# 构建与发布

## 完整版 3.2.0

在 Linux 或 WSL x64 下使用 Go 1.27.5、JDK 21、GNU C++、MinGW-w64 x64 POSIX、binutils、Python 3.11+。保留 go.work 和两份 vendor。下文说明 Android 签名环境变量。完整包不含开发者私钥。

完整 Windows 构建需要 MinGW-w64 12 或更新的头文件。检查 `mingw-w64-common` 的版本，GCC 的版本号与头文件版本相互独立。Ubuntu 24.04 默认安装的 11.0.1 缺少 `WTSINFOEXW` 等会话结构定义，无法完成锁屏状态的编译期布局检查。已验证 Debian 13 的 12.0.0 和 Ubuntu 26.04 的 13.0.0 交叉编译工具包。请保留 `unlock/provider/smoke.cpp` 中的结构和常量检查。

```sh
python3 scripts/preflight.py
bash scripts/build-full.sh --windows-only
# 或一次构建两端，需预先给出 ANDROID_HOME、ZXING、KEYSTORE 和 KS_PASS
bash scripts/build-full.sh
python3 scripts/package_release.py dist/YaoLink.exe dist/YaoLink.apk dist/release
```

脚本先单独构建登录服务、原生 DLL、自检程序，最后以 yaolink_bundle 标签嵌入桌面主程序。桌面开发构建默认不含三个文件。发布工具会拒绝缺失或不匹配的服务。请不要用其他工具链产出的不同散列覆盖已有登录服务。扩展沿用 3.1.5。构建只使用调用者提供的签名材料。

在根目录运行 `python3 tests/ui/control_settings.py` 验证模拟管理界面。用 `bash unlock/mobile/test/quick.sh`、`bash unlock/mobile/test/lan.sh`、`bash unlock/mobile/test/lan_adapter.sh`、`bash unlock/mobile/test/boot.sh` 和 `bash unlock/mobile/test/guards.sh` 核对解锁约束。不要与使用同一回环端口的服务测试并行。

运行 `bash tests/android/power_schedule.sh` 验证新版关机请求。运行 `YAOLINK_TIMER_REAL=1 go test -race -count=1 -run TestScheduledShutdownWallClock -v ./internal/desktop` 使用真实时钟和模拟系统回调验证断连计时与撤销。

## Windows x64 普通开发构建

仓库根目录是 Go 模块。使用 Go 1.27.5 和仓库中的 `vendor` 即可离线构建。以下命令以仓库根目录为工作目录。

Windows 可直接双击 [scripts/build.cmd](../scripts/build.cmd)，或在 PowerShell 运行 `.\scripts\build.cmd`。脚本先执行测试，再生成 `dist\YaoLink.exe`。请使用独立的可写目录运行程序，浏览器扩展会自动导出至 EXE 同级的 `Extension`。

在 Linux 上交叉编译 Windows x64 版本时运行以下命令。

```sh
go test -race -buildvcs=false ./...
GOOS=windows GOARCH=amd64 go vet -buildvcs=false ./...
mkdir -p dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOPROXY=off go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o dist/YaoLink.exe ./cmd/yaolink
```

[winres.json](../cmd/yaolink/winres/winres.json) 是图标和版本资源配置。更新版本后在 `cmd/yaolink` 目录使用 go-winres v0.3.3 执行 `go-winres make --arch amd64`，提交生成的 `rsrc_windows_amd64.syso`。修改扩展或网页资源清单时同步更新 [ui/embed.go](../ui/embed.go) 和 [ui/embed_test.go](../ui/embed_test.go)。依赖升级时核对 `go.mod` 和 `go.sum`，运行 `go mod tidy` 和 `go mod vendor`，更新第三方许可。

## Android

当前使用 Linux 或 WSL、JDK 21、Android SDK Platform 35、Build Tools 35.0.0、zip、GNU sed 和 ZXing core 3.5.3。仓库不依赖 Gradle 或 Node 打包，不包含 SDK。支持设置 ANDROID_JAR 和 BUILD_TOOLS 覆盖默认目录。运行前请将 ANDROID_HOME 指向已安装的 SDK。

