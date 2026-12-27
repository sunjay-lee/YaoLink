# YaoLink 3.2 · Android 解锁模块

完整 App 的「电脑控制」保留锁定、睡眠、关机和唤醒四个操作。未完成对应配对时，点操作图标只显示提示。锁定、睡眠和关机通过手机首页进行普通 App 配对。解锁配对从「电脑控制」右上角「配对」进入，再点「扫描配对码」扫描解锁专用码。未完成时右上角显示「继续配对」，完成后显示「管理配对」，可核对或解除解锁配对。配对后「唤醒」处理开机、唤醒和按需登录。普通配对和登录授权分别管理，详见[安装说明](../../START.txt)及[组件说明](../README.md)。

本目录包含 Android 11 及以上使用的原生解锁模块。完整 App 请按[构建说明](../../docs/BUILD.md)从仓库根目录构建。

| 构建 | 应用 ID | 安装说明 |
| --- | --- | --- |
| 3.2.0 完整 App | `cn.yaolink.lan` | 与 3.1.5 相同。覆盖安装仍需兼容的签名和版本号 |
| 独立解锁模块 | `cn.yaolink.unlock.preview2` | 与 3.2 Beta 系列共用此 ID。入口为 `cn.yaolink.unlock.Main`，仅供开发验证，请在单独的测试环境使用 |

源码不包含历史签名私钥。两个应用 ID 之间不会迁移配对或共享密钥。切换到完整 App 时，先确认本机 Windows 登录可用，核对并撤销电脑上不再使用的普通授权，再在电脑点「重新配对」，在新 App 的「电脑控制」点右上角「配对」，再点「扫描配对码」扫描解锁专用码。

## 手机数据与授权

- 手机不接收 Windows 密码，也没有密码输入框。首选项记录电脑公开信息、手机 IPv4、网关、配对信息和最近的连接验证状态。HMAC 查询密钥和两把不导出的私钥保存在 Android Keystore。
- RSA-OAEP 解封每次要求 TEE 或 StrongBox 支持的强生物识别，不回退手机 PIN。P-256 密钥对解封结果和当次请求做签名，单独使用这把签名密钥不能解密凭据。系统可能接受已录入的其他强生物识别方式。使用 SHA-256 作为 OAEP 主摘要、SHA-1 仅用于 Android 兼容的 MGF1 参数。新增指纹可能造成解封密钥失效。
- 仅当前 Wi-Fi 直连私有 IPv4 子网。绑定网络与本机 IP，无代理、无 DNS，检查路由与广播。操作中网络发生变化会停止。手机开启 VPN 时要求可核实的局域网分流及系统允许绑定实体 Wi-Fi，不能回退到 VPN 或移动数据。仅有相同 IPv4 与网关不能证明是原来那台路由器。应用不索取位置权限，不依赖 SSID 或 BSSID。
- 「唤醒」先查状态。首次连接超时或直连主机无响应才发一组 WOL。端口暂未监听只继续等，认证错误立即停止。只有解锁配对验证成功后 App 才允许发送 WOL。标准魔术包没有配对签名，能将包送达网卡的其他设备也可能唤醒电脑。
- 等待就绪上限 120 秒，离开页面停止等待。指纹窗口从收到挑战计最多 40 秒，给服务 45 秒时限留出传输余量。连续确认登录界面就绪后才发起授权。授权被接受后，仅查询桌面状态，最长 30 秒。连续两次确认配对账户的桌面已打开，才显示成功。若仍显示壁纸，请在电脑上点击或滑开锁屏，必要时使用 Windows Hello 或 PIN。授权不自动重试。已发出的数据无法撤回。
- 电脑端启用时用双设备共同保护加密凭据。手机丢失请立即在电脑上重新配对或卸载，仅删除手机数据无法清理电脑记录。

## 单独构建开发模块

在本目录下使用 Linux / WSL、JDK 21、Android SDK Platform 35、Build Tools 35.0.0、bash 和 zip。依赖 ZXing core 3.5.3，构建脚本会核对 JAR 的 SHA-256。将临时签名材料放在源码目录之外，后续覆盖安装需使用同一签名。

```bash
export ANDROID_HOME="$HOME/Android/Sdk"
mkdir -p "$HOME/.cache/yaolink" "$HOME/.keys"
export ZXING="$HOME/.cache/yaolink/core-3.5.3.jar"
curl -fL https://repo.maven.apache.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar -o "$ZXING"
export KEYSTORE="$HOME/.keys/yaolink-unlock.p12"
test -e "$KEYSTORE" || keytool -genkeypair -storetype PKCS12 -keystore "$KEYSTORE" -alias yaolink-unlock -keyalg RSA -keysize 3072 -validity 11000
read -rsp 'Keystore password: ' KS_PASS
export KS_PASS
bash build.sh
unset KS_PASS
```

测试依赖本地 JDK 21、Go 1.27.5、上面的 Android SDK 和 ZXing JAR。请确保回环端口 39829 空闲，按顺序执行测试，避免并发占用端口。

```bash
bash test/boot.sh
bash test/lan.sh
bash test/lan_adapter.sh
bash test/quick.sh
bash test/guards.sh
bash test/qr.sh
cd ../win
YAOLINK_JVM="$(cd ../mobile/test && pwd)/run.sh" go test -count=1 -run TestAndroidLoopback -v ./internal/bridge
```

测试依次覆盖开机等待、网络策略、模拟 Android 网络适配、快捷操作和配对布局、异常响应、二维码旋转识别和 TLS 签名互操作。签名使用独立的模拟密钥，不依赖用户密码。真实 Android Keystore、系统指纹和 Windows 登录仍需实机测试。
