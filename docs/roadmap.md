# 开发路线图与里程碑（Roadmap）

> 原则：先打通“最小可用闭环”（本地打包便携运行时 → Go 核心驱动 → Wails GUI），再扩展自动化与 CI 自动发版。每个里程碑均有明确的可验证验收标准（DoD）。
>
> 后续规划从用户任务出发：先让用户装得上、用得稳、改坏了能恢复，再减少开发工作流中的手工步骤。功能数量、参数覆盖率和竞品对标不单独构成立项理由。

## 规划与验收口径

- **[x] 只表示代码或脚本已经实现**，不自动表示已进入公开 Release，也不代表真机验收通过；是否达成 DoD 以各里程碑的状态说明和实测记录为准。
- **已发布**：用户能从公开 `stable` Release 获得，且应用、运行时、manifest、补丁与源码包描述一致。
- **已验收**：在记录清楚的 Windows、GPU、运行时和 macOS 版本组合上完成真实用户任务，并留下可复核结果；单元测试或 CI 构建成功不能代替这一步。
- **后续条目必须先回答**：服务哪类用户、解决哪一步阻塞、现有替代办法是什么、怎样验收、失败如何恢复。没有这些内容的点子留在候选池，不占版本计划。

```mermaid
flowchart LR
    M0["M0 便携包与环境验证\n（2–3 天）"] --> M1["M1 Go 核心层与 CLI\n（1 周）"]
    M1 --> M2["M2 Wails 桌面 GUI MVP\n（1–2 周）"]
    M2 --> M3["M3 硬件调优与 CoW/QMP\n（1–2 周）"]
    M3 --> M4["M4 CI 自动构建与发版"]
    M4 --> M5["M5 macOS 日常主力体验\n（v0.2.2+）"]
```

---

## M0：便携运行时打包与纯净验证

**目标**：把本机已验证可用的 `reims-vgpu` 产出一份标准、可复现、可校验的便携运行时压缩包，并在纯净目录中验证完整建机/启动闭环。

- [x] **M0.0**：把 Win10 补丁的来龙去脉记清楚：在 `vendor/qemu` 里 `git diff` 与 `patches/qemu-whpx-win10-compat.patch` 比对一致；并在 `patches/README.md` 与 `docs/upstream-pr-prep.md` 归档复现与修复证据。
- [x] **M0.1**：编写 `scripts/pack-runtime.ps1`，从本地 `reims-vgpu` 安装产物打包 `reims-runtime-win-x64-<commit>.tar.zst`、`manifest.json`（含 SHA256、`vendor/qemu` commit、补丁清单与哈希）、`patches/`、`NOTICE.md` 与 `licenses/`，并附 `pack-msys2-sources.ps1` 打包对应 MSYS2 copyleft 源码。
- [x] **M0.2**：在独立路径解压并发布稳定版运行时 `runtime-3731afd`，验证在不依赖 MSYS2 / Rust / 源码仓库的条件下可正常 `list --json`、`doctor` 并拉起 macOS 桌面。
- [x] **M0.3**：初始化 `go.mod` 与 Wails v2 工具链并完成可执行文件构建。

**DoD**：
- 存在可重复生成的便携运行时包及其 SHA256 清单；
- 脱离 MSYS2 后实测可成功引导 macOS Tahoe 桌面，且 C 盘无新增 reims 文件。

---

## M1：Go 核心层与 CLI（`reims-go` 无界面闭环）

**目标**：先用纯 Go 打通所有底层能力与单元测试，确保 CLI 单独就能跑完整个生命周期。

- [x] **M1.1**：`internal/config` + `internal/i18n` — 实现配置持久化（`locale: zh-CN | en-US`、`data_root`）与双语消息字典；`internal/host` 实现 Windows 原生体检（`*_windows.go`：含 WHPX、**物理内存与可用提交内存 `FreeVirtualMemory` 安全档位推荐**、Vulkan ICD、三层 P/E/LP-E 核拓扑、磁盘总线类型探测）与非 Windows 桩（`*_other.go`）。
- [x] **M1.2**：`internal/runtime` — 实现便携运行时导入（本地 `.tar.zst` 与 HTTP 下载）、SHA256 校验、原子解压、版本切换与子进程环境变量构造（`XDG_*` + `REIMS_CTL_QEMU`）。
  - 2026-11-28：补上在线安装，运行时从本仓库的 GitHub Release 下载（`runtime-<commit>` tag，alpha 和稳定版两个通道；alpha 在 2026-11-28 前叫候选版），支持续传，并对照 `SHA256SUMS.txt` 校验。CLI 用 `reims-go runtime available` 和 `reims-go runtime fetch [commit]`；界面在宿主页和首次启动页。细节见 `portable-runtime-spec.md` 第 4 节。
