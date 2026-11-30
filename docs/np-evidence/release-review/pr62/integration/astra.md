# Draft #62 · 6.2 Astra 独立只读审核

**三个指定门禁通过，整张 PR 仍红。** 固定 head 的六个 `pull_request` 工作流均已结束，4 个成功、2 个失败。53 个作业中 33 个成功、2 个失败、0 个取消、18 个跳过。两处红灯分别是代码质量的静态分析和独立 CI/CD 的 PR 快速 fuzz。[Draft #62](https://github.com/VanTam-CN/law-oa-go/pull/62)

**固定清单的 `gci` 精确命中为 125/125。** 按仓库相对路径与本轮原生日志逐字匹配，结果与最终 `remaining.json` 一致。历史未更正的临时清单按同一方法命中 123/125。

## 两个应保留的失败

| 作业 | 独立核实的原生结果 | 判断 |
|---|---|---|
| [静态分析](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870) | Code Quality 的静态分析步骤失败，公开日志中提取 4,117 条带位置和规则的 Go 诊断。 | 红灯有效。其他工作流中名称相近的静态作业有各自的执行条件和结论。 |
| [PR 快速 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432) | 检出测试合并提交，运行参数为每目标 30 秒、并行 2。前 9 个目标逐项通过，第 10 个目标 `Fuzz_CacheService_ConcurrentAccess` 报 `context deadline exceeded`，后续 5 个目标未启动，清理完成，步骤退出 1。 | 红灯有效。同一合并提交上的 60 秒、并行 4 正式完整作业通过，两个结果均保留。失败的进一步成因未确定。 |

## 检出与范围

GitHub PR 元数据、测试合并对象的两个父提交、Git 树及三个原生作业的 checkout 输出吻合。每个门禁都核对了检出步骤输出的完整 SHA。[测试合并提交](https://github.com/VanTam-CN/law-oa-go/commit/9e9f75dca1536b171dbff9d54e40b900887df730)

| 对象 | 已核实的标识 |
|---|---|
| 固定来源，也是 head 的直接父提交 | `d9d960f67bec9d123a62d64551e72ba7a21ef4eb` |
| Draft #62 head | `efb824f38a7be6c70c299bd55fff7e95fc5e62f7` |
| PR 基线 | `d9c92fbd583a0cbbf7f9b4c071e1f2329981f4d7` |
| 实际测试合并 | `9e9f75dca1536b171dbff9d54e40b900887df730` |
| head 与测试合并共用的 tree | `4098f13bafc91e875d3d864900db7877818ee0fe` |

来源到实际测试树仅 6 个工作流文件有差异。逐文件移除新增的同分支比较后，内容与固定来源完全相等，共 46 处。应用代码、测试夹具和正式目标顺序一致。对固定清单的 125 个不同路径逐项核实，两端全部存在，文件模式、对象类型和 Git 对象 ID 均一致。[来源到 head 的差异](https://github.com/VanTam-CN/law-oa-go/compare/d9d960f67bec9d123a62d64551e72ba7a21ef4eb...efb824f38a7be6c70c299bd55fff7e95fc5e62f7) · [125 项清单](https://github.com/VanTam-CN/law-oa-go/blob/8fdea89/docs/np-evidence/release-review/pr60/imports/scope.json)

## 三个指定门禁

**I11 全量。** 从同一作业逐对核实 17 个阶段的 START、END、时间顺序和退出码，每阶段只出现一次、均返回 0，末尾有一次 `I11_FULL_PASS`。阶段顺序为 `fuzz-normal → build → redis → go → tagged → typecheck → jest → frontend-build → route-b → selection → storage → navigation → editing → tabs → legacy → prod → native`。Go、带标签 Go、Jest 三组具名回执分别为 32、11、124。九个浏览器组按清单通过 34 例，其中路线 B 为 4 例。[I11 原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141654874603)

路线 B 的固定清单涵盖多轮摘要经原生保存后重开来源、阻止旧版手工摘要覆盖、断线后按原键回查、生成期间保留未发送输入及人工摘要。审核将公开的四例组回执与同树验收器交叉核对，验收器要求逐名匹配且每项仅有一次成功结果。隔离 PG 的前置校验要求来源和回执均为 0，后置回执为来源 3、回执 4，其中关联 3、手工 1。数据库比较器校验受保护字段、对照记录及关联记录的摘要一致。独审直接取得公开组回执和 PG 摘要，逐条浏览器 JSON 和原始数据库行留在 runner 内。[场景清单](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/scripts/np-ci/i11-browser-cases.json) · [浏览器验收器](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/scripts/np-ci/check-i11-browser.py) · [PG 比较器](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/scripts/np-first-slice/compare-main-browser-db.py)

**115 项 Chromium。** 从原生日志提取 115 条实际通过记录，检查序号 1–115 各一次，再按 spec 和用例名与登记清单逐项匹配。后端就绪、前端预览 HTTP 200、最终 115 passed。用例失败、跳过、重试均为 0。I11 的 34 例另行统计。[E2E 原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141657020812) · [登记清单](https://github.com/VanTam-CN/law-oa-go/blob/47b2c1e/docs/np-evidence/release-review/pr52/combined-e2e/cases.tsv)

**正式完整 fuzz。** 单独提取运行步骤的 15 条 START 与后续核实步骤的 15 条 PASS，两列名称逐项等于固定来源的执行顺序。无重名、漏项、额外目标或 FAIL，合成回归回执未计入。另查 15 个矩阵作业，各自检出同一测试合并提交，各有唯一对应目标的 PASS。以下是完整作业的执行顺序，两类正式回执均已核实。[完整 fuzz 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671964/job/141655000303) · [矩阵及汇总](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671964)

| 1–5 | 6–10 | 11–15 |
|---|---|---|
| 1. `Fuzz_JWTKeyManager_ValidateToken` | 6. `Fuzz_QueryBuilder_Like` | 11. `Fuzz_LayeredCache_Get` |
| 2. `Fuzz_CaseValidator_Validate` | 7. `Fuzz_QueryBuilder_Order` | 12. `Fuzz_WorkerPool_SubmitTask` |
| 3. `Fuzz_ClientValidator_Validate` | 8. `Fuzz_CacheService_SetAndGet` | 13. `Fuzz_CircuitBreaker_Execute` |
| 4. `Fuzz_LawyerValidator_Validate` | 9. `Fuzz_CacheService_SetWithExpiration` | 14. `Fuzz_RateLimiter_Allow` |
| 5. `Fuzz_QueryBuilder_Where` | 10. `Fuzz_CacheService_ConcurrentAccess` | 15. `Fuzz_ConcurrentService_SubmitTask` |

## 六个工作流终态

| 原生工作流 | 结论 | 成功 / 失败 / 取消 / 跳过作业 | 跳过依据 |
|---|---|---:|---|
| [🧪 Test Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950) | `success` | 5 / 0 / 0 / 2 | np-m2-early 的分支条件未命中，Coverage Check 由本 PR 路由跳过。 |
| [Fuzzing测试工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671964) | `success` | 19 / 0 / 0 / 0 | 19 个作业均执行成功。 |
| [安全测试工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671844) | `success` | 3 / 0 / 0 / 1 | 扩展安全测试仅在定时或指定的手动运行启用。 |
| [PGO优化工作流](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671855) | `success` | 2 / 0 / 0 / 5 | 常规负载、采样和报告受分支条件限制，常规优化构建与性能基准的上游跳过。PR 专用 PGO 作业已执行。 |
| [🚀 CI/CD Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890) | `failure` | 0 / 1 / 0 / 5 | 多架构与前端构建排除 PR，部署条件未命中，通知由本 PR 路由跳过。构建还依赖已失败的质量作业。 |
| [Law OA Go CI/CD Pipeline](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888) | `failure` | 4 / 1 / 0 / 5 | PGO 构建、Docker、测试部署、生产部署及测试报告的事件或分支条件未命中。 |

PGO 专用作业已核对实际检出、采样步骤及标准与优化构建验证步骤，均为成功。此处只认定运行器内的构建和健康请求校验。表中按作业计数，另有上传报告、截图、缓存、覆盖率及特定探针等步骤跳过，跳过项均未计入成功覆盖。全体作业及其步骤均无 `cancelled` 终态。[PGO 专用作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671855/job/141654873788)

## 静态诊断复检

直接从两次 GitHub 原生静态作业下载日志，在临时目录独立提取带位置和规则的诊断，保留重复次数。前次 #61 和本次 #62 均为 **4,117 条**。以文件、行号、规则比较，多重集合完全一致。再加列号与文案，4,110 条完全相同，余下 7 对都在同一文件、行号和规则上同时改变了列号和提示文案，其中 `goconst` 6 对、`revive` 1 对。原 20 项内的 `gci/goimports` 诊断为 0。最终 `remaining.json` 采用 Git 固定清单，125 个不同路径均在本轮原生日志中精确命中 `gci`。[本次原生日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870) · [前次原生日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675215/job/141581681376)

固定清单的两个独立核查结果均为 **125/125**：一项比对来源与测试树的 Git 条目，确认文件保全；另一项比对原生日志的完整路径，确认每个文件都有 `gci` 诊断。历史临时清单把 `test/testutils.go` 和 `test/swagger_test.go` 写成根目录路径，故精确命中 **123/125**。这两条诊断分别位于实际文件的 18:1 和 13:1。[固定保护清单](https://github.com/VanTam-CN/law-oa-go/blob/8fdea898f2dce1a0a134044a996d752f0726401b/docs/np-evidence/release-review/pr60/imports/scope.json)

七处所在文件的 Git 对象在两次 PR head 间均相同。下表保留可定位的位置，省略原始告警文案。

| 规则 | 同一源码位置 | 前次列号 → 本次列号 |
|---|---|---|
| goconst | [conflict_handler_simple.go · 第 364 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/handlers/conflict_handler_simple.go#L364) | 38 → 27 |
| goconst | [conflict_review_handler.go · 第 213 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/handlers/conflict_review_handler.go#L213) | 17 → 40 |
| goconst | [dashboard_handler.go · 第 257 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/handlers/dashboard_handler.go#L257) | 35 → 15 |
| goconst | [approval_conflict_integration_service.go · 第 684 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/services/approval_conflict_integration_service.go#L684) | 22 → 7 |
| goconst | [authorization_service.go · 第 72 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/services/authorization_service.go#L72) | 31 → 76 |
| revive | [commission_service.go · 第 237 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/services/commission_service.go#L237) | 46 → 94 |
| goconst | [conflict_check_service.go · 第 254 行](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/services/conflict_check_service.go#L254) | 9 → 27 |

**审核边界。** Astra 自行读取 Git 对象、GitHub 原生作业和日志，执行了独立的清单、状态及诊断比对，随后与协调者的八份摘要交叉核对。终态复核逐一匹配了两项失败的作业、步骤及日志摘要，18 项跳过的作业 ID、工作流条件及上游依赖，以及快速 fuzz 的已通过、失败和未启动目标。执行测试的主体是原生 Actions，未在本地重跑应用测试。结论仅适用于上述测试合并提交。#61 的历史失败原因仍未确定。本次未触发 CI、修改工作树、合并、部署或试用。
