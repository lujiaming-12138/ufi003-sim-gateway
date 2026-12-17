# AirSimHub 与 NasSimHub 源码审查记录

在抽查的代码路径中，未发现静默上传短信、录音或后台挖矿的明确证据。最值得注意的是 **NasSimHub 默认尝试把网关的 NKN 公钥登记到公共活跃统计目录**。公开记录可能让外部观察者关联同一网关在不同时间的活动。只需要短信、电话和网页管理时，建议优先核对这项设置。

## 版本和范围

下文文件路径均相对于对应仓库根目录。

| 对象 | 审查依据 | 核对结果 |
| --- | --- | --- |
| AirSimHub | 源码归档标注的提交 `ea019485` | 解包后的 375 个普通文件逐字节一致。源码、内核及头文件包、启动镜像、音频源码共 5 份构建输入通过本地 SHA-256 清单校验 |
| NasSimHub | 网关源码快照的 `VERSION` 为 `1.15.0` | 抽查启动流程、对外通信、短信转发、网页依赖和通话轮询。未独立确认此快照对应的上游提交 |
| ModemDeck | NasSimHub 的 `UPSTREAM.md` 标记基线 `0437f297` | 用于追溯衍生关系和许可边界，未单独审查完整上游 |

检查了 AirSimHub 的 `node/agent/go.mod`、`node/agent/go.sum`、网关的 `go.mod` 及两份网页源码快照的 `web/package-lock.json`。两份网页锁文件各有 310 个依赖条目，均指向 npm 官方注册表且带完整性校验值。标有安装脚本的包为 `esbuild` 和 `fsevents`。校验值可帮助检测内容变化，无法证明原始包可信。

## 默认联网行为

以下结论描述缺少已保存配置时的代码行为。实际运行还受构建选项、持久化设置、组件可用性和联网状态影响。

| 组件 | 发现 | 源码依据 |
| --- | --- | --- |
| 网关 NKN 客户端 | 默认开启。启动后维护网络连接，连接成功后可接收控制消息 | `cmd/modemdeck/main.go`、`internal/httpapi/homesim_nkn_settings.go` |
| NKN 公共统计目录 | 单独默认开启。用网关 NKN 身份订阅覆盖 24 小时、30 天和 90 天的公开主题。订阅元数据为空，调用处未附加号码或短信 | `internal/httpapi/homesim_nkn_network.go` 的 `loadSettings`、`supervise` 和 退订逻辑 |
| 分布式哈希表（DHT） | 默认开启，需要相应代理支持。可用于节点发现和交换版本信息 | `internal/httpapi/homesim_dht.go`、`internal/httpapi/homesim_tunnel_lifecycle.go` |
| 版本分享 | 默认经对等网络共享签名版本清单。分享开关与主动查询分开 | `internal/httpapi/release_peers.go` |
| NKN 中继进程 | 提供可选中继及收益相关功能。默认关闭，启动还需要相应程序和配置 | `internal/httpapi/homesim_nkn_node.go`、`internal/httpapi/homesim_nkn_lifecycle.go` |
| 短信与 Bark | 通用转发器要求渠道启用并订阅短信事件。Bark 有独立配置。若发送正文且未启用内容加密，推送服务可读取正文，可能包括验证码 | `internal/httpapi/homesim_forward.go`、`internal/barkpush/barkpush.go` |
| AirSimHub 局域网发现 | 默认启用 mDNS。会公布设备标识、平台、协议、配对状态和服务位置，所查公告字段不含 SIM 号码或短信 | `node/deploy/agent.conf`、`node/agent/advertise/advertise.go` |

若不使用对等网络，先确认远程连接、转发规则和设备发现没有依赖这些功能，再依次关闭公共统计目录、版本分享、DHT 和 NKN 客户端。先关目录让后台任务有机会退订。退订可能失败，已有链上历史也可能保留。重新检查各开关和运行状态，并验证远程连接、短信与语音。仅关闭分享仍可能有版本查询流量。

