# PR #60 导入分组复核

基线 `9fb84799ab377f78bc42e4038d4f58e516edcc36`，分支 `codex/np-pr60-imports`，Hermes 任务 `t_85be7ea8`。目标取自上轮静态明细的全部 20 个 gci 文件。

| 隔离副本中的排版 | 目标文件 gci 告警 | 目标文件 goimports 告警 |
| --- | ---: | ---: |
| 原提交及原配置 | 20 | 0 |
| 原配置，应用 gci 指定的分组 | 0 | 20 |
| 再应用 goimports | 20 | 0 |
| 仅在临时配置将 gci 的 local-prefixes 修正为 law-oa-go，并按新前缀分组 | 0 | 0 |

原配置使用 github.com/your-org/law-oa-go。gci 把实际的 law-oa-go 导入和其他第三方路径排在同一组，goimports 对无点号的首段采用不同的排序。固定导入路径及别名时，gci 产生的目标布局仍被同版本 goimports 改写。[逐文件结果](original-conflict.json)

最小配置实验只修改 gci 的前缀。20 个文件逐一执行 gci 与 goimports 后内容稳定。19 个文件需重排，另一个文件的原分组已经符合修正后的规则。独立比对每个 import 块内的路径与别名集合，以及块前后全部字节。[前缀实验](minimal-prefix.json) · [分组外字节核对](probe-import-only.json)

本机另对 ./... 运行 gci，对比不同配置下出现告警的文件集合。目标之外有 125 个文件新出现告警、25 个文件原告警消失；全仓有诊断的文件数为 88→168。此为设置变化引起的静态检查影响，不代表这些文件发生源码变动。[文件清单](scope.json)

工具为 golangci-lint v1.64.8、gci v0.13.5、golang.org/x/tools v0.31.0，本机 Go 1.25.6。两个 linter 单独选取、保留原仓库规则，诊断不按行折叠，并按冻结的目标文件集合统计。上述实验只验证排版和规则，运行态门禁需绑定新的测试合并树。

## 用户确认后的候选

[Draft PR #61](https://github.com/VanTam-CN/law-oa-go/pull/61) 包含三个独立提交。647e660 仅把分支名加入六个工作流的 46 条既有条件；5905deb 仅修正 gci 的一行本地前缀；7885c5d 仅重排 19 个 Go 文件的导入。query_builder_fuzz_test.go 维持原分组即可通过新配置。20 个文件再次运行两种格式化器和仓库检查均得到共同定点。每个文件的路径、别名和 import 块外字节均已复核。[提交与工具检查](candidate-check.json) · [导入边界](final-import-only.json) · [CI 条件](ci-diff.json)

GitHub 测试合并提交 72145b53，父提交为 main d9c92fbd 与候选 7885c5d；其树 d3d23175 与本地 merge-tree 相符。[冻结引用](refs.json)

## 新测试合并树的原生门禁

普通 Chromium 用例 115/115，逐项对照原清单，无跳过或重试。完整 I11 的 17 个阶段和路线 B 四场景通过。PG 来源 0→3、回执 0→4，包含 3 个关联来源和 1 个手工回执。目标受保护字段、对照草稿及相关主体、客户、材料行摘要一致。[E2E 运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675262/job/141583607252) · [I11 运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675262/job/141581681298) · [数据库范围](i11.json)

原生 Code Quality 仍红。20 文件的两项导入告警均清零，两次原生输出中的复杂度记录按文件、规则和诊断内容比较相同。全库可见诊断行数 4064→4117。此统计与单独启用 gci 时目标之外新增告警的文件数采用不同口径。[静态核对](native-lint.json)

独审发现首次归档的目标外清单漏记了两个路径的 test/ 目录。我改为在两个冻结工作树全量重跑 gci，将每条诊断的完整相对路径与 Git 跟踪清单逐项比对。已更正为 test/swagger_test.go 和 test/testutils.go，其余 123 个新增项和 25 个消失项匹配，数量结论相同。[首次记录](https://github.com/VanTam-CN/law-oa-go/blob/12a864be889a9b8ed8efd07328b9dafc46857634/docs/np-evidence/release-review/pr60/imports/scope.json) · [勘误后的清单](scope.json)

## 完整检查终态

最终 53 个作业中 34 成功、18 按条件跳过、1 个静态失败、0 取消。六个 PR 工作流的产物数与 PR 合并引用的缓存数均为 0，步骤记录未见成功执行上传或通知。PGO 合成剖析及普通、优化双构建成功。[全量核对](verification.json)

综合 fuzz 首轮脚本退出 1，汇总随之失败；可访问输出缺少具体失败目标。对同一 head 仅重跑失败作业后，综合作业与汇总成功，日志有 15 个具名目标的成功回执。首次失败原因仍未定位。[首轮](fuzz-attempt-1.json) · [同提交复跑](fuzz-attempt-2.json)

## 独审与放行

6.2 Astra 独立重跑格式化与 lint，复核 Git 和 GitHub 原生日志。三个增量提交通过本轮验收；路径勘误已复核。222 条原生可见复杂度诊断与 #60 逐条一致，静态红灯继续保留。PR 保持 Draft，合并、部署、小范围真实试用均 HOLD。[独立复审](astra.md)