- [x] **M1.3**：`internal/installer` — 封装 `reims-util offline-installer list --json`、`reims-util offline-installer <ver> -o <DataRoot>\data\reims-ctl\installers --json` 与 `reims-ctl downloads`：实现结构化 JSON 进度流解析、取消/断点续传与缓存清理。
  - 2026-11-28 完成。
    - CLI：`reims-go installer list | download <版本> | cached | delete <文件名>`。
    - GUI 绑定：`ListOfflineReleases`、`DownloadInstaller`、`ListInstallers`、`DeleteInstaller`；下载进度通过任务事件推送（见 `ui-redesign.md` B1）。
  - 依据上游 `3731afd` 的 `crates/reims-ctl/src/reims_util.rs` 和 `downloads.rs`：
    - 参数顺序是 `reims-util --json offline-installer <版本> -o <目录>`，`--json` 放在子命令前面；
    - 事件格式见 `reims_util.rs:423-431`；
    - 暂停就是结束进程，再次运行同一条命令会接着下载（`reims_util.rs:30-31`）；
    - 删除走 `reims-ctl downloads delete NAME --yes`，VM 正在使用或正在下载的文件会被拒绝（`downloads.rs:108-123`）。
  - 与 reims-ctl 互斥：下载期间对 `installers/.lock` 持有排他锁，Windows 上用 `LockFileEx`，和 Rust 的 `File::try_lock` 相同。已实测：reims-go 持锁时，真实的 `reims-ctl downloads delete` 会以「正在下载」拒绝。测试是 `internal/installer` 的 `TestLockExcludesReimsCtl`，需要设置 `REIMS_GO_TEST_CTL`。
  - 实测（2026-11-28，reims-util 0.1.0）：
    - `offline-installer list` 读取 Apple 的目录约需 10 秒，返回字段为 product、title、version、build、posted、size、url、integrity_url、digest；
    - 下载一开始就会创建一个与完整镜像同样大小的 `.part` 文件（26.7.3 为 19.7 GB），**磁盘可用空间当场减少约 20 GB**；M2.2 的下载管理器要在开始前检查剩余空间；
    - 暂停后重新开始，会从中断处继续，不会从头下载。
  - 未实测：
    - 完整跑完一次离线安装包下载（18.4 GB）；
    - 下载完成时 `done` 事件里是否带 `installer.build` 字段（代码按可选处理）。
- [x] **M1.4**：`internal/driver/reims` — 封装 `reims-ctl` 的 `list --json`、`show`、`create`、`start`、`stop`、`set`、`insert`、`eject`、`update-opencore`、`delete`、`logs`、`downloads` 与 `qemu-img` 转换/CoW 派生，带单元测试。
- [x] **M1.5**：命令行模式（2026-11-28 起从 `cmd/reims-go` 移到 `internal/cli`，并入 `reims-go.exe`）— 提供 `doctor`、`runtime available/fetch/install/list/use`、`installer list/download/cached/delete`、`vm list/create/set/start/stop/eject/type`、`version` 子命令，支持 `--lang zh-CN|en-US` 与中英双语输出。

**DoD**：
- 在一个从未 dot-source `reims-env.ps1` 的全新 PowerShell 中，仅运行 `reims-go` CLI 即可完成体检、导入运行时、断点续传下载离线包、启动/查看 VM；
- `go test ./...` 全通过。

---

## M2：Wails 桌面 GUI MVP（一站式开箱体验）

**目标**：做成真正给普通开发者/自己点几下就能用的轻量桌面应用。

- [x] **M2.1**：**首次启动向导（中英双语实时切换）** — 自动识别系统语言（支持切换 `中文 / English`）；引导选择非 C 盘数据目录（外置盘风险提示）、展示环境体检（WHPX 一键提权启用、Vulkan 显卡、提交内存推荐值）并一键在线安装/导入便携运行时。
- [x] **M2.2**：**离线安装包下载管理器（核心体验）** — 调用 `reims-util --json` 展示可选 macOS Tahoe 精确版本，在 GUI 内直接触发宿主机直连下载、实时显示进度条 / 速率 / 已下体积 / 自动重试状态、支持「暂停/取消」与「断点续传」，并可视化管理 `<DataRoot>\data\reims-ctl\installers` 缓存。
  - 2026-11-28（v0.2）：侧边栏新增「安装包」页。上半部分是已下载的安装包：可以继续未下载完的、删除（两步确认，删除走 `reims-ctl downloads delete`）。下半部分是 Apple 提供的版本：下载、进度、暂停。下载前检查剩余空间（按安装包大小加 10% 计，因为一开始就会占满整个镜像的空间）。速率显示在进度的悬停提示里。暂停后再次下载会接着下。
