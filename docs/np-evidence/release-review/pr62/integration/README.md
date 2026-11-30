# PR #62 集成验收

独立分支 `codex/np-pr61-integrate` 从 `d9d960f` 建立，PR head 为 `efb824f`。对 `main` 的测试合并提交为 `9e9f75d`，本地按同一对父提交重算得到同一棵树。与已审候选相比，仅有六个 CI 工作流、46 处分支条件增量；成功、失败与取消情况下的条件真值已经核对。已按旧版清单比对 125 个范围外文件的 Git 对象和模式。Hermes 工作项为 `t_d42ff5ea`。[Draft PR](https://github.com/VanTam-CN/law-oa-go/pull/62) · [测试合并提交](refs.json) · [范围](scope.json)

## 三项原生验收

三份日志均记录实际检出的测试合并提交为 `9e9f75d`。采信本 PR 首次运行的逐项记录。普通 E2E 按用例文件、标题和序号与冻结清单比对。I11 对照每个阶段的起止与退出码，再核对用例组和 PG 校验输出。fuzz 单独核对完整运行步骤中的目标开始记录与后续证明步骤签出的目标 PASS。

| 门禁 | 同树核验结果 | 日志与逐项记录 |
|---|---|---|
| 普通 E2E | Chromium 115 项通过，0 跳过、0 重试。后端就绪，构建预览返回 HTTP 200 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141657020812) · [逐例](e2e.json) |
| 完整 I11 | 17 个阶段退出码均为 0。浏览器组 34 例，含路线 B 4 例。来源从 0 到 3，回执从 0 到 4，受保护行 SHA-256 一致 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671950/job/141654874603) · [阶段及 PG](i11.json) |
| 完整 fuzz | 15 个目标按基线顺序开始，15 个同名真实 PASS 回执按序产生，无重复。合成负向测试独立计数 | [作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671964/job/141655000303) · [目标及回执](fuzz.json) |
