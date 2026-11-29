# 便携运行时规范（Portable Runtime Spec）

> 实测日期：2026-11-28  
> 基准上游：`steelbrain/reims-vgpu` commit `3731afd9b13416a24f74ec27a90b3913aef2dcc0`（QEMU `11.1.90`，`reims-util 0.1.0`）  
> **本地补丁**：本机实测用的 QEMU **不是纯上游构建**。`vendor/qemu`（`4571bc5`）的 `target/i386/whpx/whpx-all.c` 带着一个未提交的修改，内容与 [`macos-vm-lab/patches/qemu-whpx-win10-compat.patch`](../../macos-vm-lab/patches/qemu-whpx-win10-compat.patch)（SHA256 `3eed7895…0304b8`，无 BOM、LF 行尾）一致。没有它，Win10 19045 上 VM 起不来。见第 5 节。

## 1. 脱离 MSYS2 / Rust / 源码仓库的实测结论

2026-11-28 在本机（Windows 10 19045 x64 + i7-12700K + RTX 4070 Ti）构造了纯净临时环境：
- `PATH` 仅保留便携 `bin\` 与 Windows 系统目录（`System32` / `Wbem` / `WindowsPowerShell`），**完全不含** `MSYS2`、`Cargo/Rust`、`Git`、`reims-vgpu` 源码目录。
- 通过 `XDG_CONFIG_HOME`、`XDG_DATA_HOME`、`XDG_CACHE_HOME` 将所有读写重定向至隔离目录。

实测结果：

| 检查项 | 结果 | 说明 |
| :--- | :--- | :--- |
| `qemu-system-x86_64.exe -device help` | ✅ PASS | 正确列出 `reims-graphics-pci`（71 个 CLANG64/libva DLL 已由上游 `install-ctl.sh:783-797` 随 `bin\` 打包） |
| `reims-util.exe --version` | ✅ PASS | 输出 `reims-util 0.1.0` |
| `reims-ctl.exe list --json` | ✅ PASS | 输出 `[]`，无报错 |
| `reims-ctl.exe doctor` — `host` / `files` / `qemu` / `audio` / `hypervisor platform` / `vulkan` / `sound` / `desktop` / `reims-util` | ✅ 9/9 PASS | 全部 `ok`，正确识别 RTX 4070 Ti（`nv-vk64.json`）与 XDG 数据路径 |
| `reims-ctl.exe doctor` — `checkout` | ❌ FAIL（预期内） | 见第 2 节源码分析：仅因 `install.toml` 缺少必填 `repo` 字段，且 `checkout` 仅用于 `reims-ctl update` |

**结论**：`reims-vgpu` 的 Windows 运行时在二进制层面**已经自包含，可以脱离 MSYS2 与编译环境独立运行**。

**限定条件**：这次实测的 `qemu/` 带着第 5 节的 Win10 补丁。纯上游构建在 Win10 19045 上已于 2026-11-28 实测必现两处崩溃（见第 5 节证据）。所以运行时包必须说明自己带了哪些补丁，不能写成「纯上游 `3731afd`」。

## 2. 上游源码关键发现（`3731afd`）

1. **Option ROM 与 Guest Kext 已内嵌**（`crates/reims-ctl/src/prebuilt.rs:1-32`）：
   - `reims-ctl.exe` 编译时已将 `ReimsGraphics.rom` 与 `guest/prebuilt/set.toml` 内的全部 kext 嵌入二进制，运行时按内容哈希释放到 `<XDG_DATA_HOME>/reims-ctl/prebuilt/`，不依赖源码树。
2. **XDG 路径重定向在 Windows 原生生效**（`crates/reims-ctl/src/paths.rs:54-77`）：
   - 只要传入 Windows 绝对路径格式的 `XDG_CONFIG_HOME`、`XDG_DATA_HOME`、`XDG_CACHE_HOME`，`reims-ctl` 与 `reims-util` 均遵守重定向，不会写入 `%USERPROFILE%`。
   - 唯一仍在系统盘的是临时运行目录 `%TEMP%\reims-ctl`（用于短路径 socket，体积极小）。
   - 上游另有两个专用变量，优先级高于 XDG：`REIMS_CTL_CONFIG_DIR`（`paths.rs:61-66`）和 `REIMS_CTL_DATA_DIR`（`paths.rs:68-73`）。它们直接给出 `reims-ctl` 的目录，不再拼 `reims-ctl` 子目录。缓存目录没有专用变量，只认 `XDG_CACHE_HOME`（`paths.rs:75-77`）。`reims-util` 是否认这两个变量**待验证**，所以 `reims-go` 先继续注入 XDG 三件套。
3. **QEMU 定位优先级**（`crates/reims-ctl/src/install.rs:85-101`）：
   - 优先读取环境变量 `REIMS_CTL_QEMU`（`qemu-img.exe` 自动从其同级目录查找）；
   - 未设置时回退到 `<XDG_DATA_HOME>\reims-ctl\qemu\current\bin\qemu-system-x86_64.exe`。
4. **`install.toml` 的 `repo` 字段**（`crates/reims-ctl/src/install.rs:34-50`）：
   - `Install.repo` 没有 `#[serde(default)]`，省略会导致 `Install::load()` 返回 `None`，令 `doctor` 报 `FAIL checkout`。
   - `reims-go` **不调用 `reims-ctl update`**，而是由自带的 Runtime Manager 下载新版预编译包并原子切换版本目录；自检模块直接消费 `reims-go` 的健康检查，不依赖 `checkout` 项。

