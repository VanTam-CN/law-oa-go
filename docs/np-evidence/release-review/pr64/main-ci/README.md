# main@6879a8b 合并后 CI 复核

范围为 GitHub 收到 main 的 push 后创建的六个工作流。核对键为仓库、事件、分支、完整提交 SHA 与运行尝试编号。#64 的已验 PR 文件树与本次主干文件树相同，两个事件走不同的工作流条件。Hermes 卡号为 t_314b9bc1。[主干提交](https://github.com/VanTam-CN/law-oa-go/commit/6879a8b4964e54a8f7d621387acea48005008737) · [合并树证据](../merge/post.json)

**部署继续 HOLD。** GLM-Flash 跟踪六次运行至终态，协调者另行复核。3 个工作流成功、3 个失败。53 个作业为 35 成功、5 失败、13 跳过、0 取消。除保留的静态红灯，另 4 个失败作业在 #64 的 PR 事件上均跳过，本次对应 3 个根因。[原生回执与制品清单](summary.json) · [GLM 执行回执](glm-receipts.json) · [部署前条件](deployment.md)

## 失败与归属

| 作业 | 日志与比较 | 部署影响 |
| --- | --- | --- |
| [Code Quality](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579295793/job/142409514868) | 与 #64 同树。完整日志解析得到 4,118 条静态诊断，PR 为 4,117。按文件、行和规则匹配 4,117 条；其中 25 条的列或消息不同。多出的一条为 enhanced_case_service.go:330 的 revive，#63 已报告过。 | 沿用原静态台账。两项复杂度与 #55 的一条 goheader 维持既有裁决。该裁决不覆盖其他规则或下列作业。该流水线的后端多架构、前端镜像构建均受阻。[逐项差异](static.json) · [#64 原对照](../static-comparison.json) |
| [PGO 生成工作负载](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579296034/job/142409676331) 和 [CI/CD 的 PGO 构建](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579296091/job/142413868274) | 两个独立作业实际失败于“设置数据库”，使用无密码 MySQL root，均为 1045、退出 1。两处数据库步骤的内容在父 main 中已经存在。#64 在 PR 上运行专用合成 PGO 路径，普通主干路径这次才暴露该失败。 | 两个失败共用一个根因。工作负载和本次 PGO 制品未获验证。准备可复现的 CI 数据库后复验两个入口；是否使用 PGO 制品由发布负责人确定。[两份首红回执](mysql.json) |
| [Docker 构建与推送](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579296091/job/142413868221) | main push 启用了 PR 跳过的 registry 推送。日志显示导出镜像层后，GHCR 拒绝创建组织包；作业有效权限为 Packages: read。后续缓存导出错误也引用同一 registry 拒绝信息。 | 本次没有可用于部署的成功推送回执。发布负责人需确定目标包、授权边界或获准的其他发布路径，在拟用平台上传并按不可变 digest 回读。仅改工作流权限是否足够仍待验证。[作业取证](registry.json) |
| [生成综合测试报告](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579296091/job/142425422761) | test、benchmark 和 fuzzing 三个前置作业均成功。已下载并校验 591 字节的压缩包。包内路径自带 fuzzing-results/，下载动作再创建同名目录。脚本全目录查到文件，却读取少一层的固定路径，cat 退出 1。 | 独立修正报告生产与消费的路径契约，以实际制品重验。测试结果与汇总失败分别记录。[压缩包目录与首红](report.json) |

上述三类主干特有故障指与已验 PR 相比新增的失败路径。父 main 的 PGO 支持检查曾更早失败，其 Docker 构建也未完成该路径，因此证据不足以声称父版本曾通过相同操作。[父 main 原生作业](parent-main.json)

## 如何解读成功和跳过

普通 E2E 的 115 条 Chromium 日志按 spec 名与用例名对上 #64 的冻结清单。独立 fuzz 工作流实际运行 15 项，每项 60 秒、并行 4。主干 CI/CD 的另一组 fuzz 以每项 120 秒、并行 4 实跑，也是 15/15。[两组独立回执](push-gates.json)普通 Go、前端、unit/integration 与基准作业分别记录在[原生作业清单](jobs.json)。

完整 I11、M2 早期门禁与试点 PGO 的触发条件均不匹配 main push；#64 的 I11 17 个阶段及路线 B 四个场景保留原验收口径。主干覆盖率汇总 job 生成报告，其当前步骤没有执行数值阈值断言。PGO 汇总成功也不能替代被阻断的性能采集或构建。[同树 I11](../i11.json) · [逐项跳过条件与上游状态](skips.json) · [PR 与主干每项对照](comparison.json)


## 跳过与部署判定

13 个跳过中，8 个符合触发条件：4 个测试或生产部署入口、3 个试点入口、1 个扩展安全检查。另 5 个由失败的上游阻断：后端多架构与前端镜像构建 2 个，常规 PGO 的采集、优化构建及基准 3 个。取消项为 0。核对时该提交的 GitHub 部署记录为 0，#63 仍是原 head 的打开 Draft。

部署前需明确三类主干故障的处置，为实际选择的发布路径取得不可变制品，核验目标环境兼容性、恢复及切换。报告路径修复与测试执行分别验收。本轮未改程序、CI 或权限，未重跑、部署或试用。[部署前待办](deployment.md)
