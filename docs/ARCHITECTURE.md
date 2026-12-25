# 系统架构和信任模型

## 组件

桌面端由 [cmd/yaolink](../cmd/yaolink) 启动。状态与权限归 [internal/desktop](../internal/desktop) 管理。系统适配层通过托盘回调读取接收目录、请求退出或重启，倒计时窗口只回报当前操作。窗口无权自行改变设备授权或绕过传输中的退出检查。

| 代码入口 | 职责 |
| --- | --- |
| [app.go](../internal/desktop/app.go) · [hub.go](../internal/desktop/hub.go) | 服务生命周期、共享状态、托盘接入和安全退出 |
| [network.go](../internal/desktop/network.go) · [secure.go](../internal/desktop/secure.go) | 网卡监听、配对、验证设备、重连和发现 |
| [http.go](../internal/desktop/http.go) · [admin.go](../internal/desktop/admin.go) | 请求入口、来源检查、管理接口和二维码 |
| [bridge.go](../internal/desktop/bridge.go) · [浏览器扩展](../ui/extension) | 回环通信、命令派发与播放器适配 |
| [media.go](../internal/desktop/media.go) · [queue.go](../internal/desktop/queue.go) · [watch.go](../internal/desktop/watch.go) · [series.go](../internal/desktop/series.go) | 功能开关、临时队列、稍后再看和合集选择 |
| [link.go](../internal/desktop/link.go) · [chunks.go](../internal/desktop/chunks.go) · [storage.go](../internal/desktop/storage.go) | 剪贴板、文件分享、分块续传、Range 与流式 ZIP |
| [power.go](../internal/desktop/power.go) | 关机授权、一次性确认、心跳、倒计时与取消 |
| [internal/platform](../internal/platform) | Windows 用户密钥保护、托盘、登录启动、媒体键、存储与电源操作。Linux 文件仅供本地测试 |
| [ui/embed.go](../ui/embed.go) · [export.go](../internal/desktop/export.go) | 按清单嵌入网页和扩展。启动时将扩展导出至程序旁的 `Extension` |
| [ui/web](../ui/web) | 电脑管理页、手机遥控页及共享脚本和样式。Android 也使用同一份手机页面 |
| [android/src](../android/src) · [android/native.js](../android/native.js) | 扫码、发现、加密连接、文件选择、下载和返回键 |
| [tests](../tests) | 依赖浏览器、Android Java 或扩展脚本的测试。Go 单元测试与对应包同目录 |

根目录的 `go.mod`、`go.sum` 和 [vendor](../vendor) 共同固定 Go 构建依赖。Windows 版本资源随 [命令入口](../cmd/yaolink/winres) 维护。构建与测试步骤详见[开发指南](BUILD.md)。

Android 使用 Java、平台 WebView 和同一份 HTML/CSS/JS。界面随包固定发布，避免两套媒体交互各自演进。未采用 Compose。WebView 只承载包内页面，原生桥只允许固定请求，禁止从远程加载脚本，不使用跳过证书警告的 WebView 回调。第三方 HTTPS 封面图片依赖 B 站图床。Android 端签名密钥和电脑私钥均不进入脚本。

## 网络接口

| 位置 | 用途 | 身份与权限 |
| --- | --- | --- |
| 回环 127.0.0.1:39821 | 管理页及 /bridge | 管理接口限回环和本机来源，扩展桥使用浏览器扩展来源 |
| 选中私网 IPv4 TCP 39821 | 可关闭的兼容 Web 页面 | 同子网、一次性配对、内存令牌。无 TLS |
| 选中私网 IPv4 TCP 39822 | Android App | 双向 TLS 1.3、已登记手机公钥、同子网 |
| mDNS UDP 5353 | 通过 _yaolink._tcp.local. 发现候选地址 | 实例名包含电脑公钥摘要前 12 位，仅用于匹配，不授予权限 |

## 关机状态

App 在加密通道 POST /power/prepare，电脑仅接受延迟 0 或 30，生成一次性任务。Android 原生认证成功后才能发送 /power/confirm，普通网页桥没有此权限。电脑验证任务、延迟和设备。延时任务只保存在进程内，通过 /power/beat 续期，可经 /power/cancel 或电脑本地操作撤销。执行时只调用系统目录的 shutdown.exe /s /t 0，不拼接用户输入，不添加 /f。接受请求后短时间内拒绝重复提交。测试用模拟函数替代系统调用。

## 首次配对与重连

