# 系统架构设计（Architecture）

> 技术栈：**Go + Wails**（Windows x86-64 优先，GUI 与 CLI 共用核心逻辑）

## 1. 设计目标与原则

1. **零编译上手**：用户拿到单个 `reims-go.exe`（或便携压缩包），首次启动向导自动检测环境 → 下载/导入便携运行时 → 创建并启动 macOS Tahoe。
2. **不重复造 `reims-ctl` 的轮子**：`reims-go` 通过受控子进程包装 `reims-ctl`（及 `qemu-img`），避免像手写 PowerShell 启动脚本那样在每次上游变更参数时失效。
3. **GUI 与 CLI 同源、同一个 exe**：所有核心能力落在 `internal/` Go 包中。只发布一个 `reims-go.exe`：双击（无参数）打开 Wails 桌面界面，带子命令（`reims-go <subcommand>`）走命令行模式，供终端、脚本、CI 和 Agent 调用。2026-11-28 起不再单独发布 `reims-go-cli.exe`。
4. **C 盘零污染**：所有运行时、下载缓存、VM 磁盘与快照严格留在用户选定的 `<DataRoot>` 下。
5. **Day-1 中英双语（`zh-CN` / `en-US`）**：前端界面、装机引导文案（默认贴合简体中文 macOS 恢复与安装界面术语，如「磁盘工具 → 抹掉为 APFS → 重新安装 macOS」）与 CLI 输出从第一天即内置双语字典，自动跟随系统语言并支持在界面顶部实时切换（持久化到 `reims-go.json`）。
6. **跨平台开发友好**：虽然宿主机运行目标优先面向 Windows x86-64（WHPX），但所有 Windows 原生 API（`WinHvPlatform.dll`、注册表 Vulkan ICD、`GetLogicalProcessorInformationEx`、进程亲和性）严格隔离在 `*_windows.go` 构建标签中，提供 `*_other.go` 桩实现，确保在中文 macOS 开发环境上也能直接进行前端开发、`go build` 与 `go test ./...`。

## 2. 总体分层架构

```mermaid
flowchart TB
    subgraph UI["交互层"]
        GUI["Wails 桌面界面\n(React / Vite + WebView2)"]
        CLI["命令行模式（同一个 exe）\n(reims-go doctor/runtime/installer/vm)"]
    end

    subgraph Core["Go 核心服务层 (internal/)"]
        Preflight["host/ 环境体检与调优\n(WHPX检测与一键提权、提交内存预检、\nVulkan ICD扫描、P/E核亲和性绑核)"]
        RuntimeMgr["runtime/ 便携运行时管理\n(Release拉取、SHA256校验、\n原子解压、版本切换与回滚)"]
        InstallerMgr["installer/ 离线安装包下载管理\n(reims-util --json 宿主机直连下载、\n断点续传、版本目录与缓存清理)"]
        VMMgr["driver/reims 与 App 编排\n(创建、启停、eject、日志流、\nCoW 派生、磁盘扩容与回收)"]
        Control["qmp/ guesttools/ opencore/\n(QMP 键入与截屏、冷重启监视、\n剪贴板与共享目录、客体语言)"]
    end

    subgraph External["外部运行时（独立子进程，全部在 DataRoot 下）"]
        ReimsCtl["reims-ctl.exe + reims-util.exe"]
        QEMU["qemu-system-x86_64.exe + qemu-img.exe\n(含 reims-graphics-pci + 71 DLLs)"]
    end

    GUI --> Preflight & RuntimeMgr & InstallerMgr & VMMgr & Control
    CLI --> Preflight & RuntimeMgr & InstallerMgr & VMMgr & Control
    InstallerMgr --> ReimsCtl
    VMMgr --> ReimsCtl
    VMMgr --> QEMU
    Control --> QEMU
    ReimsCtl --> QEMU
```

## 3. 核心模块设计

