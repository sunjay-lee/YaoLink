# YaoLink 2.1.0 · 传输测试与设备功能评估

2026 年 12 月 24 日。传输功能已随本包提供。设备监测和电源管理仅评估可行性，不包含在 EXE 中。

## 为什么选 8 MiB

2.0 的 256 MiB 单文件和 1 GiB 暂存总量是应用设定的保护值。电脑已使用流式写入，但收发都要先暂存，手机端下载会先生成完整 Blob，大文件失败后还要全程重试。保护值用来约束临时磁盘和浏览器资源开销，不能据此推断程序需要 1 GiB 内存。

2.1 的单文件上传用浏览器 File.slice，每次提交 8 MiB（8,388,608 字节），电脑用 128 KiB 缓冲写入同一个断点文件。写盘并确认后立即发送下一块，没有人为速率上限。8 MiB 取决于一次中断愿意重传多少数据、手机端资源和确认开销。单次请求过程中中断，正常续传最多重发当前块。浏览器和操作系统还会分配各自的缓存。

### 千兆网络的计算示例

假设链路在传输数据期间能达到 1,000,000,000 bit/s，额外每块等 5 ms（包括写盘确认、网络往返和请求调度），并忽略其他损耗。每块总时间等于数据传输时间加额外等待。1 MiB = 1,048,576 字节，1 MB = 1,000,000 字节。

| 每块 | 传 1 GiB 的提交次数 | 额外等待总计 | 预计应用层速率 |
| --- | ---: | ---: | ---: |
| 8 MiB | 128 | 640 ms | 116.3 MB/s |
| 32 MiB | 32 | 160 ms | 122.7 MB/s |
| 64 MiB | 16 | 80 ms | 123.8 MB/s |

在这个假设下，32 MiB 比 8 MiB 每 GiB 节省 0.48 秒，64 MiB 再节省 0.08 秒。Wi-Fi 抖动、实际链路速率、硬盘写入和手机读取会改变结果。下载使用浏览器直接读取 HTTP 响应，没有上传分块的逐块确认逻辑。

### 分块对比实测

Linux 回环环境，使用相同服务端代码，测试构建只改变分块常量，复用 HTTP 连接，Python 客户端将 256 MiB 数据写到磁盘，每个分块都调用文件同步。每种组合 3 次，轮换先后顺序，完成后对比 SHA-256，18 次全部通过。第二种条件由客户端每次收到确认后额外等待 5 ms，未模拟带宽限制或丢包。下表单位为 MiB/s，中位数后附三次的范围。

| 每块 | 不增加等待 | 每块增加 5 ms |
| --- | ---: | ---: |
| 8 MiB | 692.2（164.4–946.8） | 489.7（355.3–555.9） |
| 32 MiB | 709.9（450.4–834.0） | 602.5（592.9–749.7） |
| 64 MiB | 726.3（525.3–738.6） | 615.0（418.4–928.1） |

运行环境的波动较大，范围重叠。回环测试用于验证没有每秒 8 MB 的程序限速，并观察固定确认开销的影响。它无法预测手机 Wi-Fi 吞吐量，也不能证明某一分块对所有设备最优。本包保持 8 MiB 固定分块。针对更快局域网，建议先测真实环境的确认耗时，再考虑在任务开始时选择 8 或 32 MiB，且在续传期间保持一致。

### 断点与服务内存

Linux 测试构建允许回环地址模拟配对，传输逻辑与 Windows 版本共用，磁盘剩余空间及改名使用各平台实现。客户端模拟下载断开后用 Range 与 If-Range 续传，服务返回 HTTP 206。上传时停止进程，重新启动、配对并授权，再用相同的断点信息继续。两种大小、两个方向的文件均与原件 SHA-256 一致。校验由测试脚本进行。

| 文件字节数 | 下载恢复字节位置 | 上传恢复字节位置 | 服务进程峰值常驻内存 |
| ---: | ---: | ---: | ---: |
| 67,108,864 | 22,369,621 | 16,777,216 | 12.4 MiB |
| 1,342,177,403 | 447,392,467 | 444,596,224 | 14.1 MiB |

以上为最终回归一轮的 /proc 进程 VmHWM，两次启动中取较大值。前一轮大文件测试约 14.3 MiB。未统计浏览器、客户端和系统文件缓存，未测实际 Windows 或手机内存。大目录索引占用还随文件数量增长。

