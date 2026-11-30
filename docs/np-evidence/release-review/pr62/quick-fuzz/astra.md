# 6.2 Astra 独立只读终审 · Draft #62 快速 fuzz 工具链修复

**裁决：候选 `d6490da207d70640c05932eec51519de2f874399` 通过本轮 fuzz 专项终审。** Linux 受控对照复现了 Go fuzz 协调器在到期时误报失败的机制。候选在原快速参数下产生 15 项真实 Go PASS 和 15 条验收回执，完整工作流的 19 个作业全部成功。原 #62 的快速 fuzz 首红和静态分析红灯保留为原提交的结果。首红没有记录父、子 context 当时的内部状态，历史根因无法唯一确定。[候选差异](https://github.com/VanTam-CN/law-oa-go/compare/efb824f38a7be6c70c299bd55fff7e95fc5e62f7...d6490da207d70640c05932eec51519de2f874399) · [原快速首红](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432) · [候选快测](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365119807/job/141668933082) · [候选完整作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365070573/job/141668858059)

## 首红能定位到哪一步

原 `pull_request` 的 head 为 `efb824f38a7be6c70c299bd55fff7e95fc5e62f7`，原生作业检出的测试合并提交为 `9e9f75dca1536b171dbff9d54e40b900887df730`。运行器实际打印 **Go 1.25.14 linux/amd64**。在 30 秒、并行 2 的快速步骤内，前 9 个目标逐项 PASS。第 10 个目标 `Fuzz_CacheService_ConcurrentAccess` 在 30.05 秒报 `context deadline exceeded`，Go 与步骤均退出 1。清理成功，余下 5 个目标未启动。[原作业与日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432)

