# 迁移基线归档

这里保存从旧 Windows 与 macOS 客户端提炼出的迁移依据。旧项目的源码、构建和测试工程不属于新客户端的运行时依赖，也不作为新项目的平行工程结构。

- [Windows 第一期架构](windows/2026-08-17-phase-1-architecture.md) 记录 Cloud `list` 授权、只读盘、`media-ticket`、MediaHub Range 和缓存边界。
- [Windows 开发说明](windows/development.md) 记录旧工程的验证入口和完成度边界。
- [Windows 安装说明](windows/it-installation.md) 记录 WinFsp、安装与升级边界。
- [Windows 故障排查](windows/troubleshooting.md) 记录旧客户端诊断语义。
- [macOS README](macos/README.md) 与 [macOS 中文说明](macos/README.zh-CN.md) 仅保留产品与工程背景。

历史实施记录仅用于理解旧边界。新工程不继承旧机器、账号、测试计数、脚本或发布证据。StudioX Drive 的早期 SMB/代理素材计划在 [历史规划](history/2026-06-21-studiox-drive-desktop-project-plan.md) 与 [macOS 第一期计划](history/2026-06-21-studiox-drive-desktop-macos-phase1-implementation-plan.md)，只作背景参考。
