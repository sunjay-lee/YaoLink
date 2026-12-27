# 第三方组件

- Go 版本与模块锁定见 go.mod、go.sum 和 vendor/modules.txt。Windows 可从管理页查看 ui/web/licenses.txt。Go 运行时、x/sys、x/net、x/sync、x/mod、x/tools、go-qrcode、zeroconf、backoff 和 miekg/dns 的许可声明见 vendor 各模块下的 LICENSE 和 ui/web/licenses.txt。
- Android QR 解码使用 ZXing core 3.5.3，Apache License 2.0。来源 https://github.com/zxing/zxing 。许可证在 android/ZXing-LICENSE.txt 和 APK 的 assets 中。构建时从 Maven Central 获取 JAR。
- B 站商标、视频和封面属于各自权利人。项目不包含第三方视频，不是 B 站官方产品。相关网页和接口由网站维护，随时可能变化。

- 工程自有代码与文档采用 [MITNC-1.0](LICENSE)，源自 [The Shop 冻结版](https://github.com/the-shop/mitnc/blob/v1.1/versions/MITNC-1.0/LICENSE)，仅替换版权行。此条款不改变独立第三方代码、站点内容或商标的许可。
- backoff、zeroconf、go-qrcode 保留 MIT 许可。miekg/dns、Go 和 x/mod、x/net、x/sync、x/sys、x/tools 保留各自的 BSD 三条款声明。ui/web/licenses.txt 汇总适用许可和 miekg/dns 额外版权说明。
- Android APK 内的 assets/LICENSE 为项目许可，assets/ZXing-LICENSE.txt 为 ZXing 的独立许可。独立扩展附 LICENSE。测试中用到的 Conscrypt、Playwright、JDK、Android SDK 和构建工具不随正式二进制文件分发。

## 可选登录组件

登录服务的 Go 依赖见 unlock/win/go.mod 和 unlock/win/vendor/modules.txt。Windows 原生组件使用 MinGW-w64 工具链。完整包在 NOTICES 目录随附 Go、x/sys、go-qrcode、ZXing、MinGW-w64、GCC 运行库及相关许可文本，源码中的原文位于 unlock/NOTICES。只分发 EXE 时也需附带适用声明。
