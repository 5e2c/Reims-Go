# 开发路线图与里程碑（Roadmap）

> 原则：先打通“最小可用闭环”（本地打包便携运行时 → Go 核心驱动 → Wails GUI），再扩展自动化与 CI 自动发版。每个里程碑均有明确的可验证验收标准（DoD）。

```mermaid
flowchart LR
    M0["M0 便携包与环境验证\n（2–3 天）"] --> M1["M1 Go 核心层与 CLI\n（1 周）"]
    M1 --> M2["M2 Wails 桌面 GUI MVP\n（1–2 周）"]
    M2 --> M3["M3 硬件调优与 CoW/QMP\n（1–2 周）"]
    M3 --> M4["M4 CI 自动构建与发版\n（v0.2.1）"]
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
- [x] **M1.5**：`cmd/reims-go` — 提供 `doctor`、`runtime available/fetch/install/list/use`、`installer list/download/cached/delete`、`vm list/create/set/start/stop/eject/type`、`version` 子命令，支持 `--lang zh-CN|en-US` 与中英双语输出。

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
- [x] **M2.4**：打包为单文件 `reims-go.exe`（~13.3 MB）与命令行版 `reims-go-cli.exe`（~11.5 MB）。无代码签名，冷启动时间待量化实测。
- [x] **M2.5**：**设置面板（对齐 macOS）** — 按 [`shell-design.md`](shell-design.md) 类别分页；VM 运行中可改并标出生效时机；保存前在 Go 侧校验提交内存与 ICD，写入仅走 `reims-ctl set`。
- [x] **M2.6**：**待生效修改** — 详情页列出「已保存、下次启动才生效」的修改并提供「重启以应用」按钮。
- [x] **M2.7**：**主窗口结构** — 侧边栏 + 详情 + 工具栏，分步新建助手并在最后一步预览完整 `reims-ctl` 命令。

**DoD**：
- 双击 `reims-go.exe` 即可走完「体检 → 导入运行时 → GUI 断点续传下载离线安装包 → 创建/启动 VM → 离线装完并退出恢复模式」全流程，无需打开命令行。
- VM 运行中修改 CPU / 内存 / 显示器数量并保存，重启后 `reims-ctl show` 显示新值；非法输入（如内存超过宿主可用提交内存、ICD 文件不存在）在保存前被拦下。
- **可测量的时间目标**：从首次双击到出现 macOS 安装界面 ≤ 10 分钟（不计入开启 WHPX 重启、运行时下载与 Apple 安装包下载）。macOS 离线安装第二阶段耗时受宿主磁盘与 `kernel-irqchip` 影响，继续实测记录。

---

## M3（v0.3）：硬件自动调优、宿客互通与开发者进阶能力

**目标**：拉平并超越社区 Windows 管理器体验，补齐宿客互通、安全边界与工程化能力。

- [x] **M3.1**：**三层大小核防超售绑核与 WHPX 兼容自愈** — 识别三层混合架构（P + E + LP-E，如 Intel Core Ultra 200 无超线程 CPU），`vCPU < P 核逻辑线程数` 时绑 P 核，超出时自动改绑 `P + E`（仅排除慢速 LP-E 核）避免自旋锁超售卡顿；自动探测 Win11 `hr=0x80370302` 嵌套虚拟化属性并预置/补丁化处理；新建 VM 默认 `NVMe` 控制器。
- [x] **M3.2**：**安全 AF_UNIX QMP 通道与键入** — Win10 冷重启辅助 QMP 通道已迁至 Windows `AF_UNIX` 套接字（杜绝 SLIRP 下 `10.0.2.2:<port>` 宿主机逃逸风险，自动清理旧 TCP 参数）；已基于 `reims-ctl` 的 `qmp.sock` 实现 QMP 键盘一键键入。后续按需补齐优雅关机增强与 QMP 截屏。
- [x] **M3.3（v0.3 核心）**：**安全鉴权 Guest Tools（双向剪贴板 + 共享目录）** — 内置仅监听 `127.0.0.1` 的纯 Go HTTP 宿客桥接（每台 VM 独立 256-bit 随机 Bearer Token + 严格共享目录路径隔离），通过纯 Go HFS+ 辅助盘 `REIMSTOOLS` 一键安装免 Xcode/Python 的 macOS LaunchAgent，支持双向 UTF-8 剪贴板与 `~/Desktop/ReimsShare` ↔ `<DataRoot>/shared/<vm>` 双向文件同步。**（macOS 桌面端真机联调待验证）**
- [x] **M3.4（v0.3 后续）**：**退出恢复模式自动升级 `NVMe` + 存储/内存性能诊断** — 对旧 `AHCI` VM 在退出恢复模式时自动切至 `NVMe`，并在 VM 主页提供一键升级按钮；自动检测外置 USB/网络盘（`GetDriveTypeW` + `IOCTL_STORAGE_QUERY_PROPERTY` `BusTypeUsb`）与高内存负载（≥ 85%）并展示可操作提示。
- [x] **M3.5（v0.3 后续）**：**一键导出脱敏排障日志包（`.zip`）** — 收集体检报告、运行时清单、VM 配置、自动脱敏（序列号/MAC/SMC OSK/Bearer Token）的 QEMU、串口与应用日志，一键导出到 `<DataRoot>/reports/` 并定位目录（已通过单测验证零敏感信息泄漏）。
- [x] **M3.6（v0.3 后续）**：**磁盘导入增强（VMDK / RAW 自动转 qcow2）** — 复用便携运行时内置 `qemu-img convert`，新建向导支持直接选择 `.vmdk` / `.raw` 并自动转为 `.qcow2` 导入。**（真机大容量 VMDK 转换待验证）**
- [x] **M3.7（v0.4 差异化王牌）**：**Golden Image 与 CoW 秒级派生** — 已停止的已装系统 VM 支持在「更多」里通过 `qemu-img create -f qcow2 -b <golden> -F qcow2` + `reims-ctl create --disk --disk-mode in-place` 秒级派生独立身份副本，原盘只读不改。**（真机 CoW 派生启动待验证）**

**DoD**：
- 三层大小核防超售绑核、`AF_UNIX` QMP、Guest Tools 剪贴板与共享目录、CoW 派生在真实宿主均有实测通过记录。

---

## M4（v0.4）：上游性能/窗口跟进与 CI 自动发布

**目标**：自动化跟进上游 Windows 性能与窗口体验改进，建立 `alpha` → `stable` 冒烟发布闭环。

- [ ] **M4.1**：**上游窗口与性能 PR 跟进（运行时升级，持续跟踪）** — 已建立跟踪清单 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md)，跟踪上游 [`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) 关键 Windows PR（`#153`、`#152`、`#107`、`#123`、`#172` 与 Win→Command）合入后由 `build-runtime.yml` 的每日构建自动产出 `alpha` 运行时。
- [x] **M4.2**：编写 GitHub Actions workflow（[ci.yml](../.github/workflows/ci.yml) + [build-runtime.yml](../.github/workflows/build-runtime.yml)）：CI 自动先构建前端再跑 `go test` / `go vet` 并编译 CLI 与 GUI；运行时构建 workflow 每天从上游最新 commit 自动构建（2026-11-28 起；已发布过的 commit 跳过），在 `windows-latest` 上通过 MSYS2 CLANG64 拉取 `vendor/qemu`、按 `patches/series.txt` 应用补丁（已被上游合并的跳过并开 issue 提醒，冲突就停止）、调用上游 `scripts/install-ctl.sh --yes`、执行 `scripts/pack-runtime.ps1`，经 `scripts/check-runtime-alpha.ps1` 准入检查后发布 `alpha` 预发布包与对应源码包，并只保留最近 7 个 alpha。**（GitHub Actions 运行时编译待首次手动触发实跑验证）**
- [x] **M4.3**：**`alpha` → `stable` 冒烟脚本** — 已编写 [scripts/smoke-runtime.ps1](../scripts/smoke-runtime.ps1)，支持校验 SHA-256、在干净隔离目录（无 MSYS2 PATH）解压并跑 `reims-ctl doctor` / `list --json` 与合规文件核查，产出供人工评审的 Markdown 冒烟报告。
- [x] **M4.4**：**客户端自动发布与在线更新检查** — 已新增 [.github/workflows/release.yml](../.github/workflows/release.yml)（打 `v*` tag 自动跑测、构建 `reims-go-<tag>-windows-amd64.exe` / `reims-go-cli-<tag>-windows-amd64.exe` + `SHA256SUMS.txt` 并发布 GitHub Release）；客户端与 CLI 接入 `internal/version` 版本号与稳定版在线更新检查（`HostView` 一键检查/跳转下载，运行时支持多版本回滚切换）；合规文件（`NOTICE.md`、`LICENSE`、运行时源码包与 `MSYS2-PACKAGES.txt`）已随构建脚本落盘。
- [ ] **M4.5**：**补丁上游化（人工提交 PR）** — 已在 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md) 整理好 3 个 QEMU WHPX 补丁的根因、复现步骤与实测证据，待人工向上游提 PR 并合入后从 `patches/` 队列清零。

