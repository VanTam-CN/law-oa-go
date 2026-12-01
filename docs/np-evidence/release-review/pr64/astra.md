# #64 独立合入技术评审

**裁决：可以解除 Draft；在维护者已明确接受的静态范围内，技术上可合并。没有待补跑的技术门禁。** 仅适用于 Draft #64 的 head `6e9ee7d5a71b8a50cb92d59eb965c0f03053359b`，base 为 `d9c92fbd583a0cbbf7f9b4c071e1f2329981f4d7`。GitHub 测试合并 `1049bd02d0f573a9d0e09d81a9d0bbbdb3f81e80` 的双亲与此对应，合并树和 head 的 tree 均为 `a4d35f443a51cbb81d9cde89a4d4ea69faf7a5bf`。[PR #64](https://github.com/VanTam-CN/law-oa-go/pull/64)

### 本轮原生门禁

| 门禁 | 最终测试合并的独立核验 |
|---|---|
| 普通 Go 与 E2E | 单元、集成步骤成功，目标鉴权用例在作业日志中两次运行、两次通过。另一个 E2E 作业后端就绪、前端 preview 返回 200，115 个 Chromium 用例按名称及数量与冻结清单一致。[普通 Go](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887129/job/142378108993) · [普通 E2E](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887129/job/142380689435) |
| 原生 I11 | 核验 PR 事件、base/head、合并检出和 17 个有序阶段，各阶段 rc=0；Go 32、带标签 Go 11、Jest 124，9 组浏览器共 34 项，其中路线 B 4 项。PG 有保护字段指纹，来源 3、回执 4、关联 3、人工保存 1。[I11 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887129/job/142378109622) |
| 快速 fuzz | 限定正式命令 `-a -t 30s -f 2` 的步骤，排除前置能力探测的两行 PASS。15 个真实 Go 目标均按基线顺序 PASS。[快速作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887125/job/142381084432) |
| 完整 fuzz | 读取实际参数 60 秒、并行 4。15 个 START 和 15 个 PASS 与固定目标清单顺序相同，无目标失败标记；合成回归回执单列。完整 fuzz 工作流 19 个作业成功。[完整作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887277/job/142378211848) |

六个工作流均已终态，5 成功、1 失败。53 项作业中 34 成功、18 跳过、1 失败、0 取消；唯一失败作业是下述 Code Quality。PGO 的本地 profile 和两种构建作业已成功。六个运行的 GitHub Actions artifact 均为 0，PR 合并引用 refs/pull/64/merge 的 Actions 缓存为 0。已逐项核对 jobs.json、skipped-jobs.json 和 go.json 与原生回执。18 项跳过按原生状态记录，包含发布、部署和受条件限制的检查。GitHub 最终显示 Draft、未合并、mergeable=true、mergeable_state=unstable。[全部检查](https://github.com/VanTam-CN/law-oa-go/pull/64/checks) · [PGO 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887117/job/142378108718)

### 源码、冻结范围与编号

- 相对已审编号来源，创建 handler 将同一事务体交给有界重试函数；每轮重新开启事务，换号只改候选编号，父行、当事人和材料仍在同一事务中提交。PG 路径按驱动类型、23505、表（如提供）及两个确切编号约束名识别。首次加至多 3 次换号；遇其他错误或耗尽即以 %w 保留原错误链，调用方仍能识别业务错误或处理同键重放。38 字符格式保留秒前缀，随机后缀为 64 位。最终时序提交仅改鉴权测试一个文件。
- 独立检查六个工作流的 46 处追加：28 个 if、13 个 cache、3 个 fail-fast、2 个 PILOT_PR。删去新分支比较项，文件恢复原条件，旧集成分支仍在。11 类表达式的 2,664 组取值验证同仓新 PR 沿用旧集成路由，普通 PR、同名 fork、旧分支和非 PR 事件沿用原判断；新树未继续修改工作流。
- Git 清单 blob `37e43765a7dc11e19809497b1bd69125d0b0b002` 的 125 个固定路径，模式、类型、对象 ID 逐项相同；托管 gci 诊断也精确命中 125/125。清单包含 `internal/auth/token_session_store.go`。获准修改的 `internal/auth/token_session_store_test.go` 列在另一组 cleared_outside_20，故全部 125 项仍保全。
- 合并树的本地编号验证由协调者执行，Astra 核对带 race 的原始 Go 事件、PG 日志和带本轮标签的在线只读查询。PG 六个子用例和八个单测全部通过。17 行、17 个不同编号、17 个不同键、17 份材料；历史 18 字符旧行仍有原材料。真实编号冲突 1 次后第二次插入成功，连续 4 次冲突后停止；不同键同秒 12 路成功，同键并发为 1 次创建、11 次重放；提交前取消及提交后丢响应均按原键收敛到一行。八项本地负向回执逐项命中预期原因，均退出 1；其中三项 fuzz 使用合成预检或汇总输入，真实 fuzz 证据见上表。

### 首红与静态裁决

原树 `c1ccc43` 首次普通 Go 在原第 212 行失败。同一旧树重跑普通 Go 成功；临时 overlay 只加入时序与观测，同秒 PASS、跨秒只在该断言 FAIL。旧托管日志没有撤销时刻与签发时刻的成对原值，能独立复现机制，不能反推首次具体时间。最终测试以数据库中保存的撤销时刻为基准，独立检查前一秒、所在秒、后一秒及实际签发秒，保留旧会话被拒、新会话可用两端断言。没有修改鉴权生产实现；最终同秒、跨秒两组控制均通过。[首次失败](https://github.com/VanTam-CN/law-oa-go/actions/runs/46566668614/job/142367244821) · [旧树重跑](https://github.com/VanTam-CN/law-oa-go/actions/runs/46566668614/job/142373357993)

最终 Code Quality 的静态分析实际检出测试合并并退出 1。与 #63 同配置托管结果按文件、映射行及规则复算：两轮总数均为 4,117，本轮有 4,116 条匹配。#63 的 `internal/services/enhanced_case_service.go:330` 一条 revive 本轮未报告；新测试 `internal/handlers/intake_code_collision_test.go:1` 新增一条 goheader。维护者只批准这一条登记并保留红灯。#55 自身仍未合并，#64 使用的配置仍启用 goheader。[最终静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46569887098/job/142378108946) · [#55 单条授权登记](https://github.com/VanTam-CN/law-oa-go/pull/55#issuecomment-7299845711)

既有两项复杂度按原裁决处理：`restoreMetadataArray` 为 49，覆盖数组精度、隐藏字段和历史同形请求边界；`strictUpdate` 为 47，覆盖严格保存的锁、权限、版本、来源和回执。两份生产文件与 #63 相同。上述裁决不扩展到其他静态残留；编号创建函数的托管复杂度另由 73 降至 62，仍高于阈值。

### 权限与适用范围

复核时 main 指向上述 base；GitHub 报告 protected=false，经典保护接口返回 Branch not protected，分支适用规则和仓库 rulesets 列表均为空。平台未强制成功状态或审查人数量，合入决定仍归维护者。本次独立查询 GitHub 作业、检出与原始日志，对照固定测试清单、Git 对象与本地回执，未触发 CI 或更改 PR。意见限于固定树的合入技术准备；部署、试用及生产验收另有各自条件。

署名：6.2 Astra · 独立只读复核
