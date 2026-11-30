# Draft PR #63 放行评审独审意见

**署名：6.2 Astra。裁决：四项工程验收通过。合并待维护者书面裁决，部署和真实试用继续 HOLD。** 当前没有合并授权。唯一失败作业仍为 Code Quality 静态分析。对本轮发布评审有一处比较范围需要明确。[Draft #63](https://github.com/VanTam-CN/law-oa-go/pull/63)

## 审阅问题与静态残留

1. **请在“冻结的 125 个文件内容相同”一句写明两端。** 逐路径比对 Git 条目，固定来源 `d6490da` 到 `#63@61bcc9f` 为 **125/125 相同**。同段讨论的 `main@d9c92fb` 到 `#63@61bcc9f` 则是两边均存在 125 个路径，**81 个相同，44 个不同**。本机两侧各有 122、125 个清单内文件出现 `gci`，这是诊断命中数。建议定稿直接注明上述端点，避免维护者把保护范围理解成整个 PR 的变更范围。[固定清单](https://github.com/VanTam-CN/law-oa-go/blob/8fdea898f2dce1a0a134044a996d752f0726401b/docs/np-evidence/release-review/pr60/imports/scope.json)
2. **静态风险接受必须覆盖候选新增代码。** 我直接解析了协调者本机两侧原始 JSON、退出码和配置指纹。使用同一候选规则，Go 1.25.0、golangci-lint v1.64.8，两侧都退出 1。main 有 **4,130** 条，候选有 **4,122** 条；按路径、Git 映射的未变行、规则和消息复算，匹配 **3,059** 条，余下 main **1,071**、候选 **1,063**。净差 8 无法说明修复或新增缺陷数。两侧均记录停用规则，计数仅覆盖可见输出。GitHub 托管的 #63 红灯为 **4,117** 条；#62 同配置也为 4,117 条。维护者应按拟合入 SHA、规则、业务影响及后续负责人签认残留，或要求整改后复验。[#63 托管静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448454/job/141679496622) · [#62 对照](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671890/job/141654873870)

| 候选原始诊断 | 认知复杂度／阈值 | main 树核对 |
|---|---:|---|
| [restoreMetadataArray，元数据精度恢复](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/intake_native_transaction.go#L279) | 49／20 | main 无该文件 |
| [strictUpdate，摘要保存](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/narrow_pilot_write.go#L243) | 47／20 | main 无该文件 |

## 当前树、检查与保护

- GitHub 当前 main 为 `d9c92fb`，head 为 `61bcc9f`。测试合并提交的父节点依次为两者，tree `e1dc59a0895f69834dfb562f2ed846c00652bfd7` 与 head 完全相同。main 是 head 的祖先。相对 main 为 **166 个提交、384 个变更路径**；来源到集成 head 的增量为六个工作流。[实际测试合并提交](https://github.com/VanTam-CN/law-oa-go/commit/3c919c03615ccc2be4e04abbc4b86d37d8dd40ee)
- 本轮重新查询六个真实 PR 运行，逐个比对 attempt 和 53 个作业 ID 及结论：5 绿、1 红，34 成功、18 跳过、1 失败、0 取消。四份门禁的原生作业日志指纹与冻结记录相同：快测 30 秒／并行 2 和完整 60 秒／并行 4 均为 15/15，普通 E2E 115/115，I11 全部 17 阶段通过，路线 B 4 例，PG 来源增加 3、回执增加 4。[快测](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448390/job/141681833145) · [完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448376/job/141679598437) · [E2E](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141681640611) · [I11](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448370/job/141679496032)
- GitHub 显示 Open Draft、MERGEABLE、UNSTABLE，自动合并未设置，未见 PR 审批。main 的经典保护接口明确返回 404 “Branch not protected”，适用规则接口返回空数组，CLI 未列出必需检查。技术可合并性不能代替红灯处置、解除 Draft 及合并授权。[PR 状态](https://github.com/VanTam-CN/law-oa-go/pull/63)

## 历史证据、部署与试用

- **历史证据归原 SHA。** 独立比对 `ee1db31` 的八个负向作业实际失败步骤、预期标记、退出码 1 和日志指纹；八项均符合预期。4173 后续成功作业的指纹及公开断言吻合，覆盖合成律师登录、读取本人既有草稿、与 PG 对照，来源及回执均为 0→0。两批均属历史限定覆盖。[八项负向](https://github.com/VanTam-CN/law-oa-go/actions/runs/46237135642) · [4173 登录读取](https://github.com/VanTam-CN/law-oa-go/actions/runs/46238391179/job/141269444855)
- **编号碰撞仍影响新建。** main 和候选的原生新建均按秒生成接案编号；历史隔离演练留有 PG 唯一约束 23505 和 HTTP 500 记录。旁支修复 `a9a5116` 是回归提交 `a7ded85` 的直接父提交，两者均非候选祖先，候选中也无相应回归文件。只试用已有草稿，须证明能隔离同环境原生新建风险并由负责人书面接受残余风险；若包含新建或无法隔离，须先在拟用版本集成修复并通过真实 PG 并发回归。[候选编号生成逻辑](https://github.com/VanTam-CN/law-oa-go/blob/61bcc9fb8b49e78f1c2df68563a290277b9f473f/internal/handlers/demo_aggregate_handler.go#L1952)
- **部署 HOLD。** 核对 M6 历史记录，旧候选 `49e5c15` 与回滚构建 `89f2eb9` 的四阶段演练峰值为一个根服务，86 号迁移文件散列与当前一致。当前目标环境仍需绑定前后端制品和可回滚版本、PG/Redis、schema、迁移及旧全量写入方；验证备份恢复、单实例切换、重启回滚和来源／回执／放弃记录保全，落实白名单、维护窗口及运维授权。#63 PGO 属于运行器内构建和健康请求验证。[PGO 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46368448380/job/141679496474)
- **真实试用 HOLD。** 取得部署及试用授权，限定律师、本人已有草稿及终端，确认资料与来源访问权限、旧缓存及未决保存处置，并验证保存重开、来源核对、回执回查、撤权和停用。路线 B 限于现有材料保全，两版文件流仍后置。真实节时、漏项与返工需在获准试用中测量。

本次自行查询 GitHub、核对 Git 对象、解析历史日志及本机静态报告。双侧 lint 由协调者运行；本次未重跑 lint、并发故障或部署演练，未修改 Git、Hermes 或放行评审正文。
