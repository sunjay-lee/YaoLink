# 安全边界

适用于本人控制的可信家庭局域网。请勿将端口映射到公网。选定网卡和路由器白名单是附加过滤条件，不能代替身份校验。

- App 的私网连接使用双向 TLS 1.3。初始信任来自本人电脑屏幕上的二维码和本机确认。不要使用他人转发的配对图片。Android 私钥由系统 Keystore 管理，硬件保护级别取决于具体设备。电脑配置由 DPAPI 保护，不能抵御已控制同一 Windows 用户的程序。
- Web 兼容访问为明文 HTTP，网页控制、临时令牌、剪贴板、文件、搜索词和标题可能被同网段监听或修改。下载码允许持码者领取特定文件。使用 App 时建议关闭兼容 Web，特别是启用自动恢复的电脑。
- 本机管理端信任本地登录用户与本机浏览器。浏览器扩展桥允许扩展来源，本机恶意程序和不可信扩展不在防护范围内。沿用 B 站浏览器登录状态，不导出账号 Cookie。封面图片可能直接请求 B 站图床。
- 「添加到 B 站稍后再看」和「从稍后再看批量移除合集稿件」分别授权。新安装默认关闭，升级保留原添加权限。「全部媒体」不会主动开启两项写权限。授权对所有已配对的 App 和 Web 生效。确认清单是客户端交互，不能防止已获授权的恶意客户端模拟确认。建议不需要时关闭账号写入，并仅在可信网络使用 Web。
- 账号批量操作先由电脑按当前账号成员和最近浏览的选集计算范围，逐项核查。接口超时或取消可能已有部分效果。操作后请回读，避免重复提交。不会将 Cookie 或防伪字段传给手机。批量移除按整个稿件生效，可能包含之前单独添加的同一 BV。
- 扩展在 www.bilibili.com 隔离脚本内通过 Cookie Store 取指定的 bili_jct 防伪字段，用于站内请求。未声明浏览器 cookies 权限，不读取 SESSDATA，不转发防伪字段、账号 Cookie 或原始响应给远端。无视频页时可能短暂打开 B 站后台页完成提交。仅在该标签仍停留于程序创建的未激活临时地址时自动关闭它。
- 遗失手机时在电脑端移除该设备。离线手机仅清除本地地址不能代替电脑端撤权。怀疑电脑身份泄露时，停止连接、退出应用，离线备份后移走 home3.dat 再重新登记各手机。
- 关机仅对单独授权的已配对 App 开放。原版 App 要求系统验证。服务器校验设备身份、操作编号、权限、时限及确认参数，不接收生物数据，也无法证明改装客户端完成了本地验证。只授权本人控制的设备。未提供任意系统命令接口。仅运行来自可信来源的 EXE，扩展文件夹应仅允许可信用户写入。
## 私密报告

请在 [GitHub Security Advisories](https://github.com/sunjay-lee/YaoLink/security/advisories) 使用 “Report a vulnerability” 提交最小复现条件、受影响版本及平台。若当前没有私密入口，请仅在 Issues 请求维护者开通私密联络方式，勿公开问题细节。不要附真实密钥、二维码、带令牌的截图、个人账号数据或家庭设备详情。维护者会优先处理最新公开版本的报告。

实现参考：[Android Keystore](https://developer.android.com/privacy-and-security/keystore)、[Android WebView 桥限制](https://developer.android.com/privacy-and-security/risks/insecure-webview-native-bridges)、[Go crypto/tls](https://pkg.go.dev/crypto/tls)、[Windows DPAPI](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata)。
