# 测试

在仓库根目录运行。测试入口需要 Node.js 22+。前端测试首次运行前执行 `pnpm --dir frontend install --frozen-lockfile`。

| 场景 | 命令 | 验证内容 |
| :--- | :--- | :--- |
| 改动一个或几个 Go 包 | `node scripts/test.mjs quick go ./internal/app ./internal/qmp` | 指定包的测试，可命中 Go 缓存 |
| 改动前端 | `node scripts/test.mjs quick frontend` | 界面逻辑、国际化、架构约束和静态检查 |
| 改动持久化或升级 | `node scripts/test.mjs quick storage` | 配置和数据目录、迁移及插件状态存储，使用真实临时文件 |
| 改动调试工具 | `node scripts/test.mjs quick tooling` | 临时目录和工单工具自测 |
| 跨模块改动或提 PR | `node scripts/test.mjs ci` | 前端测试和类型检查、`cmd/`、`internal/`、`pkg/`、`scripts/` 下的 Go 测试与 vet、调试工具自测 |
| 核对发布候选 | `node scripts/test.mjs release` | 使用 `desktop,production` 构建标签运行同一套 Go 检查，禁用测试结果缓存并随机化用例顺序 |
| Windows 桌面冒烟 | `node scripts/test.mjs webview2 build/bin/reims-go.exe` | 启动已构建的客户端，在真实 WebView2 中完成首启数据目录设置 |

GitHub CI 额外检查变更日志、工作区纪律、前端生产打包、Windows GUI 可执行文件的 `version` 输出与 WebView2 首启。`main` 的滚动版复用同一提交的 CI 测试，手动构建会跑 CI 测试并冒烟。带版本标签的发布先跑发布候选测试，再对待发布的 EXE 运行桌面冒烟。两个发布流程都在上传前验证实际 EXE 的版本、ZIP 内的文件和 SHA-256 校验和。

桌面冒烟需要已安装 WebView2 Runtime 的 Windows 桌面会话。测试通过 Windows UI Automation 填入独立的数据目录、点击继续，检查配置和目录指针落盘，并等待运行时设置页渲染。每次运行使用独立的 WebView2 配置目录。失败时，测试入口打印保留的目录，应用日志在其中的 `app.log`。

## 并发和速度

每次调用在 `.debug/tmp/` 创建独立的运行目录。Go 编译临时文件、测试夹具和应用状态都写入该目录，成功后清理，失败时保留路径。测试进程共享 `.debug/cache/` 下的 Go 构建缓存。新建监听服务应让 OS 分配端口，原生窗口等系统级资源也需要使用每次运行独有的标识。

Go 包并发默认为可用 CPU 数与 4 的较小值。多个 Agent 同时跑 Go 套件时，可通过 `REIMS_TEST_JOBS` 分配预算，例如 PowerShell 中用 `$env:REIMS_TEST_JOBS = '2'`。依赖安装和生成生产包由工作流单独执行。同一工作树需要同时生成产物时，为每个构建使用独立工作树。

## 覆盖和后续改进

- 前端的任务排序、过期事件和键盘映射由生产逻辑模块直接验证。涉及 React 交互时，优先补一条用户可观察的场景，例如切换 VM 时旧请求返回，避免按源码行或正则提取组件代码执行。
- Go 单包验证业务规则，跨层测试保留真实接口处的代表性用例，包括 Wails 桥接、QMP、HTTP、子进程与数据迁移。异步用例用完成信号或 `testing/synctest` 验证顺序，超时用于报告卡住的测试。
- 当前持久化使用文件。`config`、`dataroot`、`datamigrate` 和 `plugin` 测试验证真实磁盘读写、旧数据迁移、重开状态、备份和损坏处理。新增 SQL 存储时，在持久化测试中使用每次运行独立的数据库，覆盖迁移与事务失败。
- 真实 `reims-ctl`、`qemu-img`、OpenCore 及安装镜像用例依赖各自的 `REIMS_GO_TEST_*` 输入，常规档位会跳过它们。发布涉及虚拟机或运行时时，需要在 Windows 主机验证受影响的路径，例如 VM 开关机或磁盘操作。
