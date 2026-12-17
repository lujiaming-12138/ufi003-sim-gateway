# UFI003_MB_V02 家用 SIM 网关实测

在一根 MSM8916 随身 Wi-Fi 棒上使用中国移动实体 SIM。家里的 Wi-Fi 负责互联网连接，SIM 负责短信和 VoLTE，云服务器提供远程网页。本文记录一台实机的验证结果，不能推断同板号的所有批次都能注册。

## 实测边界

| 项目 | 结果 |
|---|---|
| 短信 | 在普通上网 APN 禁用后，节点直接发出服务查询并收到回复，网关同步成功 |
| 锁屏提醒 | Bark 服务端接受了短信和响铃推送，iOS 实际展示取决于通知权限和网络 |
| 外呼 | 设备进入可信状态后，网页已通过中继拨通运营商服务号码 |
| 接听 | 公网 WebRTC 客户端通过中继接起来电，主叫听到了测试音 |
| 双向语音 | 网页下行音频及录音回放已验证，手机端双向音质与延迟仍待复测 |
| 待机 | 有过未接通且节点无呼入事件的情况，后续呼入成功，长期可靠性仍需验证 |

## 从哪里看起

1. 阅读 [排查记录](docs/diagnosis.md)，先分清读卡、入网、IMS 和音频四个问题。
2. 在棒子的主机网络命名空间中，以有相应权限的用户运行 `sh scripts/status.sh`。脚本只读，不发短信、不拨号，不打印号码和认证信息。它假定使用单个 QMI 模组和 ModemManager。
3. 查看 [部署与隐私](docs/deployment.md)，再判断是否采用防流量和会话复用示例。

运行本地会话测试只需 Python 3，测试使用模拟响应。

```sh
python3 -B -m unittest discover -s tests
```

## 维护

查看 [依赖审查与性能建议](docs/source-review.md)。运行 `sh scripts/resources.sh` 采样 10 秒，分别检查状态分区、根分区和内存。

## 范围和上游

本目录包含实测文档、只读检查脚本和配置示例。没有整盘镜像、QCN、基带二进制、签名材料或可直接刷入的安装器。

- [AirSimHub](https://github.com/Viper-Boss/AirSimHub) 提供 Linux 节点与音频方案。
- [NasSimHub](https://github.com/Viper-Boss/NasSimHub) 提供网关。
- [ModemDeck](https://github.com/human-agent65535/ModemDeck) 是网关的上游之一。

分发前请查看 [许可与发布范围](NOTICE.md)。