## 降低节点空闲负载

优先减少只读查询启动的子进程。下表列出可试验的间隔，实际执行周期还包含任务耗时和系统调度延迟。缓存超过有效期可能导致界面显示未知状态。

| 任务 | 默认间隔 | 建议试验值 | 缓存有效期 | 定时器与缓存代码 |
| --- | --- | --- | --- | --- |
| IMS 注册与服务状态 | 5 秒 | 10 秒 | 30 秒 | `node/deploy/audio/nassimhub-ims-status.timer`、`node/agent/internal/imsprobe/qmi.go` |
| 无线频段与小区指标 | 15 秒 | 45 秒 | 90 秒 | `node/deploy/audio/nassimhub-radio-status.timer`、`node/agent/internal/systemstats/radio.go` |
| SIM 本机号码 | 30 秒 | 60 秒 | 90 秒 | `node/deploy/nassimhub-sim-number.timer`、`node/agent/internal/simnumber/cache.go` |

IMS 脚本每轮通常执行一次 `mmcli` 和两次 `qmicli`，无线脚本每轮执行两次 `qmicli`。本机号码探测可复用同一张卡 30 分钟内的有效查询结果。放慢刷新会增加换卡后显示新号码的等待时间。对应实现见 `node/deploy/audio/query-ims-status`、`node/deploy/audio/query-radio-status` 和 `node/agent/internal/simnumber/probe.go`。

1. 在相同空闲时长和通话负载下，分别记录调整前后的 CPU 时间、内存占用、定时任务次数、日志增长量及缓存年龄。一次调整一项。
2. 用 systemd 覆盖配置时保留首次启动延迟，确认生效的计时规则没有重复。仅重载配置并重启对应定时器。语音服务的 `node/deploy/audio/nassimhub-agent-voice.conf` 在代理停止后会挂断全部通话，避免在通话中重启代理或贸然降低内存硬限制。
3. 保持通话和短信处理频率。所查网关快照的 `internal/nassimhubnode/call_poll.go` 每秒检查通话状态。节点的 `node/agent/internal/systemstats/sampler.go` 在最后一次读取后约 30 秒停止采样，比较空闲负载时应保持监控页面的使用方式一致。
4. 复测来电、外呼、双向音频、录音回放和短信收发。发现状态频繁过期或响应变慢时，恢复对应定时器原值。清理磁盘前先区分持久存储和内存文件系统，优先限制日志增长，保留业务数据与可恢复备份。

## 许可和发布范围

- AirSimHub 的 `LICENSE`、`LICENSES/README.md` 和 `NOTICE.md` 指明项目自有用户态代码、集成代码及文档采用 AGPL-3.0-only。`kernel/audio/` 通常适用 GPL-2.0-only，具体文件的 SPDX 标记优先。
- NasSimHub 的 `UPSTREAM.md`、`NOTICE.md`、`LICENSE` 和 `LICENSE-AGPL.txt` 分别说明 ModemDeck 衍生部分受 PolyForm Noncommercial 1.0.0 非商业限制，原创新增部分适用 AGPLv3。保留适用声明，逐文件确认分发条件。修改受 AGPL 约束的程序并提供远程交互时，应核对第 13 条的对应源码提供义务。
- 第三方代码、图标、音频与数据各有授权，参见 NasSimHub 的 `THIRD_PARTY_NOTICES.md` 及各组件许可。上游许可不自动覆盖另行取得的素材、基带或厂商固件。公开资料应排除设备分区镜像、校准数据、通信内容和认证材料。

## 结论边界

本次为静态抽查。未连接设备、抓取流量、核验线上二进制与源码的一致性，也未逐行审查全部传递依赖、闭源基带、启动链或厂商程序。构建输入校验只证明与本地清单一致。性能建议尚需实测，不能据此承诺具体的 CPU、内存或磁盘节省量。