**DoD**：
- 触发一次 tag/手动 workflow 即可产出完整的 `alpha`（App + Runtime + SHA256 + 源码包）；冒烟通过并经人确认后升为 `stable`；在干净目录下载 `stable` 后，按 M2 的时间目标跑通。

---

## M5（v0.2.2+）：macOS 日常主力体验与性能优化

**目标**：让 macOS 虚拟机真正脱离「仅供测试与点亮」，在图形/磁盘性能、窗口与键鼠直觉、宿客无缝协作和长期运维安全性上达到可作为日常主力/开发机使用的水准。

### P0 — `v0.2.2` 优先优化方向（决定“能不能当主力用”）

- [ ] **M5.1（P0 / 上游运行时联动）**：**沉浸全屏、无黑边缩放与 GPU 性能升级**
  - 本仓已完成：VM 详情页与设置页/新建向导补齐「无边框全屏启动」一键开关（走 `reims-ctl set --borderless`，支持运行中变更进入待生效列表）与 `Ctrl+Alt+Enter` / `Ctrl+Alt+G` 热切快捷键提示条；
  - 待上游跟进：待 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md) 中上游 `reims-vgpu` PR 合入后由 `build-runtime.yml` 产出新 `alpha`，冒烟后升为 `stable`：`#123`（`Ctrl+Alt+Enter` 运行中热切全屏）、`#172`（Windows 拖动窗口动态贴合、消除黑边）、`#152`（原生 Windows Vulkan 后端）、`#153`（NVIDIA MAILBOX/FIFO 首帧优化）、`#107`（采样纹理回读就地消费）。
