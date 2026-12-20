# AirSimHub 节点读取优化补丁

基于 [AirSimHub](https://github.com/Viper-Boss/AirSimHub) 提交 `ea019485e5d890a96acae357c52b94c746de837f`。本目录的 [补丁](inbox.patch) 包含上游上下文，按 [AGPL-3.0-only](COPYING) 提供。保留上游权利声明和许可证。未包含固件、内核、真实短信或设备配置。

2026-12-20 整理的改动通过 D-Bus 读取短信和服务状态，检查读取前后 SIM 与服务实例是否一致，无法确定时回退到原命令行实现。状态为 receiving 的短信尚未接收完毕，先跳过这一条，下一轮重新判断。空闲且仅有一个语音调制解调器时省去不必要的 SIM 查询。

在一份干净的上游源码目录执行以下命令，将 PATCH 改为本目录补丁的绝对路径。

```sh
PATCH=/path/to/ufi003-sim-gateway/patches/airsimhub/inbox.patch
git switch --detach ea019485e5d890a96acae357c52b94c746de837f
git apply --check "$PATCH"
git apply "$PATCH"
(cd node/agent && GOWORK=off CGO_ENABLED=0 go test -count=1 ./...)
```

回退前先检查本地改动，使用 `git apply -R --check "$PATCH"` 和 `git apply -R "$PATCH"`。测试代码默认不读真实短信。可选的 TestLocalReadParity 只有在显式设置 UFI_LOCAL_PARITY=yes 时才读取本机收件箱并逐字段比较。只能在自己有权管理的设备上运行。

一次实机只读对照中，20 条已收短信加 1 条接收中的短信，三次完整记录逐字段一致。旧路径中位数 5.82 秒，新路径 0.116 秒。该成绩只代表读取函数。此版本未做整机长期及完整通话回归验证，不提供签名 OTA 镜像。