### 3.1 `internal/host` — 宿主机体检与自动硬件调优
- **WHPX 检测与引导**：
  - 直接加载 `WinHvPlatform.dll` 调用 `WHvGetCapability`（与 `reims-ctl` 逻辑一致），同时查询 `Win32_OptionalFeature`（`HypervisorPlatform` / `VirtualMachinePlatform`），**无需管理员权限即可准确判断**。
  - 仅在检测到未启用时，GUI 提供「开启 Hypervisor Platform（需要 UAC）」按钮，调用 `ShellExecuteW(..., "runas", ...)` 弹出标准桌面 UAC 并提示重启。
- **提交内存（Commit Limit）实时预检（2026-11-28 实测沉淀）**：
  - 实测 32 GB 宿主在开启日常软件后，剩余可提交内存可能仅 `14.7 GiB`，QEMU 启动时 `CreateFileMapping` 一次性提交 `16G` 直接报错退出。
  - `internal/host` 通过 `GlobalMemoryStatusEx` 同时采集物理内存与当前可用提交内存（`AvailPageFile`），建机向导默认预留 ≥ 2.5–3 GiB 给宿主机并推荐安全档位（32 GB 宿主默认推荐 `8G–12G`）；启动 VM 前若可用提交内存不足，GUI 直接拦截并给出「一键调小内存」或「关闭宿主机程序后重试」。
- **GPU / Vulkan ICD 自动选卡**：
  - 读取注册表显示适配器类键下的 `VulkanDriverName` 与 `DriverDesc`，自动区分独立显卡（NVIDIA/AMD）、核显（Intel UHD）与虚拟显示适配器（ToDesk / GameViewer 等），默认推荐并可一键锁定独显 ICD 传给 `reims-ctl --gpu <json>`。
- **Alder Lake / 异构大小核 P-Core 绑核**：
  - 通过 `GetLogicalProcessorInformationEx(RelationProcessorCore)` 解析 `EfficiencyClass`，计算 P-Core 逻辑 CPU 亲和性掩码（如 i7-12700K 的 `0xFFFF`）。
  - VM 启动后，自动将对应 `qemu-system-x86_64.exe` 进程设置 `SetProcessAffinityMask` 到 P-Core（支持按 VM 开关）。