- [x] **M2.3**：**VM 主面板与创建/装机引导（贴合简体中文 / 英文 macOS 界面术语）** — 实例列表、实时状态、一键启停与串口/图形日志抽屉；新建默认推荐复用本地离线包 + 默认 `NVMe` 磁盘控制器，启动前校验提交内存；离线安装通过纯 Go HFS+ 辅助盘 `REIMSHELP` 自动绕过 macOS 26.7.3 缺 `pkgutil` / `installer -target` 失效，支持空白盘自动 APFS 抹盘 + QMP 一键键入；提供对称的「进入/退出恢复模式」切换与约 1 GB 在线恢复镜像兜底拉取。
- [x] **M2.4**：打包为单文件 `reims-go.exe`（~13.3 MB）。无代码签名，冷启动时间待量化实测。
  - 2026-11-28：不再单独发布命令行版 `reims-go-cli.exe`，命令行模式并入同一个 exe：带子命令即走命令行；`vm start` 把启动交给界面进程（没在运行就以 `--background` 拉起到托盘），因此命令行启动的 VM 也有剪贴板、共享目录和 Win10 冷重启。细节见 [`architecture.md`](architecture.md) 3.5 节。
- [x] **M2.5**：**设置面板（对齐 macOS）** — 按 [`shell-design.md`](shell-design.md) 类别分页；VM 运行中可改并标出生效时机；保存前在 Go 侧校验提交内存与 ICD，写入仅走 `reims-ctl set`。
- [x] **M2.6**：**待生效修改** — 详情页列出「已保存、下次启动才生效」的修改并提供「重启以应用」按钮。
- [x] **M2.7**：**主窗口结构** — 侧边栏 + 详情 + 工具栏，分步新建助手并在最后一步预览完整 `reims-ctl` 命令。

**DoD**：
- 双击 `reims-go.exe` 即可走完「体检 → 导入运行时 → GUI 断点续传下载离线安装包 → 创建/启动 VM → 离线装完并退出恢复模式」全流程，无需打开命令行。
- VM 运行中修改 CPU / 内存 / 显示器数量并保存，重启后 `reims-ctl show` 显示新值；非法输入（如内存超过宿主可用提交内存、ICD 文件不存在）在保存前被拦下。
- **可测量的时间目标**：从首次双击到出现 macOS 安装界面 ≤ 10 分钟（不计入开启 WHPX 重启、运行时下载与 Apple 安装包下载）。macOS 离线安装第二阶段耗时受宿主磁盘与 `kernel-irqchip` 影响，继续实测记录。

---

## M3：硬件自动调优、宿客互通与开发者进阶能力

**目标**：补齐硬件调优、宿客互通、安全边界与工程化能力。M3 的功能随 v0.2.1 发布。

- [x] **M3.1**：**三层大小核防超售绑核与 WHPX 兼容自愈** — 识别三层混合架构（P + E + LP-E，如 Intel Core Ultra 200 无超线程 CPU），`vCPU < P 核逻辑线程数` 时绑 P 核，超出时自动改绑 `P + E`（仅排除慢速 LP-E 核）避免自旋锁超售卡顿；自动探测 Win11 `hr=0x80370302` 嵌套虚拟化属性并预置/补丁化处理；新建 VM 默认 `NVMe` 控制器。
- [x] **M3.2**：**安全 AF_UNIX QMP 通道与键入** — Win10 冷重启辅助 QMP 通道已迁至 Windows `AF_UNIX` 套接字（杜绝 SLIRP 下 `10.0.2.2:<port>` 宿主机逃逸风险，自动清理旧 TCP 参数）；已基于 `reims-ctl` 的 `qmp.sock` 实现 QMP 键盘一键键入。后续按需补齐优雅关机增强与 QMP 截屏。
- [x] **M3.3**：**安全鉴权 Guest Tools（双向剪贴板 + 共享目录）** — 内置仅监听 `127.0.0.1` 的纯 Go HTTP 宿客桥接（每台 VM 独立 256-bit 随机 Bearer Token + 严格共享目录路径隔离），通过纯 Go HFS+ 辅助盘 `REIMSTOOLS` 一键安装免 Xcode/Python 的 macOS LaunchAgent，支持双向 UTF-8 剪贴板与 `~/Desktop/ReimsShare` ↔ `<DataRoot>/shared/<vm>` 双向文件同步。**（macOS 桌面端真机联调待验证）**
- [x] **M3.4**：**退出恢复模式自动升级 `NVMe` + 存储/内存性能诊断** — 对旧 `AHCI` VM 在退出恢复模式时自动切至 `NVMe`，并在 VM 主页提供一键升级按钮；自动检测外置 USB/网络盘（`GetDriveTypeW` + `IOCTL_STORAGE_QUERY_PROPERTY` `BusTypeUsb`）与高内存负载（≥ 85%）并展示可操作提示。
- [x] **M3.5**：**一键导出脱敏排障日志包（`.zip`）** — 收集体检报告、运行时清单、VM 配置、自动脱敏（序列号/MAC/SMC OSK/Bearer Token）的 QEMU、串口与应用日志，一键导出到 `<DataRoot>/reports/` 并定位目录（已通过单测验证零敏感信息泄漏）。
- [x] **M3.6**：**磁盘导入增强（VMDK / RAW 自动转 qcow2）** — 复用便携运行时内置 `qemu-img convert`，新建向导支持直接选择 `.vmdk` / `.raw` 并自动转为 `.qcow2` 导入。**（真机大容量 VMDK 转换待验证）**
- [x] **M3.7**：**Golden Image 与 CoW 秒级派生** — 已停止的已装系统 VM 支持在「更多」里通过 `qemu-img create -f qcow2 -b <golden> -F qcow2` + `reims-ctl create --disk --disk-mode in-place` 秒级派生独立身份副本，原盘只读不改。**（真机 CoW 派生启动待验证）**

