# 上游临时补丁队列（Upstream Patch Queue）

本目录仅存放**尚未被上游合入的最小兼容性补丁**，由本地打包脚本与 CI 构建流程在编译 `vendor/qemu` 前通过 `git apply` 自动应用。应用顺序和作用对象以 [`series.txt`](series.txt) 为准，CI（`scripts/apply-patch-series.ps1`）与 `scripts/pack-runtime.ps1` 都只读这一份清单。

## 原则
1. **内核/引擎 Bug 优先上游化**：补丁同步提交 PR/Issue 给上游（`steelbrain/qemu-reims-vgpu` / `steelbrain/reims-vgpu`），绝不长期维护独立 fork。
2. **合入即退役**：一旦上游目标 commit 包含等价修复，立即从本目录移除对应补丁文件。

## 当前补丁清单

| 文件 | 目标仓库 / 基准 commit | 解决的问题 | 上游状态 |
| :--- | :--- | :--- | :--- |
| `reims-vgpu-cargo-lock.patch` | `steelbrain/reims-vgpu` (`3731afd`) 的 `Cargo.lock` | 不改代码：cargo 构建时给 `metal2vulkan`、`metal2vulkan-air`、`metal2vulkan-runtime` 三个包补上了 `source = "git+…metal2vulkan?rev=0b0ac58…"`。为了让源码包和实际构建逐字节一致，照实声明（2026-11-28 从本机构建目录 `git diff` 取得） | 不需要上游修复；上游 `Cargo.lock` 补齐后即可删除 |
| `reims-vgpu-win32-unicode-input.patch` | `steelbrain/reims-vgpu` (`3731afd`) 的 `crates/reims-vgpu-window` | Windows 窗口层仅处理 `SDL_EVENT_KEY_DOWN`/`UP` 且丢弃扫描码为 0 的 `VK_PACKET` 及 `WM_CHAR`/`WM_UNICHAR`/`WM_IME_CHAR`，导致远程输入法、宿主机 IME、语音输入注入的文字无法进入客体；通过 `SDL_SetWindowsMessageHook` 在配置 `REIMS_GO_INPUT_URL` 时将非物理按键字符异步转发至本地回环桥，物理键码路径零影响 | 2026-11-28 新增补丁，待编入下一版 alpha 运行时实测验证后提上游 PR |
| `reims-ctl-win32-random-bytes.patch` | `steelbrain/reims-vgpu` (`3731afd`) 的 `crates/reims-ctl/src/vm.rs` | `random_bytes()`（`vm.rs:849-864`）在打不开 `/dev/urandom` 时退回用「纳秒时间 ^ (pid << 64)」当种子。Windows 上永远走这条退路，于是新 VM 的 MAC 后 3 字节（也就是 OpenCore 的 ROM）只剩约 22 位、可预测的时钟熵，第 4 段永远是 4 的倍数。改成用 std `RandomState` 做哈希（它的密钥来自系统随机源 ProcessPrng），不加依赖，不改 Cargo 文件 | 2026-11-29 新增补丁，`git apply --check` 通过；本机没有 Rust 工具链，尚未编译，待编入下一版 alpha 运行时验证后提 PR |
| `qemu-whpx-win10-compat.patch` | `steelbrain/qemu-reims-vgpu` (`4571bc5`) | 修复 Windows 10 19045 上 WHPX 两处必现崩溃：① `whpx_tsc_deadline_refused()` 在正式 partition 上删建 vCPU 0 导致 `WHvCreateVirtualProcessor` 返回 `0x80070057`；② `whpx_set_registers()` 调用 Win11 新增的 `WHvResetPartition` 未判空导致 `0xc0000005` 崩溃 | 待提交上游 PR |
| `qemu-whpx-win10-startup-ipis.patch` | 同上，须在前一项之后应用 | Win10 开启内核 irqchip 时，将多核客体的 INIT/SIPI 经 `WHvRequestInterrupt` 转发，避免 XNU 启动从核时停住。8 核两次冷启动与 12 核冷启动均验证 x2APIC、FileVault、SSH 和图形登录，默认 8 核启动与正常关机也通过。多核整体性能收益和客体冷重启仍待验证 | 待提交上游 PR |
| `qemu-whpx-nested-virt-nonfatal.patch` | 同上，须在前两项之后应用 | 部分 Windows 11 宿主（如 24H2/Home 或 Core Ultra 200）在 `WHvGetCapability` 报告 `Bank1.NestedVirtSupport=1`，但 `WHvSetPartitionProperty(NestedVirtualization)` 返回 `hr=0x80370302`（`WHV_E_UNKNOWN_PROPERTY`）。原代码将其视为致命错误直接中止启动，迫使退回 `kernel-irqchip=off`；改为 `warn_report` 并清零 `Bank1.NestedVirtSupport`，保留完整的 Hyper-V 内核态 x2APIC / SynIC 加速 | 待真机编译冒烟后提交上游 PR |
| `qemu-win32-coroutine-fiber-commit.patch` | `steelbrain/qemu-reims-vgpu` (`4571bc5`) 的 `util/coroutine-windows.c` | 修复 Windows 下并发磁盘 I/O（如登录 Apple ID 触发 VA-API 解码 + iCloud/AHCI 并发读盘）时 `CreateFiber(1 MiB)` 提前提交整块 1 MiB 栈导致提交内存见底返回 `NULL`，且未判空直接进入 `SwitchToFiber(NULL)` 触发 `0xc0000005`（读 `0x10`）闪退；改为 `CreateFiberEx(64 KiB, 1 MiB, 0, ...)` 将初始提交降为 1/16，同时在 `qemu_coroutine_new()` 与 `qemu_coroutine_self()` 中处理 `IsThreadAFiber()` 并对 `NULL` 报错中止 | 待编译冒烟验证后提交上游 PR |
