# YaoLink 一键解锁 3.2.0-preview.3 验证记录

> 此页归档 3.2.0-preview.3 的验证结果和当时的界面用语。当前版本请阅读[安装说明](../START.txt)、[组件说明](README.md)、[安全说明](../SECURITY.md)和 [3.2.0 验证记录](../docs/TEST-3.2.0.md)。

2026-12-27 · Windows x64 交叉编译 · Android 11 起 · 测试签名

## 先区分三件事

| 观察 | 能确认 | 不能确认 |
|---|---|---|
| 手机提示已发送唤醒包 | 应用已在选定的本地 Wi-Fi 提交 UDP 广播 | 网卡已收到、电脑因它启动、其他设备不能发包 |
| 电脑显示配对手机 IP 和最近授权时间 | 服务曾接受本次配对的有效签名与密钥材料，并给当前登录界面签发一次授权 | 上一个 WOL 包来自这部手机、具体是哪位用户的指纹、Windows 已登录成功 |
| 目标账户进入桌面 | Windows 接受了登录 | 系统其他登录方式都被禁止 |

服务只监听指定有线 IPv4 的 TCP 39829，不接收 UDP 唤醒包。手机在同一子网向广播地址的 UDP 9 发 3 份相同的标准魔术包，载荷只含同步字节与目标 MAC。Windows 服务无需给 UDP 9 开入站端口。网卡或驱动可能上报唤醒原因，有的还会保存报文。普通 WOL 没有可供验证的配对签名。能看到源地址并不能验证身份，开机后也不能把两个事件当成同一发送者。

## 自己核对局域网边界

在可信的家庭网络，启用登录后打开 PowerShell。下面的命令只读本机状态，不访问路由器，不修改配置。

```powershell
Get-NetConnectionProfile | Select-Object InterfaceAlias,NetworkCategory
Get-NetFirewallProfile -PolicyStore ActiveStore | Select-Object Name,Enabled,DefaultInboundAction
Get-NetTCPConnection -State Listen -LocalPort 39829 |
    Select-Object LocalAddress,LocalPort,OwningProcess
$rules = Get-NetFirewallRule -PolicyStore ActiveStore -DisplayName 'YaoLink Unlock 3.2 *'
$rules | Select-Object DisplayName,Enabled,Direction,Profile,Action,EdgeTraversalPolicy
$rules | Get-NetFirewallAddressFilter | Select-Object LocalAddress,RemoteAddress
$rules | Get-NetFirewallPortFilter | Select-Object Protocol,LocalPort
$rules | Get-NetFirewallApplicationFilter | Select-Object Program
Get-NetAdapterPowerManagement -Name '以太网' |
    Select-Object Name,WakeOnMagicPacket,WakeOnPattern
powercfg /lastwake
```

- 监听地址应为电脑有线 IPv4，不能是 0.0.0.0 或 ::。专用网络防火墙应开启。新建的允许规则应为入站、Private、TCP 39829、指定程序 YaoLinkService.exe 和本机有线地址。安装演练初期的远端范围为选择的子网。完成配对后服务立即校验实际手机 IP，点「启用登录」时将防火墙规则进一步收紧为单台手机地址。若此时规则过宽、存在其他意外允许规则或防火墙未开启，请暂停登录并核查。
- 网卡名不同可替换“以太网”。若驱动支持，可在设备管理器选择只允许魔术包唤醒，减少普通流量误唤醒。这样不会限制魔术包的来源。lastwake 提供上一次睡眠恢复的信息，关机后开机不保证有记录。
- 外网可达性取决于上游设备。检查光猫及路由器的端口转发、UPnP 动态映射、DMZ、远程管理或云端 WOL、VPN、跨网段转发及广播中继。Windows 只读检查不能证明这些路径已关闭。不要为了测试临时开放公网端口。
- 访客网及不可信设备应与电脑隔离。若要求“只有配对手机能让电脑通电”，可将电脑放进仅允许可信常在线网关发送唤醒流量的隔离网段，由网关先验身份再代发。还须阻断其他设备直达网卡的二层路径。这个包未部署网关，也未验证路由器支持这些功能。只加一个代发服务而不隔离原路径无法实现目标。