- [ ] **M5.2（P0 / 本仓 + 上游）**：**HiDPI 智能推荐与 Mac 键位习惯适配**
  - 本仓已完成：`internal/host` 新增原生 Windows 物理显示器与 DPI 缩放探测（`EnumDisplayMonitors` + `EnumDisplaySettingsW` + `GetDpiForMonitor`），按主屏分辨率与 DPI 缩放自动推荐 1× / 2× HiDPI 预设（2K/2.5K/4K/16:10），并在宿主页、新建向导第 4 步与设置页展示智能推荐与多屏引导；设置页键盘分类补齐 Mac 键位提示；
  - 待验证：自由指针模式下 `Win` 键映射 macOS `Command`（优先随上游 PR 落地，避免维护私有分叉）。
- [x] **M5.3（P0 / 本仓）**：**Guest Tools 2.0（图片剪贴板 + 真挂载式共享目录）**
  - 剪贴板 2.0：Windows 端支持原生 `"PNG"` 与 32-bit `CF_DIB` 双向图片剪贴板编解码（纯 Go，零外部依赖），服务端基于 `GetClipboardSequenceNumber()` 实现低延迟长轮询事件唤醒（`?since=&wait=&accept=image`），Guest POSIX 脚本使用 macOS 原生 `osascript` + `sips` 实现零 Xcode/Python 的文本 + PNG 截图双向剪贴板；
  - 共享目录 2.0：在 `reims-go` 内置仅监听 `127.0.0.1`、带 per-VM 256-bit Basic/Bearer Token 鉴权与严格目录防穿越的纯 Go **WebDAV 服务**（`/dav/<vm>/`），Guest 侧优先 `mount_webdav` 实时零双份挂载到 `~/Desktop/ReimsShare` 并在不可用时自动回退同步模式；
  - UI 升级：主界面实时显示 Guest Tools 连接状态、`WebDAV 挂载` / `文件同步` 模式徽章、旧版工具升级提示与「投递文件到 macOS」快捷入口。**（macOS 桌面端真机 WebDAV 挂载与图片剪贴板联调待验证）**
