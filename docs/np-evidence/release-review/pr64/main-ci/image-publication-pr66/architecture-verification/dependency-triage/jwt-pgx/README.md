# JWT 和 pgx 隔离候选验收

2026-12-02。主干基线 `91411652`，候选分支 `codex/np-deps-jwt-pgx`，Hermes `t_db373f03`。两个提交只涉及 go.mod 和 go.sum。JWT v5.0.0 → v5.2.2。pgx v5.6.0 → v5.9.2，并按 Go 模块图带入 x/sync v0.17.0、x/text v0.29.0、x/tools v0.36.0。Go 声明仍为 1.25.0，验收工具链为 Go 1.25.14。[JWT 提交](https://github.com/VanTam-CN/law-oa-go/commit/be64acaafeccbda02ef98a365bacfa0e7e0c2bfd) · [pgx 提交](https://github.com/VanTam-CN/law-oa-go/commit/9fbc75d7153812784bd82dccf443c4a21b2a09a7)

| 检查 | 实际结果 |
| --- | --- |
| 首次构建与校验 | 初次局部候选 bad459a 缺少 x/sync v0.17.0 的源码校验和。go mod verify 当时通过，只读构建失败。补齐后实际只读构建解析 1,304 个包，go mod verify 通过。 |
| 原生认证用例 | 在基线、仅升级 JWT 和最终候选上执行相同用例。每版 12 个顶层测试及 10 个子用例通过，覆盖登录、注销、会话撤销、续签轮换和并发重用拒绝。上述持久化用例使用 SQLite。 |
| PG 认证与事务 | 两版分别使用一次性 PostgreSQL 16.14，实际挂载 Go router，在进程内经 HTTP 处理器验证错误密码 401、登录 200、访问本人设备 200、登出 200、旧令牌 401、新登录 200。PG 仅有一条已撤销会话。参数化写入提交保留 1 行，回滚保留 0 行。未启用 Redis。 |
| PG 迁移与恢复 | 两版均通过真实 cmd/migrate bootstrap 两次及受控 086 追加。另建合成历史库，从干净检查点 1 执行仓内 078，再回退至 1，哨兵行未变。对 078 时刻的 pg_dump 进行 pg_restore 到空库，核对版本、会话行、哨兵行。历史链验证通过 lib/pq，bootstrap、应用读写通过 pgx。 |
| 历史目录末端回退 | 若提供的目录止于当前 078，原版和候选都因预检拒绝 down，数据库保持 078 clean、会话行保留。成功的回退使用包含后续 079 文件的目录；079 未执行。此结果只覆盖上述合成迁移和恢复，不外推为任意版本可回退。 |
| Linux 二进制复核 | 使用 CGO_ENABLED=0 构建服务与迁移程序，读取实际嵌入的模块版本。相同公告库下，amd64 基线服务命中 4 项目标公告，基线迁移程序命中 3 项 pgx 公告。候选 amd64、arm64 的两个程序均未命中这 4 项。对照旧版剔除目标项后的集合，两架构其余 49 个 Go 公告标识一致。 |

扫描使用 govulncheck v1.3.0 的 binary/module 模式，数据库时点为 2026-11-24 15:56 UTC。49 是这个二进制模块扫描口径下的计数，镜像 Trivy 台账继续单独维护。普通 E2E、完整 I11、拟发布 OCI 镜像逐摘要重扫与真实部署均未在该候选上执行。[结构化回执与散列](verification.json) · [原发布前台账](../README.md)

## 复核入口

认证用例可在三个固定提交的干净工作树上分别运行 `bash test-auth.sh <临时目录> <工作树绝对路径> <标签>`。PG 用例需本地 Docker、postgres:16.14、Go 1.25.14、psql 和空闲回环端口 18790。将 testdata 中的 probe.go 复制到专用临时目录，然后分别对基线、候选执行 `bash pg.sh <临时目录> <工作树绝对路径> <标签>`。脚本只连接本次创建的合成容器，使用随机凭据，进程结束时清理容器。首次空跑的 Go overlay 已被标记检查拒绝，最终回执均包含实际 PG_AUTH_OK 和迁移标记。公开证据仅含合成用例和摘要。

6.2 Astra 独立复核两次提交、模块依赖、六份扫描与 PG 回执，结论为隔离范围通过。独审复算已有输出，未另起 PG 或重扫。协调者回读了远端候选 SHA，本次分支推送触发的 GitHub Actions 作业数为 0。[独立审核记录](independent-review.json)

后续已在同一候选上完成普通 E2E 和完整正向 I11 的本地隔离回归。[阶段、逐例及 PG 回执](full-gates/README.md)

GitHub 已对 Draft PR #67 的测试合并提交执行普通 E2E 和完整正向 I11。逐项回执、静态检查差异和独审结论见 [PR #67 原生验收](native-pr67/README.md)。