## 已在构建环境验证

| 项目 | 结果 |
|---|---|
| Go 竞态检查 | 32 个顶层测试通过，涵盖配对失效、手机 IP、网卡类型、路由、网段、演练、会话切换、授权超时、速率、并发与历史版本识别 |
| 双设备保护 | 验证凭据最小及最大长度、缺少或错误手机材料、绑定变化、密文异常、重用旧记录应答、重放及轮换。使用临时随机密钥与模拟数据 |
| 回环互操作 | Java 与 Go 在 127.0.0.1 完成 TLS 1.3、扫码数据解析、双公钥配对、演练、状态查询、授权及模拟领取。此测试模拟局域网来源及系统登录进程 |
| 手机网络 | 52 项合成局域网与 WOL 检查通过。验证直连 Wi-Fi、子网边界、冲突路径、VPN、目标 MAC 和 102 字节报文，不发真实广播 |
| 等待和取消 | 虚拟时钟覆盖就绪、首查超时仅发一组、端口未监听时等待、取消、截止与错误。证书或协议错误停止 |
| 通信异常 | TLS 证书和 IP 不匹配、非法二维码、非就绪、短帧、错误封装、重复签名请求均按预期处理 |
| 二维码 | 24 个模拟二维码 × 4 个旋转方向，272 px 共 96 次识别通过 |
| Windows 构建 | Go vet、x64 交叉编译、DLL 导出及系统依赖检查通过。C++ 报文检查遍历 65,536 个长度值。预览 2 服务摘要在升级清单中，登录 DLL 和自检组件未变 |
| Android 构建 | 目标 API 35，APK v3 签名及对齐检查通过。包名与测试签名和预览 2 一致，版本号升至 30202 |

## 未实测及退出条件

未在真实 Windows 上运行安装、升级、DPAPI、注册表、系统服务、防火墙、COM 自检、锁屏、登录、暂停或卸载。未实测 Android Keystore、相机、Wi-Fi 和指纹提示。未连接实际路由器或改动任何用户设备。此版本未经过独立安全审计，不能保证风险与原生 Windows 登录相同。

先按 START.txt 测演练和取消，再测锁屏，最后测休眠和关机。如果未经手机授权就因 YaoLink 登录、授权时间异常更新、配对码不一致或出现未知监听，立即暂停登录并排查。密码验证失败时请勿重复尝试。系统可能仍要求进入登录页或选择账户。紧急停用和完整卸载是两个步骤。

## 方案依据

- [Windows 凭据提供程序](https://learn.microsoft.com/en-us/windows/win32/secauthn/credential-providers-in-windows) 负责提交凭据，系统认证模块负责判断能否登录。微软的 [Companion Device Framework](https://learn.microsoft.com/en-us/windows-hardware/design/device-experiences/windows-hello-companion-device-framework) 已弃用。
- [PhoneUnlock](https://github.com/Azer884/PhoneUnlock) 使用 LSA secret。[WinUnlock](https://github.com/imabd645/WinUnlock) 使用机器 DPAPI。[fido-local-logon](https://github.com/token2/fido-local-logon) 用实体密钥协助解密本地凭据。这些项目仍涉及可恢复的 Windows 密码。这里仅参考思路，没有引入它们的代码。
- [Android Keystore](https://developer.android.com/privacy-and-security/keystore)、[每次操作的生物验证](https://developer.android.com/identity/sign-in/biometric-auth) 和 [OAEP 参数](https://developer.android.com/privacy-and-security/cryptography) 说明手机端的硬件能力及兼容性要求。
- [NDIS WOL 类型](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/ntddndis/ne-ntddndis-_ndis_pm_wol_packet)、[驱动报告能力](https://learn.microsoft.com/en-us/windows-hardware/drivers/network/reporting-wake-reason-status-indication-capabilities)、[powercfg](https://learn.microsoft.com/en-us/windows-hardware/design/device-experiences/powercfg-command-line-options) 与 [RFC 2644](https://www.rfc-editor.org/rfc/rfc2644) 分别说明网卡匹配、唤醒记录及路由器的定向广播默认行为。
