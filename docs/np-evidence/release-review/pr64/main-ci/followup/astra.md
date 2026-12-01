# 6.2 Astra 独立只读复核 · 主干 CI 后续

**裁决：通过本轮限定范围的技术复核。** 两个 PGO 入口、fuzz 报告消费和镜像作业权限改动符合授权，未发现阻塞。托管实测来自已有隔离分支；合并、真实主干发布及生产部署均在本次授权之外。

**对象**　基线 `6879a8b4964e54a8f7d621387acea48005008737`，候选 `817c2ddb0ce4a9ef7cf68474ba37d30d8d6269c3`。独立读取 Git 对象，差异限于 `.github/workflows/pgo.yml` 与 `.github/workflows/ci-cd.yml`。

### 两个入口与原 pilot

直接 PGO 工作流遇到 main push 时进入 `pilot-pgo`。CI/CD 的 `pgo-build` 仍要求 main push 且前置 `test` 成功，通过同仓相对路径调用同一工作流，传入布尔值 `ci-build: true`。调用作业仅有 `contents: read`。旧的工作负载链在 main push 上跳过，原来带 `always()` 的末端报告也有显式排除。对 push、定时、手动及同仓／fork PR 的 26 组上下文重算三个分流谓词，78 项符合预期。原有分支和来源仓库判定保持原义，既有 pilot PR 不增加上传；普通 PR、定时和手动仍走原配置。

原 pilot 的前五步、服务和作业权限与基线逐项相同。PG 16.14、应用和基准各自的 Redis 7 均在 runner 内运行。逐包测试和基准产生 CPU、内存 profile，检查非空后合并。标准版明确用 `-pgo=off`，优化版指定合并 CPU profile，两者均从根包构建。每版都须启动、通过就绪检查、完成 50 次成功的 `/health/live` 请求并结束进程，随后才准备上传。

### 托管回执与产物兼容

两次均为 GitHub Actions 第一次尝试，作业实际检出隔离探针 `0c86c9ab15b2a3266bf552d661d1226fe9d9f925`。我将探针中的分支名还原后逐字段比较，直接工作流与候选一致，调用作业与候选 CI/CD 中的 `pgo-build` 一致。调用探针的前置步骤读取基线主干两个已成功测试作业的回执，本轮未重跑这两个测试。两次原生日志和步骤结论均证实准备数据库、采样、构建及验证双版本、上传通过；旧 PGO 链各跳过五个作业。

| GitHub 运行 | 最终作业 | 我下载后验过的归档及根目录成员 |
|---|---|---|
| [直接入口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46586930419/job/142434995921) | 2 成功、5 跳过 | `pgo-optimized-binaries` 包含 `law-oa-go-standard` 和 `law-oa-go-pgo`；`profile-data` 包含 `cpu.prof` 和 `mem.prof`；`pgo-performance-report` 和 `pgo-build-report` 各含同名 Markdown 文件。 |
| [CI/CD 调用入口](https://github.com/VanTam-CN/law-oa-go/actions/runs/46586930475/job/142435050025) | 3 成功、5 跳过 | 仅产出 `pgo-build`，内含优化版 `law-oa-go`。标准版也完成构建和运行验证。 |

独立重算五个 ZIP 的大小及 SHA-256，均与 GitHub 记录相符。三个二进制均为 Linux/amd64，内嵌 revision 与实际检出相符，两个优化版带 PGO 参数。两个 profile 均能由 Go pprof 解析。直接入口构建报告中的两个 SHA-256 与包内二进制一致，性能报告的两组字节数也与实物一致。本地另用合成文件确认调用入口确实复制优化版，缺优化版时准备步骤返回 1。

兼容范围为归档名称、包内路径、二进制角色及上述运行检查。CI/CD 的新入口采用 pilot 的根包编译命令，旧 Makefile 的 `netgo osusergo` 标签和链接参数不再沿用。此次报告提供字节数和健康请求计数，不能据此判断吞吐、延迟或生产性能收益。

### fuzz 综合报告

我取基线原始归档，独立执行 Git 对象中的 Bash 步骤。旧版遇到真实双层路径返回 1；候选同一输入返回 0，嵌入的正文逐字节匹配。上游 success 而目标缺失、为空或只有错层同名文件，三个控制均返回 1。上游 failure、cancelled、skipped 即使同时提供有效正文，也只记录相应状态；此时生成报告步骤可返回 0，上游原结论继续保留。以上共八组，修复范围限于综合报告的 fuzz 一节。

我还从 GitHub 核对已有报告探针的实际检出、成功标记和正文 SHA-256 `667aa39229350cd884fc25855a7ba2912d50fa096855ad713e1b5c930c5cac8f`，与基线归档 `15455644281` 相符。[原生报告作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46586299063/job/142432956210)

### 镜像权限与发布边界

`docker-build` 唯一差异为作业级 `contents: read` 和 `packages: write`。工作流级与其他作业未获包写权限，现有依赖、镜像地址、标签、登录及推送条件原样保留。该授权会覆盖作业原有的 main、develop、release/* 分支推送、v* 标签推送及 published release，均受原前置条件约束；PR 不运行此作业。基线日志记录包权限为 read，GHCR 拒绝创建组织包。本轮只确认 YAML 权限修正；组织创建包策略、包对仓库的访问以及真实登录推送仍须在获准的发布场景验证。[基线镜像作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46579296091/job/142413868221)

最终归档的五份 JSON 与上述独立核对一致。候选仅含正式工作流改动；两个探针工作流及测试专用分支触发均只存在于隔离提交。

独审署名　**6.2 Astra**　｜　2026-12-01
