# YaoLink 登录选项

这是供 Windows 10 / 11 x64 本地密码账户使用的 V2 Credential Provider。它只在登录或解锁时为已配置、经 LogonUI 枚举的本地账户提供一个额外选项。它不注册过滤器，不采集键盘输入，不处理 UAC、RDP 或更改密码。安装和撤销由配套管理程序完成，不要用 regsvr32 注册。

## 构建与测试

在 Debian 13 使用 GNU C++、Python 3、binutils、g++-mingw-w64-x86-64-posix 和 mingw-w64-x86-64-dev。

```bash
CXXWIN=x86_64-w64-mingw32-g++-posix ./build.sh
```

脚本运行本机协议测试，检查完整响应长度范围、授权编号和 UTF-16 边界，再交叉编译 64 位 DLL 和免注册检查程序。最后检查 DLL 的导出、导入和 PE 保护标记。产物在 build 目录。

把同次构建的 ProviderSmoke.exe 与 YaoLinkProvider.dll 放在同一受信任目录。在 Windows 普通用户命令行运行 ProviderSmoke.exe。该检查只直接加载 DLL，核验 COM 类工厂、接口、零用户时不出登录项、字段、场景限制和释放。它不会安装服务或注册组件，也不会进行 Windows 登录。只在实际 Windows 环境执行后，才能记录该检查的结论。

## 机制与限制

- 管理程序在 HKLM 的 64 位注册表视图登记指定账户 SID 和用户名。DLL 将其与本机账户和系统枚举的 SID 比对，拒绝非控制台会话。
- COM 必须使用 Apartment。后台线程约每 900 毫秒查询一次本机服务，仅获取一次性授权号。管道客户端以 Identification 级别打开管道，并核对服务管理器返回的进程号。手机未授权时不会提交。
- 新授权抵达后通过组件所属线程触发 CredentialsChanged。LogonUI 决定当前是否允许直接提交，可能要求点击箭头。锁屏背景页和登录页之间的切换由 Windows 控制。
- GetSerialization 才会按授权号领取一次密码。DLL 检查长度和 UTF-16 结构，调用 CredProtectW 后生成供 Negotiate 验证的缓冲区，在返回前擦除本地密码数组。系统对返回的缓冲区负责。组件不写入密码或日志。
- 配置失效、管道不可用或授权超时不会触发凭据提交。实际密码错误仍会计入 Windows 账户的失败登录次数，首次失败后应先使用原有登录方式检查账户。
- 实机验收应在可还原的 Windows 测试机上完成。先验证原有 PIN 或密码可用，再检查锁屏、取消指纹、未授权手动点击、有效授权、授权过期、服务停止、重新启动及卸载后原有登录选项。使用其他账户时应验证不出现 YaoLink 选项。

## Microsoft 资料

- [保留系统登录方式](https://learn.microsoft.com/en-us/windows/win32/secauthn/credential-providers-in-windows)
- [V2 账户关联](https://learn.microsoft.com/en-us/windows/win32/api/credentialprovider/nn-credentialprovider-icredentialprovidercredential2)
- [使用场景及 Windows 10 之后的锁屏行为](https://learn.microsoft.com/en-us/windows/win32/api/credentialprovider/ne-credentialprovider-credential_provider_usage_scenario)
- [授权变更通知](https://learn.microsoft.com/en-us/windows/win32/api/credentialprovider/nf-credentialprovider-icredentialproviderevents-credentialschanged)
- [系统可能保留登录按钮](https://learn.microsoft.com/en-us/windows/win32/api/credentialprovider/nf-credentialprovider-icredentialprovidercredential-setselected)
- [提交凭据](https://learn.microsoft.com/en-us/windows/win32/api/credentialprovider/nf-credentialprovider-icredentialprovidercredential-getserialization)
- [保护提交内容](https://learn.microsoft.com/en-us/windows/win32/api/wincred/nf-wincred-credprotectw)
