# main 合并后 CI 整改候选

开发分支 codex/np-main-ci-followup-6879 以 main 的 6879a8b 为基线。候选 817c2dd 修改两份工作流。主干原始运行仍保留 5 个首红；本记录列出分支修复与实际复验范围。Hermes 卡 t_7763acf7。[候选差异](https://github.com/VanTam-CN/law-oa-go/compare/6879a8b4964e54a8f7d621387acea48005008737...817c2ddb0ce4a9ef7cf68474ba37d30d8d6269c3) · [主干首红](../README.md)

| 提交 | 处置 | 复核口径 |
| --- | --- | --- |
| 428e2ed | 报告读取上游制品解压后的确切文件；成功时缺失或为空即退出 1，失败、取消或跳过则在摘要中保存上游真实状态。 | 从原生 job 142412335852 回执和产物 15455644281 复验。隔离机上取实际 YAML 步骤执行 8 组对照，托管运行器重新下载原制品并逐字节比对报告嵌入内容。真实主干综合报告 job 尚待候选合入后的 push。[本地对照](report-results.json) · [托管回执](hosted-report.json) |
| 45f91af | 仅 docker-build 声明 contents: read 和 packages: write，沿用原有登录、标签和推送逻辑。 | 结构比较核实只有该 job 的权限声明变化；未更改用户、仓库或包权限。仓库默认 token 权限为 read，旧作业实际为 Packages: read。包接口的只读查询返回 404，无法区分对象不存在与当前调用方不可见。只有获准的真实发布及按 digest 回读可以验证 GHCR 接受该身份。[原 registry 回执](../registry.json) |
| 817c2dd | 将既有合成 PG/Redis PGO 工作流开放为本仓库内的可复用调用。直接的 main push 和 CI/CD 的 main 专用 job 使用同一个采样、编译及 HTTP 验证实现；其他事件保留原有分流。 | 主干专用模拟分支只替换入口与 ref 判断。第二条用例保留 CI/CD 调用声明，test 前置读取原 main 的两条成功回执。模拟分支未运行镜像上传、部署或真实试用。[结构逐项核对](structure.json) |

## PGO 验证范围

两个入口分别在独立托管运行器启动合成 PG 16.14 和 Redis。实际执行现有测试与基准得到 CPU/内存 profile，分别以关闭 PGO 和显式 CPU profile 编译根程序，两版均须通过启动就绪及 50 次 health/live 请求。直接入口交付两种二进制、合并后的 profile 和两份报告；CI/CD 入口保留 pgo-build 制品名与 law-oa-go 可执行文件名。

早先的常规流程引用当前提交缺失的 scripts/pgo_workload.go 和 scripts/comprehensive_pgo_workload.go。本轮授权覆盖首版主干发布路径；普通非试点 PR、定时与手动事件仍沿用原分流，其中使用旧生成器的路径未在本轮重验。合成 profile 与健康响应不能证明真实案情负载下的性能提升。

## 部署前边界

既有静态红灯及两项复杂度、一项文件头裁决沿用原记录。候选需另行集成评审；实际发布须在获准的环境中证明发布身份对目标包有效，取得前后端对应制品的不可变 digest 并回读验证。目标 PG/Redis、042 与 086、兼容旧保存方、备份恢复、单实例切换、空白名单以及部署/试用授权按前轮清单执行。[部署前条件](../deployment.md)

## 托管结果

两个入口的隔离演练均在首次运行成功。直接入口上传双版本二进制、profile-data、性能记录与构建记录共四种制品；复用调用上传 pgo-build，其中的 law-oa-go 是使用 profile 编译的优化版。两个运行共实际构建并启动四次程序，每次通过 50 个额外的健康请求。两台独立 runner 各自采样，分别核对其产物。[直接入口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46586930419/job/142434995921) · [复用入口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46586930475/job/142435050025)

协调者下载全部 5 个制品 ZIP，核对 API 标记的大小和 SHA-256、内部文件清单、文件哈希。CPU/内存 profile 均可被 Go pprof 解析；双版本报告中的校验值和二进制一致。三份交付二进制均为 linux/amd64，Go 构建标记中两个优化制品含 PGO，标准版无 PGO 选项。嵌入的提交号是演练分支 0c86c9a。该分支只重绑定触发条件及模拟前置回执；这些文件不作为候选 817c2dd 的正式发布制品。[逐项结果](pgo-verified.json) · [原生作业与步骤](pgo-runs.json) · [分支与权限边界](boundaries.json)

## 独审意见

6.2 Astra 独立复核通过。两个需要在发布评审中保留的差异如下。[签审全文](astra.md)

- CI/CD 的优化二进制改用已验 pilot 的根包编译参数，旧 Makefile 的 netgo、osusergo 标签和链接参数不再沿用。本轮记录验证 Linux/amd64 合成服务可启动；正式制品仍须按目标运行环境验收。
- packages: write 绑定已有的 docker-build 作业。除 main 外，该作业原先已接受的分支、标签与 release 事件也使用同一声明；PR 不执行该作业。真实 GHCR 推送和按 digest 回读仍待发布授权。
