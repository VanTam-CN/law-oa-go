# Draft #59 原生 PR 独立审核意见

**普通 E2E 与 full-I11 均通过。授权的工作流条件修改及试点隔离通过本次核验。合并、部署、小范围真实试用分别 HOLD。** 两项作业均来自同一次 pull_request 运行 46267515756，attempt 1。本次独审只读取 GitHub 数据及冻结清单，仅写本临时文件。模型子型号未能独立核验。

## 被测版本和授权范围

GitHub 给出的 base 为 d9c92fb，head 为 05dfb408，测试合并提交为 52be6cbb97641987cb22b6fdf20ef60056d88b4c，其两位父提交依次为 base、head。head 与测试合并树均为 18c412f56562e3d94b268b7d0f6db10685c2b247。ee1db31 的参照树为 82a38945b80adf59aee952bfd13e1b965bcfc8f2。远端树差异仅含五份工作流，业务、规格、配置、夹具、冻结检查器等其余文件相同。#52 仍是开放 Draft，头仍为 b22736b。[PR #59](https://github.com/VanTam-CN/law-oa-go/pull/59)

逐行逆向还原新分支判断，42 个条件全部还原为基线原文，涉及 ci-cd 11、ci 5、pgo 5、security 7、tests 14 处。新头分支只在同仓 PR 继承旧 I11 分支待遇，未改变测试命令、权限或 push、手动事件选择。普通 E2E 按 PR merge ref 入选，I11 通过同仓 head 条件选择 full。fuzzing.yml 无变化。[远端差异](https://github.com/VanTam-CN/law-oa-go/compare/ee1db311682410653e6129c985c52efa3ef91a97...52be6cbb97641987cb22b6fdf20ef60056d88b4c)

## 原始作业及副作用

- 普通 E2E 检出 52be6cbb。后端就绪、4173 预览 HTTP 200。日志为 115 passed，逐行提取的 115 条 Chromium 成功记录按规格及用例标题与冻结清单多重集合完全一致，涉及 17 份规格。普通导航使用配置中的 3003；4173 本次只验证就绪。[E2E 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515756/job/141362511958)
- full-I11 的 I11_EVENT 与 I11_SOURCE 均指向 52be6cbb。17 对阶段起止记录全部 rc=0，9 组浏览器检查合计 34 项，路线 B 四项。PG 保全检查通过，来源 0→3、回执 0→4、同版本关联 3、手工保存 1，末尾 I11_FULL_PASS。[I11 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515756/job/141360723079)
- Go/前端的覆盖率上传、测试报告、E2E 报告及截图、覆盖率汇总、PR 评论均跳过。ci 的通知、镜像构建及部署作业均跳过。检查时该头提交的六个 PR run 产物计数各为 0，PR merge ref 的 Actions 缓存条目为 0，PR 普通评论为 0。这是工作流条件、步骤和查询时库存的证据，不涵盖 GitHub 平台自身的订阅通知或运行器临时文件。[测试流水线](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515756) · [构建与通知](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515686)

## 其余检查和放行

两项完成后的快照为成功 18、失败 9、取消 6、跳过 17；基准测试、PGO local profiles and builds 当时仍在运行。PR 为 Draft、UNSTABLE。

| 失败项 | 本次证据及影响 |
|---|---|
| Code Quality | 本次原始日志有 4,147 行带 Go 源位置的 error，其中 192 行落在相对 main 新增的 37 个文件。计数单位是日志行。新增缓存回归文件有 goheader 与 importas 各一条。应按当前树处置；#52 的 4,145 / 190 / 36 是旧快照。[作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515686/job/141360723115) |
| unit、快速 fuzz、旧 PGO 支持探测 | unit 在 MySQL 准备报 1045；快速 fuzz 在能力探测退出；旧 PGO 探测报未启用。目标执行证据仍缺。[Go CI](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515789) · [PGO](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515866) |
| 真实 fuzz 的五个失败作业 | Order 在 MySQL 准备报 1045；ConcurrentAccess、JWT、完整 fuzz 在准备 Redis 服务时失败；all 汇总失败。负向探针的预期拒绝不能关闭这些真实目标。[fuzz 运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515693) |

六项取消均核对各自 check-run annotation：unit 失败导致 integration 取消；Order 失败导致 Where、Like 取消；ConcurrentAccess 失败导致另三个缓存目标取消。六项均缺自身成功结果。拟合并树需处理诊断和环境故障，取得目标结果或由维护者记录有依据的逐项例外。新提交需重新绑定树和必要验证。两项专项绿灯保留。目标环境制品、迁移与回滚未经本次验证；真人授权、数据及停用条件也未验收。

## 最终复核补记（2026-11-29 21:53:31，北京时间）

此前的 18 成功、9 失败、6 取消、17 跳过、2 运行中，记录于普通 E2E 和 full-I11 刚完成时。此次在同一 PR 头 05dfb408 的六个 PR 工作流全部结束后重新读取全量检查。

[基准测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515789/job/141362979263) 于 21:46:04 成功；[PGO local profiles and builds](https://github.com/VanTam-CN/law-oa-go/actions/runs/46267515866/job/141360723505) 于 21:52:42 成功。最终共 **53 项：20 成功、9 失败、6 取消、18 跳过、0 运行中**。相较前次快照，两个运行项转为成功，跳过数增加一项。逐名核对九个失败作业与前次一致，**无新增首红**。旧“检查PGO支持”仍为失败，两项专项通过及三项放行 HOLD 的裁决维持。[PR #59 检查](https://github.com/VanTam-CN/law-oa-go/pull/59/checks)
