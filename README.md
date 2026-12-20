# UFI003 家用 SIM 网关工具集

在一根 MSM8916 随身 Wi-Fi 棒上使用中国移动实体 SIM。家里的 Wi-Fi 负责互联网连接，SIM 负责短信和 VoLTE，云服务器提供远程网页。本文记录一台实机的验证结果，不能推断同板号的所有批次都能注册。

## 选用组件

| 需要做什么 | 从哪里开始 |
| --- | --- |
| 在 iPhone 上收到来电和短信提醒 | [Bark 服务与部署步骤](docs/notify.md) · [Go 源码](notify/main.go) |
| 记录线路离线和恢复时间 | [仅本机记录的健康服务](deploy/ufi-notify-health.service) |
| 排查能注册但没有可用线路的问题 | [开机补读与资源管理](docs/device.md) |
| 试验语音缓冲参数 | [录音和播放包装脚本](docs/device.md) |
| 减少读取短信时启动的进程 | [AirSimHub 补丁、适用提交及测试方法](patches/airsimhub/README.md) |

已有网关时，可以只运行通知组件。使用 Go 1.25 或更新版本，从仓库根目录执行以下命令。测试使用模拟推送，不会联系手机。

```sh
(cd notify && go test ./... && CGO_ENABLED=0 go build -trimpath -o ufi-notify .)
sh scripts/check.sh
```

通知默认隐藏号码和短信正文。自行决定是否把来电号码和正文交给 Bark。安装脚本仅针对通知组件，设备修复脚本不会自动安装。此版本不包含完整网页、网关服务端或刷机镜像。

## 实测边界

| 项目 | 结果 |
|---|---|
| 短信 | 在禁用普通数据自动拨号后，节点直接发出服务查询并收到回复，网关同步成功 |
| 锁屏提醒 | Bark 服务端接受了短信和响铃推送，iOS 实际展示取决于通知权限和网络 |
| 外呼 | 设备进入可信状态后，网页已通过中继拨通运营商服务号码 |
| 接听 | 公网 WebRTC 客户端通过中继接起来电，主叫听到了测试音 |
| 双向语音 | 网页下行音频及录音回放已验证，手机端双向音质与延迟仍待复测 |
| 待机 | 有过未接通且节点无呼入事件的情况，后续呼入成功，长期可靠性仍需验证 |

## 从哪里看起

1. 阅读 [排查记录](docs/diagnosis.md)，先分清读卡、入网、IMS 和音频四个问题。
2. 在棒子的主机网络命名空间中，以有相应权限的用户运行 `sh scripts/status.sh`。脚本只读，不发短信、不拨号，不打印号码和认证信息。它假定使用单个 QMI 模组和 ModemManager。
3. 查看 [部署与隐私](docs/deployment.md)，再判断是否采用防流量和会话复用示例。

完整检查需要 Python 3、Go 和常用的 POSIX 命令行工具，首次构建需要下载依赖。

## 维护

查看 [依赖审查与性能建议](docs/source-review.md)。运行 `sh scripts/resources.sh` 采样 10 秒，分别检查状态分区、根分区和内存。

## 范围和上游

本仓库包含独立程序、可选维护脚本、上游补丁和实测文档。没有整盘镜像、QCN、基带二进制、签名材料或可直接刷入的安装器。

- [AirSimHub](https://github.com/Viper-Boss/AirSimHub) 提供 Linux 节点与音频方案。
- [NasSimHub](https://github.com/Viper-Boss/NasSimHub) 提供网关。
- [ModemDeck](https://github.com/human-agent65535/ModemDeck) 是网关的上游之一。

分发前请查看 [许可与发布范围](NOTICE.md)。
