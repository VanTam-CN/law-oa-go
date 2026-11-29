# Draft #60 冻结版本独立复审

**两道原生门禁通过，#59 原 15 个失败或取消目标中 14 个已取得自身成功结果。最终 53 项检查为 34 成功、18 跳过、1 失败、0 取消，全部终态。唯一失败是 Code Quality。合并、部署、小范围真实试用分别 HOLD。** 用户已决定逐函数登记复杂度、保留红灯。本轮仍找到新增文件上的导入格式诊断，需要在合并签认时单独处置。[PR 检查](https://github.com/VanTam-CN/law-oa-go/pull/60/checks)

## 版本及两道门禁

GitHub 测试合并 f327153da0f0bce1e0cf163604610952442db68a 的双亲为 main d9c92fbd 和 PR 头 9fb84799，树 1c1f9d910f9deb7d42454543ad0f1c3988a6b8c3 与冻结头一致。05dfb408 是冻结头祖先，相隔 24 个提交、58 个变更文件。整改包括业务源码、测试与工作流。相对 #59，普通前端 E2E 规格、Playwright 配置和 full-I11 主脚本均无差异。[冻结头](https://github.com/VanTam-CN/law-oa-go/commit/9fb84799ab377f78bc42e4038d4f58e516edcc36)

| 门禁 | 本 PR 事件的证据 |
|---|---|
| 普通 Chromium | 作业 141401184632 成功。原始日志 SHA-256 与 e2e.json 一致。按规格和用例标题重建成功记录，17 个规格、115 条，与 #59 清单多重集合一致；115 passed，无重试或跳过。普通导航为 3003，4173 在本作业核对预览就绪。[作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806857/job/141401184632) |
| full-I11 | 作业 141399172760 成功。检出 f327153d，日志指纹与 i11.json 一致，17 个阶段全部 rc=0 并输出 I11_FULL_PASS。Go 32、带标签 Go 11、Jest 124；浏览器 9 组 34 项，包括路线 B 四项。PG 来源 0→3、回执 0→4，同版本关联 3、手工保存 1，指定目标字段、对照草稿及关联行保全通过。[作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806857/job/141399172760) |

## 原 15 项逐目标核对

以工作流名和作业名关联 #59、#60 的 GitHub 检查，原 9 失败变为 8 成功、1 失败，原 6 取消全部成功。

