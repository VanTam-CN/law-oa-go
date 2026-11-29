# 新集成 PR #59 验收与放行评审

冻结业务候选 `ee1db31`，base `d9c92fbd`，head `05dfb408`。GitHub 为本 PR 生成的测试合并提交为 `52be6cbb`，树为 `18c412f5`。参照合并树 `82a38945` 与实际树之间仅五个工作流、42 处条件有差异。其余文件、测试、夹具及门禁脚本的 Git 对象全部相同。两道门禁均在同一真实 pull_request 事件的测试合并提交执行。[Draft PR #59](https://github.com/VanTam-CN/law-oa-go/pull/59)

## 两道门禁

- 普通 E2E 在后端就绪、4173 预览响应 HTTP 200 后，以 Chromium 执行 115/115 项。对照冻结清单逐项核对实际文件名与测试名，首轮全部成功。普通 E2E 浏览器用例使用项目配置的 3003，4173 此次只判就绪。[实际作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515756/job/141362511958) · [逐项清单](e2e-cases.tsv)
- 完整 I11 的 17 个阶段按序退出 0。Go 32、带标签 Go 11、Jest 124 个具名用例及 9 组 34 个浏览器用例得到核验，其中路线 B 四场景全部通过。PG 来源 +3、回执 +4（3 条关联来源、1 条手动），受保护数据前后摘要一致。[实际作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515756/job/141360723079) · [阶段、时间、日志散列及数据库摘要](verification.json)

## 其余检查

GitHub 记录的单项作业终态为 cancelled 6，failure 9，skipped 18，success 20。取消按平台注释单独记录。下表按根因列出所有失败和取消；跳过项完整列入结构证据。

| 根因 | 直接证据及影响 | 关闭条件 |
| --- | --- | --- |
| go-fuzz-probe | Go 帮助文本探测未匹配 fuzz，快速 fuzz 目标未取得结果。 [Fuzzing测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515789/job/141362979308) | 用受支持的能力探测，实跑目标。 |
| mysql-setup | 准备 MySQL 时返回 1045，测试未进入目标。 [运行测试 (unit)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515789/job/141362979348)、[数据库Fuzzing (Fuzz_QueryBuilder_Order)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829917) | 在同 runner 修正临时数据库初始化，重跑该矩阵。 |
| matrix-cancel | 同矩阵其他目标首红后被 GitHub 取消。逐项注释及部分作业已发生的准备步骤失败见结构证据。 [运行测试 (integration)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515789/job/141362979386)、[缓存Fuzzing (Fuzz_LayeredCache_Get)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829932)、[缓存Fuzzing (Fuzz_CacheService_SetWithExpiration)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829955)、[缓存Fuzzing (Fuzz_CacheService_SetAndGet)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829964)、[数据库Fuzzing (Fuzz_QueryBuilder_Where)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829984)、[数据库Fuzzing (Fuzz_QueryBuilder_Like)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360830013) | 修复同矩阵首红后，取得本目标独立终态。 |
| redis-setup | runner 找不到 redis-server.service，启动命令退出 5。 [完整Fuzzing测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829891)、[缓存Fuzzing (Fuzz_CacheService_ConcurrentAccess)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829937)、[安全组件Fuzzing (jwt-validation)](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141360829956) | 提供隔离 Redis，再实跑每个选中目标。 |
| fuzz-summary | all 模式的若干上游 fuzz 目标失败，汇总校验拒绝放行。 [Fuzzing测试汇总报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693/job/141361519861) | 所有选定分组拿到成功记录后复跑汇总。 |
| static-analysis | 静态检查输出实际 Go 诊断并退出 1。 [🔍 Code Quality](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515686/job/141360723115) | 用相同工具及配置比对 main，修复增量或由维护者有据裁决。 |
| go-pgo-probe | Go 帮助文本探测未匹配 PGO，探测退出 1。 [检查PGO支持](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515866/job/141360723688) | 修正探测并复验依赖的 PGO 作业。 |

与 #52 的区别：普通 E2E 已真正启动并通过；本轮“集成静态分析”终态为 success，另一个 Code Quality 作业在静态分析步骤报红。两者分属不同工作流。此次 unit 首红，integration 随矩阵取消；数据库 fuzz 的 Order 首红，缓存 fuzz 的 ConcurrentAccess 首红。旧 PR 的具体失败作业与本轮分别计数。

当前静态检查日志含 4147 条带 Go 文件位置的诊断，其中 192 条落在本候选相对 main 新增的 37 个文件。其余诊断仍需同配置主干对照。

## 放行判定

- 合并 HOLD。两道原生验收已通过。其余红灯须在对应目标复跑通过，或由维护者基于同配置主干对照裁决；被取消的目标须有单独执行证据。
- 部署 HOLD。合并准入后，另行核验目标环境版本、PG 迁移与备份恢复、单实例切换和回滚，并取得部署授权。
- 小范围真实试用 HOLD。确认终端缓存处置、来源访问角色、白名单及撤回，经真实试用授权再开放。原生新建接案编号碰撞仍单列，若无法隔离原生新建须先修复复验。路线 B 只覆盖现有材料保全。

本轮 6 条 PR 工作流产物合计 0，GitHub 返回该 PR 合并引用的缓存 0。分支路由保留 #52 及普通 PR 原条件。#52 仍为 Draft，head 保持 `b22736b6`。旧候选的八项负向与 4173 身份读取证据保留原提交和运行归属。[前次评审](../pr52/combined-release-review/README.md)

[独立审核](astra.md) · [审核证据](verification.json)
