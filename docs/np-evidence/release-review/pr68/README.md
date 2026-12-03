# Draft PR #68 合并评审

**结论为有条件可合并。** 在本次固定的测试合并树上，三项指定验收均通过。仓库仍有 Code Quality 红灯，合并决定需明确接受这项残留。若主干或候选有变，按新树差异重新核验。PR 保持 Draft。

## 验收对象与变更

主干 `1b43004ea531baaed622943d58f07645b82bd310`、已验候选 `a536769077e7cf89b048ffd69f67af8f89ea2ccd`、最终 head `0313b9f1f408d3acd691ed4a3084432503c32d77`、测试合并提交 `46b4da3f4d6397cd5e44a48a5a98ed6ac5ed714e`、文件树 `9f751e6d34cde7465c886fb950b0af5542001152`。测试合并树与 head 的文件树相同。相对已验候选，六个工作流增加本分支名共 46 处，另有一个 PG 测试文件整理重复断言和上下文参数。应用、SQL 迁移、依赖及前端文件均与候选一致。见 [对象差异](refs.json) 与 [归档前复核](final-refs.json)。

## Luna 执行与协调者复核

- 普通 Chromium E2E 实跑 115/115，无跳过、失败或重试。逐例清单和原始日志摘要见 [E2E 对账](e2e.json)。[原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056666/job/144038435669)
- 完整正向 I11 的 17 个阶段均返回 0。路线 B 的多轮整理后重开、旧版本防覆盖、断线按原键核对及人工编辑保全四项均通过。PG 来源 0→3，回执 0→4，3 条关联来源、1 条手工记录。受保护行前后摘要一致。见 [阶段及数据库对账](i11.json)。[原生作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056666/job/144035973022)
- 同一测试合并提交的合成 PG 16.14 分别验证空库首次初始化、二次初始化后既有法条分类关联保全、已有库迁移重跑与追加记录保护。禁用专用测试时实录为 SKIP，启用后两个子用例均 PASS。修复前首红 42P01 出现在空库初始化，已有库同次测试通过。[首红回执](pg-first-red.json)。本轮重跑的是带前置表和记录的迁移用例。旧版初始化库通过正式 arm64 迁移程序升级的验证来自前序独审，相关生产源码和依赖已做同树比对。[PG 运行摘要](pg.json) · [原始事件](raw/pg16.14.jsonl) · [协调者对账](pg-coordinator.json)
- 两轮普通 E2E 和 I11 均分别绑定当轮的合并提交。八项 I11 负向探针未在本轮复跑。完整及快速 fuzz 的 15 个目标均有逐项通过回执。[fuzz 对账](fuzz.json) · [首轮证据](first-round.json) · [Luna 运行记录](luna-gates.json)

## 失败、跳过与取消

最终六条工作流共 53 个作业，34 通过、1 失败、18 跳过、0 取消。首轮分布相同。GitHub 在两轮都把 Code Quality 所属工作流判为失败。六次最终运行均未上传产物，PR 合并引用下缓存条目为 0。各作业及其步骤终态、运行次数与链接见 [原生状态记录](all-jobs.json) 和 [按条件核对](review-summary.json)。

对照主干、首轮、最终三次报告，静态诊断总数依次为 4,118、4,120、4,118。首轮新增的两条上下文顺序告警已修正；该测试函数的认知复杂度依次为 23、25、21，阈值 20。最终 4,113 条在忽略行号后与主干的文件、规则及信息相符，其余差别已逐项登记。主干与 PR 使用同版 golangci-lint v1.64.8，分别由 Go 1.25.0 和 1.26.11 构建。静态红灯保留。[差异核对](static.json) · [处置结果](lint-assessment.json)

| 跳过的作业 | 原因 |
|---|---|
| [PGO优化构建](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056551/job/144040305744) | 主干 push 专用，由本 PR 的合成 PG/Redis PGO 作业覆盖相应构建验证 |
| [构建Docker镜像](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056551/job/144040306270) | 镜像作业的事件条件未命中 |
| [部署到测试环境](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056551/job/144040306638) | 测试部署条件未命中，镜像作业亦跳过 |
| [部署到生产环境](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056551/job/144042510918) | 生产部署条件未命中，镜像作业亦跳过 |
| [生成测试报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056551/job/144042742878) | 仅在 push 或定时事件汇总 |
| [🚀 Deploy to Staging](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056399/job/144037368526) | PR 事件不部署，上游质量检查失败、构建跳过 |
| [🚀 Deploy to Production](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056399/job/144037368945) | PR 事件不部署，上游质量检查失败、构建跳过 |
| [🏗️ Multi-Arch Build](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056399/job/144037368981) | 多架构作业排除 PR，上游 Code Quality 也失败 |
| [📢 Notification & Report](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056399/job/144037369071) | 隔离分支抑制外部通知 |
| [🎨 Frontend Build](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056399/job/144037369163) | 发布用前端构建排除 PR，上游 Code Quality 也失败；E2E 和 I11 中的前端构建成功 |
| [np-m2-early](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056666/job/144035974699) | 仅对 M2/M3 指定分支执行 |
| [📊 Coverage Check](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056666/job/144038437151) | 独立集成分支排除该覆盖率作业 |
| [生成工作负载数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056359/job/144036148550) | 此 PR 走合成基准作业 |
| [性能基准测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056359/job/144036149899) | 常规优化构建未启动 |
| [收集性能数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056359/job/144036150004) | 常规工作负载作业跳过 |
| [PGO优化构建](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056359/job/144036150481) | 常规采样作业跳过 |
| [生成PGO构建报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056359/job/144036151064) | 当前分支排除常规报告 |
| [扩展安全测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/47043056406/job/144035973530) | 仅在定时事件或手工显式开启时运行 |

## 独立审核与发布边界

6.2 Astra 的审核范围、证据和保留意见见 [独立审核记录](astra.json)。前端发布制品、成套回退件仍待验证来源、提交、不可变摘要及相互对应关系。隔离前端构建和 PG 迁移回归仅覆盖各自的工程门禁。真实发布审查另行办理。

Hermes 工作组 `law-oa-np-main`，本轮 `t_6db22667`，发布前待确认事项 `t_562b434d`。
