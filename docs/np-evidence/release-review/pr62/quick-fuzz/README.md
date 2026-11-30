# PR #62 快速 fuzz 第 10 项退出复查

固定来源为 `efb824f38a7be6c70c299bd55fff7e95fc5e62f7`。原 PR 测试树在 Go 1.25.14、Linux/amd64、每目标 30 秒和并行度 2 下运行。第 10 项在 30.05 秒返回 `context deadline exceeded`，清理成功；前 9 项通过，随后 5 项未启动。原始日志的 SHA-256 为 `43d7ffbbf8ad7fba39167947d9fb71c8e0fc785ed754874a6b4eed8d70473f1e`。[原始作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432) · [首红摘要](first-red.json)

此轮用独立分支复查。目标函数调用内存中的键格式化，超长输入会跳过；目标和被调用函数均未使用上下文或定时器。上游记录了 fuzz 计时到期时父、子上下文取消之间的调度窗口。[目标函数](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/cache/cache_test.go#L241) · [Go 问题记录](https://github.com/golang/go/issues/75804) · [Go 修复提交](https://github.com/golang/go/commit/5a957dc766aed011cdfe7c953987a2ff86c0829c)

## 同目标退出对照

四个独立 Linux 作业均检出原源码 `efb824f`，执行同一 `Fuzz_CacheService_ConcurrentAccess`，以每目标 30 秒、并行度 2 运行。首行使用原版工具链。后三行在临时标准库 overlay 中仅延迟父上下文发布到期到子上下文被取消之间的调度，并从协调器观察父、子状态。对比第二、三行时，唯一变量是上游的一条错误判断。运行中的测试体、输入种子、预算和退出码规则相同。[原生诊断运行](https://github.com/VanTam-CN/law-oa-go/actions/runs/46364783409) · [逐作业观测](diag.json)

| Go 工具链与条件 | 观察到父到期且子尚未取消 | 目标结果 |
|---|---|---|
| 原生 1.25.14，自然运行 | 未插桩 | PASS，退出 0 |
| 1.25.14，固定调度窗口 | 是 | FAIL，context deadline exceeded，退出 1 |
| 相同 1.25.14 和窗口，加上游条件 | 是 | PASS，退出 0 |
| 已含上游修复的 1.27.4，相同窗口 | 是 | PASS，退出 0 |

旧 Go 的协调器接收自身 30 秒计时器的终止信号，然后仅用子上下文比较返回错误。子上下文尚未收到取消时，正常到期被当成测试失败；修复后的判断也核对父上下文。此机制足以解释原症状。原始作业没有记录当时的父子状态，无法事后观察那一次调度。原作业的清理成功，未改写退出码。

候选 `d6490da` 仅在 CI/CD 的 fuzz 作业与专用 fuzz 工作流使用 Go 1.27.4。项目 go.mod、其他 CI 的构建配置、目标程序、断言、超时和并行度均沿用基线。冻结清单的 125 个文件都核对了内容与模式。[候选](https://github.com/VanTam-CN/law-oa-go/commit/d6490da207d70640c05932eec51519de2f874399) · [范围核验](scope.json)
