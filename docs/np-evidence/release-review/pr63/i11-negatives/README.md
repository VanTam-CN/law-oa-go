# #63 固定候选的八项 I11 负向验证

**8/8 按预期报红，本项验收通过。** GitHub Actions 运行 46400328670（push，attempt 1）及其 8 个作业的结论均为 failure。每个作业只有运行探针的步骤失败；准备和身份核验成功，退出码均为 1。没有取消作业，没有上传产物。[原生运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670) · [逐份日志指纹与执行身份](verification.json)

独立验证分支 `codex/np-pr63-i11-neg8` 上的 `947fa6d` 是 `61bcc9f` 的直接子提交，仅新增一个验证入口。相对旧入口仅换了分支名与固定 SHA。每个作业验证父提交和变更路径后，切回干净的 `61bcc9f` 执行。协调者逐份读取原始日志，核对运行提交、实际命令、唯一预期标记及其后的退出行。Hermes 为 `t_e7415faf`。

| 探针 | 故障条件 | 实际错误标记 |
|---|---|---|
| [missing-pg](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784821569) | 不启动 PostgreSQL，连接检查失败 | `M2_PG_UNAVAILABLE` |
| [missing-dsn](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822069) | 清除测试 DSN，在启动测试前被拒绝 | `M2_DSN_MISSING` |
| [skip](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822240) | 通过临时编译 overlay 跳过必测并发用例 | `M2_REQUIRED_TEST_SKIPPED` |
| [partial](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822157) | 只运行 schema 组，漏掉必测并发用例 | `M2_REQUIRED_TEST_MISSING` |
| [none](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822148) | 选择不存在的测试名，实际测试集合为空 | `M2_NO_TESTS` |
| [fuzz-unknown](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822086) | 测试类型未登记，被候选预检拒绝 | `I11_FUZZ_PREFLIGHT_REJECTED` |
| [fuzz-selected-failed](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784822078) | 选中的 validators 作业报失败，即便提供 verified 标志仍被拒 | `I11_FUZZ_SUMMARY_REJECTED fuzz-selected-failed` |
| [fuzz-missing-proof](https://github.com/VanTam-CN/law-oa-go/actions/runs/46400328670/job/141784821993) | 选中的 validators 作业报成功，但没有 verified 证明 | `I11_FUZZ_SUMMARY_REJECTED fuzz-missing-proof` |

三个测试集合探针在独立 PG 16.14 夹具中运行，由 Go 事件检查器判断。三个 fuzz 探针把受控输入交给候选实际使用的预检或汇总脚本；真实快速及完整 fuzz 的逐目标结果沿用 #63 自身的原生作业。本轮零产物以该运行的 GitHub artifacts 列表为据。[真实 fuzz 与 I11 正向结果](../integration/README.md)

这次验证补齐当前候选的负向证据。#63 自身的 Code Quality 红灯仍按原放行评审处置。[放行评审](../release/README.md)

GLM-Flash 触发独立分支运行，协调者复核，6.2 Astra 独立读取第 1 次尝试的作业与日志，并对照检查器源码确认八项拒绝原因。[署名独审](astra.md)