- [x] **M5.4（P0 / 本仓）**：**防休眠守护、系统托盘驻留与资源状态条**
  - 防休眠守护：Guest Tools 2.0 支持由宿主机 UI 一键实时开关 `caffeinate -dims`（免 sudo，通过 `/v1/config` 实时下发），并在 `REIMSTOOLS` 附带可选 `Apply-Prevent-Sleep-pmset.command`；
  - Windows 系统托盘驻留：新增纯 Go Win32 `internal/tray`（`Shell_NotifyIconW` + 动态中英文右键菜单，含 VM 状态/快捷启停/打开共享目录/显示窗口/退出），默认关闭主窗口最小化到托盘（可在宿主页开关），保障后台 Guest Tools 桥接不断线；
  - VM 实时资源条：新增 `internal/host` 进程 CPU%/内存采样与纯 Go `.qcow2` 实际占用 vs 逻辑容量解析，在 VM 详情页每 3 秒轻量展示 QEMU CPU、宿主机内存、磁盘占比与运行时长。

- [x] **M5.5（P0 / 本仓 + 上游化）**：**系统外预设 macOS 系统语言（`prev-lang:kbd`）**
  - 根因：`reims-util@7867384`（`src/opencore/config.rs:216-228`）在生成 `opencore.qcow2` 时将 `NVRAM > Add/Delete > prev-lang:kbd` 硬编码为 `en-US:0`，导致每次进入恢复模式、设置助理和登录界面均强制回退为英文。
  - 本仓已实现：新增纯 Go `internal/opencore`（直读/原地改写 `opencore.qcow2` / `opencore.img` 的 GPT+FAT32 `EFI/OC/config.plist` 中 `NVRAM > Add/Delete > prev-lang:kbd`，必要时自动回退 `qemu-img` 原子转换）；新建向导、VM 设置「通用」页、VM 详情页与 CLI（`--guest-lang`）均已支持预设（默认跟随界面语言，如 `zh-Hans:0` / `zh-Hans:252` / `zh-Hant:0` / `en-US:0` / `ja-JP:0` / `ko-KR:0`），偏好持久化到 `.reims-go-guest-lang` 并在 `update-opencore`、显卡切换、CoW 克隆与 `StartVM` 前自动重放（`zh-Hans:0` vs `zh-Hans:252` 在 Tahoe Recovery 下的真机键盘布局表现**待验证**）。
  - 长期上游化：向 `reims-util` / `reims-ctl` 提议支持 `opencore --lang` 并在 `update-opencore` 重建时保留原有 `prev-lang:kbd`（登记在 [`docs/upstream-pr-prep.md`](upstream-pr-prep.md)）。

### P1 — `v0.2.3+` 高频开发提效与长期运维

- [x] **M5.6（P1 / 本仓）**：**磁盘 I/O 进阶调优与空间生命周期管理**
  - 已实现：封装 `qemu-img resize` 停机扩容（支持 `+32G`/`+64G`/`+128G`/`256G` 等增量与绝对目标，防误缩容，完成后自动生成不依赖盘符序号的 macOS `diskutil repairDisk` + `apfs resizeContainer` 一键扩展命令）；封装停机「回收未用空间」（校验非 CoW overlay 与剩余空间后重写稀疏 `.qcow2` 并通过 `qemu-img check` 完整性校验再原子替换）；补齐 `NVMe` / `VirtIO-blk` / `SATA` 控制器说明并接入设置页「存储与网络」与 CLI（`vm resize` / `vm compact`）；
  - 待验证：已装 macOS 26 真机下 `nvme` vs `virtio-blk` 实际编译/读写基准对比。
