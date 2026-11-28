# 系统架构设计（Architecture）

> 技术栈：**Go + Wails**（Windows x86-64 优先，GUI 与 CLI 共用核心逻辑）

## 1. 设计目标与原则

1. **零编译上手**：用户拿到单个 `reims-go.exe`（或便携压缩包），首次启动向导自动检测环境 → 下载/导入便携运行时 → 创建并启动 macOS Tahoe。
2. **不重复造 `reims-ctl` 的轮子**：`reims-go` 通过受控子进程包装 `reims-ctl`（及 `qemu-img`），避免像手写 PowerShell 启动脚本那样在每次上游变更参数时失效。
3. **GUI 与 CLI 同源**：所有核心能力落在 `internal/` Go 包中；既可双击启动 Wails 桌面界面，也可通过 `reims-go <subcommand>` 在终端或 CI 中自动化调用。
4. **C 盘零污染**：所有运行时、下载缓存、VM 磁盘与快照严格留在用户选定的 `<DataRoot>` 下。
5. **Day-1 中英双语（`zh-CN` / `en-US`）**：前端界面、装机引导文案（默认贴合简体中文 macOS 恢复与安装界面术语，如「磁盘工具 → 抹掉为 APFS → 重新安装 macOS」）与 CLI 输出从第一天即内置双语字典，自动跟随系统语言并支持在界面顶部实时切换（持久化到 `reims-go.json`）。
6. **跨平台开发友好**：虽然宿主机运行目标优先面向 Windows x86-64（WHPX），但所有 Windows 原生 API（`WinHvPlatform.dll`、注册表 Vulkan ICD、`GetLogicalProcessorInformationEx`、进程亲和性）严格隔离在 `*_windows.go` 构建标签中，提供 `*_other.go` 桩实现，确保在中文 macOS 开发环境上也能直接进行前端开发、`go build` 与 `go test ./...`。
7. **面向未来扩展**：驱动层抽象出 `Engine` 接口，当前实现 `reims`（macOS x86-64 WHPX），预留扩展位以对接后续 `vphone`（iOS）或远程宿主模式。

## 2. 总体分层架构

