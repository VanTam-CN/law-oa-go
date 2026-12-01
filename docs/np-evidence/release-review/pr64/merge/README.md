# PR #64 主干合并回执

2026-12-01 12:56（北京时间），按维护者授权将 #64 以 squash 方式合入 main。此方式保留已验文件树，且使 #63 的提交历史继续独立。Hermes 跟踪卡为 t_123518cc。[合并 PR](https://github.com/VanTam-CN/law-oa-go/pull/64) · [实际主干提交](https://github.com/VanTam-CN/law-oa-go/commit/6879a8b4964e54a8f7d621387acea48005008737)

| 核对对象 | 合并前 | 合并后 |
| --- | --- | --- |
| 远端 main | d9c92fb | 6879a8b，唯一父提交为 d9c92fb |
| 候选 head | 6e9ee7d，合并请求绑定完整 SHA | GitHub 确认 #64 已合并 |
| GitHub 测试合并 | 1049bd0，双亲为上述 base 和 head | 主干与测试合并的根树均为 a4d35f443a51cbb81d9cde89a4d4ea69faf7a5bf |
| #63 | open、Draft、head 61bcc9f | open、Draft、head 61bcc9f |

合并前重新读取主干、候选和测试合并提交并与固定评审包核对。既有 PR 作业为 34 成功、18 条件跳过、1 个已登记的静态检查红灯。引用和树均一致，沿用该树的普通 E2E、完整 I11、两档 fuzz 及编号专项证据。[合并前快照](pre.json) · [原验收与风险裁决](../README.md)

合并后独立读取远端 main 引用和实际提交对象。根树哈希相等，GitHub 递归列表完整；再用该列表与本地已验测试合并的 1,543 个条目逐项核对路径、模式、对象类型和 Git 哈希，差异为 0。[GitHub 合并回执](response.json) · [合并后核对](post.json)

main 推送已触发仓库例行 CI，本记录只证明合并及文件树一致性。两份 CI 工作流中的 staging/production 部署条件均不匹配本次 main push。核对时 GitHub 该提交的部署记录为 0。本次未执行部署或真实试用。