```bash
mkdir -p "$HOME/.cache/yaolink" "$HOME/.keys"
export ZXING="$HOME/.cache/yaolink/core-3.5.3.jar"
curl -fL https://repo.maven.apache.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar -o "$ZXING"
echo "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82  $ZXING" | sha256sum -c -
export KEYSTORE="$HOME/.keys/yaolink.p12"
# 第一次自签时使用，之后保留同一份密钥。
test -f "$KEYSTORE" || keytool -genkeypair -storetype PKCS12 -keystore "$KEYSTORE" -alias yaolink -keyalg RSA -keysize 3072 -validity 11000
read -rsp 'Keystore password: ' KS_PASS
export KS_PASS
bash android/build.sh
unset KS_PASS
```

产物默认写入 android/YaoLink.apk。发布前应将正式签名密钥放到你控制的密钥管理或离线备份中，并保留恢复流程。完整 App 保留 3.1.5 的应用 ID `cn.yaolink.lan`，版本号 30215。旧 Beta 使用 `cn.yaolink.unlock.preview2`，两种 ID 不共享应用数据或密钥。迁移见[安装说明](../START.txt)。维护签名库及口令时必须单独保管并验证恢复流程。独立分发的分支请使用自己管理的签名和包名。更换签名无法直接覆盖同包名安装，卸载后需重新配对。也可用不同应用 ID 并行安装，注意清单中 Activity 类名与 Java 包的关系。

## 回归

本次自动化覆盖范围和真实网页操作的边界见[测试记录](TEST-3.2.0.md)。账号变更用例只对隔离数据执行。

```bash
for f in tests/extension/*.cjs; do node "$f" || exit 1; done
# 需要 Python Playwright 和 Chromium，可设置 CHROMIUM 为浏览器路径
python tests/ui/playlist.py
python tests/ui/fullscreen_switch.py
python tests/ui/isolated_switch.py
python tests/ui/desktop.py
# 先将 YAOLINK_CONSCRYPT_JAR 与 ZXING 设为对应 JAR 绝对路径
python tests/ui/paired_ui.py
bash tests/android/qr_batch.sh
# 传入打包好的 APK，使用模拟 Android 桥测试界面
python tests/ui/app_ui.py android/YaoLink.apk
python tests/ui/refresh_ui.py android/YaoLink.apk
python tests/ui/batch_ui.py android/YaoLink.apk
python tests/ui/quiet_ui.py android/YaoLink.apk
python tests/ui/swipe_ui.py android/YaoLink.apk
python tests/ui/long_ui.py android/YaoLink.apk
python tests/ui/queue_ui.py android/YaoLink.apk
# 生成没有音轨的纯色测试片。以下用例禁止向真实账号发请求，后三项在 Linux 串行占用 39825 和 39826。
ffmpeg -v error -f lavfi -i color=c=gray:s=160x90:r=4:d=100 -an -c:v libvpx /tmp/yaolink-test.webm
python tests/ui/routes_probe.py /tmp/yaolink-test.webm
python tests/ui/loopback_probe.py /tmp/yaolink-test.webm
python tests/ui/autoplay_probe.py /tmp/yaolink-test.webm
python tests/ui/queue_sources.py /tmp/yaolink-test.webm
# JDK 21，keytool 和 Linux。测试仅绑定回环地址，需空闲的 39822 端口
YAOLINK_INTEROP=1 go test -race -buildvcs=false -count=1 ./...
```

桌面浏览器用例通过 [loopback_host.py](../tests/ui/loopback_host.py) 与 Go 的临时构建覆盖文件模拟回环网卡，源码和发布程序不包含测试改动。运行 desktop.py 时需先确认本机端口 39821、39822 空闲。Java 互操作测试把传输层私网检查在临时副本中替换为回环检查，使用临时 PKCS12。测试文件不进入 APK。只有 Windows 版本实际使用 DPAPI，Linux 平台适配仅供开发测试，不能作为发布服务部署。

另设 YAOLINK_CONSCRYPT_JAR 为本机 org.conscrypt:conscrypt-openjdk-uber:2.5.2 JAR 绝对路径，可在 YAOLINK_INTEROP=1 时复验旧密钥用途与现配置的差异。测试用文件 SHA-256 为 eaf537d98e033d0f0451cd1b8cc74e02d7b55ec882da63c88060d806ba89c348。只作测试依赖，未进入 APK。paired_ui.py 需要上述 YAOLINK_CONSCRYPT_JAR 与 ZXING 环境变量、JDK 和空闲的 39821、39822。建议在独立测试机逐个运行这些回环用例。

