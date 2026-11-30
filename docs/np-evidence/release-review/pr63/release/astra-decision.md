# Draft #63 两个函数的条件性合入意见

**署名：6.2 Astra。建议维护者对固定候选 `61bcc9fb8b49e78f1c2df68563a290277b9f473f` 的这两项复杂度风险作有条件接受。** 定向 PG 证据足以支持保留已验证的保存语义，可将两个函数的重构留待单独评审。合并仍须维护者书面接受静态残留并另行授权。本意见只覆盖下述两项及其协议边界。[Draft #63](https://github.com/VanTam-CN/law-oa-go/pull/63)

## 本轮实跑和独审

协调者在隔离 PostgreSQL 16.14、迁移 86、合成数据环境使用 Go 1.25.0 执行两条 `go test -race -count=1`。我核对候选 HEAD、tree、夹具脚本及两份原始 JSONL 的 SHA-256，独立解析每个具名测试的 run、pass、fail、skip 和包终态，再与 `decision-run.json` 的具名结果逐项比对。两条命令均正常结束。执行人是协调者；我的工作是独立验读事件和源码断言。

| 定向范围 | 顶层组 PASS | 子用例 PASS | FAIL / SKIP | 原始包终态 |
|---|---:|---:|---:|---|
| 数组恢复 R4、R5、R7 | 3 | 60（R5 为 14，R7 为 46） | 0 / 0 | PASS |
| 严格保存 | 6 | 0 | 0 / 0 | PASS |

## 两项风险及已验证的行为

**数组恢复 `restoreMetadataArray`，认知复杂度 49，阈值 20。** 旧表单用二进制浮点数回传 JSON，服务器要辨别原值回显、显式编辑及元素移动，也要保全客户端看不到的字段。误判可能写入舍入数、错配隐藏字段，或拒绝本可安全保存的修改。R4 从 PG 核验精确数字回显及合法编辑；R5 核验平面或嵌套数组、本来就精确的显式编辑、舍入及溢出回显；R7 通过接案和主体两个入口，各执行 23 种嵌套场景，包含隐藏字段和移动来源。[实现](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/intake_native_transaction.go#L279) · [R4](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/tests/integration/m1/r4_recovery_pg_test.go#L14) · [R5](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/tests/integration/m1/r5_metadata_arrays_pg_test.go#L12) · [R7](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/tests/integration/m1/r7_nested_arrays_pg_test.go#L14)

R5 实际为 9 次 HTTP 200、5 次 409；其断言允许指定场景精确保存并升版，或拒写且整行、版本不变。R7 实际为 30 次 200、16 次 409；成功时核对提交前 PG 快照计算的预期值、另一入口未变及升版，拒写时核对业务码 `INTAKE_METADATA_ARRAY_AMBIGUOUS`、接案和主体整行及版本均未变。这里的 409 均为测试通过的受控结果。

**保留历史同形协议边界。** 从同一版本的旧值 `[[9007199254740993]]` 出发，“给原子数组追加 7”和“删掉唯一子数组再新建”可以产生逐字节相同的 PUT 数组 `[[9007199254740992,7]]`。旧协议没有操作意图字段，当前约定按追加处理，保留原精确整数并升版。若用户本意是替换，则不能承诺保留新输入的舍入值。历史 R8 对接案、主体各保留一条替换意图预期失败；本轮未选中这两个探针，其历史状态未变。若业务要求区分两种意图，现有协议及其验收不足以支持该承诺。[历史协议约定与两个探针](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/docs/np-evidence/m1/review-r8/README.md)

**严格保存 `strictUpdate`，认知复杂度 47，阈值 20。** 授权、草稿版本、按人及请求键串行、来源快照和持久回执共同决定事务结果。误改会造成旧摘要覆盖、重复写入、来源错绑或断线后状态难以判定。以下核验来自经过实际 HTTP 入口与 PG 的六个测试组，断言同时涉及相邻的读取、放弃和授权逻辑。[实现](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/narrow_pilot_write.go#L210) · [六组集成断言](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/narrow_pilot_pg_test.go#L228)

| 实际通过的组 | 关键断言 |
|---|---|
| 保存、重开与回执 | 同键同参重放原版本，PG 只留一条对应回执和来源快照；同键改参、陈旧版本被拒。同文换来源会升版，同文手工可无变更，手工改文解除当前关联；受保护字段和关联行保持。 |
| 提交后断线 | 确认 PG 已提交再关闭下游 TCP，原键查到 committed，重放不二次升版或重复生成快照。 |
| 提交前断线 | 观察真实 PG 行锁等待后断开 TCP，草稿保留原文，先查得 unknown，再显式放弃，迟到重试被拒。 |
| 并行写与锁忙放弃 | 同版本两次不同键写入得到一个 200、一个 409；锁忙时放弃不落墓碑，解锁后可放弃。 |
| 来源权限与字段边界 | 越界字段被拒，角色变化后的来源访问受限；旧令牌在角色变更或停用后无法完成确认。关闭助手后仍可按权限手工保存摘要。 |
| 旧表单与严格手工保存 | 严格保存后，旧表单持旧版本全量写入得到 409，查库仍为已保存的摘要。 |

## 合入条件与后续责任

1. 维护者将这两个函数、当前 SHA、同形请求的既定解释、整改责任人与复验触发条件写入风险接受记录。修改数组匹配或旧 PUT 协议时，两个入口须重验，保留替换意图探针；修改严格保存的锁、权限、版本、来源或回执时，重验并行写、两种断线和重放。
2. 九组通过只支持列明的正确性断言。复杂度告警仍在；本轮未度量所有分支、所有数组形状或所有调度，也未覆盖两版材料的文件字节流、目标环境部署和真实律师试用。#63 托管静态作业仍有 **4,117 条**可见诊断，其余残留需独立处置。未取得对拟合入版本的书面接受与合并授权前，维持合并 HOLD；部署、试用沿用各自门禁。[静态红灯](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448454/job/141679496622)

本轮只读，未修改 PR、Git 或 Hermes。
