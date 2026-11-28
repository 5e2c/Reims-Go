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

**目标**：自动化跟进上游 Windows 性能与窗口体验改进，建立 `candidate` → `stable` 冒烟发布闭环。

- [ ] **M4.1**：**上游窗口与性能 PR 跟进（运行时升级）** — 跟踪上游 [`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) 关键 Windows PR 合入并纳入新 `candidate` 运行时：
  - 图形与平台层：**#153**（Windows NVIDIA MAILBOX 经 FIFO 首帧优化）、**#152**（原生 Windows Vulkan 后端）、**#107**（采样纹理回读就地消费）；
  - 窗口与键位体验：**#123**（`Ctrl+Alt+Enter` 热切全屏）、**#172**（Windows 拖动窗口贴合消除黑边）；以及评估「自由指针下 Win 键映射 Command」是否提交上游 PR 或短期进补丁队列。
- [x] **M4.2**：编写 GitHub Actions workflow（[ci.yml](.github/workflows/ci.yml) + [build-runtime.yml](.github/workflows/build-runtime.yml)）：常规 CI 自动执行 `go test` / `go vet` / 前端构建与 CLI 编译；手动运行时构建 workflow 在 `windows-latest` 上通过 MSYS2 CLANG64 先 `git apply --check` 并应用 `patches/`（补丁不匹配即硬失败），产出 `candidate` 预发布包与源码包。**（GitHub Actions 实跑验证待触发）**
- [x] **M4.3**：**`candidate` → `stable` 冒烟脚本** — 已编写 [scripts/smoke-runtime.ps1](scripts/smoke-runtime.ps1)，支持校验 SHA-256、在干净隔离目录（无 MSYS2 PATH）解压并跑 `reims-ctl doctor` / `list --json` 与合规文件核查，产出供人工评审的 Markdown 冒烟报告。
- [ ] **M4.4**：自动构建 `reims-go.exe` 并发布 GitHub Release，客户端接入在线版本检查，默认只拉 `stable`，支持一键回滚旧版本；补齐 `NOTICE.md`、第三方许可证包、对应源码包与合规核验清单。
- [ ] **M4.5**：补丁上游化：整理 `patches/` 里每个补丁（Win10 兼容/startup-ipis、Win11 nested-virt-nonfatal）的复现步骤与实测证据，交给人向上游提 PR；合并后从队列删除。

**DoD**：
- 触发一次 tag/手动 workflow 即可产出完整的 `candidate`（App + Runtime + SHA256 + 源码包）；冒烟通过并经人确认后升为 `stable`；在干净目录下载 `stable` 后，按 M2 的时间目标跑通。

---

## 不做的事

- **不维护长期 fork**：对上游的改动只走补丁队列，目标是清零（见 `portable-runtime-spec.md` 第 5 节）。
- **不跟踪上游最新 commit**：用户只拿到冒烟过的 `stable`。
- **暂不做 TAP / Wi-Fi MacNAT 虚拟网卡驱动安装器**：维护与签名风险高，优先服务好 SLIRP + SSH 端口转发 + Guest Tools 共享目录。
- **暂不兼容已淘汰的 `apple-gfx` 旧图形栈**，暂不实现 `vphone` 等其他 `Engine`（接口位置保留）。
