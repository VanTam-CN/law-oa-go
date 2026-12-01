# QueryBuilder fuzz 整改运行证据

PR #60 首红（`query_builder_test.go` 整文件 `go:build ignore`、三个 fuzz 目标空循环假绿）整改后的本地运行证据。受测提交 `4e45f0f`（分支 `codex/np-pr59-remediation`），生成时间 2026-11-29 15:24 UTC。执行参数、逐目标次数与断言语义见 [verification.json](verification.json)。

| 目标 | 种子数 | 真 fuzz（2s、2 workers） | 执行次数 | 结果 |
| --- | --- | --- | --- | --- |
| Fuzz_QueryBuilder_Where | 5 | exit 0 | 16911 (8147/s) | PASS |
| Fuzz_QueryBuilder_Like | 6 | exit 0 | 16397 (7880/s) | PASS |
| Fuzz_QueryBuilder_Order | 2 | exit 0 | 16656 (8128/s) | PASS |

Where/Like 的预期结果不是人工写死的非空断言：对同一内存 fixture 先做直接参数化查询取得预期行 ID 列表，再与生产 QueryBuilder 的实际 ID 列表 `require.Equal`。命中与非命中都由同一对比覆盖，"name = ? 不存在"、"%不存在%"、"zz%"、"ad%"、"role = ? admin" 等零命中种子按空结果正确通过，不再对任意 fuzz 输入误报 NotEmpty。Order 仅受控 `name` 列与 ASC/DESC，对比完整行序。

每个 fuzz 目标持有独立 `file::memory:?cache=private` SQLite（连接池固定为 1 以保活内存库），Cleanup 在播种前注册并检查 Close 错误；不与包内其他测试共享状态，无包级 TestMain 与全局 DB。静态检查 `go vet`、`gofmt`、`go build ./...` 全部通过。

`scripts/fuzzing_test.sh -r` 端到端（每目标 2x）也通过：`-run/-fuzz` 双锚定后，脚本按 `^--- PASS: <目标> [(]` 在各目标日志核收精确 PASS 行，三目标各核收到 1 条，报告生成正常。运行记录含本机 /tmp 日志与输出目录，未推 CI；分支真实 runner 结果另行验收。