**DoD**：
- 三层大小核防超售绑核、`AF_UNIX` QMP、Guest Tools 剪贴板与共享目录、CoW 派生在真实宿主均有实测通过记录。

**状态**：功能都已实现，但 DoD 还没达成。M3.3（Guest Tools 真机联调）、M3.6（大容量 VMDK 转换）、M3.7（CoW 派生启动）还没有真机实测记录。

---

## M4：上游性能/窗口跟进与 CI 自动发布

**目标**：自动化跟进上游 Windows 性能与窗口体验改进，建立 `alpha` → `stable` 冒烟发布闭环。

- [ ] **M4.1**：**上游窗口与性能 PR 跟进（运行时升级，持续跟踪）** — 已建立跟踪清单 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md)，跟踪上游 [`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) 关键 Windows PR（`#153`、`#152`、`#107`、`#123`、`#172` 与 Win→Command）合入后由 `build-runtime.yml` 的每日构建自动产出 `alpha` 运行时。
- [x] **M4.2**：编写 GitHub Actions workflow（[ci.yml](../.github/workflows/ci.yml) + [build-runtime.yml](../.github/workflows/build-runtime.yml)）：CI 自动先构建前端再跑 `go test` / `go vet` 并编译 CLI 与 GUI；运行时构建 workflow 每天从上游最新 commit 自动构建（2026-11-28 起；已发布过的 commit 跳过），在 `windows-latest` 上通过 MSYS2 CLANG64 拉取 `vendor/qemu`、按 `patches/series.txt` 应用补丁（已被上游合并的跳过并开 issue 提醒，冲突就停止）、调用上游 `scripts/install-ctl.sh --yes`、执行 `scripts/pack-runtime.ps1`，经 `scripts/check-runtime-alpha.ps1` 准入检查后发布 `alpha` 预发布包与对应源码包，并只保留最近 7 个 alpha。**（GitHub Actions 运行时编译待首次手动触发实跑验证）**
- [x] **M4.3**：**`alpha` → `stable` 冒烟脚本** — 已编写 [scripts/smoke-runtime.ps1](../scripts/smoke-runtime.ps1)，支持校验 SHA-256、在干净隔离目录（无 MSYS2 PATH）解压并跑 `reims-ctl doctor` / `list --json` 与合规文件核查，产出供人工评审的 Markdown 冒烟报告。
- [x] **M4.4**：**客户端自动发布与在线更新检查** — 已新增 [.github/workflows/release.yml](../.github/workflows/release.yml)（打 `v*` tag 自动跑测、构建 `reims-go-<tag>-windows-amd64.exe` + `SHA256SUMS.txt`（2026-11-28 前还附带 `reims-go-cli-<tag>-windows-amd64.exe`） 并发布 GitHub Release）；客户端与 CLI 接入 `internal/version` 版本号与稳定版在线更新检查（`HostView` 一键检查/跳转下载，运行时支持多版本回滚切换）；合规文件（`NOTICE.md`、`LICENSE`、运行时源码包与 `MSYS2-PACKAGES.txt`）已随构建脚本落盘。
- [ ] **M4.5**：**补丁上游化（人工提交 PR）** — 已在 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md) 整理好 4 个 QEMU 补丁的根因、复现步骤与实测证据，待人工向上游提 PR 并合入后从 `patches/` 队列清零。

**DoD**：
- 触发一次 tag/手动 workflow 即可产出完整的 `alpha`（App + Runtime + SHA256 + 源码包）；冒烟通过并经人确认后升为 `stable`；在干净目录下载 `stable` 后，按 M2 的时间目标跑通。

