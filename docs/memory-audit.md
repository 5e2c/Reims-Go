# 内存占用审计（2026-11-29）

## 范围与结论

本轮检查了 Reims-Go 的 Go 后端、React 前端、Guest Tools、QMP 截图和 VM 启停链路，并采样已运行的桌面应用，使用无磁盘 WHPX 虚拟机和 4K 图像分别测量 QEMU 启动占用与预览开销。用户的 macOS 虚拟机处于关机状态。

已确认并修复 Reims-Go 按 VM 生命周期无界保留的状态：缩略图锁、Guest Tools 注册与 WebDAV handler、进程采样、磁盘路径、绑核 PID、远程文本队列及其 worker。删除 VM 时立即回收；通过 CLI 或外部工具删除时，由 VM 轮询回收。日志和任务列表也有上限或过期清理。

本机 macOS VM 的配置与上次启动日志均记录了 8 GiB 客体内存。检查时 Windows 可用提交内存约 7.2 GiB，低于启动器对该 VM 要求的 9 GiB（含 1 GiB 余量）。QEMU 和 vGPU 在固定 macOS 图形负载下是否会持续增长，待验证。

## 测量与修复

- 在 macOS VM 关机时，每 15 秒采样一次，共 11 次。Reims-Go 主进程的私有提交为 59.9–60.5 MiB，其进程树中的 6 个 WebView2 进程合计 282.6–286.3 MiB。数值来自修复前已在运行的桌面程序。
- 用本机便携运行时（`3731afd`）启动无磁盘、无网络的 WHPX 测试机，依次配置 512、1024、512 MiB 内存。各轮第 10 秒的 QEMU 私有提交为 537.2、1049.9、537.3 MiB，工作集为 46.8、46.8、46.9 MiB，三次 QMP 退出的进程退出码均为 0。此测试覆盖固件空载阶段。
- 后台监视串口和 QEMU 日志时，旧实现遇到一直没有换行的输出会持续拼接并保留整行。现在每行暂存上限为 64 KiB，过长行跳到下一个换行，原始日志文件完整保留。
- 前端会在已结束任务超过 10 分钟后清理任务记录及通知去重标记，与后端保留时间一致。运行中的任务持续显示。
- 用相同的 3840×2160 PPM 文件生成宽 640 像素的 JPEG，各测 8 帧。`BenchmarkPreview4K` 在原版本（`704f68c`）每帧分配 56.4 MiB，按行缩放后为 1.04 MiB，下降约 98%。这是单帧累计 Go 分配量。手动复制截图仍保留全分辨率，并按行将 RGB 转为 RGBA。
- VM 详情原先随每次宿主状态刷新重新调用 `reims-ctl show`，包含窗口可见时每 10 秒一次的轮询。现在只随选择、运行/过渡状态和显式 `reims:state-changed` 事件重取，配置保存后的刷新语义保持不变。
- Go 的 RSS 在 GC 后不必然立即下降；只有保留对象持续增长才证明泄漏。不要为了压低任务管理器数字在热路径加入 `debug.FreeOSMemory`。

## 实机复测建议

使用同一 VM、固定客体负载和同一分辨率，在启动稳定后、1 小时、4 小时分别记录 QEMU 与 Reims-Go 进程树的 Private Bytes、Working Set 和句柄数。期间分别覆盖打开/隐藏 Reims-Go 窗口、切换 VM、截图、复制大图片和客体睡眠唤醒。

若 QEMU Private Bytes 在固定负载下持续线性增长，再按运行时 manifest 中的 commit 和补丁进行上游定位。既有 `qemu-win32-coroutine-fiber-commit.patch` 将每个协程栈初始提交从 1 MiB 降为 64 KiB，但仍是待真机验证的补丁，且不会改变 Guest RAM 的基础占用。

## 验证

- `go test ./...`：通过。
- `pnpm --dir frontend run build`：通过；仅有既存的 Vite 大 chunk 提示。
- 临时启用 CGO 并使用本机 MSYS2 CLANG64，`go test -race ./...` 通过。
