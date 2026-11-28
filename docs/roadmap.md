# 开发路线图与里程碑（Roadmap）

> 原则：先打通“最小可用闭环”（本地打包便携运行时 → Go 核心驱动 → Wails GUI），再扩展自动化与 CI 自动发版。每个里程碑均有明确的可验证验收标准（DoD）。

```mermaid
flowchart LR
    M0["M0 便携包与环境验证\n（2–3 天）"] --> M1["M1 Go 核心层与 CLI\n（1 周）"]
    M1 --> M2["M2 Wails 桌面 GUI MVP\n（1–2 周）"]
    M2 --> M3["M3 硬件调优与 CoW/QMP\n（1–2 周）"]
    M3 --> M4["M4 CI 自动构建与发版\n（1 周）"]
```

---

## M0：便携运行时打包与纯净验证

**目标**：把本机已验证可用的 `reims-vgpu` 产出一份标准、可复现、可校验的便携运行时压缩包，并在纯净目录中验证完整建机/启动闭环。

- [ ] **M0.0**：把 Win10 补丁的来龙去脉记清楚：在 `vendor/qemu` 里 `git diff` 与 `patches/qemu-whpx-win10-compat.patch` 比对一致；用一份**不带补丁**的上游构建在本机启动一次 VM，记下失败现象（作为补丁必要性的证据，也是向上游提 PR 的材料）。
- [ ] **M0.1**：编写 `scripts/pack-runtime.ps1`，从本地 `reims-vgpu` 安装产物打包 `reims-runtime-win-x64-<commit>.tar.zst`、`manifest.json`（含 SHA256、`vendor/qemu` commit、补丁清单与哈希）、`patches/`、`NOTICE.md` 与 `licenses/`，实测压缩体积，并列出包内 MSYS2 DLL 对应的包名与许可证。
- [ ] **M0.2**：在 `D:\Build\Temp\` 纯净路径中解压该包，验证在不依赖 MSYS2 / Rust / 源码仓库的条件下，可正常 `list --json`、`doctor`（9/9 运行时项通过）并拉起现有 `m0` 虚拟机进入 macOS 桌面。
- [ ] **M0.3**：在本地初始化 `go.mod` 与 Wails 工具链检查（确认 `wails doctor` 通过）。

**DoD**：
- 存在可重复生成的便携运行时包及其 SHA256 清单；
- 脱离 MSYS2 后实测可成功引导 macOS Tahoe 桌面，且 C 盘无新增 reims 文件。

---

## M1：Go 核心层与 CLI（`reims-go` 无界面闭环）

**目标**：先用纯 Go 打通所有底层能力与单元测试，确保 CLI 单独就能跑完整个生命周期。

- [ ] **M1.1**：`internal/config` + `internal/i18n` — 实现配置持久化（`locale: zh-CN | en-US`、`data_root`）与双语消息字典；`internal/host` 实现 Windows 原生体检（`*_windows.go`：含 WHPX、**物理内存与可用提交内存 `FreeVirtualMemory` 安全档位推荐**、Vulkan ICD、P/E 核拓扑）与非 Windows 桩（`*_other.go`，确保 macOS 开发环境可直接 `go test ./...`）。
- [x] **M1.2**：`internal/runtime` — 实现便携运行时导入（本地 `.tar.zst` 与 HTTP 下载）、SHA256 校验、原子解压、版本切换与子进程环境变量构造（`XDG_*` + `REIMS_CTL_QEMU`）。
  - 2026-11-28：补上在线安装，运行时从本仓库的 GitHub Release 下载（`runtime-<commit>` tag，候选版和稳定版两个通道），支持续传，并对照 `SHA256SUMS.txt` 校验。CLI 用 `reims-go runtime available` 和 `reims-go runtime fetch [commit]`；界面在宿主页和首次启动页。细节见 `portable-runtime-spec.md` 第 4 节。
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
- [ ] **M1.4**：`internal/driver/reims` — 封装 `reims-ctl` 的 `list --json`、`show`、`create`、`start`、`stop`、`set`、`eject`、`delete`、`logs`、`downloads`，带 Fake CLI 单元测试。
- [ ] **M1.5**：`cmd/reims-go` — 提供 `doctor`、`runtime install/list/use`、`installer list/download/delete`、`vm list/create/start/stop/eject/logs` 子命令，支持 `--lang zh|en` 与中英双语输出。

**DoD**：
- 在一个从未 dot-source `reims-env.ps1` 的全新 PowerShell 中，仅运行 `reims-go` CLI 即可完成体检、导入运行时、断点续传下载离线包、启动/查看 VM；
- `go test ./...` 全通过。

---

## M2：Wails 桌面 GUI MVP（一站式开箱体验）

**目标**：做成真正给普通开发者/自己点几下就能用的轻量桌面应用。

- [ ] **M2.1**：**首次启动向导（中英双语实时切换）** — 自动识别系统语言（支持顶部一键切换 `中文 / English`）；展示环境体检卡片（WHPX、**提交内存与推荐 RAM**、显卡、磁盘）；WHPX 未开时提供「一键提权启用并重启」按钮；引导选择非 C 盘数据目录并一键安装/导入便携运行时。
  - 2026-11-28 已完成一部分。首次启动先选数据目录：推荐有空间的非系统盘，USB 外置盘排在最后并标出风险，也可以手填路径；选好后进入运行时在线安装，这一步可以跳过。已有安装会被直接沿用，不再询问。选择结果记在 `%APPDATA%\reims-go\location.json`（只有这一个小文件放在数据目录之外）。环境体检卡片和一键启用 WHPX 还没并进这个流程。
  - 2026-11-28（v0.2）：选好目录后的那一步加了环境检查，包括 WHPX（未启用时可以一键启用，会弹 UAC）、Vulkan 显卡、内存（按 Windows 可分配内存推荐大小），之后再在线安装运行时。
- [x] **M2.2**：**离线安装包下载管理器（核心体验）** — 调用 `reims-util --json` 展示可选 macOS Tahoe 精确版本，在 GUI 内直接触发宿主机直连下载、实时显示进度条 / 速率 / 已下体积 / 自动重试状态、支持「暂停/取消」与「断点续传」，并可视化管理 `<DataRoot>\data\reims-ctl\installers` 缓存。
  - 2026-11-28（v0.2）：侧边栏新增「安装包」页。上半部分是已下载的安装包：可以继续未下载完的、删除（两步确认，删除走 `reims-ctl downloads delete`）。下半部分是 Apple 提供的版本：下载、进度、暂停。下载前检查剩余空间（按安装包大小加 10% 计，因为一开始就会占满整个镜像的空间）。速率显示在进度的悬停提示里。暂停后再次下载会接着下。
- [ ] **M2.3**：**VM 主面板与创建/装机引导（贴合简体中文 / 英文 macOS 界面术语）** — 实例列表、实时状态、一键启停与串口/图形日志抽屉；新建默认推荐复用本地离线包（附 `--network false`，启动前校验提交内存），装机侧边栏展示离线安装 3 步引导（抹盘 APFS → `sh /Volumes/Installer/install-macos.sh` → 一键 **弹出安装盘并恢复网络**）。
  - 2026-11-28（v0.2）：新建助手默认改为「离线安装包（推荐）」，执行 `reims-ctl create --macos <版本> --offline --network false`。版本列表来自 Apple，已下载的会标出来。这样建的 VM，装机引导改为三步：抹盘、在终端运行 `sh /Volumes/Installer/install-macos.sh`（命令可以一键复制）、点「完成安装」（弹出安装盘并打开网络，下次启动生效）。
  - 可分配内存检查：体检会读取 Windows 的可分配内存（commit）上限和当前剩余。新建和修改设置时超过上限的会被拦下；启动前如果「内存 + 1 GB」超过当前剩余，就拒绝启动，并说明原因和推荐的大小。新建助手、设置面板、首次启动页都会显示推荐值。M1.1 和 M2.5 里要求的提交内存检查也是这一项。
- [ ] **M2.4**：打包为单文件 `reims-go.exe`（验证体积与冷启动速度）。
  - 2026-11-28：`wails build -trimpath` 产出 12.7 MB 的单文件，命令行版 7.7 MB，作为 [v0.1.0](https://github.com/Nwflower/reims-go/releases/tag/v0.1.0) 发布。没有代码签名，首次运行会被 SmartScreen 拦截一次。冷启动时间还没测。
- [ ] **M2.5**：**设置面板（对齐 macOS）** — 按 [`shell-design.md`](shell-design.md) 第 3 节的类别分页（平台、引导、CPU、内存、存储、网络、图形与显示器、音频、键盘与指针、串口与日志、高级）；VM 运行中也能打开、能改，每个字段标出生效时机；保存前先在 Go 里校验（含提交内存与 ICD 检查），再调用 `reims-ctl set` 写入；平台类字段只读且脱敏。
- [ ] **M2.6**：**待生效修改** — 详情页列出「已保存、下次启动才生效」的修改（例如 `cpus 8→12`），提供「重启以应用」按钮；状态模型按 `shell-design.md` 第 4 节实现。
- [ ] **M2.7**：**主窗口结构** — 侧边栏 + 详情 + 工具栏，新建用分步助手，最后一步显示将执行的 `reims-ctl create` 命令（`shell-design.md` 第 5 节）。

**DoD**：
- 双击 `reims-go.exe` 即可走完「体检 → 导入运行时 → GUI 断点续传下载离线安装包 → 创建/启动 VM → 离线装完并弹出安装盘」全流程，无需打开命令行。
- VM 运行中修改 CPU / 内存 / 显示器数量并保存，重启后 `reims-ctl show` 显示新值；非法输入（如内存超过宿主可用提交内存、ICD 文件不存在）在保存前被拦下。
- **可测量的时间目标**：从首次双击到出现 macOS 安装界面 ≤ 10 分钟。不计入：开启 WHPX 后的重启、运行时下载、从 Apple 下载离线安装包。macOS 离线安装本身的耗时单独实测记录（**待验证**），不作为 DoD。

---

## M3：硬件自动调优与开发者进阶能力

**目标**：补齐现有社区 GUI 的空白，对接 `macos-vm-lab` 的工程化需求。

- [ ] **M3.1**：**P-Core 自动绑核与 Win10 `kernel-irqchip=on` 验证** — 启动 VM 后自动定位对应 `qemu-system-x86_64.exe` PID 并应用 P-Core 亲和性掩码，界面显示当前绑核状态；实测 Win10 下强制开启 `kernel-irqchip=on` 的稳定性与 I/O CPU 收益（稳定则优先向上游提 PR）。
- [ ] **M3.2**：**独立 AF_UNIX QMP 与优雅关机** — 通过 `--extra-args` 接入独立 Windows `AF_UNIX` 套接字（严禁使用 `tcp:127.0.0.1:<port>`，避免 SLIRP 下客机经 `10.0.2.2:<port>` 访问无鉴权 QMP 逃逸；也不抢占 `reims-ctl` 自带的 `qmp.sock`），实现运行态监控、优雅关机与截屏。
- [ ] **M3.3**：**Golden Image 与 CoW 秒级派生** — 支持将已装好系统的 VM 标记为模板，用 `qemu-img` 秒级派生临时测试实例，销毁后模板哈希不变。
- [ ] **M3.4**：**一键打包排障日志** — 收集体检报告、QEMU/串口日志（自动脱敏序列号/MAC/OSK），一键导出 `.zip`。

**DoD**：
- P-Core 绑核、QMP 连接、CoW 派生在本机均有实测通过记录。

---

## M4：GitHub Actions 自动化构建与发布

**目标**：彻底自动化上游跟进，用户点「检查更新」即可拉取新版运行时与外壳。

- [ ] **M4.1**：编写 GitHub Actions workflow：在 `windows-latest` 上通过 MSYS2 CLANG64，先 `git apply --check` 并打上 `patches/` 补丁队列，再构建指定上游 commit 的 `reims-runtime-win-x64-<commit>.tar.zst`、`SHA256SUMS.txt` 与源码包。产物只进 `candidate` 通道。补丁打不上时 workflow 失败，不自动修补丁。
- [ ] **M4.2**：**`candidate` → `stable` 升级流程**（排在自动发版之前）：编写 `scripts/smoke-runtime.ps1`，在真实宿主上解压候选包，跑 `doctor`、用 golden 镜像启动到桌面、截屏、正常关机，输出报告；由人看过报告后再升级为 `stable`。规则见 `portable-runtime-spec.md` 第 6 节。
- [ ] **M4.3**：自动构建 `reims-go.exe` 并发布 GitHub Release，客户端接入在线版本检查，默认只拉 `stable`，支持一键回滚旧版本。
- [ ] **M4.4**：补齐 `NOTICE.md`、第三方许可证包、对应源码包（含本地补丁）与安全/合规核验清单（`portable-runtime-spec.md` 第 7 节）。
- [ ] **M4.5**：补丁上游化：整理 `patches/` 里每个补丁的复现步骤与实测证据，交给人向上游提 PR；合并后从队列删除。

**DoD**：
- 触发一次 tag/手动 workflow 即可产出完整的 `candidate`（App + Runtime + SHA256 + 源码包）；冒烟通过并经人确认后升为 `stable`；在干净目录下载 `stable` 后，按 M2 的时间目标跑通。

---

## 不做的事

- **不维护长期 fork**：对上游的改动只走补丁队列，目标是清零（见 `portable-runtime-spec.md` 第 5 节）。
- **不跟踪上游最新 commit**：用户只拿到冒烟过的 `stable`。
- **暂不实现 `vphone` 等其他 `Engine`**：接口位置先留着，等 x86 macOS 主线稳定后再说。
