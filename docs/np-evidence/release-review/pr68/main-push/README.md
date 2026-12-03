# PR #68 合并与主干 CI 核验

维护者授权合并并接受此前登记的 Code Quality 静态红灯。PR 从 Draft 转为可合并后，重新核对远端 main、PR head、测试合并提交、父提交及树，按冻结 head 合并。[PR #68](https://github.com/VanTam-CN/law-oa-go/pull/68)

| 对象 | 提交或文件树 |
|---|---|
| 合并前 main | `1b43004ea531baaed622943d58f07645b82bd310` |
| PR head | `0313b9f1f408d3acd691ed4a3084432503c32d77` |
| 已验测试合并提交 | `46b4da3f4d6397cd5e44a48a5a98ed6ac5ed714e` |
| 合并后实际 main | `309e9f497ba8715d0220f1f8a4c771265fb348cc` |
| 共同文件树 | `9f751e6d34cde7465c886fb950b0af5542001152` |

实际合并与测试合并提交的两个父提交相同，文件差异为 0。[合并前核对](pre-merge.json) · [解除 Draft 后复核](pre-ready.json) · [实际主干回读](post.json)

## push 工作流终态

六条工作流共 59 个作业，39 成功、1 失败、19 跳过、0 取消。相对上一主干的 push 按工作流及作业名称核对，状态差异 0 项。GitHub 记录的 420 个步骤中，400 成功、19 跳过、1 个静态检查步骤失败，逐步结论与上一主干一致。[逐作业差异](job-delta.json) · [原生步骤与终态](snapshot.json) · [步骤差异](steps.json) · [Luna 独立跟踪](luna.json)

| 工作流 | 结果 | 成功 / 失败 / 跳过 / 取消 |
|---|---|---|
| [ci-cd.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574) | success | 9 / 0 / 7 / 0 |
| [ci.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435) | failure | 1 / 1 / 4 / 0 |
| [fuzzing.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126518) | success | 19 / 0 / 0 / 0 |
| [pgo.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369) | success | 2 / 0 / 5 / 0 |
| [security.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126432) | success | 3 / 0 / 1 / 0 |
| [tests.yml](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126357) | success | 5 / 0 / 2 / 0 |

### 失败、跳过及取消

| 作业 | 结论 | 原因或证据 |
|---|---|---|
| [扩展安全测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126432/job/144049563451) | skipped | 仅在计划任务或显式启用的手工运行时执行 |
| [🔍 Code Quality](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435/job/144049561557) | failure | 已接受的静态检查红灯，4,118 条诊断 |
| [🎨 Frontend Build](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435/job/144050991092) | skipped | 依赖 Code Quality，该作业静态检查失败 |
| [🏗️ Multi-Arch Build](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435/job/144050991835) | skipped | 依赖 Code Quality，该作业静态检查失败 |
| [🚀 Deploy to Production](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435/job/144050992021) | skipped | 生产部署条件未满足；本事件为 main push |
| [🚀 Deploy to Staging](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126435/job/144050992231) | skipped | 测试部署条件未满足；本事件为 main push |
| [生成工作负载数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369/job/144049764892) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [PGO优化构建](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369/job/144049765925) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [性能基准测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369/job/144049766148) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [收集性能数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369/job/144049766675) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [生成PGO构建报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126369/job/144049767438) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [np-m2-early](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126357/job/144049562496) | skipped | 仅在 M2/M3 早期集成分支执行 |
| [np-i11](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126357/job/144049630716) | skipped | main push 不命中 I11 专用引用或指定 PR 分流；完整正向 I11 的实跑回执绑定 PR 测试合并提交 |
| [PGO优化构建 / 生成工作负载数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144054497992) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [PGO优化构建 / PGO优化构建](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144054498844) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [PGO优化构建 / 收集性能数据](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144054498983) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [PGO优化构建 / 性能基准测试](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144054499357) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [PGO优化构建 / 生成PGO构建报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144054500032) | skipped | main push 启用合成 PG/Redis 的 PGO 作业，常规链上该作业的事件条件或上游依赖未满足 |
| [部署到测试环境](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144057400620) | skipped | 测试部署条件未满足；本事件为 main push |
| [部署到生产环境](https://github.com/VanTam-CN/law-oa-go/actions/runs/47047126574/job/144066627356) | skipped | 生产部署条件未满足；本事件为 main push |

Code Quality 与 PR 最终轮逐位置、规则及文本一致的诊断有 4,088 条。差异局限于 goconst 和 revive 的报告项，变更的两个 Go 文件分别为 8/8、12/12 条完全一致。报告支持保留原红灯。[逐项对照](static-positions.json)

## 运行证据及发布边界

普通 Chromium E2E 115/115，通过用例与 PR 已验清单逐项匹配。完整 fuzz 和主干 120 秒、并行度 4 的 fuzz 各 15 个目标通过。主干按既有条件跳过完整 I11，PR 阶段的 17/17、路线 B 4/4 与 PG16.14 回归保留原验收身份。[主干运行对账](main-push.json) · [合并前验收](../README.md)

源码 govulncheck 调用层公告从 59 项降至 8 项，新增 0 项。扫描器退出码为 3，安全工作流在留存报告后完成。该结论只覆盖本次源码扫描。[报告摘要与公告差异](scan.json)

单独 Docker 作业完成构建，日志核实 PUBLISH_IMAGE=false、push=false，未登录仓库，实际构建命令未包含推送标志。四个部署作业全部跳过，此 SHA 的 GitHub 部署记录为 0。前端可交付制品及成套回退件需分别核实来源、提交与摘要，部署与真实试用继续暂缓。[CI 产物目录](artifacts.json)

| 待确认事项 | 尚需的证据 | 跟踪 |
|---|---|---|
| 前端发布制品 | 可取件位置、构建提交与参数、平台清单摘要及入口资源对账 | t_562b434d |
| 成套回退件 | 目标环境的真实前驱版本以及可取的前后端制品、配套提交与逐平台摘要 | t_562b434d |

Hermes 工作组 `law-oa-np-main`，任务 `t_378bd82d`。