### 3.2 `internal/runtime` — 便携运行时管理
- 维护 `<DataRoot>\runtimes\` 下的多版本便携运行时包：
  - **来源**：本仓库的 GitHub Release（主源，tag `runtime-<commit>`，预发布为 `alpha`，正式发布为 `stable`）与官方镜像仓 [GitCode `Nwflower/Reims-Go`](https://gitcode.com/Nwflower/Reims-Go)（支持 `auto` 自动回退、`github`、`gitcode` 三种模式；自动读取环境变量与 Windows 系统代理；GitHub 限流时自动降级网页解析），均支持 HTTP `Range` 断点续传并强制对照 `SHA256SUMS.txt` 校验；也可以导入本地 `.tar.zst` 包；
  - 校验 `manifest.json` 与 SHA256 后解压至 `<commit>.tmp` 再原子重命名，失败不破坏现有版本；
  - 统一构造子进程环境（`XDG_*`、`REIMS_CTL_QEMU`、`PATH`），彻底消除对用户全局环境变量与 C 盘的依赖；

### 3.3 `internal/installer` — GUI 离线安装包下载管理器（2026-11-28 实测沉淀）
- **背景与痛点**：实测通过在线恢复镜像（`--macos tahoe`）在 Guest Recovery 内经 QEMU 用户态 NAT（`slirp`）拉取 ~17 GB 系统包时，受限于 Apple CDN 频繁 `Peer disconnected` 与 `OSISDownloadOperation` 抗断流能力弱，极易在耗时数十分钟后接近完成时失败重来。
- **方案设计（基于 `reims-util 0.1.0` 一手 CLI 能力）**：
  1. **动态版本列表**：调用 `reims-util.exe offline-installer list --json` 获取 Apple 目录可用的 macOS Tahoe 精确版本（如 `26.7.3`），供 GUI 下拉选择（同时保留在线恢复模式作为备选）。
  2. **只从 Apple 官方源下载**：macOS 系统包由 `reims-util` 从 Apple 软件更新目录拉取，并校验 chunklist，不接第三方镜像。`reims-go` 不做路由选择，`reims-util` 使用进程环境里的代理变量（2026-11-28 实测，国内直连 Apple 边缘节点稳定在 11.2 MiB/s）。
  3. **宿主机直连下载 + 结构化进度条**：调用 `reims-util.exe offline-installer <version> -o <DataRoot>\data\reims-ctl\installers --json`（或在建机时走 `reims-ctl create --macos <version> --offline --network false` 共享同一缓存目录）。`reims-util --json` 原生按行输出 JSON 进度事件，Go 后端实时解析并通过 Wails `EventsEmit` 推送进度百分比、已下载字节、速率与断流重试状态，无需脆弱正则匹配。
  4. **暂停 / 断点续传与空间预警**：`reims-util` 原生支持中断后重跑同命令自动断点续传；GUI 提供「暂停/取消」与「继续下载」按钮。`reims-util` 一开始就会创建与完整镜像同样大小的 `.part` 文件，所以下载前先检查剩余空间是否够安装包大小的 1.1 倍。
  5. **缓存复用与可视化清理**：已下载的离线镜像常驻 `<DataRoot>\data\reims-ctl\installers\`，GUI 包装 `reims-ctl downloads` 与 `reims-ctl downloads delete <NAME>` 展示体积并支持一键清理；后续新建 VM 直接通过 `--installer <path>` 复用本地镜像，零重复下载。
  6. **离线装机 3 步引导卡**：使用离线包创建 VM 时默认开启 `--network false`（遵从 `reims-ctl create --help` 建议，阻止安装器联网拉更新），并在 GUI 突出提示：① 磁盘工具抹掉最大 `QEMU HARDDISK Media` 为 APFS → ② 打开终端执行 `sh /Volumes/Installer/install-macos.sh` → ③ 装完点击「弹出安装盘并恢复网络」。

### 3.4 `internal/driver/reims` — `reims-ctl` 受控包装器
- 包装 `list --json`、`show`、`create`、`start`、`stop`、`set`、`eject`、`delete`、`logs`、`command`、`doctor`、`downloads`。
- 流式捕获 stdout/stderr 与串口日志，实时推送到 Wails 前端事件总线（`runtime.EventsEmit`），让用户在安装 macOS Tahoe 期间直观看到进度与内核启动日志。
- **Win10 自动冷重启补偿（2026-11-28 实测沉淀）**：Win10 19045 缺少 `WHvResetPartition`，Guest 内部热重启时 QEMU 会停在 `WHPX: Unexpected VP exit code 4`。在 Win10 宿主上可通过 `--extra-args "-no-reboot"` 让 QEMU 收到 Guest 重启请求时干净退出，再由 `reims-go` 自动重新 `start` 建立新分区，实现无感重启体验（待实测验证）。
- **两条 QMP 通道**：上游 `reims-ctl` 给每台 VM 开一个 `qmp.sock`（Windows 上是 Winsock AF_UNIX，`crates/reims-ctl/src/qmp.rs:1-8`、`vm.rs:1000-1027`）。QEMU 的一个 `-qmp` 同一时间只接受一个客户端，第二个连接会一直等到超时（同上 `qmp.rs` 注释，引自 QEMU `chardev/char-socket.c`）。
  - 键入（`qmp.TypeIntoVM`）和截屏缩略图（`qmp.Screendump`）都是短连接，直接连 `qmp.sock`，并且按 VM 串行（`type_flow.go` 的 `typing`、`thumbnail_flow.go` 的 `thumbLocks`）；键入期间不截屏。它们连着的时候，`reims-ctl stop` 要等它们断开，实际延迟**待验证**。
  - Win10 冷重启监视需要长连接，所以通过 `reims-ctl set --extra-args` 另开一个 AF_UNIX monitor（`qmp.RebootSocketPath`），不占用 `qmp.sock`。不用 TCP，是为了不让客体经 SLIRP 的 `10.0.2.2` 访问到这个 monitor。
- **配置写入只用 `set`**：`reims-ctl set` 的修改在**下次启动**时生效（`cli.rs:73`）；改图形会在 VM 停止时重建 OpenCore 镜像（`cli.rs:242`）。可改字段见 `cli.rs:551-616`，外壳如何呈现见 [`shell-design.md`](shell-design.md)。

### 3.5 启动编排：`internal/vmstart` 与 GUI 编排层
- `internal/vmstart` 是 GUI 和 CLI 共用的启动步骤：提交内存预检、离线辅助盘、恢复模式引导菜单、客体语言重放、WHPX 嵌套虚拟化兼容，以及启动后的 P 核绑定。GUI 的 `StartVM`（`app.go`）调用它；CLI 的 `vm start`（`internal/cli/start.go`）通常把启动交给界面进程，只在指定了 `--data-root` 时自己调用它。
- 只有界面进程做的两步：Guest Tools 桥接（`guesttools_flow.go`）和 Win10 冷重启监视（`app.go`）。这两步都需要启动后仍在运行的进程，而命令执行完就退出，所以 `vm start` 会把启动交给界面进程：
  - 界面已在运行：按 Wails 单实例协议（`options.SingleInstanceLock`，WM_COPYDATA）把 `--start-vm=<名称>` 发给它，不弹窗；
  - 界面没在运行：以 `--background` 拉起一个只在托盘里运行的界面进程（`StartHidden`）。拉起时与调用方的控制台和句柄分离，Agent 读的管道会随命令结束而关闭；
  - 两种情况都由界面调用 `StartVM`，再把结果写到 `<DataRoot>\tmp\cli-start-*.json`（只接受这个目录下的这类文件名），命令读到后带退出码返回。
  - 指定了 `--data-root` 的 `vm start` 仍在命令进程里启动，没有剪贴板和共享目录，Win10 上客体重启后不会自动拉起。
- 单实例：同一用户只运行一个界面进程。再次双击会把已有窗口调到前台。`wails dev` 构建用另一个锁名（`internal/cli/instance_id_dev.go`），不会和已安装的 Reims-Go 互相抢。
- 命令行模式与 Windows 子系统：`reims-go.exe` 是 GUI 子系统程序。命令行模式会保留调用方传入的句柄（管道、文件），缺失的才用 `AttachConsole` 接回父进程控制台（`console_windows.go`）。所以 Agent、脚本、管道调用都能正常拿到输出和退出码；在交互式 PowerShell / cmd 里，提示符会先返回，要等命令结束需加 `| Out-Host`。
- GUI 的其余编排仍在根目录的 `App`（`app.go`）和各个 `*_flow.go` 里：CoW 派生（`clone_flow.go`）、磁盘扩容与回收（`disk_flow.go`）、运行监视与里程碑日志（`vm_monitor.go`）。
- **CoW 派生**：先 `qemu-img create -f qcow2 -F qcow2 -b <golden> <overlay>`，再 `reims-ctl create --disk <overlay> --disk-mode in-place`，原盘不改。真机上从派生盘启动**待验证**。
- **SSH**：只展示 `reims-ctl` 的 `--ssh-port` 转发端口，没有命令执行通道。

## 4. 代码目录结构

```text
reims-go/
├── main.go                   # 唯一入口：无参数启动 Wails 界面，带子命令走 internal/cli
├── window_launch.go          # 界面处理 --background / --start-vm 与第二次启动
├── internal/
│   ├── cli/                  # 命令行模式：子命令、把 vm start 交给界面进程
│   ├── config/               # reims-go.json（含 locale: zh-CN|en-US、DataRoot、P-Core 开关）
│   ├── i18n/                 # Go 端中英双语消息字典与结构化错误码
│   ├── host/                 # WHPX、提交内存预检、Vulkan ICD、P/E 核拓扑、进程亲和性（*_windows.go + *_other.go）
│   ├── runtime/              # 便携运行时下载/导入、校验、解压、环境构造
│   ├── installer/            # reims-util --json 离线安装包下载、断点续传、缓存管理
│   ├── driver/
│   │   └── reims/            # reims-ctl 子进程包装与 JSON/日志解析
│   ├── qmp/                  # QMP 客户端：键入、截屏、Win10 冷重启监视
│   ├── vmstart/              # GUI 与 CLI 共用的启动前检查、准备与绑核
│   ├── guesttools/           # 宿客剪贴板与 WebDAV 共享目录、REIMSTOOLS 辅助盘
│   ├── opencore/             # 改写 OpenCore 镜像里的 prev-lang:kbd
│   ├── thumb/                # 把截屏缩小成 JPEG
│   ├── tray/                 # 系统托盘
│   └── version/              # 版本号与更新检查
├── *.go                      # GUI 的 App 与各 *_flow.go 编排（package main）
├── frontend/                 # Wails 前端（轻量 React + Vite + TypeScript + zh-CN/en-US i18n）
├── patches/                  # 上游临时补丁队列（合入即退役）
├── scripts/
│   ├── pack-runtime.ps1      # 从本地构建打包便携运行时（tar.zst + manifest）
│   ├── pack-msys2-sources.ps1 # 打包对应的 MSYS2 copyleft 源码
│   └── smoke-runtime.ps1     # 生成 alpha → stable 冒烟报告
└── docs/
```

## 5. 与 `Reims-GUI-Win` 的核心差异

> 本节关于 `Reims-GUI-Win` 的数据（Release 约 1.68 GB、PySide6 + PowerShell 7、双套 QEMU）没有附来源，按事实核验规则标为**待验证**。另外注意，上游 `reims-ctl` 自带一个终端界面，有创建和编辑表单（`crates/reims-ctl/src/tui.rs`、`form.rs`）。`reims-go` 的 GUI 要比它多出价值，而不是重做一遍，见 [`shell-design.md`](shell-design.md) 第 5 节。

| 维度 | `Reims-GUI-Win`（社区参考） | `reims-go`（本设计） |
| :--- | :--- | :--- |
| 外壳与体积 | Python + PySide6 + PowerShell 7 + 双套 QEMU（Release ~1.68 GB） | Go + Wails（WebView2 原生）+ 单套 `zstd` 便携运行时（实测运行时仅 `160.4 MB`） |
| 上游耦合方式 | 手写 PowerShell 拼 QEMU 参数与 `fatsync` 改 OpenCore | 直接包装 `reims-ctl` / `reims-util`，上游升级只需替换运行时包 |
| 装机下载体验 | 依赖 Recovery 在线下载或手工准备镜像 | GUI 内置 `reims-util --json` 离线包下载器（宿主机直连、断点续传、缓存复用） |
| 硬件调优与防呆 | CPU 预设 + SMBIOS 伪装 | WHPX + 提交内存预检 + 过滤虚拟显卡锁定独显 ICD + 异构大小核 P-Core 绑核 |
| 开发者能力 | 基础创建/启停，`taskkill` 强杀 | GUI + CLI 双模、串口日志流、CoW 派生、独立 QMP/SSH 自动化接口 |

## 6. 与上游 `reims-vgpu` 的演进边界

| 层次 | 归属方 | 具体职责 |
| :--- | :--- | :--- |
| **引擎与内核层** | 上游 `steelbrain/reims-vgpu` | vGPU 设备、Metal2Vulkan、Guest Kexts、OpenCore/Ambrosia 引导、QEMU WHPX/KVM 补丁、`reims-ctl` / `reims-util` 核心 CLI。本仓发现的底层 Bug（如 Win10 WHPX 崩溃、Win10 `kernel-irqchip`）优先向上游提 PR。 |
| **便携与产品工作台层** | 本仓库 `reims-go` | Windows 免编译便携运行时分发（`stable` 冒烟通道）、C 盘零污染隔离、WHPX/提交内存/GPU/P-Core 自动体检与调优、GUI 离线包断点续传下载器、对齐 macOS 的设置与向导、CoW 秒级派生与独立 QMP/SSH 工程工作流。 |
