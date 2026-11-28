# 上游 PR 跟进与补丁上游化准备（M4.1 / M4.5）

> 遵循 [`AGENTS.md`](../AGENTS.md) 规则 4：本仓库不维护长期 fork，所有对上游的改动仅以补丁队列存于 [`patches/`](../patches/)，向上游提交 PR 由人工确认执行。

---

## 一、上游 Windows 重点 PR 跟踪清单（M4.1）

目标上游仓库：[`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu)（当前稳定运行时基准 commit：`3731afd`）。

| 上游 PR | 方向 | 价值与影响 | 建议动作 |
| :--- | :--- | :--- | :--- |
| `#153` | 图形呈现 | Windows NVIDIA MAILBOX 经 FIFO 首帧优化，改善高帧率与首帧延迟 | 合入后 `build-runtime.yml` 每日构建自动产出 `alpha`，再跑冒烟 |
| `#152` | 平台层 | 原生 Windows Vulkan 后端，减少 Windows 图形适配开销 | 合入后升级运行时并对比帧率/稳定性 |
| `#107` | 图形内存 | 采样纹理回读就地消费，降低显存/内存拷贝开销 | 合入后随运行时一并纳入 |
| `#123` | 窗口体验 | `Ctrl+Alt+Enter` 热切全屏 | 合入后在前端文档/帮助提示同步快捷键 |
| `#172` | 窗口体验 | Windows 拖动窗口贴合，消除缩放黑边 | 合入后验证高 DPI 与多显示器缩放 |
| Win → Command | 键位映射 | 自由指针下 Windows 键映射为 macOS Command | 优先向上游提议/提交 PR，避免长期维护私有补丁 |
| `reims-util` `--lang` / `prev-lang:kbd` | 客体语言预设 | `reims-util@7867384` `src/opencore/config.rs:216-228` 硬编码 `prev-lang:kbd=en-US:0` 并置于 `NVRAM > Delete`，导致恢复模式/设置助理强制回退英文 | 短期本仓停机改写 `opencore.qcow2` 并在 `update-opencore` 后重放；长期向上游提议 `opencore --lang` 与重建保留 |

---

## 二、待提交上游 PR 的本地补丁证据汇总（M4.5）

目标上游仓库：[`steelbrain/qemu-reims-vgpu`](https://github.com/steelbrain/qemu-reims-vgpu)（基准 commit：`4571bc5`），修改文件均为 `target/i386/whpx/whpx-all.c`。

### PR 1：`whpx: probe TSC deadline on throwaway partition and guard WHvResetPartition`

- **补丁文件**：[`patches/qemu-whpx-win10-compat.patch`](../patches/qemu-whpx-win10-compat.patch)
- **影响环境**：Windows 10 22H2（Build 19045）启用 WHPX 的 x86-64 宿主。
- **复现与根因**：
  1. `whpx_tsc_deadline_refused()`（`target/i386/whpx/whpx-all.c:3211`）在正式 `whpx_global.partition` 上临时创建并删除 vCPU 0；Windows 10 19045 上随后 `whpx_init_vcpu()` 再次为 vCPU 0 调用 `WHvCreateVirtualProcessor` 必现失败，返回 `E_INVALIDARG (0x80070057)`。
  2. `whpx_set_registers()`（`target/i386/whpx/whpx-all.c:530`）在复位状态直接调用 `whp_dispatch.WHvResetPartition`，但该 API 在 Windows 11 才新增；Windows 10 上函数指针为空，引发空指针解引用崩溃（`0xc0000005`）。
- **最小修复**：
  1. 改在一次性探测 partition 上测试 `WHvX64RegisterTscDeadline`，测完即销毁探测 partition；
  2. 调用 `WHvResetPartition` 前判断 `whp_dispatch.WHvResetPartition != NULL`。
- **实测证据**：已在 Windows 10 19045 真机通过多轮冷启动与日常使用验证（见 `runtime-3731afd` 稳定版运行时）。

### PR 2：`whpx: forward INIT/SIPI via WHvRequestInterrupt on legacy Windows 10 with kernel-irqchip`

- **补丁文件**：[`patches/qemu-whpx-win10-startup-ipis.patch`](../patches/qemu-whpx-win10-startup-ipis.patch)（依赖 PR 1）
- **影响环境**：Windows 10 19045 开启 `kernel-irqchip=on` 且多核（`smp.max_cpus > 1`）的 macOS 客体。
- **复现与根因**：
  - Win10 上开启 WHPX 内核态 APIC 仿真后，XNU 启动从核（AP）发出的 INIT/SIPI 可能无法唤醒已 halt 的从核，导致客体卡在多核拉起阶段。
- **最小修复**：
  - 仅在 `whpx_is_legacy_os() && whpx_irqchip_in_kernel() && ms->smp.max_cpus > 1` 且宿主支持 `X64ApicInitSipiExitTrap` 时开启捕获，并在 `WHvRunVpExitReasonX64ApicInitSipiTrap` 退出中通过 `WHvRequestInterrupt` 转发 INIT/SIPI（忽略 INIT level deassert）。
- **实测证据**：Win10 19045 上 8 核两次冷启动、12 核冷启动均验证 x2APIC、FileVault、SSH 与图形登录通过；客体软重启仍由外层 `AF_UNIX` QMP 监控兜底（待进一步观测纯补丁下软重启行为）。

### PR 3：`whpx: make nested virtualization property failure non-fatal`

- **补丁文件**：[`patches/qemu-whpx-nested-virt-nonfatal.patch`](../patches/qemu-whpx-nested-virt-nonfatal.patch)（依赖 PR 1 & PR 2）
- **影响环境**：部分 Windows 11 宿主（如 24H2 / Home 或 Core Ultra 200 系列）。
- **复现与根因**：
  - `WHvGetCapability` 返回 `Bank1.NestedVirtSupport = 1`，但实际调用 `WHvSetPartitionProperty(WHvPartitionPropertyCodeNestedVirtualization)` 时返回 `hr=0x80370302`（`WHV_E_UNKNOWN_PROPERTY`）。
  - 上游原代码（`target/i386/whpx/whpx-all.c:3533-3545`）将该错误当作致命错误直接 `goto error` 中止 VM 启动，迫使用户退回 `kernel-irqchip=off`（损失 Hyper-V 内核态 x2APIC / SynIC 加速）。
- **最小修复**：
  - 将 `error_report` + `goto error` 改为 `warn_report` 并将 `processor_features.Bank1.NestedVirtSupport` 清零，继续保留完整 `kernel-irqchip=on` 启动。
- **实测状态**：已在 `Reims-Go` 宿主探测逻辑（`internal/host/whpx_probe_windows.go`）复现 `hr=0x80370302`；带该补丁的 `alpha` 运行时需经真机编译冒烟验证后再提上游 PR（**待验证**）。

### PR 4：`util/coroutine-windows: reserve 1 MiB stack with 64 KiB initial commit and check fiber creation`

- **补丁文件**：[`patches/qemu-win32-coroutine-fiber-commit.patch`](../patches/qemu-win32-coroutine-fiber-commit.patch)（独立于 PR 1–3，修改 `util/coroutine-windows.c`）
- **影响环境**：Windows 10 / 11 宿主在高并发磁盘 I/O + GPU/VA-API 显存提交叠加场景（如登录 Apple ID 触发 iCloud/Spotlight 并发读盘与 HEVC 硬解）。
- **复现与根因**：
  1. `runtime-3731afd` 真机崩溃日志在 `CPU 0/WHPX` 线程触发 `0xc0000005`（read of `0x0000000000000010`），符号化调用栈为 `execute_ncq_command`（`hw/ide/ahci.c:1096`）→ `blk_aio_prwv`（`block/block-backend.c:1624`）→ `qemu_aio_coroutine_enter`（`util/qemu-coroutine.c:298`）→ `qemu_coroutine_switch`（`util/coroutine-windows.c:58`）→ `KERNELBASE!SwitchToFiber`（`movq 0x10(%rcx), %rax`）。
  2. `qemu_coroutine_new()`（`util/coroutine-windows.c:78`）调用 `CreateFiber(COROUTINE_STACK_SIZE, ...)`，Windows 会将 `1 MiB` 全部作为初始 Commit Size 立即扣除系统 Commit Charge；当提交内存见底时 `CreateFiber` 返回 `NULL`，原代码未判空即返回并在 `SwitchToFiber(NULL)` 崩溃。
  3. 同时 `qemu_coroutine_self()`（`util/coroutine-windows.c:99`）直接调用 `ConvertThreadToFiber(NULL)`，若线程已被外部库转为 Fiber 会返回 `NULL`（`ERROR_ALREADY_FIBER`）且同样未检查。
- **最小修复**：
  1. 改用 `CreateFiberEx(64 * 1024, COROUTINE_STACK_SIZE, 0, ...)`，保留完整 1 MiB 栈空间但将每个协程初始提交降为 64 KiB（提交开销降低 16 倍）；
  2. 在 `qemu_coroutine_self()` 中通过 `IsThreadAFiber()` 复用现有 Fiber；
  3. 对 `co->fiber == NULL` 与 `leader->fiber == NULL` 打印 `GetLastError()` 并显式 `abort()`，杜绝静默空指针解引用。
- **实测状态**：补丁已通过 `git apply --check`（基于 `4571bc5`）；需编入下一版 `alpha` 运行时并在真机验证登录后高负载场景（**待验证**）。

---

## 三、补丁退役检查表

每当上游合入对应 PR（每日构建会跳过该补丁，并开 issue「Patch queue: patches already upstream」提醒）后：
1. 移除 `patches/` 下对应 `.patch` 文件，并同步更新 `patches/series.txt` 与 `patches/README.md`；
2. 等下一次每日构建，或手动触发 `.github/workflows/build-runtime.yml`，产出新 `alpha`；
3. 在真机运行 `scripts/smoke-runtime.ps1` 并人工确认通过后升级为 `stable`。
