package main

import (
	"context"
	"encoding/binary"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net"
	"testing"
)

func TestLocalQuery(t *testing.T) {
	t.Setenv("LIFX_ALLOWED_IPS", "127.0.0.1")
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 56700})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	go func() {
		b := make([]byte, 36)
		n, addr, e := c.ReadFromUDP(b)
		if e != nil {
			return
		}
		if n != 36 || binary.LittleEndian.Uint16(b[32:]) != 101 {
			t.Error("wrong get")
			return
		}
		r := make([]byte, 88)
		copy(r, b)
		binary.LittleEndian.PutUint16(r, 88)
		binary.LittleEndian.PutUint16(r[32:], 107)
		binary.LittleEndian.PutUint16(r[40:], 65535)
		binary.LittleEndian.PutUint16(r[42:], 3000)
		c.WriteToUDP(r, addr)
	}()
	h := newHandler(sdk.ConnectorInfo{})
	r, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: `{"host":"127.0.0.1","serial":"d073d5001234"}`})
	if e != nil || r.Total != 1 {
		t.Fatal(r, e)
	}
}
func TestBadState(t *testing.T) {
	if _, e := decodeState(make([]byte, 36), make([]byte, 87)); e == nil {
		t.Fatal("bad packet")
	}
	t.Setenv("LIFX_ALLOWED_IPS", "127.0.0.1")
	if _, e := newServiceClient(map[string]any{"host": "192.168.1.3", "serial": "d073d5001234"}); e == nil {
		t.Fatal("not approved")
	}
}
