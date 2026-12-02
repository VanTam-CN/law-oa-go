# PR #67 · 6.2 Astra 八项 I11 负向独审

**判定：8/8 按预期拒绝。** GitHub Actions 首轮 `46869767640` 为独立分支 push，attempt 1，工作流终态 `completed / failure`。逐作业核对了 GitHub 步骤记录及原始日志字节；八个 job 均仅在 `Run frozen probe natively` 失败，均命中各自的 marker 并以 1 退出。运行制品 0 个。[原生运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640)

**提交和入口。** wrapper `2acabecbc12aa22a91315caacf1f48f32e84b8f2`，树 `ce4b6ed54bce3473b7a15c8f3eb3d0de4ddf251d`，唯一父提交为固定测试合并提交 `e6484a2132337f37f7416920ae8ec8b164bb84f5`。该父提交的树为 `23be048c9b133390b47b1a2606c1faf5ceec3c31`，双亲依次为 base `91411652` 和 PR head `49c101ad`。wrapper 相对父树仅新增 `.github/workflows/np-cache-i11-neg8-hosted.yml`。与参考 `947fa6d` 同名入口逐行比较，仅替换触发分支及固定基线 SHA 两行。入口按路径触发，权限为 contents: read，checkout 不持久化凭据，Go 缓存关闭，矩阵 fail-fast 关闭。

**逐项证据。** 下表每行均从该 job 的实际输出核实相同的 checkout 链：先检出 wrapper，通过父提交、差异路径及干净工作树检查，再 detach 到固定提交；八份日志的 `RUN_SHA` 均为上列完整 `e6484a2132337f37f7416920ae8ec8b164bb84f5`。前五项调用冻结版 `early-pg.sh`，后三项调用 `i11-fuzz-probe.sh`，均携带对应探针名。散列为 GitHub 单作业原始日志的 SHA-256。

| 探针 / job | 故障输入 | 实际 marker | exit | SHA-256 |
|---|---|---|---:|---|
| missing-pg / [143420533700](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533700) | 不启动隔离 PG，数据库身份查询失败 | `M2_PG_UNAVAILABLE` | 1 | `0d19ff3c4f568922b3f599885747baf940273d5c0196b0d1c8f1e4df52e42f39` |
| missing-dsn / [143420533668](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533668) | 清除 NP_TEST_DSN，启动数据库前拒绝 | `M2_DSN_MISSING` | 1 | `32c6a386da9156164641201c1ef39b55361a7cc11d59c0b3c2fe8eb761e88860` |
| skip / [143420533710](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533710) | 编译 overlay 令必需并发测试调用 t.Skip | `M2_REQUIRED_TEST_SKIPPED` | 1 | `dfcd7a6199735c522714a5a53aff09286913c2cf572231a4dc787cd6f7a0b011` |
| partial / [143420533634](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533634) | 仅选 schema 测试，缺少必需并发测试 | `M2_REQUIRED_TEST_MISSING` | 1 | `1406310889ba724bf1ada6484971b852835799e97726fdd8ff1c0963dd6dc318` |
| none / [143420533995](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533995) | 选择不存在的测试名，零项执行 | `M2_NO_TESTS` | 1 | `fe914f2dab63ab36bd3fee80376c80498b298d2c21ffde4aefca292c79525b84` |
| fuzz-unknown / [143420533069](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533069) | 预检输入 unknown，日志另有「未知 test_type」 | `I11_FUZZ_PREFLIGHT_REJECTED` | 1 | `6afe8a0a62989dc4c152fedb975f59b640dee0ffdcee6338ec37f24ffb449f54` |
| fuzz-selected-failed / [143420533711](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533711) | 选中 validators，合成 failure 且 verified=true | `I11_FUZZ_SUMMARY_REJECTED fuzz-selected-failed` | 1 | `9155b9edb6eaac7934c51c1d3e436c56d24c6f254ff78ed1f8675a2c5af6ce67` |
| fuzz-missing-proof / [143420533658](https://github.com/VanTam-CN/law-oa-go/actions/runs/46869767640/job/143420533658) | 选中 validators，合成 success 但无 verified | `I11_FUZZ_SUMMARY_REJECTED fuzz-missing-proof` | 1 | `c1b82b7e5b8deedc94d457139019cc880a00e2dd5f186c1c24d305c14d63dd70` |

**GitHub 字段异常。** 对 143420533711，attempt 作业列表、单 job 和 check-run API 均返回 `status=in_progress`、`conclusion=failure`、`completed_at=2026-12-02T11:17:52Z`。8 个步骤的 status 全是 completed：6 成功、setup-go 按条件跳过、唯一探针步骤失败；探针、checkout 后处理和 Complete job 步骤的结束时间均为 11:17:50Z。日志在该秒依次记录摘要拒绝、exit 1 和清理。故该探针的拒绝行为已证实，job 顶层 status 与其余证据不一致，原因未证实。其余七个 job 均为 completed / failure。

**静态红灯。** PR 常规运行 46862574297 的 Code Quality 作业 143395423857 仍为 failure，失败步骤为「静态分析」。该项独立保留，不计入八项预期拒绝。[静态分析作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46862574297/job/143395423857)

**覆盖边界。** 八项与固定提交 tests.yml 的负向矩阵一致。skip、partial、none 检验 Go 事件校验器对跳过、缺项、零执行的拒绝；三个 fuzz 探针运行固定 fuzzing.yml 的预检或汇总 shell，采用合成输入或 job 结果，未实跑 fuzz 负载。本次证据来自包装工作流的真实托管 runner；原 tests.yml 的 workflow_dispatch 事件路由、正向 I11、生产环境及发布均在本次范围之外。

独立复算后对照 verification.json，八项 job ID、checkout、marker、exit 与原始日志散列一致。
