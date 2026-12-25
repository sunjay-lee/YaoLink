![YaoLink 局域网助手在 Windows 和 Android 上的界面](docs/images/cover.png)

# YaoLink 3.1.0

起因只是大冬天的，想窝在床上刷B站，手机又看着不爽，于是就有了YaoLink。在同一个局域网里，用手机挑选 B 站视频、控制电脑播放、互传文件和分享剪贴板。电脑运行 Windows 独立程序，手机可使用 Android App 或浏览器，两者也可以同时连接。

[使用手册](docs/USAGE.md) · [版本更新](CHANGELOG.md) · [源码导航](#源码导航) · [构建与测试](docs/BUILD.md) · [测试报告](docs/TEST-3.1.0.md) · [安全说明](SECURITY.md) · [兼容性](docs/COMPATIBILITY.md)

## 3.1.1 试用版改动

- 在「我的 → 稍后再看」或「队列 → 稍后再看」点播，上一条、下一条和自动接播都按账号列表顺序执行。只浏览列表不会切换播放来源。
- 临时队列保留所有条目。「本次已播」按最近播放排序，点一条即可回看，接播仍按原队列顺序。记录只保留在本次会话中。
- 扩展优先在当前 B 站播放器内切换视频。需要整页跳转时，浏览器仍可能退出全屏。电脑端可开启「切换后恢复全屏」。

<details>
<summary>查看 3.1.1 临时队列和本次已播的界面</summary>

以下截图来自 APK 内置页面，使用演示数据。

| 全部条目按队列顺序显示 | 本次已播按最近播放排序 |
| :---: | :---: |
| [![临时队列全部条目](docs/images/retained.png)](docs/images/retained.png) | [![本次已播与原始位置](docs/images/played.png)](docs/images/played.png) |

</details>

详见[变更记录](CHANGELOG.md)和[验证范围](docs/TEST-3.1.1.md)。下方已发布的 3.1.0 安装包不含这些改动。

## 下载 3.1.0

[Windows x64 便携包](https://github.com/sunjay-lee/YaoLink/releases/download/v3.1.0/YaoLink-3.1.0-windows-x64.zip) · [Android 10+ APK](https://github.com/sunjay-lee/YaoLink/releases/download/v3.1.0/YaoLink-3.1.0.apk) · [单独 EXE 与全部附件](https://github.com/sunjay-lee/YaoLink/releases/tag/v3.1.0) · [SHA-256](https://github.com/sunjay-lee/YaoLink/releases/download/v3.1.0/SHA256SUMS.txt)

首次公开试用。Windows 程序未做 Authenticode 签名。下载安装包时请核对发布账号和校验值。GitHub 自动生成的源码压缩包用于开发。

> 新安装默认只开放加密 App 入口。Web 兼容访问使用明文 HTTP，按需开启。媒体权限会影响同一电脑上所有已配对的手机端。启用账号写入会改变真实的稍后再看列表。请阅读[数据与权限](PRIVACY.md)和[安全说明](SECURITY.md)。

## 快速开始

1. 在 Windows 10 或 11 的独立可写目录解压便携包，启动 YaoLink。选择家庭网络的网卡，开启局域网连接。
2. 要控制 B 站，在 Edge 或 Chrome 的扩展管理页打开开发人员模式，加载 EXE 旁的 Extension 目录，刷新 B 站页面。仅互传文件时可跳过此步。
3. 用 Android App 扫电脑的 App 配对码并核对两端识别码。使用手机浏览器时，在电脑勾选「Web 兼容访问」后单独扫 Web 码。Android 支持加密连接及持久配对，Web 兼容入口只适用于可信局域网。

## 界面预览

以下画面由 3.1.0 的应用内置页面、手机 Web 和电脑管理页使用演示数据渲染。点击图片可查看大图。

### 从手机控制电脑

在首页选择 B 站控制或文件传输。视频在电脑浏览器中播放，手机可调进度、倍速、音量和全屏。

| 手机首页 | 播放遥控 | 文件互传 |
| :---: | :---: | :---: |
| [![Android 首页的功能卡片](docs/images/home.png)](docs/images/home.png) | [![Android 进度、音量及队列控制](docs/images/controller.png)](docs/images/controller.png) | [![手机文件收发与传输记录](docs/images/files.png)](docs/images/files.png) |

### 从合集排到临时队列

点视频标题展开选集。想从正在看的位置继续，点「从本集连播」。想留到后面看，点「＋ 全部」。3.1.1 的整组移除包括这一批的已播条目，单独添加的同一集会保留。

| 合集选集 | 临时队列分组 | 管理与多选 |
| :---: | :---: | :---: |
| [![选集面板与连播起点](docs/images/series.png)](docs/images/series.png) | [![按加入批次折叠和整组移除](docs/images/group.png)](docs/images/group.png) | [![多选三条视频，准备批量操作](docs/images/pick.png)](docs/images/pick.png) |

<details>
<summary><strong>查看关注动态、稍后再看及批量移除确认</strong></summary>

顶部「加入至」决定＋的去向。开启「跟随」后，从队列起播会同步调整本端的添加目标。长按＋可只对本次改投另一队列。

| 关注动态 | 稍后再看 | 账号操作确认 |
| :---: | :---: | :---: |
| [![关注的 UP 主发布的视频](docs/images/updates.png)](docs/images/updates.png) | [![稍后再看同步时间与播放全部](docs/images/watch.png)](docs/images/watch.png) | [![移除前逐条列出视频标题与 BV 号](docs/images/confirm.png)](docs/images/confirm.png) |

账号操作按整个稿件生效。删除前请核对标题与 BV 号，特别留意先前从其他设备单独加入的稿件。

</details>

<details>
<summary><strong>查看手机 Web 与 Android 远程关机</strong></summary>

| 手机 Web 遥控 | Android 远程关机 |
| :---: | :---: |
| [![浏览器遥控界面及顶部刷新按钮](docs/images/web-control.png)](docs/images/web-control.png) | [![在 Android 选择立即关机或 30 秒后关机](docs/images/shutdown.png)](docs/images/shutdown.png) |

同一部手机可分别配对 App 和 Web。远程关机仅面向单独授权的 App，操作前还需确认。

</details>

### 电脑端授权

只开放需要的功能。稍后再看的添加与移除分别授权，首次安装均关闭。授权对所有已配对的 App 和 Web 生效。「全部媒体」不会自动开启账号写入。

[![电脑管理页中独立的队列和播放权限开关](docs/images/desktop.png)](docs/images/desktop.png)

## 从 3.0.x 升级

先看[安装与升级说明](docs/RELEASE-3.1.0.md)。退出旧托盘程序，解压到固定的独立目录，运行新版 EXE。确认浏览器加载的是同级 Extension 3.1.0，重新加载扩展并刷新已有 B 站标签。APK 可覆盖上版。若上次卡在验证，请在升级后重新生成 App 配对码并扫码。新旧 EXE 路径不同的用户要在新目录重新启用自启动。

- **查看其他视频的合集**　动态、搜索结果、收藏和队列里的「··· → 查看合集 / 分 P」可打开对应列表，浏览时继续播放原视频。
- **移除所有匹配项**　在合集面板选择目标，进入「管理 → 全选 → 移除」。此方式也会匹配之前单独添加的项目。核对清单后再确认，账号批次可以中途停止，已完成的操作会保留。
- **版本兼容**　沿用原有网络设置和账号写入权限。没有保存过移除权限的配置默认关闭。详细验证范围见[本版说明](docs/RELEASE-3.1.0.md)。

## 先选手机入口

| 项目 | Android App | 手机 Web |
| --- | --- | --- |
| 入口 | 安装 APK，扫「Android App」码 | 打开「Web 浏览器」扫码或输八位码 |
| 电脑端口 | TCP 39822，双向 TLS 1.3 | TCP 39821，明文 HTTP，可关闭 |
| 配对 | 首次在电脑确认，持久保存设备公钥 | 仅本次服务会话，重启后重扫 |
| 手机地址变化 | 已配对手机无需固定 IP | 地址或服务变化后建议重扫 |
| 电脑地址变化 | 先尝试已保存地址，再用 mDNS 发现或手动更新 | 用新地址重新打开 |
| 文件和剪贴板权限 | 逐设备授权，重启可恢复 | 每次重新配对需授权 |

两个入口可以同时使用，播放器和队列共享，互传记录按设备区分。同一部手机的 App 和浏览器是两台逻辑设备。媒体权限对全部已配对端生效。请仅在可信家庭网络启用 Web，长期无人值守建议关闭 Web。App 不会自动降级为 HTTP。

## 从 2.2.0 升级或首次安装

1. 先完成传输。若原版已设置开机自启动，先在旧版关闭自启动再退出，防止新旧进程抢占端口。保留旧版安装包以便回退。
2. 在固定目录运行 YaoLink-3.1.0.exe，托盘左键打开管理页，右键显示菜单。管理页只在本机 http://127.0.0.1:39821/ 开放。Windows EXE 未作 Authenticode 签名。校验发布包，不要关闭系统防护。
3. 在「连接设备」选择与手机在同一家庭子网的物理网卡。电脑接网线、手机连 Wi-Fi 时通常选以太网。不要选 WSL、Hyper-V、VPN、Clash 虚拟接口。点击「开启连接」。如系统询问防火墙权限，只允许家庭专用网络。
4. 启动时会在 EXE 同级的 Extension 文件夹生成或更新扩展。Windows 便携包已包含该文件夹。将 EXE 放在有写权限的独立目录。打开 Edge 的 `edge://extensions/` 或 Chrome 的 `chrome://extensions/`，停用从旧位置加载的版本，启用开发人员模式，选「加载解压缩的扩展」，选择新 Extension。确认 3.1.0，刷新已有视频页，以后同一位置更新只需点扩展的「重新加载」。如需定位目录，在管理页「媒体设置」点「导出并打开扩展文件夹」。在这个浏览器登录 B 站，按需允许收藏、历史、稍后再看、推荐和搜索。个人数据可能对其他已配对端可见。互传和关机无需扩展。
5. 手机安装 YaoLink-3.1.0.apk。选择电脑端「Android App → 生成 App 配对码」。用 App 扫描，或从手机相册选配对码。核对两端的八位十六进制识别码，匹配后在电脑点「信任这台手机」。邀请有效期 120 秒，扫码后另有 120 秒确认。不要转发二维码。旧 Web 令牌不会迁移为长期身份。
6. 如需手机浏览器，请开启「Web 兼容访问」，切到「Web 浏览器」，用浏览器扫另一张二维码。只使用 App 可以关闭此开关，已有 Web 会话和网页下载码将停止。手机菜单里展开「B 站控制」，进入遥控、发现、我的或队列。简洁版隐藏高级入口，可在遥控页顶部切回。
7. 要互传文件，在「文件互传」先开总开关，再选具体手机并授予文件或剪贴板权限。App 下载写入系统 Download/YaoLink。手机上传每次处理一块 8 MiB，可暂停和重选原件续传。App 上传需要在前台，未实现 Android 后台传输服务。设备撤销、网络变化和服务退出会清理临时分享，已保存原件保留。

## 以后免操作

勾选「连接设备 → 启动后自动恢复此网络」，再开启「应用设置 → 开机自启动」。两个开关独立。若此前已从其他路径设置过自启，在新位置重新启用。选择性启用「登录后打开 B 站」，仅 Windows 登录自启动且成功恢复网络时生效，若扩展已连上则跳过。该功能使用默认浏览器及其默认用户配置，无法代为登录网站。

- 自启动发生在当前 Windows 用户登录后。电脑停留在登录界面、关机或睡眠时不能依靠本程序接收命令。没有后台 Windows 服务或远程开机功能。
- 程序约每 6 秒核对网卡和网关。开机时网络未就绪会等待。匹配的家庭网卡在同一子网取得新 IP 后，重新绑定，新连接会清空临时会话和队列。为了避免猜错网卡，新增网卡、网络环境改变或多地址有歧义时，在管理页手动确认并重新开启自动恢复。
- 点「停止连接」会同时关闭自动恢复。只想重启程序时用右键菜单「重启 YaoLink」。平时可以直接关闭管理网页。
- App 优先使用保存地址。发现失败时，在等待页或「连接设置」点「更新电脑 IP」，输入新 IPv4。App 校验原电脑身份后才会保存。更换路由器或网卡不必删除已配对手机。删除程序身份、清除 App 存储或重装 App 才需重新配对。
- 配置目录为 `%APPDATA%\YaoLink`。功能开关沿用 features.json，保存路径沿用 inbox.txt。home3.dat 由 Windows 当前用户的 DPAPI 保护。不要上传该文件、配对码、网页令牌或密钥。电脑上「移除」可撤销长期配对，包括暂未连接的设备。
- 移动或卸载前先关闭自启动并退出。移除浏览器扩展、删除程序文件。若确定不再需要原设备身份，可在退出后移除 home3.dat。不要误删收件目录里的用户文件。

## 远程关机

1. 默认关闭。配对后在电脑管理页「连接设备 → 已配对设备」找到自己的 Android 设备，勾选「允许远程关机」。Web 没有关机权限。
2. 保存工作，结束文件传输。打开 App 首页的「远程关机」，核对电脑名称和地址。选「立即关机」或「30 秒后关机」，再点「验证并确认关机」，按系统提示用锁屏凭据或生物识别验证。确认请求有效期 60 秒。
3. 立即模式提交后无法撤销。30 秒模式在验证通过后才开始。手机点「取消关机」，或在电脑倒计时窗口、管理页取消。请让手机保持亮屏，App 留在前台。关闭弹窗本身不会取消倒计时。
4. 倒计时期间如电脑无法显示撤销窗口、出现传输、权限被撤销、网络服务重启、连续 7 秒未收到手机心跳或到期前 3 秒内没有心跳，电脑会取消该任务。短时断线不保证取消，请主动操作并确认结果。
5. Windows 可能因未保存文档、权限或系统策略而阻止关机。应用不强制结束程序。手机提示离线不能证明电脑已关机。首次使用建议在电脑旁选择 30 秒并测试取消。

## 源码导航

| 想修改的功能 | 从这里开始 |
| --- | --- |
| Windows 程序入口、图标和版本 | [cmd/yaolink](cmd/yaolink) |
| 局域网连接、设备配对、队列、互传与关机授权 | [internal/desktop](internal/desktop) |
| Windows 托盘、自启动、媒体按键、文件对话框与密钥保护 | [internal/platform](internal/platform) |
| 电脑管理页与手机遥控页 | [ui/web](ui/web) |
| B 站播放器与账号列表 | [ui/extension](ui/extension) |
| Android 扫码、持久配对和 WebView 桥接 | [android](android) |
| 回归测试、构建和发布 | [tests](tests) · [scripts](scripts) · [GitHub Actions](.github/workflows/verify.yml) |

从仓库根目录运行 `go test ./...`。Windows 构建入口为 [scripts/build.cmd](scripts/build.cmd)，生成 `dist/YaoLink.exe`。开发时可直接加载 `ui/extension`，使用发布包时仍加载 EXE 旁的 `Extension`。

[架构与配对协议](docs/ARCHITECTURE.md) · [构建与发布](docs/BUILD.md) · [第三方依赖](THIRD_PARTY.md)

## 贡献与许可

请参阅[贡献指南](CONTRIBUTING.md)和[版本验收清单](docs/COMPATIBILITY.md)。普通问题请在 Issues 提交最小复现步骤，安全问题请先阅读 [SECURITY.md](SECURITY.md)。

本项目自有代码和随附文档采用 [MIT + NO CLAUDE License 1.0](LICENSE)（LicenseRef-MITNC-1.0），属于源码可用许可。许可对 Anthropic 及条款所定义的相关主体保留权利，普通独立用户可按条款为自身目的选用工具。再分发时需保留声明及适用的排除条款。详情以许可全文为准。

第三方组件适用[各自的许可](THIRD_PARTY.md)。YaoLink 是独立项目，与哔哩哔哩没有官方隶属关系。站点名称、标识、视频和封面的权利归各自权利人。请遵守服务提供方的规则。
