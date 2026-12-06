# 正式案件豁免与回执复验

代码基线为 `b9e993fc`，协调复验的源码为 `c466ea38`。Hermes 卡片为 `t_d1f5ed90`。数据库验证使用新建的本机 PostgreSQL 16.10、原生 HTTP 路由和合成账号。浏览器验证使用 Chromium、Vite 和合成接口响应。

| 验收项 | 修复前证据 | 固定候选 |
| --- | --- | --- |
| 律师按页面原样申请，库中同时有其他合规人员 | 409，所选人员与有效任命不符 | 省略审批人仍绑定本次任命，独立批准成功，决定只有一条，任务页与详情重开均已批准 |
| 助手复核与聚焦回执 | 5 条中 2 条失败，出现旧回执链接或其他任务行 | 5/5；包括两种晚到请求与复检后重开两张历史回执 |
| 核查人获取原始证据序号 | PG 为 9007199254740993，HTTP 末位为 2 | 原始 JSON 数字与 PG 一致 |
| 申请律师读取获准展示的数字 | d73ba831 补测发现角色投影会再次舍入 | 可见的 duration 数字与 PG 一致，核查人专属 evidence 字段仍被过滤 |
| 两处新申请和在审批准 | 三类不满足条件的案件均已阻断 | 九项均为预期 409；每个用例对比拒绝前后业务行摘要 |
| 原件保全 | 以申请前的机检结果及签署意见为准 | 显式指定与按页面省略审批人两条正例都核对创建、批准和重开后的原件 |

三种限制分别是回执覆盖受限、正式案件覆盖受限但回执完整，以及独立复核已签「信息不足」。前两种返回 `CONFLICT_COVERAGE_INCOMPLETE`，后一种返回 `CONFLICT_REVIEW_INSUFFICIENT`。保全摘要包含原始 JSON、机检行版本与签署意见。

## 复验入口

本轮使用冻结的 `np_m1_pg` 本机合成库配置。完成合成库初始化后运行以下两组测试。

```sh
go test -tags np_m1_pg -count=1 -v -run '^TestWaiver(EligibilityHTTP|OmittedReviewerNativeApprovePG)$' ./tests/integration/m1
# 在 frontend 中使用项目 Playwright 配置及合成接口
npx playwright test e2e/intake-coach.spec.ts e2e/conflict-actions.spec.ts -g '独审：|同案复查先核对'
```

时间线及逐项结果见本目录的 baseline 与 candidate JSON。测试提交 8fe42ecb 有一处用例拼接语法错误；c5b62c9c 修正后实际执行的 3 绿 2 红作为浏览器基线。中间候选 f1184296 有一次浏览器上下文创建超时，未计入业务通过；最终固定源码按原时限重跑五项。正式试用机本轮没有接入。
