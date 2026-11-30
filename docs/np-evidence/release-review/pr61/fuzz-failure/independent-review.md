# Law OA #61 独立只读审核

**最终候选通过本次独立只读审核。** 旧轮发现的退出码覆盖已通过独立复测。最终候选的原生完整作业按基线顺序启动 15 个目标，后续验收步骤为同一 SHA 的这 15 个目标逐项签出成功回执。[最终 Actions run](https://github.com/VanTam-CN/law-oa-go/actions/runs/46343872942) · [完整 Fuzzing 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46343872942/job/141601662104)

| 对象 | 确认值 |
|---|---|
| 基线 | `7885c5d3859cd578739cd85d234b26dc7ee15de1` |
| 旧候选 | `a76a6bfccfb230369c8746b8396876e3362c11d7` |
| 最终候选（运行元数据与实际检出一致） | `d9d960f67bec9d123a62d64551e72ba7a21ef4eb` |
| 分支及派发 | `codex/np-pr61-fuzz-evidence`，`workflow_dispatch`，attempt 1 |
| 原生运行 | `all`、每目标 60 秒、并行度 4，19 个作业成功，汇总成功，上传的 Actions artifacts 为 0 |
| 完整测试步骤（UTC） | 2026-11-30T02:56:38Z 至 2026-11-30T03:13:18Z，回执步骤于 2026-11-30T03:13:18Z 完成 |

## 双重失败阻塞的处置

旧轮首个目标在输出本目标 PASS 行后返回 47。清理成功时整步返回 47，清理同时返回 19 时整步变为 19，公开目标事件仍为 47。已即时通报并保留[旧轮记录](initial-independent-review.md)。旧 run [46343289863](https://github.com/VanTam-CN/law-oa-go/actions/runs/46343289863) 的完整作业成功，也有同序 15 START、15 PASS。 最终结论只使用上表的新 SHA 和新 run。

新提交在 EXIT 入口保存进入清理前的状态。清理失败单独产生 `FUZZ_RUN_FAIL reason=cleanup_failed exit=19`。独立注入目标失败 47 与清理失败 19，得到两个按序事件，整步仍为 47，随后 14 个目标均未调用。全部目标成功、仅清理失败时，整步为 19，公开流出现一次运行级失败，回执步骤未进入。另测写入失败 74 加清理失败 19，整步为 74。[候选脚本的清理逻辑](https://github.com/VanTam-CN/law-oa-go/blob/d9d960f67bec9d123a62d64551e72ba7a21ef4eb/scripts/fuzzing_test.sh#L55-L69)

## 本地独立自跑

从指定 Git 对象读取全量执行和回执命令，在工作树外的独立临时目录中运行。临时 Go 模块只含合成字符串与断言，使用 Go 1.25.6、每目标 1 秒、并行度 1。两个真实 Go 用例分别让选中目标触发合成断言、让 15 个合成目标全部通过。其他用例以受控进程注入退出状态，清理故障均为合成注入。每例核对实际调用的包、锚定的运行及 fuzz 参数、顺序、公开输出全文和整步退出状态。另独立运行了候选自带的六例回归。

| 独立输入 | 故障目标 | 原因 / 事件码 | 整步退出 | 实调 / 后续未调 | 绿灯回执 |
|---|---|---|---:|---:|---:|
| 输出本目标的 PASS 行和模拟回执后，目标非零退出 | Fuzz_ConcurrentService_SubmitTask | go_test_nonzero / 47 | 47 | 15 / 0 | 0 |
| 成功退出，仅输出近似目标的 PASS | Fuzz_QueryBuilder_Order | missing_pass / 1 | 1 | 7 / 8 | 0 |
| 合成超时特征行 | Fuzz_CacheService_SetAndGet | go_test_timeout / 29 | 29 | 8 / 7 | 0 |
| 日志写入失败 | Fuzz_WorkerPool_SubmitTask | log_write_failed / 74 | 74 | 12 / 3 | 0 |
| 近似目标的 FAIL 行，目标非零退出 | Fuzz_ClientValidator_Validate | go_test_nonzero / 51 | 51 | 3 / 12 | 0 |
| 首个目标失败，随后清理再次失败 | Fuzz_JWTKeyManager_ValidateToken | go_test_nonzero / 47，cleanup_failed / 19 | 47 | 1 / 14 | 0 |
| 全部目标成功，仅清理失败 | — | cleanup_failed / 19 | 19 | 15 / 0 | 0 |
| 写入失败，随后清理再次失败 | Fuzz_QueryBuilder_Like | log_write_failed / 74，cleanup_failed / 19 | 74 | 6 / 9 | 0 |
| 真实 Go 执行合成种子断言 | Fuzz_CacheService_ConcurrentAccess | target_failed / 1 | 1 | 10 / 5 | 0 |
| 15 个真实 Go 合成目标全部成功 | — | — | 0 | 15 / 0 | 15 |

公开事件和私有合并输出分开采集。每次执行都在私有输出检出该例的独立标记，公开标准输出逐行等于预期事件，公开标准错误为空。失败进程即使输出与本目标完全相符的 PASS 和模拟回执，也得不到成功回执或 `verified=true`。本地按 Actions 的成功条件调用回执步骤，另逐项检查工作流确实采用默认成功条件。仅清理失败一例中，15 个目标均运行成功，最终仍阻断回执。全绿合成例逐文件核对真实 Go 本目标 PASS 行，再核对验收器输出 15 个回执、15 行摘要、一次 `verified=true`。此处 15 个目标的实现是独立合成夹具。

## 原生作业与基线清单

从 GitHub 只读取得指定 attempt 的作业状态及分步骤日志。在完整作业检出步骤核对 `git log -1 --format=%H` 的实际输出。从完整执行步骤和后续验收步骤中分别提取真实运行输出，排除 Actions 回显的命令及环境、合成回归步骤和矩阵作业。执行步骤公开输出正好为 15 行 START，回执步骤正好为 15 行 PASS，两个序列各无重复、遗漏、额外行或 FAIL。按 START 到下一次 START（末项到运行步骤结束）的 UTC 时间戳取整，各段为 60 至 109 秒，包含进程启动及脚本开销。对应的默认成功条件、逐目标私有日志精确 PASS 检查及最终汇总均已核对。托管逐目标原始 Go 输出由 runner 保留在临时目录，独审读取了原生工作流回执和步骤结论。

| 基线顺序 | 目标 | 完整执行 / 验收步骤 |
|---:|---|---|
| 1 | `Fuzz_JWTKeyManager_ValidateToken` | START / PASS |
| 2 | `Fuzz_CaseValidator_Validate` | START / PASS |
| 3 | `Fuzz_ClientValidator_Validate` | START / PASS |
| 4 | `Fuzz_LawyerValidator_Validate` | START / PASS |
| 5 | `Fuzz_QueryBuilder_Where` | START / PASS |
| 6 | `Fuzz_QueryBuilder_Like` | START / PASS |
| 7 | `Fuzz_QueryBuilder_Order` | START / PASS |
| 8 | `Fuzz_CacheService_SetAndGet` | START / PASS |
| 9 | `Fuzz_CacheService_SetWithExpiration` | START / PASS |
| 10 | `Fuzz_CacheService_ConcurrentAccess` | START / PASS |
| 11 | `Fuzz_LayeredCache_Get` | START / PASS |
| 12 | `Fuzz_WorkerPool_SubmitTask` | START / PASS |
| 13 | `Fuzz_CircuitBreaker_Execute` | START / PASS |
| 14 | `Fuzz_RateLimiter_Allow` | START / PASS |
| 15 | `Fuzz_ConcurrentService_SubmitTask` | START / PASS |

这份名单从基线工作流的完整验收命令独立取得，再与基线脚本的调用顺序交叉核对。以每个名称后加一个 LF 的 UTF-8 字节串计算 SHA-256，基线、托管 START 名称序列、托管 PASS 名称序列均为 `df3c45889e14cd5bbf9987999581791ab0676301d0c9571d6cb89157dc80f69e`。15 个名称在源码中各有一个定义，分布在 5 个未变更的测试文件。

## 改动范围与外部佐证

基线到最终候选只改变 `.github/workflows/fuzzing.yml`、`scripts/fuzzing_test.sh`、`scripts/np-ci/fuzz-evidence-regression.sh`。对 `8fdea89:docs/np-evidence/release-review/pr60/imports/scope.json` 中的 `newly_flagged_outside_20` 去重并逐路径比对 Git 树。清单 blob 为 `37e43765a7dc11e19809497b1bd69125d0b0b002`，125 个路径两端全部存在，模式和对象 ID 一致。其余 8 个工作流作业，以及触发、权限、依赖和既有回执命令均一致。原有六种合成故障场景的调用参数和顺序另与基线脚本实跑对照，其中双重失败的退出码变化是本轮修复目标。

对提供方的 `synthetic-matrix.json` 和 `boundary.json` 复核了提交标识、五种故障记录、目标前缀、可见内容与保护清单，另核对 `cleanup-matrix.json` 中双重失败修复前后的 19 → 23 和仅清理失败的 19。这些数值归于提供方，上表中的 47、29、74、51、真实断言等来自独立夹具。候选自带回归的全绿使用替身输出，原生完整作业的 15 条 PASS 均取自单独的验收步骤。

**适用边界。** 结论覆盖指定 SHA 的完整 fuzz 证据、受控故障及保护范围。故障原因表示命中的受控分类或日志特征，超时用例为特征注入。整套成功判定依赖当前工作流的步骤门控及受信运行日志。原 #61 历史失败的原始原因仍未确定。本次未触发 CI、未修改 Git、Hermes 或工作树，未合并、部署或试用。原始日志仅在临时目录或内存中处理。
