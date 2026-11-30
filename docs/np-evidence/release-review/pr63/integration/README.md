# PR #63 集成验收

拟验候选 `d6490da`，独立分支 `codex/np-pr62-integrate`，head `61bcc9f`。GitHub 的测试合并对象为 `3c919c0`，本地从两个父提交重算得到相同文件树。相对拟验候选只有六个工作流文件中的 46 处分支条件变更，同仓与外部分支在成功、失败、取消场景均已对照。按冻结清单逐项核对 125 个文件的 Git 对象和模式。Hermes 工作项 `t_628bf4ef`。[Draft PR](https://github.com/VanTam-CN/law-oa-go/pull/63) · [提交与文件树](refs.json) · [范围](scope.json)

## 同一测试合并提交的四项验收

逐作业核对 checkout 输出、测试步骤的边界和原生回执，全部属于本 PR 的 pull_request 事件。
| 作业 | 实际执行结果 | 证据 |
|---|---|---|
| 快速 fuzz | Go go1.27.4 linux/amd64，原 CI/CD 命令每目标 30 秒、并行度 2。步骤内 15 条真实 Go PASS 同序，第 10 项 Fuzz_CacheService_ConcurrentAccess 通过（30.09s）。在快速步骤之前另有 2 条探测 PASS，已排除 | [原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448390/job/141681833145) · [逐目标](quick.json) |
| 完整 fuzz | 每目标 60 秒、并行度 4。综合作业中 15 条开始记录与后续 15 条正式回执逐项同序 | [原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448376/job/141679598437) · [逐目标](fuzz.json) |
| 普通 E2E | Chromium 115 项通过，0 跳过、0 重试。后端服务就绪，前端预览 HTTP 200，逐例核对冻结清单 | [原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141681640611) · [逐用例](e2e.json) |
| 完整 I11 | 17 阶段均退出 0。浏览器 34 例，含路线 B 4 例。隔离 PG 来源 0→3、回执 0→4，保护行散列一致 | [原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141679496032) · [阶段与 PG](i11.json) |

六个工作流共有 53 个作业，34 成功、1 失败、18 跳过、0 取消。取消步骤数为 0。PR 测试合并引用缓存 0 条，工作流上传产物 0 个。[汇总](summary.json) · [全量作业与步骤](jobs.json) · [跳过条件与前置依赖](skipped-jobs.json) · [剩余红灯](remaining.json)

唯一失败是 Code Quality 的 Go 静态分析。与 #62 按文件、行号、规则及出现次数比较，4,117 条诊断全部一致。按列号和提示全文再比对，4,089 条相同，28 对有差异，涉及 22 对 revive 和 6 对 goconst。静态配置及这些 Go 文件均未改动。原 20 个文件的 gci/goimports 为零；冻结清单的 125 个文件均保全，本轮 gci 精确命中 125 个。原 #62 的快速 fuzz 首红保留在原记录中，本 PR 的同名作业已原生通过。[静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448454/job/141679496622) · [GLM-Flash 记录](glm.json)

18 个跳过项由 PR 事件/分支条件、试点隔离条件或其依赖决定，含扩展安全测试、早期测试与覆盖率、常规 PGO、构建/部署与报告。PGO 试点作业运行成功。没有取消的作业或步骤。#62 保持原 Draft；本次未合并、部署、试用。

GLM-Flash 与协调者独立下载的四份原生日志 SHA-256 一致。6.2 Astra 独立复核四个作业的实际检出和逐项回执、全量终态及静态差异，裁决为四项通过，整张 PR 因静态分析仍红。[独立审核](astra.md)