## 3. 便携运行时体积与目录规范

已发布的 `runtime-3731afd` 是未裁剪、保留调试符号的历史基线：本机实测未压缩体积 **917.8 MB**，`zstd -T0 -15` 压缩包 **160.4 MB**。下文的新布局不改变这个既有 Release 的内容。

2026-11-29 起，新打包流程采用以下两项可复现的体积优化：

1. 只删除 Windows x64 启动器不会调用的通用工具 `qemu-system-x86_64.exe`、`elf2dmp.exe`、`qemu-edid.exe`、`qemu-io.exe`、`qemu-nbd.exe`、`qemu-storage-daemon.exe`，以及 ARM64、RISC-V、LoongArch64 的 EDK2 固件及其描述文件。x64 固件、BIOS、ROM、keymaps、动态加载的 `libva` 视频驱动和全部 DLL 均保留。
2. 对五个主要可执行文件使用 MSYS2 CLANG64 的 `llvm-objcopy` 提取调试符号、剥离 `.debug_*` 节并写入 GNU debug link。对应的 `.debug` 文件单独发布，不丢失崩溃定位能力。通用 DLL 的符号仍保留。

同一上游 `3731afd` 和相同两项本地补丁的暂存实验结果为：删除上述工具和异架构固件后 **425.3 MiB** 解压 / **98.3 MiB** 压缩；再剥离主要程序调试符号后 **166.4 MiB** 解压 / **48.0 MiB** 压缩。前者与旧包的目录统计口径略有差异，最终以实际归档解压结果为准。

### 3.1 运行时发布包结构（`reims-runtime-win-x64-<commit>.tar.zst`）

```text
reims-runtime-<commit>/
├── manifest.json                 # 上游 commit、vendor/qemu commit、补丁清单与哈希、通道、构建日期、各文件 SHA256
├── NOTICE.md                     # 上游源码链接与第三方许可声明
├── licenses/                     # GPL-2.0、LGPL-3.0 等许可证原文
├── patches/                      # 本包打上的补丁原文（与 manifest.json 的补丁清单一一对应）
├── bin/
│   ├── reims-ctl.exe
│   └── reims-util.exe
└── qemu/
    ├── bin/
    │   ├── qemu-system-x86_64.exe
    │   ├── qemu-img.exe
    │   ├── reims-vgpu-compile.exe
    │   └── *.dll                 # 71 个自包含 CLANG64 + libva/vaon12 DLL
    └── share/                    # x64 pc-bios / edk2 / keymaps 等数据文件
```

同一 Release 另有 `reims-runtime-symbols-<commit>.tar.zst`，按运行时相同路径保存五个 `*.exe.debug` 文件。`manifest.json` 的 `symbols_package` 指向该附件，`sha256` 记录最终已剥离程序的哈希。GNU 调试器可通过程序内的 debug link 和符号包目录定位对应文件。调试符号包不参与客户端下载。

> **版本耦合约束**：`reims-ctl.exe`、`reims-util.exe` 与 `qemu/` 必须来自**同一个上游 commit**，作为单一版本目录原子安装与回滚，避免协议或内嵌 kext 版本错配。

