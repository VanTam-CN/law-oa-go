# PR #62 集成验收

独立分支 `codex/np-pr61-integrate` 从 `d9d960f` 建立，PR head 为 `efb824f`。对 `main` 的测试合并提交为 `9e9f75d`，本地按同一对父提交重算得到同一棵树。与已审候选相比，仅有六个 CI 工作流、46 处分支条件增量；成功、失败与取消情况下的条件真值已经核对。已按旧版清单比对 125 个范围外文件的 Git 对象和模式。Hermes 工作项为 `t_d42ff5ea`。[Draft PR](https://github.com/VanTam-CN/law-oa-go/pull/62) · [测试合并提交](refs.json) · [范围](scope.json)

## 三项原生验收

三份日志均记录实际检出的测试合并提交为 `9e9f75d`。采信本 PR 首次运行的逐项记录。普通 E2E 按用例文件、标题和序号与冻结清单比对。I11 对照每个阶段的起止与退出码，再核对用例组和 PG 校验输出。fuzz 单独核对完整运行步骤中的目标开始记录与后续证明步骤签出的目标 PASS。

| 门禁 | 同树核验结果 | 日志与逐项记录 |
|---|---|---|
| 普通 E2E | Chromium 115 项通过，0 跳过、0 重试。后端就绪，构建预览返回 HTTP 200 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141657020812) · [逐例](e2e.json) |
| 完整 I11 | 17 个阶段退出码均为 0。浏览器组 34 例，含路线 B 4 例。来源从 0 到 3，回执从 0 到 4，受保护行 SHA-256 一致 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141654874603) · [阶段及 PG](i11.json) |
| 完整 fuzz | 15 个目标按基线顺序开始，15 个同名真实 PASS 回执按序产生，无重复。合成负向测试独立计数 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671964/job/141655000303) · [目标及回执](fuzz.json) |

## 剩余红灯与取消项

固定 head 对应六个 PR 工作流，四绿、两红。53 个作业终态为 33 成功、2 失败、18 跳过、0 取消。PR 合并引用下的缓存条数及本轮上传产物数均为 0。[逐作业与步骤](jobs.json) · [18 个跳过作业的条件和依赖](skipped-jobs.json)

1. Code Quality 的 Go 静态分析返回失败。与 #61 同一方式提取的 4,117 条诊断按文件、行号、规则和出现次数全部相同。4,110 条连列号和文案也相同；其余 7 对包括 6 对 goconst、1 对 revive。涉及的 Go 文件和静态检查配置没有变动。范围内原 20 个文件的 gci / goimports 均为 0。按已冻结的 Git 清单与本轮原生 gci 日志精确匹配，125 个路径均有诊断，125 个文件与候选的 Git 对象和模式均相同。历史临时清单中有两个路径缺少 test/ 前缀，曾仅匹配 123 项，本轮统一使用 Git 清单。[静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870) · [诊断差异与剩余状态](remaining.json)
2. CI/CD 的 PR 快速 fuzz 每目标 30 秒、并行度 2。快速步骤内先有 9 个目标通过，第 10 个 `Fuzz_CacheService_ConcurrentAccess` 在 30.05 秒返回 `context deadline exceeded`，清理成功，整步退出 1。随后 5 个目标未启动。另一完整作业在同一提交、60 秒/4 参数下签出全部 15 条回执。保留快速作业首次失败，进一步归因尚需证据。[首红日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432) · [快速作业逐目标核对](quick-fuzz.json)

PGO 的试点采样与构建作业成功。18 个跳过项见上表附件，覆盖事件不匹配的构建、部署及扩展测试，试点隔离的通知、覆盖率和 PGO 常规路径，以及其依赖。没有取消的作业。当前结论是指定三项验收通过，PR 保持 Draft，整体 CI 仍红。

GLM-Flash 的三项验收及快速 fuzz 首红摘要已经逐作业核对，四份原生日志散列与协调者独立下载一致。6.2 Astra 单独核对了指定门禁、静态诊断、取消与跳过项。[执行摘要](worker.json) · [独立审核](astra.md)
