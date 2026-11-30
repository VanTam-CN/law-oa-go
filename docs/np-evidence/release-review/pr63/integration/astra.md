# 6.2 Astra 独立只读终审 · Draft PR #63

**四个指定门禁通过，PR 仍有一项静态分析失败。** 六个真实 `pull_request` 工作流均已结束，5 个成功、1 个失败。53 个作业中 34 个成功、1 个失败、0 个取消、18 个跳过。独审直接取自 GitHub attempt 1 的作业元数据和分步骤输出，再与协调者摘要对照。[Draft #63](https://github.com/VanTam-CN/law-oa-go/pull/63)

固定来源为 `d6490da207d70640c05932eec51519de2f874399`，PR head 为 `61bcc9fb8b49e78f1c2df68563a290277b9f473f`。GitHub 测试合并提交的父节点为 PR 基线与该 head，其 tree 与 head 相同。下列四个门禁的 checkout 步骤实际输出均为 `3c919c03615ccc2be4e04abbc4b86d37d8dd40ee`。[实际测试合并提交](https://github.com/VanTam-CN/law-oa-go/commit/3c919c03615ccc2be4e04abbc4b86d37d8dd40ee)

| 指定门禁 | 原生执行证据 |
|---|---|
| [CI/CD 快速 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448390/job/141681833145) | 真实 PR 步骤执行原命令 `./scripts/fuzzing_test.sh -a -t 30s -f 2 -o fuzzing-results-pr`，Go 1.27.4 Linux/amd64。前置能力探测的两行 PASS 均排除，正式步骤内的 15 条 Go 目标 PASS 与固定来源清单逐项同序。第 10 项 `Fuzz_CacheService_ConcurrentAccess` 在 **30.09 秒**通过。 |
| [完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448376/job/141679598437) | Go 1.27.4，60 秒／并行 4。完整执行步骤的 15 START 和独立核实步骤的 15 PASS 与基线逐项同序。合成回归回执另计。15 个矩阵作业各有对应目标的唯一 PASS，整个工作流 19/19 成功。 |
| [普通 Chromium E2E](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141681640611) | 后端就绪，预览 HTTP 200。实际通过记录的序号 1–115 各一次，按 spec 和用例名与登记清单逐项匹配。115 通过，0 失败、0 跳过、0 重试。 |
| [I11 全量](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141679496032) | 17 个阶段各有一对有序 START／END，退出码全部为 0，末尾有一次 `I11_FULL_PASS`。具名 Go、带标签 Go、Jest 回执分别为 32、11、124。九个浏览器组共 34 例，含路线 B 的 4 例。 |

I11 阶段依次为 `fuzz-normal → build → redis → go → tagged → typecheck → jest → frontend-build → route-b → selection → storage → navigation → editing → tabs → legacy → prod → native`。路线 B 覆盖原生保存后重开来源、阻止旧摘要覆盖、断线后按原键回查、保留未发送输入和人工摘要。作业公开的是四例组回执，固定验收器核对每个名称且要求一次通过。隔离 PG 比较器要求前置来源和回执均为 0，并核实受保护数据摘要一致。后置原生回执为来源 3、回执 4、关联 3、手工 1。独审读取公开回执并复核同树验收逻辑。[路线 B 清单](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/scripts/np-ci/i11-browser-cases.json) · [PG 比较器](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/scripts/np-first-slice/compare-main-browser-db.py)

## 工作流终态

| 工作流 | 结论 | 成功 / 失败 / 取消 / 跳过 | 跳过的作业 |
|---|---|---:|---|
| [Law OA Go CI/CD Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448390) | success | 5 / 0 / 0 / 5 | PGO 构建、Docker 构建、两项部署、测试报告 |
| [Fuzzing测试工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448376) | success | 19 / 0 / 0 / 0 | 无 |
| [🧪 Test Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370) | success | 5 / 0 / 0 / 2 | np-m2-early、覆盖率检查 |
| [PGO优化工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448380) | success | 2 / 0 / 0 / 5 | 常规负载、采样、优化构建、性能基准、PGO 报告 |
| [安全测试工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448477) | success | 3 / 0 / 0 / 1 | 扩展安全测试 |
| [🚀 CI/CD Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448454) | failure | 0 / 1 / 0 / 5 | 多架构构建、前端构建、预发布部署、生产部署、通知报告 |

18 个跳过作业均与工作流的事件、分支条件或上游依赖相符，未计入通过数。PR 专用 PGO 实际检出同一测试合并提交，采样、标准与优化二进制构建和健康请求校验步骤均成功。[PGO 原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448380/job/141679496474)

## 静态与保护范围

唯一红灯是 Code Quality 的静态分析步骤。#62 与 #63 使用相同的 `.golangci.yml`、golangci-lint v1.64.8（Go 1.25.0 构建）和 5 分钟命令时限。从两次原生日志独立提取诊断并保留重复次数，两次均为 **4,117 条**。文件、行号和规则逐项一致。计入列号与文案后，4,089 条完全相同，余下 28 对均在原行原规则上改变了列号和文案，其中 `goconst` 6 对、`revive` 22 对。[#63 静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448454/job/141679496622) · [#62 对照作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870)

固定来源到测试树仅六个工作流增加本 PR 分支的 46 处条件，移除新增比较项后逐文件与来源相同。Git 固定清单 **125/125 文件保全**，模式、类型和对象 ID 均一致。本轮静态日志按仓库相对路径逐字匹配，固定清单的 **125/125 个不同文件有 `gci` 诊断**，原 20 项中的 `gci/goimports` 诊断为 0。[固定清单](https://github.com/VanTam-CN/law-oa-go/blob/8fdea898f2dce1a0a134044a996d752f0726401b/docs/np-evidence/release-review/pr60/imports/scope.json) · [来源到 head 的差异](https://github.com/VanTam-CN/law-oa-go/compare/d6490da207d70640c05932eec51519de2f874399...61bcc9fb8b49e78f1c2df68563a290277b9f473f)

终态交叉复核确认，协调者汇总与独审结果在六个运行结论、53 个作业状态、18 个跳过作业 ID、四项门禁日志摘要及静态诊断明细差异上逐项一致。

本次为原生 PR 证据的只读审核。本机未重跑应用测试，未触发 CI、改动工作树或 #62，也未合并、部署或试用。
