# AGENTS.md（Reims-Go）

> 面向在本仓库工作的 AI Agent 与协作者。

## 仓库定位

**`reims-go`** 是面向 Windows x86-64 的免编译 `reims-vgpu` macOS 虚拟机桌面启动器与工作台（Go + Wails，GUI 与 CLI 共用核心）。

与上游 [`steelbrain/reims-vgpu`](https://github.com/steelbrain/reims-vgpu) 的分工：
- **`reims-vgpu`**：底层引擎（QEMU 分支、`reims-graphics-pci`、`metal2vulkan`、`reims-ctl`、`reims-util`）。
- **`reims-go`（本仓库）**：桌面应用、命令行包装与便携运行时打包/分发流水线，提供开箱即用的环境体检、离线装机、硬件调优、Guest Tools、恢复点与 CoW 派生能力。

## 存储与产物边界

1. **大体积文件严禁入库**：便携运行时包、macOS 安装包、`.qcow2` 磁盘与快照一律保存在用户或开发者本地指定的 `<DataRoot>`（推荐非系统盘），不得提交到仓库。
2. **临时文件及时清理**：打包草稿、一次性测试目录使用完后清理，不留在仓库工作区。

## 事实核验与安全规则

1. **上游行为以一手源码为准**：引用 `reims-ctl` / `reims-vgpu` 行为时核对对应上游 commit 与 `文件:行号`；未实测项显式标注「待验证」。
2. **人工确认红线**：UAC 提权启用 WHPX、重启 Windows、macOS 图形安装向导、向上游提交 PR、将运行时升级为 `stable` 正式发布，均须由人确认触发。自动化例外：[`.github/workflows/build-runtime.yml`](.github/workflows/build-runtime.yml) 每日从上游构建，通过 `alpha` 准入检查后自动发布为 GitHub 预发布（`alpha` 通道），并自动清理较旧的未升级 `alpha` 预发布。
3. **敏感与专有内容零入库**：严禁提交 SMC OSK、SMBIOS 真实序列号、MAC 地址、任何 Apple IPSW / BaseSystem / 解密固件或闭源二进制。
4. **对上游的修改只走补丁队列**：不长期维护 fork。补丁放 [`patches/`](patches/)，顺序与状态统一在 [`patches/series.txt`](patches/series.txt) 与 [`patches/README.md`](patches/README.md) 维护，目标是清零。补丁打不上就停下报告，不要自动改写补丁。
5. **运行时包如实声明来源**：`manifest.json` 必须写清上游各仓库 commit 与实际应用的全部补丁；带补丁的包不得宣称为纯上游构建。
6. **默认用户只拿 `stable` 通道**：CI 产物先入 `alpha`，经真实宿主冒烟并人工确认后才升为 `stable`（见 [`docs/portable-runtime-spec.md`](docs/portable-runtime-spec.md)）。
7. **配置写入只走 `reims-ctl set`**：不直接改写 `vm.toml`，保证上游校验与 OpenCore 重建生效（见 [`docs/design-guidelines.md`](docs/design-guidelines.md)）。
8. **文档维护纪律**：`docs/` 只存放当前生效的长期文档，使用单一事实来源；不写私人本机路径、日期补丁式叙事、易过时的伪代码/ASCII 草图；一次性排查、审视与排期记录留在 Issue 或 PR 中。

## 开源合规边界

- `reims-go` 自身代码（Go 后端与前端外壳）采用 [Apache-2.0](LICENSE) 协议。
- 运行时组件（QEMU、`reims-ctl` / `reims-vgpu` / `metal2vulkan` 及 MSYS2 CLANG64 / libva 动态库）以独立子进程和独立压缩包形式集成。公开仓库通过 GitHub Release 分发运行时时，每个运行时 Release **必须**同处附带对应源码包（含本地补丁与 MSYS2 copyleft 源码）及完整许可证文本（[`NOTICE.md`](NOTICE.md) / `licenses/`），详见 [`docs/portable-runtime-spec.md`](docs/portable-runtime-spec.md)。
- 不打包、不托管任何 Apple 系统文件；macOS 安装包与恢复镜像均由用户端直连 Apple 服务器获取或本地导入。

## 文档导航

- [`README.md`](README.md) / [`README.en.md`](README.en.md) — 项目总览、核心特性与快速开始（中英双语）
- [`CHANGELOG.md`](CHANGELOG.md) — 应用版本更新日志
- [`docs/roadmap.md`](docs/roadmap.md) — 公开路线图与近期重点
- [`docs/architecture.md`](docs/architecture.md) — 系统架构、模块职责与安全边界
- [`docs/design-guidelines.md`](docs/design-guidelines.md) — 产品与界面设计规范（配置原语、状态模型、视觉与文案）
- [`docs/portable-runtime-spec.md`](docs/portable-runtime-spec.md) — 便携运行时打包、发布通道与合规规范
- [`docs/plugin-architecture.md`](docs/plugin-architecture.md) — 插件系统架构与扩展接口规范
- [`patches/README.md`](patches/README.md) — 上游临时补丁队列与 PR 跟踪