| 目标 | 真实执行与边界 |
|---|---|
| unit、integration | 两作业通过。隔离 MySQL 使用认证账号；integration 原始日志有四个 mysql 子用例 PASS，覆盖冲突匹配、DB 错误传递、并发审批仅一次成功、余额不足回滚。中间版本 141386237607 已越过认证，真实暴露方言夹具失败；最终候选修正历史客户选取及重复建表准备。[集成作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806900/job/141401030943) |
| 快速 Go fuzz、JWT、完整 fuzz、all 汇总 | 快速作业实际运行 Go fuzz 能力探针及限时目标；JWT 有具名 PASS 回执；完整作业有 15 条 FUZZ_TARGET_PASS，汇总步骤核对被选作业并成功。回执脚本要求目标名合法、目标日志含具名 Go PASS 后才输出 verified。[快速 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806900/job/141401030870) · [完整 fuzz](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806854/job/141399510760) |
| QueryBuilder 的 Where、Order、Like | 三个作业分别有自己的目标 PASS。首红三份日志分别报 Missing PASS；历史入口在带 ignore 构建标记的文件。新测试以独立内存 SQLite 执行生产 QueryBuilder，并与直接查询的行 ID 对照。MySQL 方言证据来自上一行的集成测试。[目标源码](https://github.com/VanTam-CN/law-oa-go/blob/9fb84799/internal/repositories/query_builder_fuzz_test.go) |
| 缓存的 SetAndGet、SetWithExpiration、ConcurrentAccess、LayeredCache_Get | 四项各自有真实 Go fuzz PASS，准备步骤要求作业独占的 Redis 容器返回 PONG。四个 fuzz 函数体实际只调用 buildKey，不能据此签认 Redis 读写、TTL 或并发语义。full-I11 另有独立真实 Redis 缓存阶段。[缓存目标源码](https://github.com/VanTam-CN/law-oa-go/blob/9fb84799/internal/cache/cache_test.go#L206) |
| PGO 支持探测 | 旧能力探测改为用 -pgo=off 真实编译，已通过。另核对 141399172527 的检出、采样和双构建步骤全部成功，于北京时间 11 月 30 日 00:07:12 结束。工作流分别用 off 和 CPU profile 构建根服务，启动后各要求 50 次健康请求成功。该证据覆盖编译及启动，不给出性能增益或生产验收结论。[PGO 作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806909/job/141399172527) |
| Code Quality | 仍失败。静态诊断归属及用户保留范围见下。 |

## 静态基线与残余根因

- 直接解析基线运行 46272848905 的 LINT_ROW，main d9c92fbd 有 4,071 条，整改前 #59 头 05dfb408 有 4,225 条。该运行对比的是这两个版本，未运行 #60。冻结树固定分析器 v1.64.8；main 与冻结树的 .golangci.yml 字节相同。基线作业原始日志指纹与归档一致。[同机基线作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46272848905/job/141377413523)
- 对 #60 静态作业 141399257825 重新解析带 Go 文件位置的原始文本诊断，含有列号及无列号记录，共 4,064 条，原始日志指纹与 final-lint-summary.json 一致。低于 main 的净数不能判定新增为零；与此前只数带列号 error 行的口径也不同。[冻结树静态作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46279806954/job/141399257825)
- 本地补充登记含 35 个函数、72 条指标，48 条为本路径新出现、24 条为基线同函数同规则已报且指标变化。已逐条核对冻结源码的文件、行号和函数归属。登记源于补充扫描，路径迁移也会影响分类；本次没有重跑该扫描。接受逐函数登记的决定保留。
- **复杂度以外仍有直接证据。** 将正式日志文件名与 main→冻结头的新增文件集合取交集，23 个文件共 43 条诊断，含 gocognit 18、gocyclo 3、nestif 2、**gci 20**。20 条 gci 落在 20 个文件；对照整改前同机输出，10 个文件当时已有该规则，另 10 个当时未显示，单行诊断折叠会影响可见性。至少 query_builder_fuzz_test.go 是本次相对 #59 新增的文件，正式日志第 13 行明确报 gci。该项属导入格式，与运行回归分开处置。43 条仅覆盖新增文件，不代表改动既有文件的全部净增诊断。
- 合并复核应单列非复杂度新增项，修复或由维护者明确接受其范围；保留现有复杂度红灯无需再要求用户重选。独审没有把全库 4,064 条都归责于本次整改。

## 副作用、放行与访问范围

六个绑定该头的 PR 工作流均查询 GitHub artifacts 接口，各为 0；最后结束的 PGO 作业完成后再次核查该 run 为 0。PR merge ref 的 Actions 缓存条目为 0，普通 PR 评论为 0。步骤记录显示覆盖率/Codecov、报告、截图、PR 评论跳过；通知、镜像及部署作业跳过。jobs.json 的终态计数和库存与独立查询一致。库存和工作流日志不覆盖平台订阅通知、临时目录或外部系统审计。

- **合并 HOLD。** 两项功能门禁通过，14 个原问题目标取得自身成功，静态作业仍红，复杂度以外的处置尚未签认。冻结版本仍为 Draft。
- **部署 HOLD。** 本次没有验证目标环境制品、迁移、备份恢复、回滚及单实例接管。
- **小范围真实试用 HOLD。** 本次没有取得具名律师及资料授权，亦未验证目标环境撤权、停用及原生新建风险隔离。

独立读取范围为 GitHub PR #59/#60 的检查、#60 的提交与作业、基线及中间首红日志、Actions 产物/缓存与 #60 评论计数，以及冻结 Git 源码和指定本地证据。local.json 所据三份事件流哈希已核，数字与锁键 32、QueryBuilder 16、隔离 PG 75 条含子用例 PASS，作为既有本地记录引用。未独立重跑本地测试、lint 或 CI，未读取密钥或连接业务服务，未访问 #52。唯一写入为本报告。当前会话无可核验的 6.2 Astra 子型号标识。
