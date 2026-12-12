# StudioX Desktop

这是 StudioX 剪辑员工端的 Go/MyGo 双平台客户端新仓库。

- 共享业务核心使用 Go，桌面界面使用 MyGo 原生 UI。
- Cloud `list` 是业务授权唯一来源，完整目录成功后才能原子切换 generation。
- 文件读取必须绑定当前账号、目录 generation、素材 ID、版本、大小、摘要和有效读取租约。
- 只读挂载只允许枚举、属性、打开和读取。创建、写入、重命名、删除和属性修改必须拒绝。
- Windows 使用 WinFsp 适配，macOS 先完成 FSKit 与 macFUSE 的 P0 选型。平台集成不能改变共享核心的授权决策。
- 不访问线上数据库，不在日志、诊断、配置或测试夹具中保存 Token、Ticket、媒体 URL、用户媒体内容或未脱敏绝对路径。
- 不自动提交、推送、签名、发布或删除旧客户端目录。删除旧目录前先确认迁移资料已归档，新仓库已独立构建和测试。

验证入口：

```sh
gofmt -w .
go test ./...
go test -race ./internal/...
go vet ./...
```

MyGo beta.10 要求 Go 1.27.3 或更高版本。当前开发机的 Go 版本需要在 P0 工具链检查中重新核对。
