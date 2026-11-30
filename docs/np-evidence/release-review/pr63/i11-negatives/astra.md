# #63 I11 八项负向独审

**裁决：八项负向均按预期拒绝。** GitHub 原生 push 运行第 1 次尝试的终态为 `failure`，8 个作业全部失败，0 个取消、0 个跳过。逐项查验作业步骤和原始日志，八个作业都只有 `Run frozen probe natively` 失败，runner 均记录退出码 1。[查看工作流运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670)

**实际执行版本。** 分支 `codex/np-pr63-i11-neg8` 的包装提交为 `947fa6ddad9993e565a90c3e71ae94795d6e2b7f`。GitHub 提交记录与本地 Git 对象均显示其唯一父提交为候选 `61bcc9fb8b49e78f1c2df68563a290277b9f473f`，唯一改动是新增本轮工作流。八份原生日志各自记录了检出的包装 SHA、直接父提交检查、分离检出和最终 RUN_SHA；八项均在干净候选树上执行。下表命令均由 bash 调用，脚本目录为 `scripts/np-ci/`。

| 探针命令 | 原生退出码及原因 | 已核实的拒绝条件 | 原生作业 |
|---|---|---|---|
| `early-pg.sh missing-pg` | 1 · `M2_PG_UNAVAILABLE` | 不启动专属 PG，身份查询连接失败。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784821569) |
| `early-pg.sh missing-dsn` | 1 · `M2_DSN_MISSING` | 移除连接配置，在连接数据库前拒绝。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822069) |
| `early-pg.sh skip` | 1 · `M2_REQUIRED_TEST_SKIPPED` | 临时编译覆盖使必需的并发草稿与历史测试跳过；事件检查器捕获 skip。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822240) |
| `early-pg.sh partial` | 1 · `M2_REQUIRED_TEST_MISSING` | 只选择冻结键与类型的 schema 测试，缺少必需的并发草稿与历史测试。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822157) |
| `early-pg.sh none` | 1 · `M2_NO_TESTS` | 选择不存在的测试名，事件集中没有任何测试运行。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822148) |
| `i11-fuzz-probe.sh fuzz-unknown` | 1 · `I11_FUZZ_PREFLIGHT_REJECTED` | 预检收到 unknown 类型，原生日志先输出“未知 test_type”。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822086) |
| `i11-fuzz-probe.sh fuzz-selected-failed` | 1 · `I11_FUZZ_SUMMARY_REJECTED fuzz-selected-failed` | 选中的 validators 合成结果为 failure，即使带有 verified=true 仍遭拒绝。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822078) |
| `i11-fuzz-probe.sh fuzz-missing-proof` | 1 · `I11_FUZZ_SUMMARY_REJECTED fuzz-missing-proof` | 选中的 validators 合成结果为 success，但没有 verified 回执，汇总拒绝。 | [日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784821993) |

**适用边界。** skip、partial、none 在专属 PostgreSQL 16.14 准备完成后走真实 `go test -json -race -count=1 -tags np_m1_pg`。按冻结检查器的分支顺序，三者都已越过 Go 非零退出和测试失败检查，最终由事件完整性检查返回非零。原始 Go 事件留在作业临时目录，Astra 核对的是原生拒绝标记及其对应源码。其余两项 PG 探针在 Go 测试前结束。三项 fuzz 探针实际执行候选 fuzzing.yml 的预检或汇总 shell，输入参数和作业结果为合成数据；本轮没有运行 Go fuzz 目标，也没有产生新的目标通过回执。此裁决仅覆盖上述八种负向条件。

署名：6.2 Astra · 独立只读复核