1. 电脑生成 P-256 密钥，当前 Windows 用户用 DPAPI 持久化。每次监听生成带当前 IPv4 SAN 的自签名证书。公钥身份与机器 IP 分离。
2. 电脑本地 POST /invite 产生 192 位一次性随机邀请，120 秒过期。App 二维码含协议标识、私网地址、完整电脑公钥 SPKI 的 SHA-256 摘要和邀请。界面不展示可长期使用的密码。
3. Android 在系统 Keystore 生成 P-256 设备密钥，用客户端证书完成 TLS 持有证明。App 检查服务端公钥摘要、证书时间、自签名和 IP SAN。客户端握手采用证书持有证明，服务端对每次请求单独执行设备白名单检查，不依赖公共客户端 CA。
4. App 的 /enroll 消费邀请。待确认时 /state 返回 425。电脑管理页显示手机名称和手机公钥摘要前八位，用户比对后点信任。/approve 只允许本机访问。不匹配则 /reject。未登记的设备不能读取媒体或文件。
5. 已登记设备使用 /state、/cmd、/link/* 和 /fetch/*。服务重启后通过手机公钥重新建立内存映射。App 请求不使用 HTTP 兼容入口的长期令牌。移除设备可阻止后续请求。不会收回已经下载或已开始传输的数据。
6. Android 缓存电脑地址和公开指纹。地址不可用时做局域网发现，或手动输入新地址。只有与已保存指纹匹配，且能通过 /state 请求的地址才会持久化。当前 App 同时记住一台电脑，电脑可登记多台手机。

## 远程播放状态

- 每个浏览器播放标签页有一份 shelf。临时待播、回退历史与稍后再看快照分别管理。浏览中的列表与添加目标是本地界面状态。客户端只提交之前由电脑列出的键，不能指定跳转 URL 或要删除的任意 aid。catalog 仅验证有序成员，不保存独立的播放游标。
- 临时追加按 BV 与分 P 去重，保留加入批次。removeMany 同时检查版本与全部键。全部通过后才更新待播列表。seriesStart 用所选集及后续成员生成临时队列计划，旧队列中未重复项接在尾部。确认目标媒体就绪后再提交。超时、权限撤回、目标不符及扩展报错不会消耗待播项。原生页面已切换时按 EndID 和 EndMedia 避免重复换片。
- 账号快照只在点播后激活。刷新不改变正在播放的控制端归属。移除当前播放项时按旧顺序寻找尚存的相邻稿件，没有共同邻居则停止接播。账号队列不对网站执行自动移除或重排。
- previewBatch 用调用端最后读取的合集和账号列表生成操作清单。服务端按设备与播放标签页绑定随机票据、操作、账号和有序 BV 键，空闲 2 分钟过期。每次 batchStep 只释放下一项。服务端间隔至少 900 毫秒，手机在每次回读后等待约一秒。关闭权限或解除配对废弃余下计划。
- 写入仅在 B 站一方页面中的扩展隔离脚本执行，逐项检查登录账号与现有列表，仅使用站内返回的 aid 进行单项移除。确认界面在已配对端。启用电脑授权的前提是信任这些客户端。任何已确认写入都可能影响同账号的其他设备。无批量清空、后台补写或自动反向写入。
- 配对与网络身份按凭据区分，不按 IP 合并 App 与 Web。Android 重新扫码使用兼容 TLS 客户端签名的密钥别名，验证完成后才持久化新选择。配对页在同一邀请期间复用二维码图片，刷新、过期、网络切换和邀请变化时更新或停止显示。

## 状态与兼容策略

- 开机恢复存储一份家庭网络配置。网卡标识包含适配器标识、物理地址、Windows 网络 GUID、网关和 IPv4 前缀。它用于减少误选，不构成网络身份认证。多个网络可能具有相同参数。使用自动恢复的笔记本应尽量关闭明文 Web。
- 已开启自动恢复时，优先选择保存的地址。若同一网络只剩一个合适的新地址则自动迁移。如果网卡换了、前缀改变或候选不唯一，等待人工选择。断开时关闭监听并清理临时状态。
- 设备信任及文件和剪贴板授权可持久化，播放队列、配对邀请、下载码和互传暂存属于当前会话。停止服务不会清除已保存的电脑原件和未完成分块。Web 与 App 的续传标识分开。
- 兼容原则为保留既有命令语义，扩展状态新增可选字段，协议不兼容变更使用新协议标识。发布时同步更新 EXE、手机端及浏览器扩展。当前不承诺跨主版本 App 协议互通。