**状态**：客户端 Release（`release.yml`）已随 v0.2.1 跑通；运行时构建（`build-runtime.yml`）还没在 GitHub Actions 上实跑过，所以 DoD 还没达成。

---

## M5（v0.2.2+）：macOS 日常主力体验与性能优化

**目标**：让 macOS 虚拟机真正脱离「仅供测试与点亮」，在图形/磁盘性能、窗口与键鼠直觉、宿客无缝协作和长期运维安全性上达到可作为日常主力/开发机使用的水准。本阶段优先验收已有能力；除“可反悔的停机快照”外，不因竞品具有类似功能就新增独立子系统。

### 核心体验的实现与跟进清单

- [ ] **M5.1（上游运行时联动）**：**沉浸全屏、无黑边缩放与 GPU 性能升级**
  - 本仓已完成：VM 详情页与设置页/新建向导补齐「无边框全屏启动」开关（走 `reims-ctl set --borderless`，支持运行中变更进入待生效列表）与按显卡后端区分的真实快捷键提示（`reims-vgpu` 捕获时显示 `Ctrl+Alt+Win` 释放输入，`vmware-svga` GTK 窗口显示 `Ctrl+Alt+F` / `Ctrl+Alt+G`）；
  - 待上游跟进：待 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md) 中上游 `reims-vgpu` PR 合入后由 `build-runtime.yml` 产出新 `alpha`，冒烟后升为 `stable`：`#123`（`Ctrl+Alt+Enter` 运行中热切全屏）、`#172`（Windows 拖动窗口动态贴合、消除黑边）、`#152`（原生 Windows Vulkan 后端）、`#153`（NVIDIA MAILBOX/FIFO 首帧优化）、`#107`（采样纹理回读就地消费）。
- [ ] **M5.2（本仓 + 上游）**：**HiDPI 智能推荐与 Mac 键位习惯适配**
  - 本仓已完成：`internal/host` 新增原生 Windows 物理显示器与 DPI 缩放探测（`EnumDisplayMonitors` + `EnumDisplaySettingsW` + `GetDpiForMonitor`），按主屏分辨率与 DPI 缩放自动推荐 1× / 2× HiDPI 预设（2K/2.5K/4K/16:10），并在宿主页、新建向导第 4 步与设置页展示智能推荐与多屏引导；设置页键盘分类补齐 Mac 键位提示；
  - 待验证：自由指针模式下 `Win` 键映射 macOS `Command`（优先随上游 PR 落地，避免维护私有分叉）。
- [x] **M5.3（本仓）**：**Guest Tools 2.0（图片剪贴板 + 真挂载式共享目录）**
  - 剪贴板 2.0：Windows 端支持原生 `"PNG"` 与 32-bit `CF_DIB` 双向图片剪贴板编解码（纯 Go，零外部依赖），服务端基于 `GetClipboardSequenceNumber()` 实现低延迟长轮询事件唤醒（`?since=&wait=&accept=image`），Guest POSIX 脚本使用 macOS 原生 `osascript` + `sips` 实现零 Xcode/Python 的文本 + PNG 截图双向剪贴板；
  - 共享目录 2.0：在 `reims-go` 内置仅监听 `127.0.0.1`、带 per-VM 256-bit Basic/Bearer Token 鉴权与严格目录防穿越的纯 Go **WebDAV 服务**（`/dav/<vm>/`），Guest 侧优先 `mount_webdav` 实时零双份挂载到 `~/Desktop/ReimsShare` 并在不可用时自动回退同步模式；
  - Windows 盘符只读共享：每台 VM 在「存储与网络」设置中独立开启内部固定盘符，默认全部关闭，系统盘显示敏感信息提示；新增 `/dav/<vm>/drives/<盘符>/`，由服务端同时限制 HTTP 写方法和文件打开标志，持久化并复核 Volume GUID 防止盘符重绑定，限制 `PROPFIND Depth` 避免整盘递归，并验证 Junction / 符号链接解析后的目标仍在授权盘符内。Guest Tools 4 根据 `/v1/config` 自动挂载/卸载 `Windows C` 等 Finder 卷，关闭开关立即拒绝新请求。**（macOS Finder 真机挂载、只读兼容与重连待验证）**
  - UI 升级：主界面实时显示 Guest Tools 连接状态、`WebDAV 挂载` / `文件同步` 模式徽章、旧版工具升级提示与「投递文件到 macOS」快捷入口。**（macOS 桌面端真机 WebDAV 挂载与图片剪贴板联调待验证）**
