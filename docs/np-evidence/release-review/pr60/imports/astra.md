# Draft PR #61 独立只读复审

**结论**　相对 #60 的导入修正符合约定，20 个目标均达到 gci、goimports 共同定点。Code Quality 保留红灯。证据提交 992bd3d 中两处路径勘误均已独立核销。六个候选工作流已终态，五绿一红。本次增量未发现新的阻塞或未关闭的证据矛盾。

## 提交与审查边界

原生 gh 登录读取了 #60、#61 的 PR 元数据及服务端 Git commit 对象。本地 Git 确认 #60 head 为 `9fb84799ab377f78bc42e4038d4f58e516edcc36`。至 #61 候选的 3 个提交为线性直接父子关系，合计 26 个文件。

| 提交 | 独立核对的全部变更 |
| --- | --- |
| `647e660cae78279710278624b34a8534f6aaa1b0` | 6 个既有工作流的 46 个分支判断 |
| `5905deb26107f305d537ab27d8a08c2cfe03e780` | 仅替换一行 gci.local-prefixes，由 github.com/your-org/law-oa-go 改为 go.mod 的模块名 law-oa-go |
| `7885c5d3859cd578739cd85d234b26dc7ee15de1` | 19 个 Go 文件仅调整导入分组 |

GitHub 测试合并提交为 `72145b53e341e1998be58d03357c1e9b0a5f1653`，两个父提交依次为 main `d9c92fbd583a0cbbf7f9b4c071e1f2329981f4d7` 和候选。main 是候选祖先，GitHub merge tree 与本地候选 tree 均为 `d3d2317501bd434db701055057993bcfe4f83dd9`。PR 为 OPEN、Draft、merged=false。GitHub 对 main 显示 161 个提交、383 个文件，本报告的源码复审只覆盖 #60 至候选的增量。[PR #61](https://github.com/VanTam-CN/law-oa-go/pull/61) · [增量差异](https://github.com/VanTam-CN/law-oa-go/compare/9fb84799ab377f78bc42e4038d4f58e516edcc36...7885c5d3859cd578739cd85d234b26dc7ee15de1)

## 导入与全仓规则影响

以冻结的 targets.txt 为集合，从两端 Git 内容比较 20 份 import 块。每个文件的非空导入项逐行排序后相同，覆盖别名、路径和重复次数；块外字节全部一致。19 个文件有重排，internal/repositories/query_builder_fuzz_test.go 原样通过。对每个候选文件独立运行 gci diff（standard、default、prefix(law-oa-go)）及 goimports 输出比较，20/20 均无差异。用 golangci-lint v1.64.8 同开两项、关闭按行去重检查三个包，目标上的 gci/goimports 从 20/0 变为 0/0。另外用 stdin 复算旧配置，20 个基线文件原本均满足 goimports，旧 gci 改写的 20 份输出均再被 goimports 改写；新前缀的 20 份输出逐一复现候选。包内其他文件仍有诊断，命令两端均退出 1。

单开 gci 对两棵干净工作树运行 ./...，取消数量限制，以仓库相对路径去重。告警文件 88→168；排除冻结的 20 个目标，新增 125、消失 25。净变化可复算为 125 − 25 − 20 = 80。这里的“目标外”仍属于本仓库。

**证据勘误已关闭**　初审复现了旧清单把两个 test/ 文件写成根目录文件的问题。随后直接读取证据提交 `992bd3d15ee0dfe42073e348e704de0951dc5a0c` 的 scope.json，从上述两个干净冻结 SHA 再次独立运行全仓 gci。每一端的每条完整诊断路径均属于该端 Git 跟踪文件。按排序清单逐项比较，新增 125/125、消失 25/25 完全匹配，两个修正项为 `test/swagger_test.go`、`test/testutils.go`。本次勘误仅在证据提交中，代码候选仍为 7885c5d。[修正清单](scope.json)

## CI 白名单

逐文件从 #60 原文重建新判断，只在原 np-pr59-remediation 比较旁插入同方向的 np-pr60-imports 比较，结果与候选逐字节一致。ci-cd、ci、fuzzing、pgo、security、tests 分别 12、5、2、6、7、14 处。重新执行并检查 guard-audit.py 的 46 个 YAML 标量真值表，同仓候选继承旧试点分支行为，同名 fork、普通 PR、原有分支、push、workflow_dispatch 维持原结果，涵盖成功、失败、取消。真实候选 PR 上的分流另由原生 job 验证。前述其他上下文是静态验证。Actions 字符串比较忽略大小写，因此同仓分支名仅大小写不同也会匹配，测试矩阵使用了列出的分支拼写。[GitHub 表达式语义](https://docs.github.com/en/actions/reference/workflows-and-actions/expressions#operators)

