# PR #52 的 10 项失败与 6 项取消

范围为 GitHub 当前 PR 检查汇总。表中 16 项均来自 pull_request 作业。四个步骤为空的取消作业未取得原始日志，取消原因以各自 GitHub check-run annotation 为据。责任按职能建议，具体认领人待维护者确定。[逐项步骤、取消注释及日志指纹](verification.json)

## 失败

| 作业与原始记录 | 实际停点与证据 | 责任与关闭条件 |
| --- | --- | --- |
| [🎭 E2E Tests](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584687934/job/139107230670) | Playwright 1.60.0 无法在 ubuntu26.04-x64 安装 Chromium，浏览器用例未启动。 | 前端 CI：ee1db31 已固定 runner 并实跑 115 项；在拟合入树的 PR 事件复验 E2E。 |
| [Fuzzing测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584687926/job/139106193572) | go help 未匹配 fuzz，能力探测退出 1，快速 fuzz 命令未执行。 | Go CI：修正探测并实跑快速 fuzz 目标。 |
| [运行测试 (integration)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584687926/job/139106193428) | MySQL 初始化报 1045，数据库准备退出 1，集成测试未执行。 | Go CI：修复临时 MySQL 初始化凭据，复跑 integration 与 unit。 |
| [Fuzzing测试汇总报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139104980014) | TEST_TYPE=all；security、repositories、cache、comprehensive 上游失败，汇总校验退出 1。 | fuzz CI：先取得各选中目标的成功标记，再核对 all 汇总；八负向只证明门禁会拒绝异常。 |
| [完整Fuzzing测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386201) | 设置 Redis 时找不到 redis-server.service，退出 5，完整 fuzz 未运行。 | fuzz CI：提供可用隔离 Redis，复跑完整目标并核实成功证明。 |
| [安全组件Fuzzing (jwt-validation)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386275) | 设置 Redis 时找不到 redis-server.service，退出 5，JWT 目标未运行。 | fuzz CI：修复 Redis 准备后复跑 jwt-validation。 |
| [数据库Fuzzing (Fuzz_QueryBuilder_Where)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386178) | 设置数据库时报 MySQL 1045，退出 1，Where 目标未运行。 | fuzz CI：修复数据库准备，按名复跑 Where、Order、Like。 |
| [缓存Fuzzing (Fuzz_LayeredCache_Get)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386353) | 设置 Redis 时找不到 redis-server.service，退出 5，LayeredCache_Get 未运行。 | fuzz CI：修复 Redis 准备，并分别取得缓存矩阵各目标结果。 |
| [🔍 Code Quality](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584687893/job/139103174831) | 静态分析出现 errcheck、wrapcheck 等具体诊断，退出 1。逐行核对 4145 条带 Go 文件位置的 error 记录，其中 190 条位于相对 main 新增的 36 个文件。例如 intake_draft_revision.go 第 23、24 行有 errcheck 诊断，该文件在候选与 PR 头内容相同。计数按日志行，不是去重缺陷数；需在最终树重跑。 | 质量负责人：同 linter 配置与工具版本对比 main/候选，修复新增诊断，存量逐项登记处置。 |
| [检查PGO支持](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688151/job/139103175887) | Go 1.25.0 的 go build --help 管道未匹配 pgo，旧探测输出未启用后退出 1；试点 PGO 作业为绿。 | 性能 CI：修复旧能力探测并运行依赖作业；试点采样、构建成功可作旁证。 |

## 取消

| 作业与原始记录 | 实际停点与证据 | 责任与关闭条件 |
| --- | --- | --- |
| [运行测试 (unit)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584687926/job/139106193542) | integration 失败引发矩阵取消；unit 的数据库准备日志也已出现 MySQL 1045。 | Go CI：修复 MySQL 初始化，取得 unit 自身测试结果。 |
| [数据库Fuzzing (Fuzz_QueryBuilder_Order)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386216) | Where 失败引发矩阵取消；Order 的数据库准备日志也已出现 MySQL 1045。 | fuzz CI：数据库可用后独立核验 Order。 |
| [缓存Fuzzing (Fuzz_CacheService_SetWithExpiration)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386321) | LayeredCache_Get 失败引发矩阵取消；步骤列表为空，无本目标执行证据。 | fuzz CI：Redis 可用后核验 SetWithExpiration。 |
| [缓存Fuzzing (Fuzz_CacheService_SetAndGet)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386405) | LayeredCache_Get 失败引发矩阵取消；步骤列表为空，无本目标执行证据。 | fuzz CI：Redis 可用后核验 SetAndGet。 |
| [缓存Fuzzing (Fuzz_CacheService_ConcurrentAccess)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386356) | LayeredCache_Get 失败引发矩阵取消；步骤列表为空，无本目标执行证据。 | fuzz CI：Redis 可用后核验 ConcurrentAccess。 |
| [数据库Fuzzing (Fuzz_QueryBuilder_Like)](https://github.com/VanTam-CN/law-oa-go/actions/runs/45584688217/job/139103386381) | Where 失败引发矩阵取消；步骤列表为空，未取得 Like 目标执行证据。 | fuzz CI：数据库可用后独立核验 Like。 |