- [x] **M5.4（本仓）**：**防休眠守护、系统托盘驻留与资源状态条**
  - 防休眠守护：Guest Tools 2.0 支持由宿主机 UI 一键实时开关 `caffeinate -dims`（免 sudo，通过 `/v1/config` 实时下发），并在 `REIMSTOOLS` 附带可选 `Apply-Prevent-Sleep-pmset.command`；
  - Windows 系统托盘驻留：新增纯 Go Win32 `internal/tray`（`Shell_NotifyIconW` + 动态中英文右键菜单，含 VM 状态/快捷启停/打开共享目录/显示窗口/退出），默认关闭主窗口最小化到托盘（可在宿主页开关），保障后台 Guest Tools 桥接不断线；
  - VM 实时资源条：新增 `internal/host` 进程 CPU%/内存采样与纯 Go `.qcow2` 实际占用 vs 逻辑容量解析，在 VM 详情页每 3 秒轻量展示 QEMU CPU、宿主机内存、磁盘占比与运行时长。

- [x] **M5.5（本仓 + 上游化）**：**系统外预设 macOS 系统语言（`prev-lang:kbd`）**
  - 根因：`reims-util@7867384`（`src/opencore/config.rs:216-228`）在生成 `opencore.qcow2` 时将 `NVRAM > Add/Delete > prev-lang:kbd` 硬编码为 `en-US:0`，导致每次进入恢复模式、设置助理和登录界面均强制回退为英文。
  - 本仓已实现：新增纯 Go `internal/opencore`（直读/原地改写 `opencore.qcow2` / `opencore.img` 的 GPT+FAT32 `EFI/OC/config.plist` 中 `NVRAM > Add/Delete > prev-lang:kbd`，必要时自动回退 `qemu-img` 原子转换）；新建向导、VM 设置「通用」页、VM 详情页与 CLI（`--guest-lang`）均已支持预设（默认跟随界面语言，如 `zh-Hans:0` / `zh-Hans:252` / `zh-Hant:0` / `en-US:0` / `ja-JP:0` / `ko-KR:0`），偏好持久化到 `.reims-go-guest-lang` 并在 `update-opencore`、显卡切换、CoW 克隆与 `StartVM` 前自动重放（`zh-Hans:0` vs `zh-Hans:252` 在 Tahoe Recovery 下的真机键盘布局表现**待验证**）。
  - 长期上游化：向 `reims-util` / `reims-ctl` 提议支持 `opencore --lang` 并在 `update-opencore` 重建时保留原有 `prev-lang:kbd`（登记在 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md)）。

### 运维与开发工作流的实现清单

- [x] **M5.6（本仓）**：**磁盘 I/O 进阶调优与空间生命周期管理**
  - 已实现：封装 `qemu-img resize` 停机扩容（支持 `+32G`/`+64G`/`+128G`/`256G` 等增量与绝对目标，防误缩容，完成后自动生成不依赖盘符序号的 macOS `diskutil repairDisk` + `apfs resizeContainer` 一键扩展命令）；封装停机「回收未用空间」（校验非 CoW overlay 与剩余空间后重写稀疏 `.qcow2` 并通过 `qemu-img check` 完整性校验再原子替换）；补齐 `NVMe` / `VirtIO-blk` / `SATA` 控制器说明并接入设置页「存储与网络」与 CLI（`vm resize` / `vm compact`）；
  - 待验证：已装 macOS 26 真机下 `nvme` vs `virtio-blk` 实际编译/读写基准对比。
- [ ] **M5.7（本仓）**：**可视化停机快照与一键回滚**
  - 基于 M3.7 已落地的 CoW / Golden Image 基础设施，提供命名停机检查点（如「升级 macOS 26.8 前」）、历史列表与一键回滚，确保日常环境改坏或 OTA 失败可秒级恢复。
- [ ] **M5.8（本仓）**：**多端口转发与开发者工作流直连**
  - 网络设置页支持自定义多条宿客 TCP 端口转发（如 `3000→3000`、`8080→8080`，安全合并至 `--extra-args` 或跟进上游多 `hostfwd`）；
  - 详情页提供「打开 SSH 终端」、一键写入 `~/.ssh/config`（`Host reims-<vm>`）与 VS Code / Cursor Remote-SSH 直连入口；
  - Guest Tools 提供可选「宿主机代理快捷配置」（经 `10.0.2.2:<port>` 显式开启/一键清除，方便 Homebrew / Xcode / npm 下载）。
- [x] **M5.9（本仓 + 上游验证）**：**音频延迟与麦克风链路打磨**
  - 已实现：`internal/host` 接入原生 Win32 `winmm.dll`（`waveOutGetNumDevs` / `waveInGetNumDevs` + 设备名枚举，与上游 `reims-ctl` `sound_devices()` 探测一致）；修复 `ParseShow` 在指定显式 `--audio-backend`（如 `dsound`/`none`）时误判音频关闭的 Bug；设置页「输入与音频」与 CLI（`vm set --audio-backend`）支持切换音频后端（`自动(dsound)` / `DirectSound` / `静音设备`），实时展示宿主播放与录音设备状态（无输出/无麦克风时明确提示上游 `reims-ctl` 路由到 `none` 的行为）及 48 kHz / P-Core / 麦克风权限排查指引；
  - 待验证：真实 macOS 桌面下 DirectSound 播放延迟与麦克风会议录音实测记录。

