# PG 16.14 空 schema 初始化修复核验

**6.2 Astra 独审通过，空 schema 的 42P01 可在此候选关闭。** 独审另用正式 arm64 CLI 重跑首次、重复和旧库升级，在未植入测试约束的新旧 CLI 空库上，该自动分类外键实查均为 0。amd64 仅核对制品和扫描，全应用回归、真实库升级仍另计。[独立签核与复算记录](astra.json)

修复以 `c3998ccd26ab5c5bf684e55394ef2cb9135366d8` 为基线，冻结源码为 `db710c5446f0e4186b32bea37ea30a8aa5f98164`。Hermes 工单为 `t_a4b20149`。[上轮基线红灯](../go-high22/extra-pg-differential.json)

## 从首红到修复

显式启用 PostgreSQL 的具名集成测试时，GORM 在创建 `legal_statutes` 的同一条 DDL 中建立 `category_id → legal_categories.id` 外键。原模型顺序在被引用的分类表存在之前创建法条表，PG 返回 `42P01`。正式迁移 CLI 的连接配置关闭 GORM 的自动外键创建，因此原先 CLI 可以成功，而直接调用同一 bootstrap 函数的默认 GORM 连接失败。

Luna 先提交测试，并将早期单独夹具收敛进已有的 opt-in 集成测试（`895bf26`）。协调者在基线和这个仅改测试的提交上分别取得相同首红。随后生产提交只把 LegalCategory 排在 LegalStatute 之前。原外键策略、事务、迁移 SQL 和 v14 版本号均保留。测试断言本 schema 内的法条外键及两行关联在重复初始化后的状态。[Luna 执行记录](luna.json) · [协调者复核](coordinator.json)

## 三条实际数据库路径

| 路径 | 验证方法及结果 |
|---|---|
| 首次初始化 | 在全新 PG 16.14 上按具名测试进入空的非 public schema，启用默认 GORM 外键，执行 bootstrap，验证分类外键、插入关联数据并核对版本。另从候选 OCI 提取 arm64 迁移程序，用正式 CLI 在无业务表的新库初始化成功，建出 118 张 public 表。 |
| 重复执行 | 在同一库写入合成分类和法条，增加一个表达式索引和一条受校验的外键，再用同一候选 CLI 执行 bootstrap。规范化 pg_dump 结构摘要、两行完整内容摘要、版本与有效外键全数一致。bootstrap 本身按既有逻辑刷新 applied_at，该运行时间不计入业务行摘要。 |
| 已有库迁移 | 用上版已验 OCI 中真实的 arm64 迁移程序建立 v14 库，再加入同样的测试数据、索引和外键。改用新 OCI 中的迁移程序后，结构、两行数据和额外约束均保全。另在原具名 SQL 用例中执行 000062 与 000079，写入两条审核记录后重跑 000079，重复、更新与删除拒绝断言均通过。 |

CLI 两侧使用 PG 16.14 临时容器、独立新库与合成记录。结构摘要来自 `pg_dump --schema-only --no-owner --no-acl`，去掉客户端随机生成的 restrict/unrestrict 行；业务摘要取两条固定记录的完整 PostgreSQL JSON 文本。CLI 夹具外键由测试显式添加，默认 GORM 入口的自动外键由另一条独立用例验证。[CLI 源程序、退出与前后摘要](cli-pg.json)

复现具名用例需在专用 PG 16.14 空库中同时指定 `LAW_OA_RUN_POSTGRES_EVIDENCE_INTEGRATION=1` 和 `LAW_OA_POSTGRES_TEST_DSN`，执行 `go test -race -count=1 ./tests/integration -run '^TestPostgreSQL_ProductionExternalEvidenceMigrationAndBootstrap$'`。本轮同时执行了 database 和 integration 两个包的普通竞态回归；默认条件下跳过项另见回执，具名 PG 用例的结果来自显式启用后的运行。

## 后端制品复扫

从固定修复提交的 Git 归档构建原 Dockerfile 的 production 阶段，只导出本地 OCI。索引为 `sha256:ef61fa661a8957887475ba2eddf263a7871d144943e2a1e7436866ec862cfe27`。两个平台的 manifest、config、文件层和四个 ELF 均核对摘要。amd64 与 arm64 的服务及迁移程序实际使用 Go 1.26.11、x/net v0.62.0、x/crypto v0.58.0、x/text v0.43.0。[制品身份](identity.json) · [扫描参数与漏洞库](context.json)

用上轮冻结漏洞库按两个平台各扫一次，对每个程序检查完整扫描结果及包清单。原 22 个 HIGH（23 个公告/模块组合）在四个程序均未命中；各剩相同的 CVE-2026-26958（LOW）与 GO-2026-5932（UNKNOWN）。[四程序逐项矩阵](matrix.json)

前端发布件与真实前驱版本的成套回退件保留在人工卡 `t_562b434d`。完整浏览器 I11、远端 CI 和目标环境未纳入本轮。
