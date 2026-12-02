# PR #66 普通主干合并与镜像发布分离

## 合并会触发什么

普通 main push 在上游测试成功时仍构建镜像。三处构建均跳过仓库登录，实际 Buildx 参数关闭推送。企业后端作业导出本次构建的本地 OCI 镜像，交给原有 Trivy 生成 SARIF。GitHub Actions 自身的构建缓存、报告和适用的通知仍按原规则执行。两个工作流已有的作业级权限与发布事件均沿用原值。发布 tag、release、手动事件和其他分支的实际发布需按各自原有条件及授权执行。[事件矩阵](matrix.json) · [范围](scope.json)

同一仓库内独立 Draft PR 从 #65 固定头 3cc7549 建立。4d84e42 修改三处镜像作业，e5909fa 将独立分支追加到原有 46 个 PR 分流条件。Astra 提出构建器启动阻塞后，2bd7ca3 仅移除原有无效的 image-optimize=true，保留原驱动和 network=host。主干基线 6879a8b。两轮的 GitHub 测试合并提交、父提交与树标识见各自回执。[原 PR](https://github.com/VanTam-CN/law-oa-go/pull/65) · [当前 PR](https://github.com/VanTam-CN/law-oa-go/pull/66)

## 镜像专项

- 3 条镜像路径 × 8 个事件/引用组合，核对原生工作流的作业、登录和推送条件。假设上游成功；事件入口与依赖图另按实际 YAML 比对。六份工作流中仅两份含镜像逻辑变更。[分流](routing.json)
- 在托管合成环境用三个双架构构建验证主干事件分支。三个登录哨兵均跳过，实际 Buildx 命令均无推送参数。企业后端本地 OCI 导出目录与扫描器输入一致；合成阶段使用默认 Buildx 配置。另在只读运行器检出 e5909fa，复用 GHCR 作业的真实业务 Dockerfile 与原有平台和构建参数，保留缓存读取、关闭缓存写入，构建通过。[合成回执](synthetic.json) · [真实 Dockerfile 回执](actual.json)
- 原企业后端构建器设置在本机及托管环境都报 invalid driver option。修正后使用同一业务 Dockerfile、相同 Buildx/QEMU 设置和原有扫描动作，在隔离分支把普通主干引用映射为演练分支，保留触发条件和实际发布开关，检出候选源码。凭据只读、使用预留的 registry.invalid 地址，显式断言推送关闭。校验本地镜像包含 linux/amd64 和 linux/arm64，记录 OCI 索引和 SARIF 的 SHA-256。镜像扫描证明扫描步骤执行并生成报告，扫描策略沿用原设置。[首红与复跑](backend-verification.json)

## 最终原生 PR 回执与合并决策

固定候选 2bd7ca3，测试合并提交 7d4d435，文件树 c274caaafa0bf5adce117725dc0f3a2463e52d2f 与本地预测一致。两轮 PR 各触发 6 个工作流，各 53 个作业，均为首次执行，34 成功、1 失败、18 跳过、0 取消。最终 PR 的制品数与合并引用缓存条目数均为 0。最终树普通 Chromium 115/115，零跳过、零重试；完整 I11 17/17，路线 B 4/4，PG 来源 +3、回执 +4、受保护行指纹一致。快速 fuzz 维持 30 秒、并行度 2，完整档为 60 秒、并行度 4，均按清单通过 15 项。PGO 合成标准版及优化版完成构建和健康检查。[固定树](refs.json) · [首轮](first-native.json) · [最终门禁](native-gates.json) · [全量作业](jobs.json) · [跳过原因](skipped-jobs.json)

唯一失败为 Code Quality。本次与已合入主干各有 4118 条诊断，按文件、行、列、规则和消息比较，4093 条完全一致，两侧各另见 25 条，规则为 revive 和 goconst。Go 源码与 lint 配置相同。继续沿用先前两项复杂度及一项文件头的登记范围。[静态差异](static.json)

6.2 Astra 在实际首红、单行修复和新测试树复验后给出限定范围通过。后端本地双平台描述符及单次默认 Trivy 扫描分别验收；此次扫描识别 Go 二进制。它没有逐架构扫描或无漏洞的结论。前端在本轮通过合成镜像分流和普通浏览器测试，完整前端 Dockerfile 镜像及其运行时另验。演练提交的构建元数据与正式主干事件存在差别，未制作用于发布的镜像。[独立审核](astra.json)

**决策**：可对 #66 进行合并决策，仍为 Draft。执行前复核 main、候选及测试合并树，如有变化按差异补验。合入后跟踪真实主干 push 的 PGO、报告及镜像作业。镜像发布另行授权，按 digest 回读；部署和真实试用沿用既有环境、备份恢复、单实例回滚及白名单门禁。Hermes 任务 t_c6d268ee。[部署前条件](../deployment.md)

[glm-flash 两轮运行核对与协调者校正](glm-crosscheck.json)

后续已在固定候选上补跑实际前端镜像及后端逐架构检查，并单列发布前依赖风险。[专项证据](architecture-verification/README.md)

## #66 合并与原生主干验收

2026-12-02 经用户授权合并。合并提交 `91411652` 的两名父提交为原主干 `6879a8b` 与已验候选 `2bd7ca3`。合并前的 GitHub 测试合并提交为 `7d4d435`，实际合并和测试合并的完整文件树均为 `c274caaafa0bf5adce117725dc0f3a2463e52d2f`。Hermes 卡 `t_127e5ae9`。[提交](https://github.com/VanTam-CN/law-oa-go/commit/91411652c9344f79d2744f35c9b2b3263144944c) · [原生回执、日志散列和逐作业结论](main-push.json)

- 6 条 push 工作流全部结束，5 成功、1 失败。59 个作业中 39 成功、19 跳过、1 失败，零取消。普通 E2E 115/115，独立完整 fuzz 15/15；两次 PGO 合成基准构建、测试汇总和主流水线报告通过。完整 I11 在主干 push 按分流跳过，合并前的结果见上文。
- 唯一失败为 Code Quality 静态分析。主干新回执有 4,117 条可解析诊断，与 #66 PR 的 4,118 条中有 4,110 条完全一致，本次多见 7 条 goconst，少见 7 条 goconst 和 1 条 revive。与旧 main 的对应比较另存于回执。该流水线的前端及后端镜像作业随之跳过。
- 另一条 CI 的 Docker 作业 143167612801 实际构建 linux/amd64 与 linux/arm64，登录跳过，构建参数 push=false，Buildx 命令未指定推送或 registry 输出。两套工作流的四个部署作业全部跳过，该提交对应的 GitHub 部署记录为 0。
- glm-flash 核对了 PGO、测试与静态检查。协调者逐个复核原生回执，使用实际完整 fuzz 作业 143162956651 计数。6.2 Astra 独立复核合并树、Docker 日志及四个部署作业。镜像发布、部署及真实试用继续 HOLD；依赖风险处理与拟发布制品重扫见 [发布前台账](architecture-verification/dependency-triage/README.md)。