### 3.2 用户数据目录结构（由用户在向导中选择，默认非系统盘如 `D:\Data\reims-go\`）

```text
<DataRoot>/
├── reims-go.json                 # reims-go 自身配置（数据目录、默认硬件参数、镜像加速等）
├── runtimes/
│   ├── <commit>/                 # 解压后的便携运行时（含 bin/ 与 qemu/）
│   └── current -> <commit>       # 当前激活版本（目录联接或配置文件指向）
├── config/                       # 注入为 XDG_CONFIG_HOME（含 reims-ctl/vms.toml）
├── data/                         # 注入为 XDG_DATA_HOME（含 reims-ctl/vms/、installers/、prebuilt/）
├── cache/                        # 注入为 XDG_CACHE_HOME
└── images/                       # Golden Images 与 CoW backing files（M3）
```

调用 `reims-ctl.exe` 时，`reims-go` 在子进程环境变量中统一注入：
- `XDG_CONFIG_HOME=<DataRoot>\config`
- `XDG_DATA_HOME=<DataRoot>\data`
- `XDG_CACHE_HOME=<DataRoot>\cache`
- `REIMS_CTL_QEMU=<DataRoot>\runtimes\<active>\qemu\bin\qemu-system-x86_64.exe`
- `PATH=<DataRoot>\runtimes\<active>\bin;<System32>...`（确保 `reims-ctl` 能直接找到同目录的 `reims-util.exe`）

## 4. 打包与发布流水线（M0 / M4）