## 自动构建

GitHub Actions 工作流见 [verify.yml](../.github/workflows/verify.yml)。推送到 main、创建 v 开头的标签、发起 PR 或手动运行会触发校验。工作流只申请仓库内容读取权限，固定第三方 Action 提交版本。它运行 Git 文件检查、Go 静态分析和竞态检测、浏览器扩展脚本与二维码测试，并交叉编译 Windows 程序和编译验证 Android 客户端。

CI 中的 Android 签名只用于该次验证，签名库与测试 APK 在任务结束时删除，均不作为发布附件。Windows CI 构建输出保留 7 天。发布的正式 APK 在受控环境单独签名。不要向 PR 作业传递正式凭据。浏览器交互测试需按上文在本地另跑。

## 维护者发布流程

1. 从干净检出构建，在本机暂存所有计划修改后运行 `python3 scripts/preflight.py`。检查 `git status --short --ignored` 和 `git diff --cached --stat`。不要把个人测试报告、真实请求日志或签名文件放入仓库。新增资源须同时修改嵌入清单和测试，先检查 `go list -f '{{.EmbedFiles}}' ./ui`。
2. 维护者使用自己控制的签名存储。主签名库、离线加密备份和口令分开保管。轮换计算机或发布人员前，用隔离的备份恢复副本签署一次测试构建，核对签名指纹后销毁测试副本。密钥丢失后不要直接用另一密钥发布同包名覆盖包。
3. 完成构建和测试后，使用 `python3 scripts/package_release.py dist/YaoLink.exe dist/YaoLink.apk dist/release` 生成包含 EXE、APK、扩展、许可和校验表的合并包与独立 APK。该脚本只复制明确列出的附件。不要把开发目录或 dist 整体公开。
4. 按版本名在同一提交创建标签。发布后核对标签、提交 ID、下载文件名、文件大小及 SHA-256，并从 Release 重新核对签名。不要用测试签名的 APK 覆盖已有正式附件。

## 发布清单

1. 确认根目录 LICENSE、ui/extension/LICENSE、ui/web/licenses.txt 头部同步，核对第三方声明与 PRIVACY.md。项目采用 MITNC-1.0，标为源码可用。
2. 更新 AndroidManifest 的 versionCode、versionName、扩展 manifest、worker、管理界面与版本检查、winres 及文档。查找旧版号，保留历史记录。
3. 用独立配置验证升级、回退、重新配对、拔线、换 IP 和撤销。按 COMPATIBILITY.md 走完 Windows 与 Android 实机验收。
4. 用 Android Build Tools 的 apksigner verify --verbose --print-certs 检查签名和证书。Windows 公开发行前准备 Authenticode 签名。生成 SHA-256 摘要。
5. 发布源码仅包含代码、测试、文档、第三方许可证和必要资源，排除本地密钥、设备数据、抓包和测试输出。对外提供界面预览时只使用演示数据。


## 更新 README 界面图

在工程根目录执行。需要 Python、Playwright 和 Chromium，以及按上文构建的 APK。若使用外部 Chromium，可设 CHROMIUM 为其绝对路径。脚本使用离线演示数据和临时浏览器环境，按选择器操作当前发布页面。请勿以真实配对二维码、下载凭据或个人播放记录替换样例。

    export YAOLINK_PREVIEW="$(mktemp -d)"
    python tests/ui/app_ui.py android/YaoLink.apk
    python tests/ui/refresh_ui.py android/YaoLink.apk
    python tests/ui/batch_ui.py android/YaoLink.apk
    python tests/ui/quiet_ui.py android/YaoLink.apk
    python tests/ui/swipe_ui.py android/YaoLink.apk
    python tests/ui/readme_ui.py android/YaoLink.apk
    python tests/ui/queue_ui.py android/YaoLink.apk
    python tests/ui/readme_art.py

最后一步从暂存目录选取界面截图，并用网页排版生成封面。它只更新 docs/images 中列出的演示图和封面。提交前检查 README 中的图像和相对链接。截图不编入 EXE 或 APK。