## 原生门禁与红灯归属

- **E2E 成功**　job 141583607252 检出 72145b53，后端就绪、前端预览 HTTP 200。将日志内 115 个 Chromium 通过项的序号、spec 和标题与冻结的 cases.tsv 核对，序号完整，清单多重集合一致，汇总 115 passed，零跳过、失败或重试。[E2E 日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675262/job/141583607252)
- **I11 成功**　job 141581681298 明示 head、base、checkout，17 个阶段全部 rc=0，末行为 I11_FULL_PASS。路线 B 按候选 manifest 和单次通过断言核对了四个场景：原生保存后重开来源、旧版手工摘要冲突保留输入、断线后按原键回查、生成期间保留输入及人工摘要。隔离 PG 的 before 要求来源和回执皆为零，after 要求来源 +3、回执 +4，其中关联 3、手工 1。原生日志打印同组计数及保护摘要 `752251167ad0bdfd9b1341058a62f8e3197d7491ba3665ec331d329277254c9a`。对照运行脚本和 compare-main-browser-db.py，摘要比较覆盖目标受保护字段、对照草稿、关联主体、材料和客户。允许变更的描述、更新时间和两项版本元数据在目标摘要之外。场景标题、起始零值和保护范围来自同树脚本断言，托管日志直接给出通过标记、最终计数和哈希。[I11 日志](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675262/job/141581681298)
- **Code Quality 失败**　job 141581681376 在静态分析步骤退出 1。与 #60 的 141399257825 原始日志同法重算，可见诊断 4064→4117，目标两项导入诊断 20/0→0/0。按文件、规则、完整消息及出现次数匹配，gocognit 119、gocyclo 36、funlen 24、nestif 42、maintidx 1，两端 222 条完全相同。全仓仍有其他规则告警，gci 的可见诊断由 88 增到 168；不能把整个红灯仅归给复杂度，或把 +53 行等同于 +53 个复杂度问题。[候选 lint](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675215/job/141581681376) · [#60 lint](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806954/job/141399257825)
- **完整 fuzz 首次失败**　run 46337675309 attempt 1 有 17 个成功、2 个失败。完整 job 141581823793 的脚本把标准输出和错误都重定向至 runner 临时文件，步骤退出 1；汇总 job 141584366053 读到 comprehensive-fuzzing=failure 后也退出 1。首次保留输出无法定位具体目标或根因。各定向 job 成功及 I11 的 fuzz-normal 通过均不能消除这条首红。[首次完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675309/job/141581823793) · [首次汇总](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675309/job/141584366053)

独立执行了 Git、格式化器、lint 和静态条件检查。E2E、I11 与两次 lint 的历史比较使用已登录 gh 原生 job 元数据和下载日志，对照仓外原始日志的 SHA-256；未在本机重跑浏览器、PG 或托管工作流。只写本报告，未对仓库、PR、Hermes、#52、部署或试用环境执行变更。

## 同 SHA 定向重试与 PGO

**PGO 成功**　run 46337675364 attempt 1 已 completed/success，2 个 job 成功、5 个按条件跳过。实际执行的 141581680992 于 2026-11-30 10:19:04（北京时间）完成，合成数据库、profile 采集、两种二进制构建及健康请求步骤均成功。日志有 CPU/内存 profile 生成记录。此门禁验证 runner 内构建和运行，不衡量生产性能增益。[PGO 原生 job](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675364/job/141581680992)

**完整 fuzz 定向重试成功**　run 46337675309 attempt 2，head 7885c5d、checkout 72145b53，原生 run 为 completed/success。完整 job 141585095457 的执行和证据校验均成功，日志中 15 个唯一 FUZZ_TARGET_PASS 与候选 workflow 的预期目标清单逐项一致。汇总 job 141590807454 读到 comprehensive-fuzzing 的 result=success、verified=true，按选中类型的检查成功，于 2026-11-30 10:23:02（北京时间）完成。attempt 2 的 API 视图为 19/19 success，包含沿用的成功 job。重试只证明同 SHA 此次通过，首次失败的具体目标及根因仍未知。[重试完整 job](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675309/job/141585095457) · [重试汇总](https://github.com/VanTam-CN/law-oa-go/actions/runs/46337675309/job/141590807454)

**最终核对**　按候选 head 查询六个 PR 工作流，Security、Test Pipeline、Law OA Go CI/CD、PGO 和 Fuzzing 成功；46337675215 因 Code Quality 失败。证据勘误已关闭，无新增阻塞。保留首次 fuzz 失败和既有静态红灯；复审结论限于上述增量和托管门禁。
