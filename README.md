# LIFX Local
Apache-2.0 第一方独立实现，LIFX LAN UDP 56700 GetColor (101) → LightState (107)，仅已授权灯具的固定目标 IPv4 和六字节序列。无需云，不发送控制、不广播、不扫描。不支持多区域/灯带每区域状态、开关及未知型号。LIFX 在受控网络内提供未经加密认证的 UDP；不宣称序列、源/序列号匹配是加密认证；禁止公网。
参考 [厂商帧格式](https://lan.developer.lifx.com/docs/packet-contents)、[状态消息](https://lan.developer.lifx.com/docs/information-messages)、[通信指南](https://lan.developer.lifx.com/docs/communicating-with-device)。通用 HTTP/MQTT/UDP 接入无法直接主动查询并匹配 LIFX binary frame，因此独立插件。
## 配置安装
运营方设置 LIFX_ALLOWED_IPS 为授权私有 IPv4 列表，生产中限制容器对目标 UDP 56700 的专属租户出口。填 host 为设备 IP，serial 为设备原生六字节序列（12 位十六进制，不带分隔符），随后发现灯具和绑定。身份以设备序列稳定哈希。10秒轮询，3秒超时。字段 hue_degrees, saturation_pct, brightness_pct, kelvin, power_pct；observed_at 为采集时间。设备不可达、帧无效不伪造零，状态设离线。
## 运行
使用官方 service-go SDK v1.1.0，CONNECTOR_SERVICE_IDENTIFIER=lifx-local CONNECTOR_INSTANCE_ID=demo；/health 与 SDK 表单。实际平台安装、真机、镜像、签名目录另验；示例 catalog 仅占位。测试 go test ./...、go vet ./...，双架构编译；loopback UDP 模拟仅证明协议查询及解析。

## 1.0.1 安装兼容候选（尚未正式发布）

UDP56700，仅固定私有IPv4与12位十六进制设备序列；无云、广播或扫描。填写 host 和 serial，授权私有网络须隔离。 管理员设置 `LIFX_ALLOWED_IPS` ，只列经授权设备的IP，多设备逗号间隔，不允许管理网段或跨租户共用凭据。安装后从服务接入发现、绑定，确认设备身份及字段，断开应显示不可用而非虚构0。仅监测，不写。实际1.0.0已批准镜像在官方v121 Agent隔离实验中两架构通过： [CI 53037945151](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/53037945151)，作业164230078615 / 164230078955；原Agent以65534:65534运行，准确读取零/false，未授权目标不发请求，坏帧拒绝、恢复同身份、撤销停止。不是实机或官方签名发布。新候选仅将Docker默认UID/GID对齐65534:65534、补真实安装配置声明及版本元数据，必须在新制品生成后再次核验摘要和安装。官方签名目录旧行不能移除。
