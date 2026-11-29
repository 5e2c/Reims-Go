# 外壳设计原语（对齐 macOS）

> 2026-11-28 起草。上游行为引自 `steelbrain/reims-vgpu` commit `3731afd`，路径相对 `crates/reims-ctl/src/`。

## 1. 「对齐 macOS」指什么

两层意思，都要做到：

1. **配置模型对齐 Apple 的虚拟化概念**。界面上的分类、字段名和校验方式，以 Apple [Virtualization.framework](https://developer.apple.com/documentation/virtualization) 的 [`VZVirtualMachineConfiguration`](https://developer.apple.com/documentation/virtualization/vzvirtualmachineconfiguration) 为词表：平台、引导、CPU、内存、存储、网络、图形与显示器、音频、键盘与指针、串口。macOS 用户和做 macOS 开发的人对这套分类最熟悉，以后做 arm64 宿主或者对接 Apple 宿主时，也能直接对上。
2. **交互对齐 macOS 的人机界面规范**（[Human Interface Guidelines](https://developer.apple.com/design/human-interface-guidelines)）：
   - 主窗口：左边侧边栏列出 VM，右边是详情，顶部工具栏放常用操作；
   - 创建：用分步助手；
   - 修改：设置面板按类别分页，像 macOS 的「系统设置」。

外壳跑在 Windows 上：**结构和术语按 macOS 来做**（侧边栏、分步助手、设置分页、VZ 词表），**渲染层面按 Windows 平台来做**（字体用 Segoe UI / 微软雅黑，窗口控件放右上角，适配 Windows 的 DPI 缩放）。2026-11-28 按 [`ui-redesign.md`](ui-redesign.md) 第 9 节 D4 修订，原先的写法是「视觉也按 macOS」。Windows 特有的部分（UAC、WHPX、Vulkan ICD）集中放在「宿主」页，不混进 VM 设置。

## 2. 三条原语

| 原语 | 含义 | 来源 |
| :--- | :--- | :--- |
| **配置是一份声明式文档** | 一台 VM 等于一份配置，界面只编辑它，不直接拼 QEMU 参数 | 对应 `VZVirtualMachineConfiguration`；上游落到 `vm.toml` |
| **先校验，后保存** | 保存前在 Go 里检查一遍（CPU 数、内存上限、GPU ICD 文件是否存在、磁盘控制器切换前是否已弹出安装盘），不合法就不提交 | 对应 `VZVirtualMachineConfiguration.validate()` |
| **随时可编辑，标明生效时机** | 不管 VM 运行与否，设置面板都能打开、能改。每个字段标出何时生效；VM 正在运行时，保存后显示「下次启动生效」和「重启以应用」按钮 | 上游所有 `set` 修改都在下次启动时生效（`cli.rs:73`） |

写入一律通过 `reims-ctl set`，不直接改 `vm.toml`。这样上游的校验和「改图形时重建 OpenCore 镜像」（`cli.rs:242`）都会照常执行。

## 3. 配置项映射

生效时机分三种：**下次启动**；**停机时**（只能在 VM 停止时修改，或者修改会触发额外操作）；**仅创建时**。

| 类别（对齐 VZ） | 界面字段 | `reims-ctl` 参数（`cli.rs:551-616`） | 生效时机 | 备注 |
| :--- | :--- | :--- | :--- | :--- |
| 平台 | Mac 机型、序列号、MLB、UUID、ROM | 存在 OpenCore 的 `config.plist`，`update-opencore` 时保留（`cli.rs:236-248`） | 只读 | 界面只显示是否已设置，**不显示具体值**；日志和排障包里一律脱敏 |
| 引导 | OpenCore 镜像、启动选择 | `update-opencore`、`--boot-selection` | 停机时 | 「重建引导镜像」放在高级操作里 |
| 系统来源 | 下载 Apple 版本 / 本地安装器 / 已有磁盘 | `create --macos`、`--installer`、`--disk`、`--disk-mode` | 仅创建时 | 装好后提示「弹出安装盘」（`eject`） |
| CPU | 核数 | `--cpus` | 下次启动 | 推荐 4 或 8；绑 P 核的开关属于 `reims-go` 自己的功能 |
| 内存 | 大小 | `--memory` | 下次启动 | 上限按宿主物理内存校验 |
| 存储 | 磁盘控制器（SATA / NVMe / virtio） | `--disk-controller` | 下次启动 | 切换前必须先弹出安装盘，否则 OpenCore 可能又从安装盘启动（`cli.rs` 中该参数的说明） |
| 存储 | 磁盘大小 | `create --disk-size` | 仅创建时 | 创建后能否扩容**待验证** |
| 网络 | 开关、SSH 端口转发、MAC | `--network`、`--ssh-port`、`--mac` | 下次启动 | MAC 属于敏感值，默认隐藏 |
| 图形与显示器 | 显卡类型、显示器数量（1–4）、分辨率、无边框全屏、宿主 GPU | `--graphics`、`--displays`、`--resolution`、`--borderless`、`--gpu` | 下次启动；改显卡类型要停机 | GPU 下拉框由 `reims-go` 扫描 ICD 后生成，过滤掉虚拟显示适配器 |
| 音频 | 开关、后端 | `--audio`、`--audio-backend` | 下次启动 | Windows 上的可选后端**待验证** |
| 键盘与指针 | 点击窗口时捕获键鼠 | `--capture` | 下次启动 | — |
| 串口与日志 | 日志开关、日志级别 | `--logs`、`--log-level` | 下次启动 | 日志在详情页抽屉里实时查看 |
| 高级 | 关机等待时间、额外 QEMU 参数、环境变量 | `--stop-timeout`、`--extra-args`、`--env` | 下次启动 | `reims-go` 自己注入的 QMP 参数要和用户填的分开存放、合并写入，不能互相覆盖 |
| 宿客协作（Reims-Go 扩展） | ReimsShare、Windows 盘符只读共享、剪贴板 | Guest Tools HTTP/WebDAV，无对应 `reims-ctl` 参数 | 立即生效 | 每台 VM 独立配置；盘符共享默认全部关闭，仅枚举内部固定磁盘，系统盘提示敏感信息风险 |

## 4. 状态模型

上游 `list --json` 只给三种状态：`running`、`stopped`、`broken`（`cli.rs:816-830`）。

`reims-go` 在此基础上加上自己发起操作时的过渡状态，名称对齐 `VZVirtualMachine.State`：

| 显示状态 | 来源 | 可用操作 |
| :--- | :--- | :--- |
| 已停止 | 上游 `stopped` | 启动、设置、复制派生、删除 |
| 正在启动 | `reims-go` 发起 `start` 到出现 `running` 之间 | 查看日志 |
| 运行中 | 上游 `running` | 关机、强制关机、截屏、弹出安装盘、设置（下次启动生效） |
| 正在停止 | `reims-go` 发起 `stop` 到出现 `stopped` 之间 | 强制关机 |
| 配置损坏 | 上游 `broken` | 打开排障、删除 |

暂停、保存和恢复状态（VZ 的 `paused`、`saving`、`restoring`）**先不提供**，因为上游没有文档化快照功能，QMP `savevm` 在 reims-vgpu 下能否用**待验证**。

状态每秒刷新一次，和上游 TUI 的做法一样（`tui.rs:1-6`），这样在 CLI 里或直接关掉 VM 窗口造成的变化也能及时反映出来。

## 5. 界面结构

```text
┌ 标题栏：reims-go                                                         ─ □ ✕ ┐
├──────────────┬───────────────────────────────────────────────────────────────┤
│ 虚拟机    [+] │ m0  ● 运行中                         [主操作]  ■  ⚙  ⋯         │
│  ● m0        │  概览：CPU / 内存 / 磁盘、GPU、SSH 端口                          │
│  ○ golden    │  待生效的修改（有才显示）：cpus 8→12  [重启以应用]               │
│  ○ run-01    │  日志抽屉：QEMU 输出 / 串口                                      │
│ ─────────    │                                                               │
│  宿主         │                                                               │
└──────────────┴───────────────────────────────────────────────────────────────┘
```

- **VM 操作放在详情页页头，不放顶部工具栏**：操作离对象近，切到宿主页时也不会出现整排按钮消失、布局跳动的问题。主操作随状态切换，其余操作是纯图标按钮或收进「⋯」菜单（2026-11-28 按 `ui-redesign.md` D1 修订）。
- **新建助手**（弹出式分步）：① 系统来源 → ② CPU 与内存 → ③ 存储 → ④ 图形与 GPU → ⑤ 摘要与校验 → 创建。每一步都能返回，最后一步列出将要执行的 `reims-ctl create` 命令。
- **设置面板**：左边是第 3 节的类别列表，右边是表单。顶部显示 VM 当前状态，以及这一页修改的生效时机。
- **宿主页**：WHPX 状态和启用按钮（UAC）、GPU 与 ICD 列表、P/E 核拓扑、数据目录与空间、运行时版本和通道。

和上游 TUI 相比，`reims-go` 多出这些东西：
- 「待生效修改」对比和一键重启以应用；
- 保存前在 Go 里预先校验；
- GPU 列表过滤掉虚拟显示适配器；
- 绑 P 核；
- 复制派生（CoW）；
- 截屏；
- 运行时通道管理。

基础的创建和编辑表单，上游已经有了（`tui.rs`、`form.rs`），不需要再做一套新逻辑，GUI 只换一种呈现方式。

## 6. 待验证

- `reims-ctl show` 能不能输出 JSON；不能的话，读取配置要解析文本或直接读 `vm.toml`（只读）。
- 磁盘创建后能否扩容。
- Windows 上可用的 `--audio-backend` 取值。
- `reims-go` 注入的 `-qmp tcp:` 与用户的 `--extra-args` 合并后，上游会不会原样传给 QEMU。
