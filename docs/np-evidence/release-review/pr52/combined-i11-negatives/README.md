# 集成候选 I11 八项负向探针

**验收通过。** 固定应用 [ee1db31](https://github.com/VanTam-CN/law-oa-go/commit/ee1db311682410653e6129c985c52efa3ef91a97)，独立验证分支 `codex/np-combined-i11-neg8`，Hermes `t_290fb86e`。GLM-Flash 触发的 [GitHub 运行 46237135642，attempt 1](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642) 终态为 failure，八个矩阵作业全部按预期失败。[逐作业身份、失败步骤、退出码及日志指纹](verification.json)

工作流提交 `8da5866d664b326c8fc06c3d0bc44dae76d7f81c` 是应用提交的直接子提交，仅新增一个工作流文件。与旧验证入口相比，仅替换触发分支与固定应用 SHA。每个作业先校验工作树和候选身份，再切回候选运行原脚本。协调者分别读取八份原始日志，核对检出身份、实际探针命令、唯一预期标记及随后出现的退出码。八项均在 `Run frozen probe natively` 失败，工具检查通过，作业无取消。三项 fuzz 探针以合成工作流输入或结果测试预检和汇总逻辑。

| 探针及原始作业 | 故障条件 | 错误标记 | 退出码 |
| --- | --- | --- | ---: |
| [missing-pg](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543867) | 未启动专属 PostgreSQL，连接校验失败 | `M2_PG_UNAVAILABLE` | 1 |
| [missing-dsn](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543913) | 移除测试 DSN，配置前置检查拒绝 | `M2_DSN_MISSING` | 1 |
| [skip](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543863) | 临时编译覆盖使必需的并发草稿测试跳过 | `M2_REQUIRED_TEST_SKIPPED` | 1 |
| [partial](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543859) | 只选择 schema 测试，缺少必需的并发草稿用例 | `M2_REQUIRED_TEST_MISSING` | 1 |
| [none](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543935) | 选择不存在的测试名，实际运行集合为空 | `M2_NO_TESTS` | 1 |
| [fuzz-unknown](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543708) | 未登记的测试类型被预检拒绝 | `I11_FUZZ_PREFLIGHT_REJECTED` | 1 |
| [fuzz-selected-failed](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543868) | 选中的 validators 作业报告失败，即使提供 verified 标志也被拒绝 | `I11_FUZZ_SUMMARY_REJECTED fuzz-selected-failed` | 1 |
| [fuzz-missing-proof](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642/job/141265543912) | 选中的 validators 作业报告成功，但缺少 verified 证明 | `I11_FUZZ_SUMMARY_REJECTED fuzz-missing-proof` | 1 |

6.2 Astra 对八份原始作业日志、候选脚本与工作流独立只读复审，确认 8/8 项均命中各自预期故障。三项测试集合探针在一次性 PG 16.14 上越过数据库初始化后，由 Go 事件检查器给出标记。两项 fuzz 汇总探针使用合成结果执行候选的实际汇总脚本；真实 fuzz 作业及 GitHub 作业间传递结果的完整链路未在本轮运行。

缓存定向及完整 I11 正向的结果另见[同一候选的正向验收](../combined-cache-i11/README.md)。4173 构建预览登录并读取本人草稿在此候选上仍为 `NOT_RUN`。PR #52 合并、部署和真实试用继续 HOLD。
