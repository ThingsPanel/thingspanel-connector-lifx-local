# LIFX Local
Apache-2.0 第一方独立实现，LIFX LAN UDP 56700 GetColor (101) → LightState (107)，仅已授权灯具的固定目标 IPv4 和六字节序列。无需云，不发送控制、不广播、不扫描。不支持多区域/灯带每区域状态、开关及未知型号。LIFX 在受控网络内提供未经加密认证的 UDP；不宣称序列、源/序列号匹配是加密认证；禁止公网。
参考 [厂商帧格式](https://lan.developer.lifx.com/docs/packet-contents)、[状态消息](https://lan.developer.lifx.com/docs/information-messages)、[通信指南](https://lan.developer.lifx.com/docs/communicating-with-device)。通用 HTTP/MQTT/UDP 接入无法直接主动查询并匹配 LIFX binary frame，因此独立插件。
## 配置安装
运营方设置 LIFX_ALLOWED_IPS 为授权私有 IPv4 列表，生产中限制容器对目标 UDP 56700 的专属租户出口。填 host 为设备 IP，serial 为设备原生六字节序列（12 位十六进制，不带分隔符），随后发现灯具和绑定。身份以设备序列稳定哈希。10秒轮询，3秒超时。字段 hue_degrees, saturation_pct, brightness_pct, kelvin, power_pct；observed_at 为采集时间。设备不可达、帧无效不伪造零，状态设离线。
## 运行
使用官方 service-go SDK v1.1.0，CONNECTOR_SERVICE_IDENTIFIER=lifx-local CONNECTOR_INSTANCE_ID=demo；/health 与 SDK 表单。实际平台安装、真机、镜像、签名目录另验；示例 catalog 仅占位。测试 go test ./...、go vet ./...，双架构编译；loopback UDP 模拟仅证明协议查询及解析。
