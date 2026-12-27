# YaoLink 3.2.0

在同一家庭局域网内，用 Android 手机锁定、睡眠、关机或唤醒 Windows 电脑。按需安装登录组件后，还可以在手机验证指纹，登录或解锁 Windows 本地账户。只用原有遥控、互传和剪贴板功能时，无需安装该组件。

**从 v3.1.0 预发布版升级需要重新配对。** 这两个版本使用相同包名，签名证书已变更。先核对新版来源，确认可以直接登录 Windows，保存需要保留的数据。然后撤销旧授权、卸载旧 App，安装新版并重新扫码。使用独立包名 `cn.yaolink.unlock.preview2` 的 Beta 可以暂时保留，确认迁移成功后再卸载。

## 下载与安装

| 附件 | 适用场景 |
| --- | --- |
| `YaoLink-3.2.0.zip` | 首次安装或更新电脑端。包含 Windows x64 主程序、Android 安装包、浏览器扩展和使用说明。解压后从 START.txt 开始。 |
| `YaoLink.apk` | 只安装手机端。与完整包内的 APK 逐字节一致。 |
| `SHA256SUMS.txt` | 核对上述两个附件的 SHA-256。压缩包内另有一份清单，用于核对解压后的文件。 |

- Windows 10/11 x64，主程序文件版本 3.2.0.4，未作 Authenticode 签名。扩展版本 3.1.5。Android 10 及以上，应用 ID 为 `cn.yaolink.lan`，版本号 30216。
- 在 PowerShell 执行 `Get-FileHash .\YaoLink.apk -Algorithm SHA256`，将结果与发布页校验清单比对。再按[安全说明](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/SECURITY.md)核对签名证书指纹。
- 手机登录需要 Android 11 及以上、硬件密钥与强生物识别，以及设置了非空密码的 Windows 本地账户。普通 App 配对和登录授权分开管理。

## 主要变化

- 手机「电脑控制」保留四个图标。未完成对应配对时，点操作图标只显示提示。锁定、睡眠和关机使用普通配对，从手机首页扫描电脑「连接设备」生成的 App 配对码，再在电脑「电脑控制」授予权限。Web 和浏览器扩展没有电源控制权限。
- 解锁单独配对。在手机「电脑控制」点右上角「配对」，再点「扫描配对码」扫描解锁专用码。未完成时右上角显示「继续配对」，完成后显示「管理配对」。
- 关机可选立即执行或延迟 30 秒。电脑负责计时，切到后台不影响倒计时。到期前可在原手机或电脑取消。
- 完成解锁配对后，电脑离线时也可点「唤醒」。登录服务就绪且需要登录时才请求生物识别。已解锁的会话不会重复登录。VPN 允许家庭 Wi-Fi 直连并能核实路由时可用。
- 自 v3.1.0 以来，B 站遥控调整为使用原生播放队列，支持合集连播、稍后再看单条及多选管理。请按需开启账号读写权限。

## 使用边界

仅在可信家庭网络使用。魔术包无法验证发送者，登录另需配对授权。能否从睡眠、休眠或完全关机唤醒取决于网卡、供电和固件。启用手机登录后，电脑保留双方共同保护的凭据密文，授权时短暂还原 Windows 密码。请保留原有登录方式和系统防护，不要开放公网端口。

[安装与迁移](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/START.txt) · [电脑开机与唤醒设置](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/docs/WAKE.md) · [操作指南](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/docs/USAGE.md) · [隐私说明](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/PRIVACY.md) · [验证范围与限制](https://github.com/sunjay-lee/YaoLink/blob/v3.2.0/docs/TEST-3.2.0.md)