### 按需评估的能力

- [ ] **M5.10（按需评估）**：**Windows USB 设备直通可行性评估** — 上游 `crates/reims-ctl/src/usb.rs` 当前仅枚举 Linux sysfs，Windows 需依赖 WinUSB / UsbDk 驱动替换，复杂度与风险较高；仅在核心体验稳定后评估作为可选高级功能（用于 iPhone 真机调试 / 硬件密钥）。
- [ ] **M5.11（按需评估）**：**QMP 实时缩略图与自动化脚本接口** — 复用现有 QMP 通道补齐 VM 画面缩略图预览与 CLI 自动化操作。

**DoD（v0.2.2 验收标准）**：
- 在真实 Windows 宿主上，使用 `reims-go` 启动 macOS 可完成：**新建/恢复阶段即可外部预设中文语言（`prev-lang:kbd`）、热切沉浸全屏/无黑边缩放、清晰 HiDPI 显示、图文双向剪贴板、零双份占用的挂载式共享目录、托盘后台常驻不掉线**，且持续高负载开发（编译/浏览器/多任务）稳定无明显卡顿或意外断连。

---

## 后续执行顺序：按用户任务验收

上面的 M5.x 是实现索引，不代表执行顺序，也不构成持续增加功能的承诺。后续迭代按下面的用户任务排序；同一任务优先修复和验证已有能力，只有现有路径确实无法完成任务时才新增功能。P0 表示任务优先级，不表示全部塞进同一个版本；每轮只选择能够完整验收的范围。

### U1（P0）：第一次使用就能装到桌面，失败也知道怎么处理

**用户故事**：我只按向导操作，不需要理解 WHPX、Vulkan、OpenCore 或 QEMU 参数，就能得到可用的 macOS 桌面；下载中断、磁盘不足或提权取消时，可以安全重试。

**实现范围**：

1. 先完成 M4 的发布闭环：实跑运行时 CI；确保公开资产的 manifest、补丁和源码包一致；冒烟报告记录最终资产完整 SHA-256，发布后替换资产必须退回 `alpha` 重新验收。
2. 用公开应用和运行时，在声明支持的 Windows / GPU / macOS 组合上跑「干净用户目录 → 体检 → 下载/导入 → 创建 → 安装 → 退出恢复模式」完整流程，而不是只跑 `doctor` 和单元测试。
3. 针对用户真实会遇到的中断做故障注入：暂停/断网后续传、磁盘不足、UAC 取消、运行时损坏、安装进程退出。界面说明发生了什么、数据是否保留以及下一步怎么做。

**验收证据**：每个受支持组合都有版本、耗时、结果和日志记录；失败后可以重试或安全清理，不留下无法解释的半配置 VM；公开文档描述与用户实际下载的稳定资产一致。

**不扩大范围**：不为了增加“支持数量”贸然承诺未测试的 GPU、Windows 或 macOS 版本，也不把高级参数暴露给首次使用者。

### U2（P0）：一天开发工作不被显示、输入和宿客协作打断

**用户故事**：我在 macOS 里使用 IDE、浏览器和构建工具，同时与 Windows 交换文字、图片和文件；全屏、HiDPI、快捷键、声音和共享目录应当稳定，不需要反复重连或调整底层参数。

**实现范围**：

1. 集中验收 M5.1–M5.5 和 M5.9 的已有实现；上游图形 PR 只有在能改善可测的全屏、缩放、帧率、首帧延迟或稳定性时才进入新运行时。
2. 在真实宿主完成一个完整工作日（8 小时）的编译、浏览器、多任务、图文剪贴板和共享目录混合负载，并覆盖窗口尺寸/DPI 变化、宿主睡眠唤醒、Guest Tools 重连和音频/麦克风场景。
3. 资源条和诊断信息用于解释卡顿、内存压力、磁盘压力和断连，不继续增加没有明确排障用途的指标。

**验收证据**：记录宿主硬件、运行时和 macOS 版本，以及卡顿、断连、延迟和恢复结果；未通过的组合明确限制或降级，不把“有开关”写成“体验已完成”。

**不扩大范围**：现有剪贴板和 WebDAV 能完成任务时，不另做一套拖放协议、共享文件系统或无缝窗口模式。

### U3（P0）：升级系统和调整环境之前，用户可以反悔

**用户故事**：在 macOS OTA、开发环境大改或磁盘整理之前，我能留下一个有名字的恢复点；改坏后可以回到之前状态，操作中断也不会弄坏原盘。