```mermaid
flowchart TB
    subgraph UI["交互层"]
        GUI["Wails 桌面界面\n(React / Vite + WebView2)"]
        CLI["CLI 子命令\n(reims-go doctor/runtime/vm/clone/exec)"]
    end

    subgraph Core["Go 核心服务层 (internal/)"]
        Preflight["host/ 环境体检与调优\n(WHPX检测与一键提权、提交内存预检、\nVulkan ICD扫描、P/E核亲和性绑核)"]
        RuntimeMgr["runtime/ 便携运行时管理\n(Release拉取、SHA256校验、\n原子解压、版本切换与回滚)"]
        InstallerMgr["installer/ 离线安装包下载管理\n(reims-util --json 宿主机直连下载、\n断点续传、版本目录与缓存清理)"]
        VMMgr["vm/ 生命周期与工作流\n(向导创建、日志流、eject、\nGolden Image、CoW 派生与快照)"]
        Control["control/ 带外控制\n(独立QMP客户端、SSH执行、\n截屏与状态监控)"]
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
  - **可选 CDN / 镜像端点 + 环境自动探测**：支持配置多下载端点（`GitHub 官方`、可选国内加速镜像或用户自定义镜像前缀）及「导入本地 `.tar.zst` 包」离线安装；拉取前对已启用端点并行发轻量 `HEAD` 探测（2 秒超时），按延迟自动择优，也允许用户在设置中手动锁定端点；
  - 校验 `manifest.json` 与 SHA256 后解压至 `<commit>.tmp` 再原子重命名，失败不破坏现有版本；
  - 统一构造子进程环境（`XDG_*`、`REIMS_CTL_QEMU`、`PATH`），彻底消除对用户全局环境变量与 C 盘的依赖；
  - **可承接上游未来官方发布**：运行时源采用清单化拉取协议，若上游 `steelbrain/reims-vgpu` 日后提供官方 Windows 预编译包，可直接切换源承接。

### 3.3 `internal/installer` — GUI 离线安装包下载管理器（2026-11-28 实测沉淀）
- **背景与痛点**：实测通过在线恢复镜像（`--macos tahoe`）在 Guest Recovery 内经 QEMU 用户态 NAT（`slirp`）拉取 ~17 GB 系统包时，受限于 Apple CDN 频繁 `Peer disconnected` 与 `OSISDownloadOperation` 抗断流能力弱，极易在耗时数十分钟后接近完成时失败重来。
- **方案设计（基于 `reims-util 0.1.0` 一手 CLI 能力）**：
  1. **动态版本列表**：调用 `reims-util.exe offline-installer list --json` 获取 Apple 目录可用的 macOS Tahoe 精确版本（如 `26.7.3`），供 GUI 下拉选择（同时保留在线恢复模式作为备选）。
  2. **下载路由可选 + 环境自动探测（合规直连 Apple 官方源）**：macOS 系统包一律从 Apple 官方软件更新目录拉取并校验 chunklist 哈希（不接入第三方非官方镜像）。支持在设置与下载页配置路由模式：`自动探测（推荐）` / `直连 Apple CDN（绕过系统代理，清空代理环境变量并注入 NO_PROXY=*）` / `跟随系统代理` / `自定义 HTTP/SOCKS5 代理`。自动模式下在下载前花 1–2 秒并行探测直连与系统代理访问 Apple 目录的连通性与首字节延迟，国内环境自动命中 Apple 国内边缘节点（2026-11-28 实测直连 `220.194.76.155` 稳定 11.2 MiB/s、零断流），直连受限时自动回退系统代理。
  3. **宿主机直连下载 + 结构化进度条**：调用 `reims-util.exe offline-installer <version> -o <DataRoot>\data\reims-ctl\installers --json`（或在建机时走 `reims-ctl create --macos <version> --offline --network false` 共享同一缓存目录）。`reims-util --json` 原生按行输出 JSON 进度事件，Go 后端实时解析并通过 Wails `EventsEmit` 推送进度百分比、已下载字节、速率与断流重试状态，无需脆弱正则匹配。
  4. **暂停 / 断点续传与空间预警**：`reims-util` 原生支持中断后重跑同命令自动断点续传；GUI 提供「暂停/取消」与「继续下载」按钮，并在目标盘剩余空间不足 40 GB 时前置预警。
  5. **缓存复用与可视化清理**：已下载的离线镜像常驻 `<DataRoot>\data\reims-ctl\installers\`，GUI 包装 `reims-ctl downloads` 与 `reims-ctl downloads delete <NAME>` 展示体积并支持一键清理；后续新建 VM 直接通过 `--installer <path>` 复用本地镜像，零重复下载。
  6. **离线装机 3 步引导卡**：使用离线包创建 VM 时默认开启 `--network false`（遵从 `reims-ctl create --help` 建议，阻止安装器联网拉更新），并在 GUI 突出提示：① 磁盘工具抹掉最大 `QEMU HARDDISK Media` 为 APFS → ② 打开终端执行 `sh /Volumes/Installer/install-macos.sh` → ③ 装完点击「弹出安装盘并恢复网络」。

### 3.4 `internal/driver/reims` — `reims-ctl` 受控包装器
- 包装 `list --json`、`show`、`create`、`start`、`stop`、`set`、`eject`、`delete`、`logs`、`command`、`doctor`、`downloads`。
- 流式捕获 stdout/stderr 与串口日志，实时推送到 Wails 前端事件总线（`runtime.EventsEmit`），让用户在安装 macOS Tahoe 期间直观看到进度与内核启动日志。
- **Win10 自动冷重启补偿（2026-11-28 实测沉淀）**：Win10 19045 缺少 `WHvResetPartition`，Guest 内部热重启时 QEMU 会停在 `WHPX: Unexpected VP exit code 4`。在 Win10 宿主上可通过 `--extra-args "-no-reboot"` 让 QEMU 收到 Guest 重启请求时干净退出，再由 `reims-go` 自动重新 `start` 建立新分区，实现无感重启体验（待实测验证）。
- **QMP 不抢上游的 socket**：上游 `reims-ctl` 自己就有 QMP 客户端，走每台 VM 的 `qmp.sock`（Windows 上是 Winsock AF_UNIX，`crates/reims-ctl/src/qmp.rs:1-8`、`vm.rs:1000-1027`）。QEMU 的一个 `-qmp` 同一时间只接受一个客户端，第二个连接会一直等到超时（同上 `qmp.rs` 注释，引自 QEMU `chardev/char-socket.c`）。所以 `reims-go` **不连这个 socket**，否则会卡住 `reims-ctl stop` 等命令；它通过 `reims-ctl set --extra-args` 另开一个自己的 monitor（`-qmp tcp:127.0.0.1:<port>,server=on,wait=off`）。QEMU 允许多个 `-qmp`，但与上游参数是否冲突仍**待 M3.2 实测**。
- **配置写入只用 `set`**：`reims-ctl set` 的修改在**下次启动**时生效（`cli.rs:73`）；改图形会在 VM 停止时重建 OpenCore 镜像（`cli.rs:242`）。可改字段见 `cli.rs:551-616`，外壳如何呈现见 [`shell-design.md`](shell-design.md)。

### 3.5 `internal/vm` 与 `internal/control` — 开发者进阶能力（M3）
- **CoW 秒级派生**：使用便携运行时自带的 `qemu-img.exe create -f qcow2 -F qcow2 -b <golden> <overlay>` 生成写时复制派生盘，挂入临时实例，实现秒级拉起与无痕销毁（待验证 `reims-ctl create --disk <overlay> --disk-mode in-place` 对 backing file 的兼容性）。
- **带外控制**：通过 QMP 查询运行态、优雅关机（失败再回退终止，避免粗暴 `taskkill` 伤盘）、截屏与键鼠注入；结合 `--ssh-port` 提供命令执行通道。

## 4. 建议代码目录结构

```text
reims-go/
├── cmd/
│   └── reims-go/             # 主入口（无参启动 Wails GUI，带子命令走 CLI 模式）
├── internal/
│   ├── config/               # reims-go.json（含 locale: zh-CN|en-US、DataRoot、P-Core 开关）
│   ├── i18n/                 # Go 端中英双语消息字典与结构化错误码
│   ├── host/                 # WHPX、提交内存预检、Vulkan ICD、P/E 核拓扑、进程亲和性（*_windows.go + *_other.go）
│   ├── runtime/              # 便携运行时下载/导入、校验、解压、环境构造
│   ├── installer/            # reims-util --json 离线安装包下载、断点续传、缓存管理
│   ├── driver/
│   │   └── reims/            # reims-ctl 子进程包装与 JSON/日志解析
│   ├── qmp/                  # 独立 QMP TCP 客户端
│   └── vm/                   # VM 编排、CoW 派生、向导状态机
├── frontend/                 # Wails 前端（轻量 React + Vite + TypeScript + zh-CN/en-US i18n）
├── patches/                  # 上游临时补丁队列（合入即退役）
├── scripts/
│   └── pack-runtime.ps1      # 从本地构建打包便携运行时（tar.zst + manifest）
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