脚本在 `./internal/cache/` 中以锚定的 `-run`、`-fuzz` 选择该函数。目标对过长输入执行 skip，其余输入创建带前缀的 CacheService 并调用 `buildKey` 格式化字符串。这条目标路径未执行 Redis 读写或启动并发任务。日志证明了目标、时限和失败症状，不能据此诊断缓存死锁或运行器环境故障。[原目标](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/cache/cache_test.go#L241) · [buildKey](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/cache/cache.go#L92) · [运行脚本](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/scripts/fuzzing_test.sh#L128)

## 上游机制与 Linux 对照

Go 协调器为限时 fuzz 建立有截止时间的父 context，再派生工作进程的子 context。父状态已记录到期而子状态尚未收到取消时，Go 1.25.14 的停止判断可能把正常到期作为错误返回。已核对官方修复提交以及两个发布标签的实际源码。1.27.4 的判断同时检查父 context 的错误状态。版本判断依据发布源码和运行时版本。[Go issue #75804](https://github.com/golang/go/issues/75804) · [官方修复提交](https://github.com/golang/go/commit/5a957dc766aed011cdfe7c953987a2ff86c0829c) · [1.25.14 源码](https://github.com/golang/go/blob/go1.25.14/src/internal/fuzz/fuzz.go#L107) · [1.27.4 源码](https://github.com/golang/go/blob/go1.27.4/src/internal/fuzz/fuzz.go#L129)

四个诊断作业都实际检出 `efb824f38a7be6c70c299bd55fff7e95fc5e62f7`，使用同一缓存目标、原包路径、30 秒及两个工作进程。下表取自各作业的诊断结果行，退出码属于实际 Go 进程。诊断作业按预期观察值验收，因此旧版窗口组观察到失败时，该诊断作业本身成功。[Linux 诊断运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409)

| 对照组 | 工具链 | 内部窗口观测 | 目标结论 | Go 退出码 |
|---|---|---|---|---:|
| [原版自然运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409/job/141667842211) | 1.25.14 | 无窗口探针 | PASS，一次自然运行未见到期报错 | 0 |
| [旧版受控窗口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409/job/141667842535) | 1.25.14 | 父已到期、子错误仍为空 | FAIL，出现相同到期报错 | 1 |
| [同版仅替换上游判断](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409/job/141667842509) | 1.25.14 | 与旧版相同的窗口及观测设置 | PASS | 0 |
| [发布版受控窗口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409/job/141667842538) | 1.27.4 | 同样观测到该窗口 | PASS | 0 |

同版本的两组在相同观测条件下，仅替换上游判断便从 1 变为 0。这支持对受控机制的归因。自然组只有一次观测，不能估计发生频率；原首红也没有该窗口的观测值。[四组作业与诊断定义](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409)

## 两行改动与错误传播

候选的直接父提交为 `efb824f38a7be6c70c299bd55fff7e95fc5e62f7`。逐文件差异及解析后的工作流比对一致，共两个文件各替换一行。CI/CD 工作流仅固定 fuzz 作业的 Go 版本为 1.27.4，其他作业沿用原配置；专用 fuzz 工作流将共享 Go 版本从 1.25.0 固定为 1.27.4，覆盖矩阵和完整作业。前一项也适用于该 CI/CD fuzz 作业在其他事件下选中的步骤。本轮没有验证其 120 秒分支。[CI/CD 工作流](https://github.com/VanTam-CN/law-oa-go/blob/d6490da207d70640c05932eec51519de2f874399/.github/workflows/ci-cd.yml#L315) · [专用 fuzz 工作流](https://github.com/VanTam-CN/law-oa-go/blob/d6490da207d70640c05932eec51519de2f874399/.github/workflows/fuzzing.yml#L37)

**这两行是覆盖两个独立工具链入口的最小范围改动。** 运行脚本、目标代码、退出码处理、回执检查、时限及并行度均无差异。候选未加重试、延时或失败豁免。诊断组用于观察调度窗口的临时设置仅存在于诊断工作流。快测还用一个真实 Go 测试运行合成断言失败，检查目标 FAIL、断言标记、退出码 1 及该目标没有 PASS 行。[候选差异](https://github.com/VanTam-CN/law-oa-go/compare/efb824f38a7be6c70c299bd55fff7e95fc5e62f7...d6490da207d70640c05932eec51519de2f874399) · [失败对照所在作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365119807/job/141668933082)

## 候选原生验收

| 独立核对项 | 快速作业 | 完整作业 |
|---|---|---|
| 事件与源码 | 独立 `workflow_dispatch` 验收入口，派发 head 为 `f83ee2583877bb9d71aa6df59c65672bc41e6edf`，实际 checkout 为候选 `d6490da` | 专用 `workflow_dispatch`，派发与实际 checkout 均为候选 `d6490da` |
| 工具链与参数 | Go 1.27.4 linux/amd64，30 秒／并行 2。对比确认快速步骤与原 PR 命令相同 | Go 1.27.4 linux/amd64，60 秒／并行 4 |
| 正式回执 | 仅在快速运行步骤内提取 15 条 Go 自身的目标 PASS，后续验收步骤另有同序 15 条 PASS 回执；已排除前置能力探测 | 完整执行步骤 15 条 START，后续验收步骤 15 条同序 PASS。另逐个核实 15 个矩阵作业的检出、工具链和回执。全工作流 19/19 成功 |
| 特别核查 | 原首红目标第 10 项 PASS。单独的合成断言对照返回 1，未计入 15 项 | 合成诊断回归与正式运行分属不同步骤，回归输出未计入 15 项 |

从固定来源的全量脚本取得下列顺序，再与快测原生 Go 行、快测验收回执、完整 START、完整验收回执四个序列逐项比较，全部相同。[快速作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365119807/job/141668933082) · [完整作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365070573/job/141668858059) · [完整工作流 19 项](https://github.com/VanTam-CN/law-oa-go/actions/runs/46365070573)

| 1–5 | 6–10 | 11–15 |
|---|---|---|
| 1. `Fuzz_JWTKeyManager_ValidateToken` | 6. `Fuzz_QueryBuilder_Like` | 11. `Fuzz_LayeredCache_Get` |
| 2. `Fuzz_CaseValidator_Validate` | 7. `Fuzz_QueryBuilder_Order` | 12. `Fuzz_WorkerPool_SubmitTask` |
| 3. `Fuzz_ClientValidator_Validate` | 8. `Fuzz_CacheService_SetAndGet` | 13. `Fuzz_CircuitBreaker_Execute` |
| 4. `Fuzz_LawyerValidator_Validate` | 9. `Fuzz_CacheService_SetWithExpiration` | 14. `Fuzz_RateLimiter_Allow` |
| 5. `Fuzz_QueryBuilder_Where` | 10. `Fuzz_CacheService_ConcurrentAccess` | 15. `Fuzz_ConcurrentService_SubmitTask` |

## 保护范围与静态边界

Git 固定清单的 **125/125** 个不同路径在来源与候选树上均存在，模式、类型及对象 ID 逐项一致。另从**原 #62** 静态作业日志复核到 4,117 条带位置和规则的诊断，按完整路径与固定清单精确匹配，125/125 个文件有 `gci` 诊断。候选本轮没有新的静态分析作业，4,117 和 125/125 是历史静态结果。历史未更正的临时清单不作主指标。[固定清单](https://github.com/VanTam-CN/law-oa-go/blob/8fdea898f2dce1a0a134044a996d752f0726401b/docs/np-evidence/release-review/pr60/imports/scope.json) · [原静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870)

**独审方式。** Astra 自行读取 Git 对象、官方发布源码、GitHub 作业元数据及原生日志，执行逐步解析、序列和范围断言，再与协调者四份摘要交叉核对。对照试验、合成断言和正式 fuzz 均由上述 Linux Actions 执行。本机未重演窗口或重跑这两套候选测试。本轮未修改工作树、派发 CI、合并、部署或试用。
