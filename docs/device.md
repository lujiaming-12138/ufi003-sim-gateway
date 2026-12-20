# UFI003 开机检查和低频采样

适用范围为已配置 ModemManager、QMI 与本机语音的 Debian 节点。设备树兼容串须为 `thwc,ufi003`。这些是可选示例，不随通知程序安装。请先保留原配置和 USB 管理通道，不在通话期间操作。

## 读卡与线路

- [ufi-sim-ready](../device/files/ufi-sim-ready) 按硬件名寻找基带，避免 Wi-Fi 先初始化时误选 remoteproc0。USIM 就绪但旧 DMS 接口重复报告错误 37 时，可能对卡槽 1 断电再上电。脚本只用于开机阶段。
- [ufi-line-check](../device/files/ufi-line-check) 针对注册成功但读不到 ICCID 的情况。它限定本机语音标记、测试运营商代码 46002、防流量服务、普通数据断开、同一 SIM 路径及空闲通话。连续两次异常才处理，每次启动最多尝试一次。卡槽复位还要额外满足错误 37 和 USIM 就绪等条件。它会请求重启 ModemManager，期间可能漏接来电。
- 首先在开发机运行 `python3 -B device/test-line.py`。模拟测试涵盖通话中、卡号已存在、卡号缺失和 DMS 卡住，不连接真实设备。
- 源文件预期安装在 `/usr/local/libexec/`，属主 root，模式 0755。配套的 [读卡服务](../device/files/ufi-sim-ready.service)、[线路服务](../device/files/ufi-line-check.service) 和 [定时器](../device/files/ufi-line-check.timer) 放在 `/etc/systemd/system/`。确认名称不冲突、接口及运营商匹配后，重载 systemd，按需启用读卡服务和线路定时器。不要直接启动读卡脚本做测试。
- 定时器在开机约 110 秒、5 分钟和 12 分钟检查。缺少部署专用的 ufi-data-block 或相关标记时会跳过。不要为了触发脚本伪造标记。

## 资源管理

下列文件只在原始定时器存在时使用。放入相应的 drop-in 目录后执行 `systemctl daemon-reload`，只重启对应 timer，并通过 `systemctl show -p TimersMonotonic 单元名` 核对生效周期。不要重启正在通话的节点代理。

| 示例 | 放置位置 | 周期 |
| --- | --- | --- |
| [IMS](../device/files/ims-status.conf) | nassimhub-ims-status.timer.d/50-sampling.conf | 10 秒 |
| [无线指标](../device/files/radio-status.conf) | nassimhub-radio-status.timer.d/50-sampling.conf | 45 秒 |
| [本机号码](../device/files/sim-number.conf) | nassimhub-sim-number.timer.d/50-sampling.conf | 60 秒 |

这些设置不改变短信与来电轮询。若状态常显示未知，撤回对应 drop-in 并恢复原值。[日志限额](../device/files/60-ufi-limits.conf) 是独立的 journald 示例，适用于 /etc/systemd/journald.conf.d/。它会缩短历史日志保留时间，请在修改前备份必要记录。

## 通话音频参数

[录音入口](../device/pcm/arecord-voice) 与 [播放入口](../device/pcm/aplay-voice) 是一组实验参数，配合 [服务覆盖示例](../device/pcm/latency.conf) 使用。仅匹配代码所列的 ALSA 设备及完整参数。录音端周期 320 帧、缓冲 2560 帧，播放端周期 800 帧、缓冲 6400 帧，播放启动延迟 400 毫秒。它们在 16 kHz 下取舍启动延迟和欠载噪声，不能保证其他设备也会更快。

启用前要确认设备编号与参数一致。在 /usr/local/libexec/ufi-pcm 下保留未经包装的原版 arecord 与 aplay 可执行文件，不能用指向覆盖目标的符号链接，以免递归。再把两个包装脚本放在同一目录并赋予执行权限。覆盖文件仅放在 nassimhub-agent.service.d 下，留到没有通话时重载配置并重启代理。回退时先撤销覆盖文件并重启代理，再删除包装脚本。此仓库不含 ALSA 二进制和录音。

测试建议使用同一网络，分别记录首次出声耗时、稳定通话时延、丢包和重复噪声。如果测试录音，先征得对方同意。只收到数据包不能证明对端听得清。
