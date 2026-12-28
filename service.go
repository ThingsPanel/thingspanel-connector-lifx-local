package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"net"

	"net/netip"

	"reflect"
	"sort"

	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type remoteDevice struct {
	ID        string
	Name      string
	Type      string
	Value     map[string]any
	Unit      string
	UpdatedAt time.Time
}
type serviceClient struct {
	addr   string
	serial []byte
}

func newServiceClient(cfg map[string]any) (*serviceClient, error) {
	ip, e := netip.ParseAddr(value(cfg, "host"))
	if e != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) || ip.IsLinkLocalUnicast() {
		return nil, fmt.Errorf("approved private numeric IPv4 required")
	}
	ok := false
	for _, a := range strings.Split(getenv("LIFX_ALLOWED_IPS"), ",") {
		p, e := netip.ParseAddr(strings.TrimSpace(a))
		if e == nil && p == ip {
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("unapproved host")
	}
	serial, e := hex.DecodeString(value(cfg, "serial"))
	if e != nil || len(serial) != 6 || bytes.Equal(serial, make([]byte, 6)) {
		return nil, fmt.Errorf("invalid six-byte device serial")
	}
	return &serviceClient{net.JoinHostPort(ip.String(), "56700"), serial}, nil
}
func (c *serviceClient) devices(ctx context.Context) ([]remoteDevice, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, e := d.DialContext(ctx, "udp4", c.addr)
	if e != nil {
		return nil, fmt.Errorf("LIFX unavailable")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	req := make([]byte, 36)
	binary.LittleEndian.PutUint16(req, 36)
	binary.LittleEndian.PutUint16(req[2:], 0x1400)
	if _, e = rand.Read(req[4:8]); e != nil {
		return nil, e
	}
	if binary.LittleEndian.Uint32(req[4:8]) <= 1 {
		req[4] = 2
	}
	copy(req[8:14], c.serial)
	req[23] = req[4]
	binary.LittleEndian.PutUint16(req[32:], 101)
	if _, e = conn.Write(req); e != nil {
		return nil, fmt.Errorf("LIFX read request failed")
	}
	resp := make([]byte, 1024)
	n, e := conn.Read(resp)
	if e != nil {
		return nil, fmt.Errorf("LIFX no response")
	}
	m, e := decodeState(req, resp[:n])
	if e != nil {
		return nil, e
	}
	return []remoteDevice{{hex.EncodeToString(c.serial), "LIFX Lamp", "light", m, "", time.Now().UTC()}}, nil
}
func decodeState(req, b []byte) (map[string]any, error) {
	if len(req) != 36 || len(b) != 88 || int(binary.LittleEndian.Uint16(b)) != len(b) || binary.LittleEndian.Uint16(b[2:]) != 0x1400 || !bytes.Equal(req[4:16], b[4:16]) || req[23] != b[23] || binary.LittleEndian.Uint16(b[32:]) != 107 {
		return nil, fmt.Errorf("unexpected or malformed LightState")
	}
	u := func(i int) float64 { return float64(binary.LittleEndian.Uint16(b[i:])) }
	return map[string]any{"hue_degrees": u(36) * 360 / 65535, "saturation_pct": u(38) * 100 / 65535, "brightness_pct": u(40) * 100 / 65535, "kelvin": u(42), "power_pct": u(46) * 100 / 65535}, nil
}

type handler struct {
	info      sdk.ConnectorInfo
	mu        sync.RWMutex
	bound     map[string]map[string]any // platform device ID -> merged service and device config
	tokens    map[string]string
	clients   map[string]mqtt.Client
	reconcile chan struct{}
}

func newHandler(info sdk.ConnectorInfo) *handler {
	return &handler{info: info, bound: map[string]map[string]any{}, tokens: map[string]string{}, clients: map[string]mqtt.Client{}, reconcile: make(chan struct{}, 1)}
}

func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "LIFX 局域网只读连接", "properties": map[string]any{
		"host":   map[string]any{"type": "string", "title": "已授权设备 IPv4"},
		"serial": map[string]any{"type": "string", "title": "设备六字节序列号（12位十六进制）"},
	}, "required": []string{"host", "serial"}, "x-order": []string{"host", "serial"}}}, nil
}

func (h *handler) FormConfigFor(ctx context.Context, req sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if req.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{
			"type": "object", "title": "模拟云服务设备配置", "properties": map[string]any{},
		}}, nil
	}
	return h.FormConfig(ctx)
}

func (h *handler) RawFormDataFor(_ context.Context, req sdk.FormConfigRequest) (any, bool, error) {
	if req.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}

