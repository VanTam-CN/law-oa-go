# PR #62 快速 fuzz 第 10 项退出复查

固定来源为 `efb824f38a7be6c70c299bd55fff7e95fc5e62f7`。原 PR 测试树在 Go 1.25.14、Linux/amd64、每目标 30 秒和并行度 2 下运行。第 10 项在 30.05 秒返回 `context deadline exceeded`，清理成功；前 9 项通过，随后 5 项未启动。原始日志的 SHA-256 为 `43d7ffbbf8ad7fba39167947d9fb71c8e0fc785ed754874a6b4eed8d70473f1e`。[原始作业](https://github.com/VanTam-CN/law-oa-go/actions/runs/46360671888/job/141657123432) · [首红摘要](first-red.json)

此轮用独立分支复查。目标函数调用内存中的键格式化，超长输入会跳过；目标和被调用函数均未使用上下文或定时器。上游记录了 fuzz 计时到期时父、子上下文取消之间的调度窗口。[目标函数](https://github.com/VanTam-CN/law-oa-go/blob/efb824f38a7be6c70c299bd55fff7e95fc5e62f7/internal/cache/cache_test.go#L241) · [Go 问题记录](https://github.com/golang/go/issues/75804) · [Go 修复提交](https://github.com/golang/go/commit/5a957dc766aed011cdfe7c953987a2ff86c0829c)
