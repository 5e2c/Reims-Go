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
        Preflight["host/ 环境体检与调优\n(WHPX检测与一键提权、Vulkan ICD扫描、\nP/E核拓扑与进程亲和性绑核)"]
        RuntimeMgr["runtime/ 便携运行时管理\n(Release拉取、SHA256校验、\n原子解压、版本切换与回滚)"]
        VMMgr["vm/ 生命周期与工作流\n(向导创建、日志流、eject、\nGolden Image、CoW 派生与快照)"]
        Control["control/ 带外控制\n(QMP 客户端、SSH 执行、\n截屏与状态监控)"]
    end

    subgraph External["外部运行时（独立子进程，全部在 DataRoot 下）"]
        ReimsCtl["reims-ctl.exe + reims-util.exe"]
        QEMU["qemu-system-x86_64.exe + qemu-img.exe\n(含 reims-graphics-pci + 71 DLLs)"]
    end

    GUI --> Preflight & RuntimeMgr & VMMgr & Control
    CLI --> Preflight & RuntimeMgr & VMMgr & Control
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
- **GPU / Vulkan ICD 自动选卡**：
  - 读取注册表显示适配器类键下的 `VulkanDriverName` 与 `DriverDesc`，自动区分独立显卡（NVIDIA/AMD）、核显（Intel UHD）与虚拟显示适配器（ToDesk / GameViewer 等），默认推荐并可一键锁定独显 ICD 传给 `reims-ctl --gpu <json>`。
- **Alder Lake / 异构大小核 P-Core 绑核**：
  - 通过 `GetLogicalProcessorInformationEx(RelationProcessorCore)` 解析 `EfficiencyClass`，计算 P-Core 逻辑 CPU 亲和性掩码（如 i7-12700K 的 `0xFFFF`）。
  - VM 启动后，自动将对应 `qemu-system-x86_64.exe` 进程设置 `SetProcessAffinityMask` 到 P-Core（支持按 VM 开关）。

### 3.2 `internal/runtime` — 便携运行时管理
- 维护 `<DataRoot>\runtimes\` 下的多版本便携运行时包：
  - 支持从 GitHub Releases（含可选国内加速镜像）拉取，也支持「导入本地 `.tar.zst` 包」离线安装；
  - 校验 `manifest.json` 与 SHA256 后解压至 `<commit>.tmp` 再原子重命名，失败不破坏现有版本；
  - 统一构造子进程环境（`XDG_*`、`REIMS_CTL_QEMU`、`PATH`），彻底消除对用户全局环境变量与 C 盘的依赖。

### 3.3 `internal/driver/reims` — `reims-ctl` 受控包装器
- 包装 `list --json`、`show`、`create`、`start`、`stop`、`set`、`eject`、`delete`、`logs`、`command`、`doctor`。
- 流式捕获 stdout/stderr 与串口日志，实时推送到 Wails 前端事件总线（`runtime.EventsEmit`），让用户在安装 macOS Tahoe 期间直观看到下载进度与内核启动日志。
- **QMP 不抢上游的 socket**：上游 `reims-ctl` 自己就有 QMP 客户端，走每台 VM 的 `qmp.sock`（Windows 上是 Winsock AF_UNIX，`crates/reims-ctl/src/qmp.rs:1-8`、`vm.rs:1000-1027`）。QEMU 的一个 `-qmp` 同一时间只接受一个客户端，第二个连接会一直等到超时（同上 `qmp.rs` 注释，引自 QEMU `chardev/char-socket.c`）。所以 `reims-go` **不连这个 socket**，否则会卡住 `reims-ctl stop` 等命令；它通过 `reims-ctl set --extra-args` 另开一个自己的 monitor（`-qmp tcp:127.0.0.1:<port>,server=on,wait=off`）。QEMU 允许多个 `-qmp`，但与上游参数是否冲突仍**待 M3.2 实测**。
- **配置写入只用 `set`**：`reims-ctl set` 的修改在**下次启动**时生效（`cli.rs:73`）；改图形会在 VM 停止时重建 OpenCore 镜像（`cli.rs:242`）。可改字段见 `cli.rs:551-616`，外壳如何呈现见 [`shell-design.md`](shell-design.md)。

### 3.4 `internal/vm` 与 `internal/control` — 开发者进阶能力（M3）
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
│   ├── host/                 # WHPX、Vulkan ICD、P/E 核拓扑、进程亲和性（*_windows.go + *_other.go）
│   ├── runtime/              # 便携运行时下载/导入、校验、解压、环境构造
│   ├── driver/
│   │   └── reims/            # reims-ctl 子进程包装与 JSON/日志解析
│   ├── qmp/                  # QMP TCP 客户端
│   └── vm/                   # VM 编排、CoW 派生、向导状态机
├── frontend/                 # Wails 前端（轻量 React + Vite + TypeScript + zh-CN/en-US i18n）
├── scripts/
│   └── pack-runtime.ps1      # 从本地构建打包便携运行时（tar.zst + manifest）
└── docs/
```

## 5. 与 `Reims-GUI-Win` 的核心差异

> 本节关于 `Reims-GUI-Win` 的数据（Release 约 1.68 GB、PySide6 + PowerShell 7、双套 QEMU）没有附来源，按事实核验规则标为**待验证**。另外注意，上游 `reims-ctl` 自带一个终端界面，有创建和编辑表单（`crates/reims-ctl/src/tui.rs`、`form.rs`）。`reims-go` 的 GUI 要比它多出价值，而不是重做一遍，见 [`shell-design.md`](shell-design.md) 第 5 节。

| 维度 | `Reims-GUI-Win`（社区参考） | `reims-go`（本设计） |
| :--- | :--- | :--- |
| 外壳与体积 | Python + PySide6 + PowerShell 7 + 双套 QEMU（Release ~1.68 GB） | Go + Wails（WebView2 原生）+ 单套 `zstd` 便携运行时（预计总下载 ~250–320 MB） |
| 上游耦合方式 | 手写 PowerShell 拼 QEMU 参数与 `fatsync` 改 OpenCore | 直接包装 `reims-ctl`，上游升级只需替换运行时包 |
| 硬件调优 | CPU 预设 + SMBIOS 伪装 | 自动体检 WHPX + 过滤虚拟显卡锁定独显 ICD + 异构大小核 P-Core 绑核 |
| 开发者能力 | 基础创建/启停，`taskkill` 强杀 | GUI + CLI 双模、串口日志流、CoW 派生、QMP/SSH 自动化接口 |