func (h *handler) ListDevices(ctx context.Context, req sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var cfg map[string]any
	if err := json.Unmarshal([]byte(req.Voucher), &cfg); err != nil {
		return sdk.DeviceListResponse{}, fmt.Errorf("invalid access-point voucher: %w", err)
	}
	c, err := newServiceClient(cfg)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	items, err := c.devices(ctx)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	list := make([]sdk.DiscoveredDevice, 0, len(items))
	for _, d := range items {
		if strings.TrimSpace(d.ID) == "" {
			continue
		}
		externalNumber := deviceNumber(d.ID)
		list = append(list, sdk.DiscoveredDevice{DeviceName: d.Name, DeviceNumber: externalNumber, Description: "LIFX sensor (" + d.Type + ")", ProtocolConfig: marshal(map[string]any{"remote_id": d.ID, "metric": d.Type, "device_number": externalNumber}), AdditionalInfo: marshal(map[string]any{"unit": d.Unit, "value": d.Value})})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceNumber < list[j].DeviceNumber })
	page, size := req.Page, req.PageSize
	if page < 1 {
		page = 1
	}
	if size > 100 {
		size = 100
	}
	if page > 10000 {
		return sdk.DeviceListResponse{Total: len(list)}, nil
	}
	if size < 1 {
		size = 10
	}
	start := (page - 1) * size
	end := start + size
	if start > len(list) {
		start = len(list)
	}
	if end > len(list) {
		end = len(list)
	}
	return sdk.DeviceListResponse{Total: len(list), List: list[start:end]}, nil
}

func (h *handler) OnDeviceAdd(_ context.Context, req sdk.DeviceAddRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tokens[req.DeviceID] != req.AccessToken {
		if client := h.clients[req.DeviceID]; client != nil {
			client.Disconnect(250)
		}
		delete(h.clients, req.DeviceID)
	}
	h.bound[req.DeviceID] = clone(req.DeviceConfig)
	h.tokens[req.DeviceID] = req.AccessToken
	return nil
}
func (h *handler) OnConfigUpdate(_ context.Context, req sdk.ConfigUpdateRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound[req.DeviceID] = clone(req.DeviceConfig)
	return nil
}
func (h *handler) OnDeviceDelete(_ context.Context, req sdk.DeviceDeleteRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.bound, req.DeviceID)
	delete(h.tokens, req.DeviceID)
	if c := h.clients[req.DeviceID]; c != nil {
		c.Disconnect(250)
	}
	delete(h.clients, req.DeviceID)
	return nil
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}

func value(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}
func marshal(v any) string { b, _ := json.Marshal(v); return string(b) }
func clone(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func deviceNumber(id string) string {
	hash := sha256.Sum256([]byte(id))
	return fmt.Sprintf("lifx-%x", hash[:12])
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cfg := map[string]map[string]any{}
	tok := map[string]string{}
	for id, c := range h.bound {
		cfg[id] = clone(c)
		tok[id] = h.tokens[id]
	}
	return cfg, tok
}

func (h *handler) runTelemetry(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			for _, c := range h.clients {
				c.Disconnect(250)
			}
			h.mu.Unlock()
			return
		case <-ticker.C:
			h.publishTelemetry(ctx)
		}
	}
}

func (h *handler) offline(id string, cfg map[string]any, token string) {
	m := h.mqttClient(id, token)
	if m == nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if reflect.DeepEqual(cfg, h.bound[id]) && h.tokens[id] == token {
		m.Publish("devices/status/"+id, 1, false, []byte("0")).WaitTimeout(5 * time.Second)
	}
}
func (h *handler) publishTelemetry(ctx context.Context) {
	if h.info.MQTTBroker == "" {
		return
	}
	configs, tokens := h.snapshot()
	for deviceID, cfg := range configs {
		client, err := newServiceClient(cfg)
		if err != nil {
			h.offline(deviceID, cfg, tokens[deviceID])
			continue
		}
		devices, err := client.devices(ctx)
		if err != nil {
			h.offline(deviceID, cfg, tokens[deviceID])
			continue
		}
		remoteID := value(cfg, "remote_id")
		var found *remoteDevice
		for i := range devices {
			if devices[i].ID == remoteID {
				found = &devices[i]
				break
			}
		}
		if found == nil {
			h.offline(deviceID, cfg, tokens[deviceID])
			continue
		}
		m := h.mqttClient(deviceID, tokens[deviceID])
		if m == nil {
			continue
		}
		h.mu.RLock()
		if !reflect.DeepEqual(cfg, h.bound[deviceID]) || tokens[deviceID] != h.tokens[deviceID] {
			h.mu.RUnlock()
			continue
		}
		payloadMap := clone(found.Value)
		payloadMap["observed_at"] = found.UpdatedAt.UTC().Format(time.RFC3339Nano)
		payload, err := json.Marshal(payloadMap)
		if err != nil {
			h.mu.RUnlock()
			continue
		}
		t := m.Publish("devices/telemetry", 1, false, payload)
		if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			h.mu.RUnlock()
			continue
		}
		st := m.Publish("devices/status/"+deviceID, 1, false, []byte("1"))
		st.WaitTimeout(5 * time.Second)
		h.mu.RUnlock()
	}
}

func (h *handler) mqttClient(deviceID, token string) mqtt.Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	if token == "" || h.tokens[deviceID] != token {
		return nil
	}
	if client := h.clients[deviceID]; client != nil {
		if client.IsConnected() {
			return client
		}
		client.Disconnect(250)
		delete(h.clients, deviceID)
	}
	opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("svc-" + deviceID).SetUsername(token).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
	c := mqtt.NewClient(opts)
	t := c.Connect()
	if !t.WaitTimeout(6*time.Second) || t.Error() != nil {
		return nil
	}
	h.clients[deviceID] = c
	return c
}