- [ ] **M5.7（P1 / 本仓）**：**可视化停机快照与一键回滚**
  - 基于 M3.7 已落地的 CoW / Golden Image 基础设施，提供命名停机检查点（如「升级 macOS 26.8 前」）、历史列表与一键回滚，确保日常环境改坏或 OTA 失败可秒级恢复。
- [ ] **M5.8（P1 / 本仓）**：**多端口转发与开发者工作流直连**
  - 网络设置页支持自定义多条宿客 TCP 端口转发（如 `3000→3000`、`8080→8080`，安全合并至 `--extra-args` 或跟进上游多 `hostfwd`）；
  - 详情页提供「打开 SSH 终端」、一键写入 `~/.ssh/config`（`Host reims-<vm>`）与 VS Code / Cursor Remote-SSH 直连入口；
  - Guest Tools 提供可选「宿主机代理快捷配置」（经 `10.0.2.2:<port>` 显式开启/一键清除，方便 Homebrew / Xcode / npm 下载）。
- [x] **M5.9（P1 / 本仓 + 上游验证）**：**音频延迟与麦克风链路打磨**
  - 已实现：`internal/host` 接入原生 Win32 `winmm.dll`（`waveOutGetNumDevs` / `waveInGetNumDevs` + 设备名枚举，与上游 `reims-ctl` `sound_devices()` 探测一致）；修复 `ParseShow` 在指定显式 `--audio-backend`（如 `dsound`/`none`）时误判音频关闭的 Bug；设置页「输入与音频」与 CLI（`vm set --audio-backend`）支持切换音频后端（`自动(dsound)` / `DirectSound` / `静音设备`），实时展示宿主播放与录音设备状态（无输出/无麦克风时明确提示上游 `reims-ctl` 路由到 `none` 的行为）及 48 kHz / P-Core / 麦克风权限排查指引；
  - 待验证：真实 macOS 桌面下 DirectSound 播放延迟与麦克风会议录音实测记录。

### P2 — 按需进阶（低优先级 / 严控复杂度）

- [ ] **M5.10（P2 / 可选高级能力）**：**Windows USB 设备直通可行性评估** — 上游 `crates/reims-ctl/src/usb.rs` 当前仅枚举 Linux sysfs，Windows 需依赖 WinUSB / UsbDk 驱动替换，复杂度与风险较高；仅在核心体验稳定后评估作为可选高级功能（用于 iPhone 真机调试 / 硬件密钥）。
- [ ] **M5.11（P2 / 本仓）**：**QMP 实时缩略图与自动化脚本接口** — 复用现有 QMP 通道补齐 VM 画面缩略图预览与 CLI 自动化操作。

**DoD（v0.2.2 验收标准）**：
- 在真实 Windows 宿主上，使用 `reims-go` 启动 macOS 可完成：**新建/恢复阶段即可外部预设中文语言（`prev-lang:kbd`）、热切沉浸全屏/无黑边缩放、清晰 HiDPI 显示、图文双向剪贴板、零双份占用的挂载式共享目录、托盘后台常驻不掉线**，且持续高负载开发（编译/浏览器/多任务）稳定无明显卡顿或意外断连。

---

## 不做的事

- **不维护长期 fork**：对上游的改动只走补丁队列，目标是清零（见 `portable-runtime-spec.md` 第 5 节）。
- **不跟踪上游最新 commit**：用户只拿到冒烟过的 `stable`。
- **暂不做 TAP / Wi-Fi MacNAT 虚拟网卡驱动安装器**：维护与签名风险高，优先服务好 SLIRP + 多端口转发 + Guest Tools 共享目录。
- **暂不强推运行中内存热快照（`savevm`）**：在未验证 `reims-vgpu` 显存与设备状态序列化前，以可靠的停机快照与 CoW 派生为准。
- **暂不兼容已淘汰的 `apple-gfx` 旧图形栈**，暂不实现 `vphone` 等其他 `Engine`（接口位置保留）。