**实现范围**：

1. 将 M5.7 的**停机快照与一键回滚**作为本任务的核心新增能力：名称、说明、创建时间、历史列表、删除和带确认的回滚；不要求运行中内存热快照。
2. 校验可用空间、VM 停机状态和 CoW backing file 链；创建、删除、回滚及磁盘 compact/resize 都要考虑进程中断和空间不足，禁止误删仍被派生盘依赖的基盘。
3. 明确“快照不是备份”。先验证数据目录的离线备份与恢复说明；只有用户确实需要跨机器迁移或自动保留策略时，才评估独立导出格式和调度功能。

**验收证据**：真实执行“创建恢复点 → 修改/升级系统 → 回滚 → 启动并核对应用与文件”；对创建和回滚过程做中断测试，原盘与可用恢复点均不受损。

**不扩大范围**：在显存和设备状态序列化未经上游验证前，不做运行中内存快照、快照树花哨可视化或 instant clone 承诺。

### U4（P1）：Windows 与 macOS 开发工具可以直接接起来

**用户故事**：我在 Windows 编辑代码，在 macOS 构建和签名，再从 Windows 浏览器或 IDE 访问客体服务；常用连接可以保存，重启 VM 后仍可使用。

**实现范围**：

1. 围绕一条完整链路实现 M5.8：多 TCP 端口转发、端口冲突检测、SSH 终端与 SSH config、VS Code / Cursor Remote-SSH，以及明确开关和一键清除的宿主代理配置。
2. 复用已经验收的剪贴板、文件投递和共享目录，把连接入口放在用户执行任务的页面，而不是再增加一个堆满网络参数的“高级中心”。
3. 默认仅绑定需要的宿主地址，清楚展示暴露端口和代理状态；CLI 只补这条工作流需要的命令，不追求完整封装所有 QMP 能力。

**验收证据**：不手写 `--extra-args` 或网络命令，完成「Windows 编辑 → macOS 构建 → Windows 浏览器预览 → 取回日志/产物」，并在 VM 重启后验证连接恢复。

**不扩大范围**：不为对标通用虚拟机而引入桥接网络、虚拟交换机等子系统；SLIRP 无法覆盖具体任务时再重新评估。

### U5（按需候选）：只有明确场景和验证路径，才进入版本计划

- **iPhone 真机调试 / 硬件密钥**：先确认目标用户和现有替代办法，再评估 M5.10 的 Windows USB 原型、驱动签名与恢复风险；不直接扩展成全量 USB 直通。
- **自动化脚本接口**：先有一个会反复执行的真实流程，例如每日创建干净测试机、运行测试并回收，再设计最小 CLI/API；不为“自动化能力完整”封装全部上游命令。
- **独立备份、迁移和保留策略**：先证明离线备份说明不够，再确定格式、兼容与恢复验收；不能只实现“导出”而没有“恢复”测试。
- **拖放、无缝窗口、更多客户机系统、企业管理**：暂不排期。只有现有方案被真实任务证明不足，且收益高于维护成本时才重新讨论。

### 新功能进入迭代前的统一门槛

1. 写明用户故事、受阻步骤、当前替代办法和不做的后果。
2. 优先复用现有 GUI、CLI、Guest Tools 与上游能力，说明为什么不能只靠文档或默认配置解决。
3. 同时设计校验、失败恢复、隐私与安全边界；涉及磁盘和身份配置的操作必须可回退或可重建。
4. 写明真实用户任务 DoD、测试矩阵和证据形式；只有单元测试的功能保持“已实现”，不得写成“已验收”。
5. 发布时核对用户实际获得的稳定资产和文档。P0 任务未通过时，不用新增 P1 功能代替修复。

---

## 不做的事

- **不为功能列表更好看而做功能**：不盲目扩张企业管理、多平台、多客户机或全量 QMP/API 封装；所有新增能力先经过上面的用户任务与验收门槛。
- **不维护长期 fork**：对上游的改动只走补丁队列，目标是清零（见 `portable-runtime-spec.md` 第 5 节）。
- **不跟踪上游最新 commit**：用户只拿到冒烟过的 `stable`。
- **暂不做 TAP / Wi-Fi MacNAT 虚拟网卡驱动安装器**：维护与签名风险高，优先服务好 SLIRP + 多端口转发 + Guest Tools 共享目录。
- **暂不强推运行中内存热快照（`savevm`）**：在未验证 `reims-vgpu` 显存与设备状态序列化前，以可靠的停机快照与 CoW 派生为准。
- **暂不兼容已淘汰的 `apple-gfx` 旧图形栈**，暂不实现 `vphone` 等其他 `Engine`（接口位置保留）。
