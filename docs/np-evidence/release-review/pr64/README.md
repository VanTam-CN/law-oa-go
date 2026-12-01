# PR #64 主干集成验收

## 候选与范围

接案编号修复从 #63 的 `61bcc9f` 经 `82bea5c` 接入独立 PR #64。最终 head 为 `6e9ee7d`，main 为 `d9c92fb`，实际 GitHub 测试合并提交为 `1049bd0`。已核对双亲及文件树。证据放在独立分支。[候选 PR](https://github.com/VanTam-CN/law-oa-go/pull/64) · [精确提交](refs.json)

六份工作流共 46 处追加试点分支条件，旧分支、普通 PR、外部同名分支以及失败、取消时的条件已核对。原始清单的 125 个路径从 #63 到当前合并树内容和模式全部相同。清单包含 token_session_store.go，本次获准单独改动的 token_session_store_test.go 在清单之外。相对上一候选 c1ccc43，最终提交只修正这个测试的时间基准。原两项复杂度涉及的完整文件与 #63 相同。[范围核对](scope.json)

## 首红、时序与重验

原树普通 Go 首红在用户级撤销后登录测试。原生同树重跑通过且实际执行该用例两次。本地强制同秒与跨秒对照时，跨秒仅旧断言失败。旧会话拒绝、新会话有效均成立。原生失败日志缺少两个事件的精确时间，因此跨秒是复现实验支持的解释。原树首次静态红灯、后续修订及托管回执一并留存。[原树记录](initial/README.md) · [原始反例](initial/clock.json) · [原生重跑](initial/same-tree-retry.json)

修正后的用例同时核对撤销记录所在秒之前、所在秒起点、下一秒及真实 JWT 签发秒，保留撤销前后两次真实会话的判断。在最终测试合并树上，复用原两种调度分别实跑同秒与跨秒，两组均通过。补丁只用于本地 Go 编译覆盖。[两组结果](clock-check.json) · [同秒覆盖](clock-same.patch) · [跨秒覆盖](clock-next.patch)

## 接案编号和隔离数据

实际合并树上启用 race，042/086 合成 PostgreSQL 中六项场景和八项单测通过。碰撞后第 2 次换号成功，连续碰撞以 4 次为限；旧行和材料保全。12 个不同键同秒成功，同键并发收敛，覆盖提交前断线和提交后响应丢失。最终 PG 实查为 17 行、17 个编号、17 个键、17 份材料，旧编号长度 18。I11 八项负向逐项退出 1、命中各自预期标记。[编号与 PG](numbering.json) · [八项负向](negative.json)

## 已有裁决与使用边界

两项复杂度沿用 #63 的原裁决与复验触发条件。维护者另行批准仅登记编号测试的 goheader，按 #55 跟踪要求 MIT 文件头、仓库 LICENSE 为 Apache-2.0 的冲突。原生 Code Quality 红灯保留。[两项复杂度裁决](../pr63/release/static-decision.md) · [#55 单条登记](https://github.com/VanTam-CN/law-oa-go/pull/55#issuecomment-7299845711)

I12 合成切换、整库恢复与 4173 生产构建登录读取的专项证据绑定 #63 的版本。真实目标环境制品、数据恢复、单实例切换、获准律师和资料访问范围需在部署与试用阶段分别验收。本次授权仅到可合并评审。[此前运行版本和边界](../pr63/release/README.md)

## 新测试合并树的原生门禁

| 托管作业 | 实际执行 | 日志核对 |
| --- | --- | --- |
| [普通 E2E](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887129/job/142380689435) | Chromium 115/115，0 跳过、0 重试 | 逐条对照文件与用例名，后端就绪、前端预览返回 200。[115 条回执](e2e.json) |
| [完整 I11](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887129/job/142378109622) | 17 个阶段、34 个浏览器用例，其中路线 B 四项全过 | PG 来源 0→3、回执 0→4，目标与对照对象的保护指纹前后一致。[逐阶段和 PG 证据](i11.json) |
| [快速 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887125/job/142381084432) | 每个目标 30 秒、并行 2，15/15 | 核对冻结目标顺序与每个目标的实际 PASS 行。[逐项目录](quick.json) |
| [完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887277/job/142378211848) | 每个目标 60 秒、并行 4，15/15 | 与工作流清单对照，15 个启动和 15 个完成标记一一相符，合成失败取证也通过。[逐项目录](fuzz.json) |

最终静态作业的 4,117 条诊断中，4,116 条与 #63 的同路径、映射行和规则匹配。新增 1 条为已批准登记的文件头告警。未改动文件 enhanced_case_service.go 第 330 行的一条旧 revive 告警本轮未列出。接案新建函数的认知复杂度为 62，#63 为 73。源码分析按规则逐条核对；净数相同不能证明无新增。[原生检查](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887098/job/142378108946) · [对照](static-comparison.json) · [规则计数](final-lint-summary.json)

## 放行结论

**协调者复核与 6.2 Astra 独审均判定该树达到合并条件。** 六个原生工作流全部结束。53 个作业中 34 成功、18 个按工作流条件跳过、1 个静态检查失败、0 取消。PGO 的 profile 与两种可执行文件构建通过；PR 专属缓存 0 条，六次运行上传产物 0 个。最终普通 Go 作业第一次运行通过，已修正的会话用例实际执行两次。[作业逐项清单](jobs.json) · [跳过条件](skipped-jobs.json) · [Go 首次运行](go.json)

GLM-Flash 执行并回收四门禁回执，协调者逐项比对日志、测试清单和本地 PG，6.2 Astra 独立核对原始托管日志和临时数据库。GitHub 报告该树可合并，main 没有强制检查；保留的静态红灯仍使状态显示 unstable。结论绑定上述 base、head 和 tree。Hermes 主卡 t_6a7b0505，会话测试修复卡 t_6d81295b。[GLM 回执](glm.json) · [独立签审](astra.md) · [最终 PR 与主干状态](eligibility.json)