Chromium 双页面测试覆盖文件夹 ZIP、中文路径、网页文件拖放事件、多文件目录选择、下载内容、暂停后继续、刷新重选后从 8 MiB 继续、撤权后保留原件和已保存文件。screenshots 目录展示手机尺寸下的实际页面，测试文件为演示数据。原生窗口拖放、目录选择和实际 Wi-Fi 下载管理器续传仍需实机验证。

## 设备状态监测

建议先做只读面板。沿用电脑端总开关和每台手机独立授权，默认关闭。面板打开时每 2 秒采样，退到后台或无订阅时停止。状态只放内存，显示采样时间，连接断开后标记数据失效。

| 指标 | 实现建议 | 边界 |
| --- | --- | --- |
| CPU | GetSystemTimes 两次采样计数差计算忙碌比例 | 第一帧显示采样中，超过 64 个逻辑处理器需单独考虑处理器组 |
| 内存与磁盘 | GlobalMemoryStatusEx 和 GetDiskFreeSpaceExW | 优先显示接收盘可用空间，避免向手机暴露具体路径 |
| 电池与供电 | GetSystemPowerStatus | 无电池设备隐藏电量，未知值单独显示 |
| 网络 | 按选中的物理网卡统计吞吐量和最近一次传输速率 | 区分网卡流量和 YaoLink 流量，防止把 WSL、Hyper-V、Clash 虚拟网卡叠加 |
| NVIDIA 显卡 | 可选加载本机 NVIDIA 驱动提供的 NVML，逐项查询显存、利用率、温度、功率 | GeForce 支持范围有限。RTX 3060 Laptop 逐项实机验证，缺失数据不显示，留意轮询可能唤醒独显 |

## 远程电源管理

建议将每个动作独立授权，优先实现锁屏。当前局域网链路使用明文 HTTP。开放电源功能前建议先加可信设备绑定、加密鉴权、单次确认和命令过期机制。手机只能请求固定动作，禁止传入可执行文件、脚本、命令行或任意参数。

| 动作 | 可行性及建议 |
| --- | --- |
| 锁屏 | 在已登录的交互式桌面调用 LockWorkStation，调用成功只代表发起请求。保留本机解锁。 |
| 睡眠、休眠 | 先检查设备电源状态支持、休眠配置及所需权限。睡眠会中断服务，手机可能收不到执行结果。 |
| 关机、重启 | 手机二次确认，应用内倒计时 30 秒，电脑和手机均能撤销。服务重启后取消待执行动作。不使用强制结束应用。Windows shutdown 命令的正数超时参数隐含强制关闭，不能直接拿来充当安全倒计时。 |
| 网络唤醒 | 电脑睡眠后无法继续提供自身网页。可让常在线路由器、NAS 或另一台电脑发送唤醒包，也可使用手机专用工具。网卡、固件、电源状态和快速启动都会影响结果，优先测试有线网卡。 |

电源操作前需要追踪完整传输任务，包括下载、ZIP、上传块间隙和待确认数据。发现活跃任务时默认阻止睡眠、休眠、重启和关机。不要仅凭某一时刻没有 HTTP 请求就判定空闲。测试应覆盖拒绝权限、撤权、重复点击、断网、双端取消、未保存文档和正在传输大文件。

## 参考资料

- [MDN 文件选择](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/input/file) · [Blob.slice](https://developer.mozilla.org/en-US/docs/Web/API/Blob/slice) · [HTTP Range](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Range_requests)
- Microsoft Learn [GetSystemTimes](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-getsystemtimes) · [GlobalMemoryStatusEx](https://learn.microsoft.com/en-us/windows/win32/api/sysinfoapi/nf-sysinfoapi-globalmemorystatusex) · [GetDiskFreeSpaceExW](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getdiskfreespaceexw) · [GetSystemPowerStatus](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-getsystempowerstatus)
- [NVIDIA NVML](https://docs.nvidia.com/deploy/nvml-api/)
- Microsoft Learn [LockWorkStation](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-lockworkstation) · [SetSuspendState](https://learn.microsoft.com/en-us/windows/win32/api/powrprof/nf-powrprof-setsuspendstate) · [shutdown](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/shutdown) · [网络唤醒](https://learn.microsoft.com/en-us/troubleshoot/windows-client/setup-upgrade-and-drivers/wake-on-lan-feature)
