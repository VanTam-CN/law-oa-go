# PR #67 合并与主干 CI 回执

按用户授权保留 Code Quality 静态红灯。合并前核对主干、PR head、测试合并提交、双亲和树，转为 ready 后再次核对，以冻结 head 为条件执行 merge。合并前验收基线及授权范围覆盖 JWT、pgx 依赖和 CI 分流。[PR #67](https://github.com/VanTam-CN/law-oa-go/pull/67)

| 对象 | Git 身份 |
|---|---|
| 合并前 main | `91411652c9344f79d2744f35c9b2b3263144944c` |
| PR head | `49c101ad28d215d42824a4c3dfccb5f4c6922a7b` |
| 已验测试合并 | `e6484a2132337f37f7416920ae8ec8b164bb84f5` |
| 实际 main 合并提交 | `1b43004ea531baaed622943d58f07645b82bd310` |
| 两提交的共同文件树 | `23be048c9b133390b47b1a2606c1faf5ceec3c31` |

远端实际合并提交与测试合并提交的父提交顺序一致，文件比较为 0。合并后两个父提交均可追溯，原有正向 I11 与八项负向证据仍绑定至测试合并提交。[合并前后回读](post.json) · [负向验收](../i11-negative/README.md)

## 主干 push 实际结果

六条工作流均已结束，5 成功、1 失败。59 个作业中，39 成功、19 跳过、1 失败、0 取消。与上一主干 `91411652` 的相同事件按工作流路径与作业名逐项对比，59 项结论一致。[作业回执](main-push.json) · [对照差异](job-delta.json) · [执行代理记录](glm-crosscheck.json)

| 工作流 | 结论 | 成功 / 失败 / 跳过 |
|---|---|---|
| [ci-cd.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904955) | success | 9 / 0 / 7 |
| [ci.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904795) | failure | 1 / 1 / 4 |
| [fuzzing.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904808) | success | 19 / 0 / 0 |
| [pgo.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994905107) | success | 2 / 0 / 5 |
| [security.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994905176) | success | 3 / 0 / 1 |
| [tests.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904939) | success | 5 / 0 / 2 |

普通 E2E 的 Chromium 用例 115/115，与 PR 已验清单逐例匹配。完整 fuzz 的 15 个目标均有成功标记，CI/CD push 的长时 fuzz 也以每目标 120 秒、并行度 4 完成同一组 15 个目标。[普通 E2E](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904939/job/143875606829) · [完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904808/job/143871708874) · [长时 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904955/job/143874573845)

唯一失败为 Code Quality 的静态分析步骤。按相同解析规则，本次主干有 4118 条诊断，与 PR 的 4118 条逐位置、规则及诊断文本对比，4111 条一致。差异按规则列在结构化证据中。[静态检查](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904795/job/143871547921)

主干 push 按已有分流跳过 np-i11、np-m2-early、定时扩展安全检查和旧 PGO 路径。独立与复用的 PGO 本地剖析/构建均通过。常规 CI 中静态失败后两个依赖构建跳过，四个部署作业均跳过。单独的 Docker 作业成功，实际日志有 `PUBLISH_IMAGE: false` 与 `push: false`，登录步骤跳过，buildx 实际命令无推送参数。该 SHA 的 GitHub deployments 回查为 0。[Docker 构建日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46994904955/job/143876543278)

Hermes `t_d4924284`。本次验证止于已合并源码和主干 CI。拟发布镜像按摘要复扫、剩余风险的具名处置及真实试用继续按原发布门禁处理。

后续读取了依赖安全作业的实际扫描报告及主干构建产物。[源码报告对照和拟发布制品缺口](release-input/README.md)
