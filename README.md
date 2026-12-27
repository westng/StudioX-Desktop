# StudioX Desktop

StudioX 剪辑员工端的 Go/MyGo 双平台客户端。项目将登录、Cloud 素材授权目录、媒体 Ticket、Range 读取、读取租约、有界缓存和脱敏诊断放在共享 Go 核心，使用 MyGo 原生 UI，并通过 Windows 与 macOS 平台适配提供只读文件路径。

## 当前状态

新工程正在从旧 Windows WPF 和 macOS SwiftUI 客户端迁移。旧项目的契约与测试依据已归档到 [`docs/legacy`](docs/legacy/README.md)。代码存在、单元测试通过或最小窗口构建成功都不能替代 WinFsp、macOS 文件系统扩展、目标剪辑软件和安装生命周期验收。

共享核心当前包含 Cloud 登录与 refresh-token 轮换、完整素材清单 generation 同步、读取绑定与 Ticket 租约适配、HEAD/Range 读取、内存与 AES-GCM 磁盘缓存，以及脱敏诊断。MyGo 页面通过应用服务接口调用登录、会话恢复、素材、合集、设置和诊断能力。素材页支持服务端分页、当前页筛选、可视区域封面加载和视频预览代码，真实节点与双平台播放验收仍未完成。素材库和合集条目已接入原生文件列表拖拽，服务层仅从当前授权目录及活动挂载解析路径；macOS 挂载未实现，Windows/macOS 剪辑软件拖入尚未实机验收。

Windows 已接入 DPAPI 凭据保护、加密凭据文件原子替换和 WinFsp 只读适配。适配器会显式拒绝写入、创建、删除、重命名、安全描述符和属性修改。macOS 已接入 Keychain 凭据适配，真实文件系统挂载尚未实现，FSKit/macFUSE 路线仍待 P0 决策。因此 macOS 当前不能把授权素材交付给剪辑软件。Windows WinFsp runtime、Windows DPAPI、macOS Keychain、真实挂载、剪辑软件、安装和发行仍没有实机验收证据。

MyGo 当前锁定 `v1.0.0-beta.10`。该版本要求 Go `1.27.3` 或更高版本。发布前需要在受控 Windows 与 macOS runner 固定工具链、依赖哈希、签名和公证配置。

## 目录

```text
cmd/studiox/       桌面入口
internal/          共享领域、Cloud、目录、媒体、缓存、诊断和应用生命周期
platform/          Windows 与 macOS 系统适配
ui/                MyGo 原生界面
docs/              稳定文档、迁移基线和 AI 计划
各包 *_test.go      共享契约和平台适配测试
```

## 本地验证

```sh
gofmt -w .
go test ./...
go test -race ./internal/...
go vet ./...
```

本地工具链为 Go `1.27.3`。CI 已配置 macOS 与 Windows 测试和静态检查。交叉构建只能证明目标平台源码可编译，不能替代平台运行和剪辑软件实测。

配置项 `STUDIOX_CLOUD_BASE_URL` 用于桌面程序装配 Cloud 客户端，未设置时使用 `APP_URL`。`STUDIOX_MOUNT_POINT` 可覆盖平台挂载点。Cloud 地址接受 HTTPS，或仅用于本地开发的 HTTP loopback 地址。应用启动时尝试恢复凭据，登录或恢复后完整刷新授权目录并挂载只读文件系统。退出和目录刷新会先撤销旧 generation，再安全卸载活动挂载。

## 远端

目标仓库为 <https://github.com/westng/StudioX-Desktop>。本地 Git 仓库已建于 `main` 并配置该远端。本轮源码和文档已暂存以供检查，尚未提交或推送。旧 Windows 与 macOS 仓库目录保留在父工作区中，未被新仓库跟踪，也未被删除。