- **本地打包验证（M0）**：编写 `scripts/pack-runtime.ps1`，直接从本机已编译的 `reims-vgpu` 产物生成 `reims-runtime-win-x64-3731afd.tar.zst` 与 `manifest.json`（含 SHA256），验证纯净解压启动。
- **本地打包与发布（2026-11-29 起）**：`pwsh -File scripts/pack-runtime.ps1 -Channel alpha` 一次产出四个压缩包及 `SHA256SUMS.txt`：运行时包、对应源码包 `reims-runtime-src-<commit>.tar.zst`、MSYS2 源码包和可选调试符号包。补丁按 `patches/series.txt` 的顺序取，`-Patches` 可以只列实际打上的那几个。
  - **打包前的检查**：脚本先核对每个补丁是否与构建目录里的 diff 完全一致；不一致、或者构建目录里有补丁没涉及的文件被改动，就直接停止，不会自动修改补丁。允许改动的文件从补丁本身读出（2026-11-28 前写死为 `whpx-all.c`，带上 fiber 补丁就会误报）。
  - **manifest 版本 2**：比版本 1 多记录 `vendor_qemu_commit`、`util_commit`、`metal2vulkan_commit`、`patches`（名称、作用对象、SHA256）、`channel`、`source_package`。`dll_count` 改为按实际文件统计；版本 1 的统计有误，记为 0。
  - **发布位置**：运行时发布在 [`Nwflower/reims-go`](https://github.com/Nwflower/reims-go/releases) 的 GitHub Release。tag 为 `runtime-<commit>`，附件包含上述四个压缩包和校验清单。GitHub 的预发布对应 `alpha`（2026-11-28 前叫 `candidate`），正式发布对应 `stable`。客户端下载仍只需要运行时包与校验清单，因此旧客户端也可安装新布局。
  - **客户端安装**（`internal/runtime/remote.go`）：从 GitHub API 列出版本 → 下载运行时包，支持续传 → 对照 `SHA256SUMS.txt` 校验，不一致就丢弃 → 用原有的导入流程解压并激活 → 删除下载的压缩包。
  - **已发布**：`runtime-3731afd`，先以候选版（即现在的 alpha）发布，同日升为稳定版。实测从 GitHub 下载 169 MB、校验、解压、激活，全程约 75 秒。
- **自动化 CI（M4，2026-11-28 改为每日自动构建）**：[`build-runtime.yml`](../.github/workflows/build-runtime.yml) 每天 03:23 UTC 运行，也可手动触发并指定上游 commit。流程：
  1. 取上游默认分支的 HEAD。已有 `runtime-<commit>` 的 Release（alpha 或 stable）就跳过，所以上游不动时不消耗构建时间。
  2. 在 `windows-latest` 上用 MSYS2 CLANG64，由 `scripts/apply-patch-series.ps1` 按 `patches/series.txt` 逐个处理补丁：能打上就打；反向检查通过（上游已经包含）就跳过并提醒退役；两者都不行就停止，不改补丁（AGENTS.md 规则 4）。
  3. 执行上游 `scripts/install-ctl.sh --yes`，再用 `pack-runtime.ps1 -Channel alpha -Patches <实际打上的补丁>` 打包，manifest 只写实际打上的补丁（规则 5）。
  4. `scripts/check-runtime-alpha.ps1` 做 alpha 准入检查（第 6 节），通过后发布为 GitHub 预发布，五个附件缺一不可。
  5. 只保留最近 7 个未升级的 alpha 预发布，更早的连同 tag 删除；正式发布不受影响。
  6. 构建失败、或有补丁已被上游合并时，在本仓库开一个 issue（已有同名的未关闭 issue 就追加评论）。

  CI 产物只进 `alpha` 通道，不直接发给用户（第 6 节）。注意 GitHub 会在仓库 60 天无活动后停用定时 workflow。
- **CI 测不到 Win10**：`windows-latest` 是 Windows Server 2022/2025，复现不了第 5 节的 Win10 问题，而且 GitHub 托管 runner 一般不提供 WHPX。CI 只能保证「能构建、`-device help` 列出 `reims-graphics-pci`」，能不能启动 VM 要靠第 6 节的本机冒烟测试。

## 5. 补丁队列（把上游当内核来优化的方式）

原则：**不长期维护 fork，补丁数以清零为目标。** 每个补丁都要经过「本地带着发 → 由人向上游提 PR → 上游合并后删掉本地副本」这个周期。

| 补丁 | 作用对象 | 解决的问题 | 状态 |
| :--- | :--- | :--- | :--- |
| `reims-vgpu-win32-unicode-input.patch` | `reims-vgpu` 的 `crates/reims-vgpu-window`（`native/windows.rs`、`native/sdl_thread/ui.rs`） | SDL3 窗口层未开启 TextInput 且只转发 `0x04..=0xE7` 物理扫描码，导致直接投递 `WM_CHAR`/`WM_UNICHAR`/`WM_IME_CHAR` 或宿主机 IME 上屏的文字被吞；通过 `SDL_SetWindowsMessageHook` 仅在设置 `REIMS_GO_INPUT_URL`（仅限 `127.0.0.1`）时异步转发非物理按键字符给宿主机文本注入桥 | 2026-11-28 新增补丁，待编入下一版 alpha 运行时冒烟验证后提 PR |
| `reims-vgpu-cargo-lock.patch` | 上游 `reims-vgpu`（`3731afd`）的 `Cargo.lock` | 不改代码。cargo 构建时会给 `metal2vulkan`、`metal2vulkan-air`、`metal2vulkan-runtime` 补上 `source = "git+…metal2vulkan?rev=0b0ac58…"`；带上这个补丁，源码包才和实际构建一致 | 不需要上游 PR；上游 `Cargo.lock` 补齐后删除 |
| `reims-ctl-win32-random-bytes.patch` | `steelbrain/reims-vgpu` (`3731afd`) 的 `crates/reims-ctl/src/vm.rs` | `random_bytes()`（`vm.rs:849-864`）在打不开 `/dev/urandom` 时退回用「纳秒时间 ^ (pid << 64)」当种子。Windows 上永远走这条退路，于是新 VM 的 MAC 后 3 字节（也就是 OpenCore 的 ROM）只剩约 22 位、可预测的时钟熵，第 4 段永远是 4 的倍数。改成用 std `RandomState` 做哈希（它的密钥来自系统随机源 ProcessPrng），不加依赖，不改 Cargo 文件 | 2026-11-29 新增补丁，`git apply --check` 通过；本机没有 Rust 工具链，尚未编译，待编入下一版 alpha 运行时验证后提 PR |
| `qemu-whpx-win10-compat.patch` | `vendor/qemu` 的 `target/i386/whpx/whpx-all.c` | ① `whpx_tsc_deadline_refused()`（`3210-3230`）原实现在真实分区上建、删 vCPU 0，Win10 19045 上随后 `whpx_init_vcpu()` 再次创建 vCPU 0 时必现 `WHvCreateVirtualProcessor` 返回 `E_INVALIDARG`（`hr=80070057`），改为独立临时探测分区；② `whpx_set_registers()`（`534`）直接调用 `WHvResetPartition` 未判空，Win10 19045 的 `WinHvPlatform.dll` 不导出该接口导致重置阶段必现 `0xc0000005 at 0x0` 崩溃（已核对导出表，10 个 supplemental API 中仅此一处漏判空） | 2026-11-28 实测复现并修复，待提交上游 PR（由人操作） |
| `qemu-whpx-win10-startup-ipis.patch` | 同上（在前一项之后应用） | Win10 开启内核 irqchip 时转发多核 INIT/SIPI，避免 XNU 从核启动停住 | 已合入补丁队列，客体冷重启待验证，待提交上游 PR |
| `qemu-whpx-nested-virt-nonfatal.patch` | 同上（在前两项之后应用） | 部分 Win11 宿主 `WHvSetPartitionProperty(NestedVirtualization)` 返回 `hr=0x80370302`（`WHV_E_UNKNOWN_PROPERTY`）导致 QEMU 在 `whpx-all.c:3479-3483` 直接致命退出，改为非致命警告并清零 `Bank1.NestedVirtSupport`，保留 `kernel-irqchip=on` 内核态 x2APIC 加速 | 2026-11-28 新增补丁，待编入下一版 alpha 运行时并在 Win11 真机冒烟验证后提 PR |
| `qemu-win32-coroutine-fiber-commit.patch` | `vendor/qemu` 的 `util/coroutine-windows.c` | 登录 Apple ID 等高并发 VA-API + 磁盘 I/O 场景下，`CreateFiber(1 MiB)` 预先提交整块 1 MiB 协程栈易耗尽 Windows Commit Charge 返回 `NULL`，未判空即调用 `SwitchToFiber(NULL)` 触发 `0xc0000005`（读 `0x0000000000000010`）崩溃；改用 `CreateFiberEx(64 KiB, 1 MiB, 0, ...)` 并将 `NULL` 与 `IsThreadAFiber()` 纳入显式处理 | 2026-11-28 符号化定位并新增补丁，待编入下一版 alpha 运行时实测验证后提 PR |

### 5.1 本机实测排障与待验证优化沉淀（2026-11-28，Win10 19045）
1. **Win10 下默认关闭 `kernel-irqchip` 导致高 CPU 开销（待验证优化）**：
   - Win10 19045 因缺少 `WHvCapabilityCodeProcessorPerfmonFeatures`（`hr=80370300`）进入 `whpx_is_legacy_os()` 分支（`whpx-all.c:3347-3397`），默认关闭 `kernel-irqchip`，导致上游专为 WHPX 实现的无锁 MSI-X（`whpx_send_msi_direct`）和无 BQL 运行（`whpx_vcpu_pre_run`，见上游 `docs/qemu.md:135-136`）全部失效；实测在 Guest 内以 6.7–10 MB/s 写入磁盘时 QEMU 消耗达 1.7–2.7 个满核 CPU 与 ~15,530 ops/s。
   - 最小 WHP 实验发现，同一从核首次启动并进入 `HLT` 后，第二次由客体发送的 SIPI 超时；经 `WHvRequestInterrupt` 转发可连续启动。[`qemu-whpx-win10-startup-ipis.patch`](../patches/qemu-whpx-win10-startup-ipis.patch) 只在 Win10、内核 irqchip 和多核同时启用时转发 INIT/SIPI。8 核两次冷启动和 12 核冷启动均已进入桌面，x2APIC、FileVault、SSH 和图形登录通过；默认启动及正常关机也通过。客体冷重启仍待验证。
2. **Windows 提交内存（Commit Limit）硬拦截**：
   - 32 GB 物理内存宿主在开启常见软件后，实测可用提交内存（`FreeVirtualMemory`）仅 `14.7 GiB`（即使空闲物理内存仍有 `17.3 GiB`）；QEMU 启动时一次性 `CreateFileMapping` 提交全部 Guest RAM，分配 `16G` 直接退出报 `Cannot set up guest memory 'ram': 系统资源不足`。`reims-go` 必须在体检与启动前检测提交内存并动态限位（详见 [`architecture.md`](architecture.md) 3.1 节）。
3. **在线 Recovery 拉取 17 GB 极易因 Apple CDN 断流失败**：
   - 实测拉取 961 MB 恢复镜像期间 Apple CDN 即出现 6 次 `Peer disconnected`；在 Recovery 内经 QEMU 用户态 NAT（`slirp`）拉取 ~17 GB 系统包时，`OSISDownloadOperation` 抗断流能力差，易在接近完成（实测 `disk.qcow2` 已达 `16.95 GiB`）时失败。因此 `reims-go` GUI 默认改为宿主机调用 `reims-util offline-installer --json` 断点续传下载离线安装包（详见 [`architecture.md`](architecture.md) 3.3 节）。
4. **登录 Apple ID 后 `SwitchToFiber(NULL)` 崩溃（`0xc0000005`，读 `0x10`）**：
   - 2026-11-28 对真实崩溃栈在 `runtime-3731afd` 上符号化定位：`whpx_vcpu_run` → `execute_ncq_command`（`hw/ide/ahci.c:1096`）→ `blk_aio_prwv`（`block/block-backend.c:1624`）→ `qemu_aio_coroutine_enter`（`util/qemu-coroutine.c:298`）→ `qemu_coroutine_switch`（`util/coroutine-windows.c:59`）→ `KERNELBASE!SwitchToFiber`（`movq 0x10(%rcx), %rax`）。
   - 根因是 `util/coroutine-windows.c:78` 调用 `CreateFiber(COROUTINE_STACK_SIZE, ...)` 预提交整块 1 MiB 栈，在 VA-API HEVC 批量解码 + iCloud/AHCI 并发读盘叠加导致 Commit Charge 见底时返回 `NULL`，且未判空直接传给 `SwitchToFiber`。补丁 [`qemu-win32-coroutine-fiber-commit.patch`](../patches/qemu-win32-coroutine-fiber-commit.patch) 改用 `CreateFiberEx(64 KiB, 1 MiB, 0, ...)` 并补齐空指针诊断与 `IsThreadAFiber()` 保护。

规则：
1. 补丁原文的权威副本放在 `reims-go/patches/`。macos-vm-lab 的那份是研究时的原始记录。
2. 每次跟进上游 commit 时，先 `git apply --check`（CI 中由 `scripts/apply-patch-series.ps1` 执行）。打不上就停下，不发布 alpha，不要自动改补丁。
3. 补丁文件必须是**无 BOM、LF 行尾**，由 `.gitattributes` 的 `*.patch -text` 保证。用 PowerShell 5.1 的 `Out-File` 或 `>` 生成的补丁会带 BOM 和 CRLF，`git apply` 不认（2026-11-28 实测，原始副本就是这样）。
4. 上游合并之后，在表里记下合并 commit，然后删掉补丁。
5. `patches/series.txt` 是补丁队列的唯一清单，规定作用对象和应用顺序；CI 和 `pack-runtime.ps1` 都从它读取。加、删补丁只改这个文件和本节的表。

## 6. 发布通道（已验证通道）

上游变动非常快（2026-11-21 到 11-28 有 100 多个提交，截至 2026-11-28 没有任何 GitHub Release），出现过某个提交弄坏 `reims-ctl` 安装的情况（[issue #138](https://github.com/steelbrain/reims-vgpu/issues/138)）。所以用户默认拿到的运行时**不跟上游最新 commit**，而是分两级：CI 每天把上游最新 commit 构建成 `alpha`，人从 alpha 中挑一个冒烟通过的升为 `stable`。

| 通道 | 来源 | 进入条件 |
| :--- | :--- | :--- |
| `alpha` | CI 每天从上游最新 commit 自动构建并打补丁（2026-11-28 前叫 `candidate`，当时是人工指定 commit） | 由 `scripts/check-runtime-alpha.ps1` 自动检查：能构建；新布局的五个附件齐全；`SHA256SUMS.txt` 覆盖四个压缩包且校验一致；manifest 的 commit、通道、补丁、五个最终可执行文件哈希及符号包一致；视频驱动和许可证文件齐全；在不含 MSYS2 的 PATH 下列出 `reims-graphics-pci`，执行 CLI 版本检查及 qcow2 创建、读取。`-RequireSlim` 用于强制新布局，省略时仍可检查历史包 |
| `stable` | 从 `alpha` 升级 | 在一台真实 Win10 或 Win11 宿主上跑通冒烟测试：`doctor` 的运行时检查全部通过，用 golden 镜像启动到 macOS 桌面，截一张屏，正常关机。由人确认后升级 |

`reims-go` 客户端默认只拉 `stable`，`alpha` 要用户主动打开（界面开关「接收 Alpha 版」，CLI `--alpha`）。旧配置里的 `runtime_channel: "candidate"` 读作 `alpha`，CLI 的 `--candidate` 保留为 `--alpha` 的别名。这层筛选是 `reims-go` 相对于「自己跑上游安装脚本」的主要价值之一。

升级记录：

| 运行时 | alpha 发布 | 冒烟测试 | 升为稳定版 |
| :-- | :-- | :-- | :-- |
| `runtime-3731afd` | 2026-11-28 | 真实宿主 Windows 10 19045，启动到 macOS 桌面并正常关机，由人确认通过 | 2026-11-28 |

升级不重新打包，只把 GitHub Release 从预发布改为正式发布，所以用户拿到的文件与冒烟测试用的完全相同。包内 `manifest.json` 的 `channel` 字段记录的是构建时的通道，会一直是 `alpha`（2026-11-28 前的包是 `candidate`）；客户端只看 Release 的发布状态。alpha 预发布只保留最近 7 个，正在冒烟的那个如果被挤出，可以用手动触发重新构建同一 commit。

## 7. 许可证与源码义务

发布二进制，就要同时提供对应的源码。只给上游链接不够，因为本地补丁不在上游。每个运行时 Release 附带：
- `reims-vgpu`（含 `reims-ctl`）、`qemu-reims-vgpu`（**含本地补丁**）、`metal2vulkan`、`reims-util` 在所用 commit 的源码包；
- 运行时里 MSYS2 CLANG64 DLL 对应的包名、版本，以及其中 LGPL/GPL 组件（如 glib）的源码或获取方式（具体清单**待 M0.1 打包时列出**）；
- `licenses/` 里的许可证全文。

2026-11-28 的做法（`runtime-3731afd`）：
- **源码包内容**：四个上游仓库在对应 commit 的原始源码树（用 `git archive` 导出），加上构建时下载的 QEMU meson 子项目、`patches/` 里的补丁原文和重建说明。补丁不预先打在源码树上，由使用者按说明自行应用；已实测两个补丁都能直接打到这份源码上。
- **DLL**：71 个 DLL 全部来自 55 个 MSYS2 包，`MSYS2-PACKAGES.txt` 按 DLL 列出所属包和版本，并给出源码下载地址（`repo.msys2.org/mingw/sources/` 和 MINGW-packages）。
- **MSYS2 包的源码（2026-11-28 决定单独打包）**：只给下载地址不够稳妥，因为 MSYS2 删掉旧版本后链接就会失效。所以许可证要求提供源码的包，其源码作为同一个 Release 的第四个附件 `reims-runtime-msys2-src-<commit>.tar.zst` 发布。这满足 GPLv2 §3 和 LGPL-2.1 §6「在同一处提供源码」的要求。由 `scripts/pack-msys2-sources.ps1` 生成，`pack-runtime.ps1` 会自动调用它。
  - **筛选规则**：从本机 pacman 数据库读取每个包的 `%BASE%` 和 `%LICENSE%`。只要有一项许可证的所有可选项都含 GPL、LGPL 或 MPL，就需要附源码。如果有可选的宽松许可证（例如 freetype 可选 FTL，zstd 可选 BSD），就不附。只适用于文档的条目（`documentation:`）不算。
  - **内容**：`repo.msys2.org/mingw/sources/` 上原样的 `<base>-<version>.src.tar.zst`，内含 PKGBUILD、上游源码和 MSYS2 的补丁。每个都附 `.sig` 签名文件；打包时用 `gpgv` 和 MSYS2 密钥逐个校验，校验不过就停止。同时附一份 README，列出全部 55 个包的许可证，以及哪些附了源码。
  - **`runtime-3731afd` 的结果**：22 个源码包，110 MB，签名全部通过。下载的源码缓存在 `D:\Data\reims-go\releases\msys2-sources-cache`，下次打包会复用。

`reims-go` 外壳用 Apache-2.0，前提是它和这些组件只通过独立进程交互，不链接它们。
