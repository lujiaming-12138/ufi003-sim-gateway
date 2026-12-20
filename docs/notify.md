# 在 OCI 或其他 Linux 主机部署通知服务

如果你的手机只需要锁屏提醒，先启用来电或短信服务即可。点击通知后在网页上接听。该程序不负责传输语音，也不能在 iOS 锁屏界面显示系统接听按钮。

## 部署前

- 服务器已运行兼容 NasSimHub 1.15.0 的网关，且能在本机通过 `https://127.0.0.1:7577` 访问。证书需包含相应 IP 的 SAN。程序固定连接本机，拒绝重定向，证书校验使用你提供的 CA。不同端口需同步修改 [主程序](../notify/main.go) 中的 origin 和拨号地址并重测。
- 在网关中确认已有可用线路。使用有相应读取权限的账号。短信和来电按线路 ID 过滤。健康监测适合单设备网关，需要读取节点和线路状态。
- Linux 使用 systemd 247 或更新版，具备 LoadCredential 与 DynamicUser 支持。Go 模块要求 Go 1.25 或更新版。构建及模拟测试无需真实号码或服务凭据。

## 构建和安装

在仓库根目录运行以下命令。安装脚本只复制程序、服务文件并重载 systemd。已有配置会保留，不会自动启动，不修改网关、防火墙或 DNS。

```sh
(cd notify && go mod verify && go test ./... && CGO_ENABLED=0 go build -trimpath -o ufi-notify .)
sudo sh deploy/install.sh
sudoedit /etc/ufi-notify/config.json
sudo install -m 600 /path/to/your/hub-ca.pem /etc/ufi-notify/ca.pem
```

[配置模板](../deploy/config.example.json) 中的空值需要按自己的环境填写。

| 字段 | 含义 |
| --- | --- |
| username、password | 网关账号及密码。只保存在服务器受保护的文件中 |
| line | 事件中的 line_id，可从已登录管理页的线路列表查看对应的 id。不是手机号或设备序列号 |
| web | 可选的 HTTPS 网页根地址，例如 `https://gateway.example`。不要加尾斜杠、路径、参数或登录信息。留空不携带跳转链接 |
| show_number | 默认 false。设为 true 才在通知中显示主叫或短信来源号码 |
| show_body | 默认 false。设为 true 会推送完整短信，可能包含验证码 |

程序从系统凭据单独读取 Bark 设备密钥。仅在需要通知时执行下面的命令。密钥文件只放一行设备密钥。不要填整个推送 URL。

```sh
sudo touch /etc/ufi-notify/key
sudo chmod 600 /etc/ufi-notify/key
sudoedit /etc/ufi-notify/key
sudo systemctl enable --now ufi-notify@calls.service
sudo systemctl enable --now ufi-notify@sms.service
```

通知会发送到 Bark 官方服务。即使不显示正文，通知时间和类型仍会经过推送服务。测试请用自己的设备。已运行旧版转发程序时，先停用旧订阅以免收到两份通知。

## 核验

```sh
sudo systemctl enable --now ufi-notify-health.service
sudo journalctl -u ufi-notify-health -u ufi-notify@calls -u ufi-notify@sms -n 30
```

- `stream ready calls` 和 `stream ready sms` 表示相应事件流建立。`call state received` 表示已收到通话状态。还需用自己的电话和短信验证手机实际收到通知。
- 健康服务每 30 秒检查一次。注册后没有网页线路会记录 `NO_LINE`，持续异常超过 3 分钟会额外记录，恢复时输出持续秒数。它只写本机日志，不需要 Bark 密钥。
- 每个服务独立保存登录缓存。通知去重数据库记录事件 ID 摘要和时间，启动时清除过期记录。掉线期间漏掉的事件不保证补发。变更配置后重启相应服务。
- 停用时运行 `sudo systemctl disable --now ufi-notify@calls ufi-notify@sms ufi-notify-health`。停用不会清除本机配置或状态目录。

## 验收范围

公开版通过 Go 单元测试、模拟 Bark 请求、隐私默认值检查和编译。个人部署版已接入真实事件流。公开版的通用安装流程尚未在全新服务器端到端测试。
