# PR #67 测试合并提交的 I11 负向验收

**8/8 出现预期拒绝。** 独立验证分支 `codex/np-pr67-i11-neg8` 的提交 `2acabecbc12a` 仅新增探针工作流。与参考入口 `947fa6d` 相比，只替换触发分支和固定 SHA。八个作业均验证了直接父提交，然后切换到干净的 `e6484a2132337f37f7416920ae8ec8b164bb84f5`，对应树 `23be048c9b133390b47b1a2606c1faf5ceec3c31`。[GitHub Actions 首轮原始运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640)

所有作业均在 `Run frozen probe natively` 步骤失败，退出码为 1。协调者逐份核对执行 SHA、命令、错误标记和其后的退出行；准备步骤通过，零取消，运行产物为 0。下表链接可打开每项的原始日志。

| 探针 | 触发的拒绝条件 | 日志标记 |
|---|---|---|
| [missing-pg](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533700) | 缺少 PostgreSQL，连接检查失败 | `M2_PG_UNAVAILABLE` |
| [missing-dsn](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533668) | 缺少测试 DSN，准备阶段终止 | `M2_DSN_MISSING` |
| [skip](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533710) | 必测并发用例被标记跳过 | `M2_REQUIRED_TEST_SKIPPED` |
| [partial](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533634) | 只运行 schema 组，缺少必测并发用例 | `M2_REQUIRED_TEST_MISSING` |
| [none](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533995) | 选择不存在的用例，运行集合为空 | `M2_NO_TESTS` |
| [fuzz-unknown](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533069) | 预检拒绝未知测试类型 | `I11_FUZZ_PREFLIGHT_REJECTED` |
| [fuzz-selected-failed](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533711) | 选中作业失败，即使提供 verified 仍被拒绝 | `I11_FUZZ_SUMMARY_REJECTED fuzz-selected-failed` |
| [fuzz-missing-proof](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533658) | 选中作业成功，缺少 verified 证明 | `I11_FUZZ_SUMMARY_REJECTED fuzz-missing-proof` |

GitHub 在采集时给 `fuzz-selected-failed`（作业 143420533711）同时返回了顶层状态 `in_progress`、结论 `failure` 和结束时间。八个步骤均已完成，探针步骤失败，日志中记录了专属拒绝标记与退出码 1，最后的清理步骤成功，整次运行也已结束。JSON 保留了这些原始字段。

PG 和用例集合探针使用候选原生脚本；需要数据库的三项使用一次性 PostgreSQL 16.14。三个 fuzz 探针将合成作业结果或类型送入候选的实际预检和汇总规则。快速及完整 fuzz 的正向执行证据保存在父目录。[逐项回执与原始日志 SHA-256](verification.json) · [6.2 Astra 独立审核](astra.md)

Hermes `t_16a8f163`。本轮补齐固定树的八项负向验证。PR #67 的 Code Quality 失败仍单列，合并和发布决定另行处理。[既有正向验收与静态差异](../README.md)

[glm-flash 执行回执](glm-flash.json)
