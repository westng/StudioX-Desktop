# StudioX 剪辑员工端 Go/MyGo 双平台客户端技术整改方案

> 文档属性：计划
> 状态：进行中，方案方向已获项目维护者确认
> 创建日期：2026-12-11
> 最后核验：2026-12-23
> 适用范围：StudioX 剪辑员工使用的 Windows 与 macOS 桌面客户端，以及从当前原生客户端迁移到 Go/MyGo 的技术路径
> 权威边界：本文提出新的双平台客户端方案与阶段验收要求。当前业务行为以 StudioX Cloud、MediaHub 当前契约、StudioX for Windows 源码、测试及已确认架构为准。本文不代表接口已经核实、系统集成已经实现、实机验收已经通过或发布已经获准。

## 1. 目标与结论

本方案评估用 Go 与 MyGo 建设剪辑员工共同使用的 Windows/macOS 客户端，以共享界面和尽可能多的应用逻辑降低两套原生应用的重复维护成本。

**建议方向是采用 MyGo 原生 UI 与共享 Go 应用核心，为 Windows 和 macOS 分别提供窄的系统适配层。** Windows 继续使用 WinFsp 只读虚拟盘。macOS 单独验证 FSKit 或 macFUSE 等实际挂载方案。鉴权、完整授权目录、媒体读取、租约、缓存和诊断规则进入 Go 核心，操作系统 API 留在各自平台适配层。

MyGo 支持 macOS 和 Windows 桌面构建，原生 UI 使用 Go 与 GPU 渲染，并提供系统辅助功能和文件拖放接口。它不要求桌面目标使用 cgo，当前文档要求 Go 1.27.3 或更高版本。截至本文核验日期，MyGo 1.0 为 Beta 版本，最新公开版本为 beta.10。客户端框架可行性较高，API 稳定性与 macOS 文件系统扩展是进入完整移植前的关键验证项。公开资料见 MyGo [产品说明](https://mygo.run/)、[架构文档](https://mygo.run/docs/architecture)、[分发文档](https://mygo.run/docs/distribution) 与 [发布记录](https://github.com/egoist/mygo/releases)。

本方案以剪辑员工客户端为范围。现有 StudioX for macOS 的内容运营工作区不作为剪辑员工挂载链路的实现基线。它当前生产装配使用内存工作区仓库，工作区挂载路径尚未对应真实只读文件系统。[macOS 迁移归档](../../legacy/macos/README.md)

现有 `StudioX-for-Windows` 与 `StudioX-for-macOS` 目录只作为迁移前的源码、测试和设计证据，当前仍保留在工作目录中。新客户端代码直接位于 `StudioX-Desktop` 仓库根目录下。旧目录在需要的资料完成归档、迁移基线完成核对并取得删除确认后移除，不把两个旧项目继续作为新客户端的运行时依赖。

## 2. 现状与方案边界

### 2.1 Windows 当前基线

Windows 客户端已采用 `.NET 10 + WPF + MVVM`，围绕 Cloud 权限目录、WinFsp `S:`、`media-ticket`、MediaHub `HEAD`/Range 和有界加密缓存建立剪辑软件读取链。当前 Cloud `list` 的结果是素材业务授权的唯一来源。Go 移植应延续这些授权与读取规则，不依赖文件路径、旧缓存或 Ticket 扩大授权范围。[Windows 一期架构](../../legacy/windows/2026-08-17-phase-1-architecture.md) [Windows README](../../legacy/windows/development.md)

Windows 工程和测试可作为业务行为基线，但现有 C# 实现不能直接复用于 Go。Windows 文档中的构建、测试和预览证据日期为 2026 年 8 月，当前真实剪辑软件的随机定位、多素材并发、长句柄、性能、安装和完整发布生命周期仍需重新核验。[Windows 开发记录](../../legacy/windows/development.md) [IT 安装说明](../../legacy/windows/it-installation.md)

### 2.2 macOS 当前基线

现有 macOS 仓库是原生 SwiftUI/AppKit 内容运营工作区，产品能力和剪辑员工素材访问并不等价。当前项目最低系统版本为 macOS 15.0。新客户端需要实现真实的授权只读挂载、按需 Range 读取、凭据安全存储和剪辑软件路径交付。

历史 StudioX Drive 计划曾提出 macOS 优先、通过 SMB 挂载代理素材、Windows 后续补齐。当前 Windows 客户端已经形成 Cloud 授权清单与 MediaHub Range 读取架构。新客户端的媒体来源策略必须显式冻结，不能把两种数据面默认拼接。当前方案把 Windows 现行授权与读取契约作为技术迁移基线，并将“剪辑读原片还是代理素材”列为业务决策项。历史方案只作为背景资料。[历史项目规划](../../legacy/history/2026-06-21-studiox-drive-desktop-project-plan.md) [当前 Windows 架构](../../legacy/windows/2026-08-17-phase-1-architecture.md)

### 2.3 目标与非目标

目标包括以下内容。

- 一套 MyGo 主界面和一套 Go 应用核心，分别构建 Windows 与 macOS 发行包。
- 两端使用相同的登录、素材列表、过滤、预览、授权目录、媒体读取、缓存、诊断和更新业务规则。
- 向剪辑软件提供标准本地只读文件路径，打开、定位和读取都受当前 Cloud 授权和有效读取会话约束。
- 保留平台惯例，包括原生菜单、键盘焦点、无障碍、托盘或菜单栏入口、凭据保护、安装与升级。
- 通过接口、测试夹具和平台契约减少双端行为漂移。

本方案不包含 Cloud 或 MediaHub 生产服务的实现变更，不授权访问线上数据库、部署、发布、系统级驱动安装或员工设备操作。现有接口有缺口时，记录实际差异，另行形成明确项目范围后处理。

## 3. 建议的目标架构

```mermaid
flowchart TB
  UI[MyGo 原生界面]
  CORE[共享 Go 应用核心]
  CLOUD[StudioX Cloud API]
  READ[媒体读取引擎]
  HUB[MediaHub Range API]
  WIN[Windows 平台适配]
  MAC[macOS 平台适配]
  WFS[WinFsp 只读 S 盘]
  MFS[macOS 只读挂载]
  CREDW[DPAPI 与 Windows 凭据]
  CREDM[Keychain 与 macOS 凭据]

  UI --> CORE
  CORE --> CLOUD
  CORE --> READ
  READ --> HUB
  CORE --> WIN
  CORE --> MAC
  WIN --> WFS
  MAC --> MFS
  WIN --> CREDW
  MAC --> CREDM
```

### 3.1 共享 Go 核心

建议按业务能力拆分 Go 包，避免 UI 控件、系统文件系统和 Cloud 协议互相引用。

```text
cmd/studiox/                    桌面程序入口和运行配置
internal/app/                   生命周期、依赖装配、单实例协调
internal/domain/                素材、授权目录、读取会话和稳定错误模型
internal/cloud/                 Cloud API、登录、刷新、标签、分页素材和 Ticket
internal/catalog/               完整授权目录同步、身份校验和 generation 提交
internal/media/                 HEAD、Range、重试边界、租约和并发读取合并
internal/cache/                 有界分块缓存、LRU、加密接口和容量策略
internal/diagnostics/           脱敏事件、计数器、诊断快照与导出
internal/platform/windows/      WinFsp、DPAPI、Windows 路径与拖放
internal/platform/macos/        Keychain、macOS 路径与文件 URL 拖放
internal/presentation/          MyGo 页面、ViewModel/状态投影和桌面交互
```

Cloud API 与媒体读取通过接口隔离。UI 调用业务用例，不直接处理 Token、Ticket、URL、WinFsp、FSKit 或本地缓存路径。现有 Go 标准库可承担 HTTP、JSON、并发和文件操作，第三方依赖采用锁定版本及许可证清单。

建议定义平台无关的只读文件系统端口，至少覆盖目录枚举、文件信息、打开、偏移读取、关闭、取消、只读属性和挂载生命周期。平台后端把操作系统回调转换为该端口。Go 读取引擎统一执行当前账号、目录 generation、素材 ID、版本、大小、摘要、读取租约和有效 Ticket 校验。

### 3.2 MyGo 界面边界

主窗口使用 MyGo 原生 UI，不把网页作为主应用页面。素材库、筛选、设置、账户和诊断使用共享 Go 模型。视频预览采用单独接口，先验证各平台解码能力、音频策略、预览授权和资源释放，再确定是否使用 MyGo 视频能力或平台播放适配。

MyGo 控件采用框架 GPU 渲染，并通过平台辅助功能树暴露交互语义。界面验收覆盖 Windows UI Automation、macOS VoiceOver、键盘焦点、缩放、高对比度、深浅色和大素材列表滚动。界面使用自有组件并不免除平台外观、菜单、标题栏和拖放行为的检查。[MyGo 辅助功能](https://mygo.run/docs/ui/accessibility) [MyGo 拖放](https://mygo.run/docs/ui/drag-and-drop) [MyGo 列表与组件示例](https://mygo.run/docs/getting-started)

文件拖放必须携带挂载后的路径表示。Windows 验收系统文件列表拖放到 Premiere、剪映专业版。macOS 验收文件 URL 拖放到 Premiere、Final Cut Pro 和公司确认的其他剪辑软件。路径对象必须来自当前授权挂载，不能传 HTTP 地址、UNC、FileRef、缓存路径或未授权原路径。

### 3.3 授权与读取契约

1. 用户通过现有 Cloud 登录流程建立会话，平台凭据库保存刷新所需秘密。
2. 素材页按页请求 Cloud 素材列表。后台从同一个授权接口完整遍历，验证分页和响应后原子提交授权目录。
3. 只有具有素材 ID、版本、非负大小、摘要和安全相对路径的记录进入挂载目录。路径冲突、信息不足和响应异常均拒绝投影。
4. 文件系统收到文件打开请求后，从当前完整目录唯一解析目录项，复核账号、版本、大小、摘要、generation 和读取租约。
5. 读取引擎通过现有 `media-ticket` 获取短期数据面地址，再执行受控 `HEAD`/Range 和读取块缓存。
6. 所有真正的读取在需要时复核有效授权和租约。完整清单刷新失败、账号切换、最终 401、身份变化或退出时失效对应读取会话。
7. 缓存块按账号、素材、版本、摘要和偏移隔离。失去授权后缓存不可单独提供素材内容。

任何客户端重构不得将 `list` 的数据权限过滤复制为另一套本地授权算法，不根据本地绝对路径、缓存、合集内容、节点地址或预览 URL 扩大可读集合。不得因 Range 失败自动切换 SMB、完整文件下载、备用账号、旧 Ticket 或 MediaHub 物理路径。

### 3.4 平台适配

#### Windows

- 通过 WinFsp 暴露只读 `S:`，保持现行盘符语义、写入拒绝、文件身份绑定和活动句柄保护。
- 调研 `go-winfsp` 的 API 覆盖、许可证、线程回调、安全属性、目录枚举、取消、长路径、安装包兼容性和 WinFsp `2.1.25156` 兼容性。
- `go-winfsp` 能运行最小挂载不代表能复现当前 C# 读取会话的撤权、卸载和失败语义。
- Token 与磁盘密钥由 Windows 用户级 DPAPI 保护。StudioX 和 WinFsp 安装/升级维持分离的受控生命周期，遵循当前 IT 安装约定。
- 文件拖放使用系统文件列表格式，用户日常运行保持普通用户权限。

WinFsp Go 绑定来自独立开源项目，具体 API 和许可必须在 P0 检查。系统仍依赖经批准安装的 WinFsp 驱动。[go-winfsp 仓库](https://github.com/winfsp/go-winfsp) [go-winfsp API](https://pkg.go.dev/github.com/winfsp/go-winfsp)

#### macOS

- P0 比较 FSKit 与 macFUSE，评价支持系统版本、用户安装体验、App Sandbox/系统扩展要求、签名公证、系统升级兼容、崩溃恢复、卸载和剪辑软件表现。
- 优先为 macOS 26 及以上验证原生 FSKit 网络工作区。独立文件系统扩展 target、签名、公证、启用和宿主 Go 进程通信仍待实现。
- 若需覆盖 macOS 15，单独评估 macFUSE 的系统依赖、用户安装和设备审批流程。
- macOS 凭据通过 Keychain 保存。缓存密钥与数据文件遵循当前用户边界和文件保护策略。
- 挂载目录采用公司确认的稳定路径，保护路径身份、大小写规范化、Unicode、冲突处理和卸载生命周期。
- 主应用可用 Go/MyGo。FSKit 扩展如需 Swift/Objective-C 系统接口，作为窄的 macOS 平台组件维护，并通过稳定协议调用共享读取核心。

#### P0 挂载验证记录

本机 macOS 26.4.1 arm64，Xcode SDK 26.5。`FSKitDefines.h` 将基础 API 标为 15.4，`FSResource.h` 将 `FSGenericURLResource` 和 `FSPathURLResource` 标为 26.0。用 Clang 开启 `-Werror=unguarded-availability-new` 后，15.4 部署目标拒绝直接使用抽象 URL 资源，26.0 目标编译并在本机成功构造和回读该资源。此测试只覆盖资源 API。宿主应用的最低版本仍待决定。[Apple FSKit](https://developer.apple.com/documentation/FSKit) [FSGenericURLResource](https://developer.apple.com/documentation/fskit/fsgenericurlresource)

原生 FSKit 原型拟使用 `FSUnaryFileSystem` 和只读卷，使用 `FSSupportedSchemes` 声明专用方案，仅传递短期卷标识。宿主校验扩展身份和卷会话，按目录 generation 映射文件句柄，所有偏移读取通过现有 Go Reader 核验授权及租约。扩展须拒绝写入与元数据修改，保留模式清零才释放引用。失去宿主连接后拒绝继续读取。后续需验证系统页缓存、内存映射、撤权和剪辑软件的长句柄行为。

macFUSE 路线需要额外运行时，须按目标 OS 核实具体后端、设备策略、挂载选项及 I/O 性能。本机缺少 macFUSE 运行时，尚待独立环境验证安装、普通用户启用、卸载、故障恢复和剪辑软件随机定位。 [安装指南](https://github.com/macfuse/macfuse/wiki/Getting-Started)

### 3.5 安全、缓存与诊断

- Token、refresh token、Ticket、签名地址、原始路径和媒体内容不得进入普通日志、配置、崩溃报告或诊断导出。
- Windows 用户密钥使用 DPAPI，macOS 使用 Keychain 保存密钥。Go 缓存块采用经审查的 AEAD 算法加密，缓存容量、LRU、活动块保护和身份键按平台无关策略定义。
- 真实模式不能回退 Mock 媒体。Mock API 与合成媒体只允许进入显式本地演示和单元测试构建。
- 目录完整同步采用新 generation 暂存并在全部分页、身份及路径检查成功后原子切换。读取必须绑定 generation 和用户身份。
- 诊断记录稳定状态码、租约/Range/缓存计数、字节数、延迟和平台版本。默认不导出文件名、用户名称、媒体 URL、Ticket 或绝对挂载路径。
- 退出和更新应等待活动句柄安全释放。超时情况下保留可恢复状态与明确提示，不强制卸载正在被剪辑软件读取的卷。

## 4. 迁移策略

Go/MyGo 客户端使用新的 `StudioX-Desktop` Git 仓库，代码直接位于仓库根目录。远端地址为 `https://github.com/westng/StudioX-Desktop.git`。本地 `main` 分支和 `origin` 已初始化，当前源码和文档已暂存，未提交、未推送。旧 Windows 与 macOS 独立目录保持原样，不属于新仓库跟踪内容。

截至 2026-12-23，已建立 Go/MyGo beta.10 工程、共享 Cloud 登录/会话恢复与 refresh-token 轮换、完整素材目录同步、强文件身份与读取绑定、Cloud Ticket 租约适配、HEAD/Range 引擎、有界内存与 AES-GCM 磁盘缓存、Windows DPAPI、macOS Keychain、合集创建与分享、上传成片及登记结果核对、诊断记录和 MyGo 业务页面。当前源码还包含视频预览及封面按可视区域加载实现。服务层测试覆盖撤权、挂载、登出、退出和失败重试。Windows WinFsp 只读适配已经接入登录后目录刷新、挂载、撤权和安全卸载链，并显式拒绝文件内容、元数据、安全属性、删除和卷标修改回调。客户端已接入单实例唤回、托盘或菜单栏常驻、活动句柄保护、延迟卸载、切网及唤醒后重新同步。macOS 已验证 FSKit URL 资源和原生样片播放，真实文件系统挂载尚未实现。自动化验证已覆盖 Go 主机构建、Windows amd64 与 386 交叉构建、macOS arm64/amd64 交叉构建、主机 race 测试和 vet。交叉测试二进制只完成编译，没有在目标系统执行。未完成 Windows/macOS 实机凭据与挂载、辅助功能、剪辑软件、安装、签名、公证或发行验收。

源码进展与阶段验收分别记录。Go/MyGo 主框架、Cloud/媒体共享核心、Windows DPAPI、Windows WinFsp 只读行为、macOS Keychain 和 MyGo 功能原型已进入源码。当前默认值暂设为 2 GiB 加密磁盘缓存和 4 MiB Range 块，须在剪辑软件实测后调整，不作为性能预算结论。由于 macOS 挂载路线未选定，双平台剪辑读取链目前不完整。当前自动化测试没有证明目标系统运行、剪辑软件兼容、签名、公证、安装或发行就绪。

建议的根目录结构如下。

```text
StudioX-Desktop/
├── cmd/studiox/                 # Go/MyGo 应用入口
├── internal/                    # 共享领域、Cloud、媒体、缓存、诊断与平台端口
├── platform/windows/            # WinFsp、DPAPI、Windows 安装与文件拖放
├── platform/macos/              # FSKit 或 macFUSE、Keychain、macOS 安装与文件 URL 拖放
├── ui/                          # MyGo 页面、组件、状态投影和资源
├── tests/                       # 共享契约、平台适配和端到端测试
├── packaging/                   # Windows 与 macOS 打包、签名、公证和校验
├── docs/                        # 新客户端稳定文档与 AI 过程材料
├── go.mod
└── README.md
```

平台专用文件可以分目录维护，不能把两个旧仓库整体复制成平行的 Windows/macOS 工程。若 macOS FSKit 扩展必须使用 Swift 或 Objective-C，扩展源码仍放在新 `StudioX-Desktop` 仓库的 `platform/macos` 下，并通过明确协议连接共享 Go 核心。

先以现有 Windows 客户端的授权和读取行为作为基线，按垂直切片逐步移植。现有 Windows 客户端在 Go 版本通过 Windows、macOS 和实际剪辑软件验收前继续作为行为参考与回退版本。两套客户端的并行期应限制在验证与迁移需要的时间窗口，不作为长期维护方案。

每个完成切片都维护与 Windows 现状对应的行为表、契约测试及差异记录。不得仅以页面已实现、单元测试通过、目录已挂载或单个文件读取成功标记切片完成。

截至 2026-12-23 的功能差距核对见 [旧版功能规划差距核对](../reviews/2026-12-23-desktop-legacy-function-gap-review.md)。核对表区分源码、自动化测试与实机验收。素材库及合集条目现已接入 MyGo 系统文件列表拖拽，服务层仅解析活动挂载中仍获当前 catalog 授权的路径；Go 测试、race 和 vet 已通过。macOS 只读挂载未实现，Windows WinFsp 与剪辑软件也缺目标系统证据，因此原生剪辑软件拖入仍未验收。视频预览与合集使用现有 Cloud 接口。已通过回归测试验证挂载不可用时可保留完整授权清单并加载预览，Cloud/MediaHub 真实节点和双平台解码仍未验收。

## 5. 验收体系

### 5.1 自动化验证

- Go domain/API/catalog/media/cache 层运行单元测试、竞争检测、模糊测试和跨平台编译。
- Cloud 请求/响应使用脱敏契约夹具，验证分页完整性、错误状态、401、响应畸形和身份冲突。
- `ReadAt(offset, length)` 验证块边界、随机偏移、重复定位、并发合并、取消、Ticket 更新、Range 边界和资源关闭。
- 缓存测试验证 AEAD 篡改拒绝、账号/素材/版本隔离、容量上限、LRU、活动块保护和失权后拒绝读取。
- WinFsp 与 macOS 文件系统适配层按相同测试向量运行目录枚举、属性、读写拒绝、句柄、挂载/卸载及错误映射。
- MyGo 界面端到端测试覆盖可访问性节点、键盘、筛选分页、错误恢复、对话框与窗口生命周期。
- 在 Windows 10/11 x64、macOS 支持版本和 Apple Silicon/Intel 设备上执行 CI 构建矩阵。CI 不替代实机系统集成验收。

### 5.2 实机和剪辑软件验证

每个支持组合分别记录 OS 构建号、CPU 架构、客户端版本、驱动/扩展版本、剪辑软件版本、机器配置、网络条件、数据源模式、运行 ID 和结果。

验收文件集至少包含中文和 Unicode 名称、空格、长路径、多个目录层级、小文件、常规视频、大文件、损坏元数据和不可用素材。剪辑操作至少覆盖首开、连续播放、跳转到随机时间、反复定位、多个素材并发、长时间句柄、暂停/恢复、应用切换和释放。

业务故障矩阵覆盖 Cloud 不可达、MediaHub 不可达、Range 响应不一致、Ticket 到期、账号撤销、素材版本变化、分页失败、睡眠唤醒、网络切换、磁盘缓存上限、WinFsp 或 macOS 扩展不可用、卸载受活动句柄阻止。

### 5.3 建议的最低验收标准

- 可见授权素材集合与同一用户 Cloud `list` 一致，差异为零或逐条有明确的缺少强身份拒绝原因。
- 未授权、过期、撤权、身份变化和清单失败场景均拒绝新读取。旧缓存不能绕过授权。
- 所有写入、创建、删除、重命名和属性修改请求均被文件系统拒绝。
- 目标剪辑软件能从 UI 拖入路径、播放并随机定位。目录列表、文件首开和跳转延迟满足公司确定的性能目标。
- 拖动多个素材不会误传路径、预览 URL 或缓存文件。应用退出时保护活动读取并完成可验证的挂载状态转换。
- 安装、升级、修复、卸载和重装不破坏用户数据，不卸载其他应用可能共享的 WinFsp，不遗留无法恢复的挂载。
- Windows 与 macOS 均有签名发布产物、校验清单、版本/Git SHA 追溯和脱敏诊断材料。

性能阈值须在实机基线阶段登记，不在本方案中虚构数字。测试失败、网络故障或外部节点不可达均保留原始脱敏证据，不覆盖后续通过运行。

## 6. 阶段计划清单

以下条目在开发内容和验收内容均完成前保持未完成。结论按源码、自动化结果、Windows/macOS 实机证据和真实剪辑软件证据分别更新。

- [ ] **P0 业务与平台决策冻结**。开发内容：确认剪辑载荷为原片还是代理素材、支持的 Windows/macOS 最低版本、普通员工账号范围、剪辑软件和版本矩阵、媒体缓存边界、离线语义、安装/更新渠道，以及现有 Windows 工作区是否继续使用 `S:`。验收内容：形成由产品、Windows IT、macOS 管理者和客户端维护者确认的决策表；指出与 2026-06 SMB/代理素材计划及 Windows 当前 MediaHub Range 架构的每项差异；没有足够证据的能力标注为待核实。
- [ ] **P0 MyGo 框架与许可锁定**。开发内容：锁定 MyGo Beta 版本和 Go 工具链，核对依赖树、许可证、安全更新策略、Windows/macOS CI 构建、GPU 绘制、无障碍、文件拖放、主题、菜单、窗口缩放、IME 和视频预览扩展性。验收内容：两端建立最小原生 UI 应用并通过构建、启动、键盘和辅助功能探针；生成可重放的框架能力矩阵和升级规则；未通过的 UI 能力不进入全量页面迁移。
- [ ] **P0 macOS 挂载路线决策**。开发内容：在目标 Mac 设备验证 FSKit 与 macFUSE，记录最低 OS、签名、公证、扩展启用、非管理员用户安装、恢复/卸载流程、公司安全策略和剪辑软件可读性。验收内容：选定路线并给出真实 Mac 端测试报告；确定与 Go 核心通信的边界、协议、版本和失效语义；确认 macOS 26 以下设备的工作区支持策略。
- [ ] **P0 Go WinFsp 适配预研**。开发内容：核对 go-winfsp 依赖版本、许可证、WinFsp 2.1.25156 兼容性、只读目录/文件操作、句柄生命周期、取消、异常恢复、常规用户运行与安装协调。验收内容：在隔离 Windows 测试环境通过只读卷枚举、打开、偏移读取、拒写、撤销句柄和卸载测试；记录与现行 C# WinFsp 实现的差异，不把 Go 包存在写成端到端兼容。
- [ ] **P0 旧客户端资料归档与目录清理准备**。开发内容：盘点 `StudioX-for-Windows` 与 `StudioX-for-macOS` 中仍具迁移价值的源码契约、测试向量、设计、安装边界和验收证据，将需要长期引用的资料复制或改写到新 `StudioX-Desktop` 仓库或稳定文档；建立旧目录删除清单，不复制旧项目的平行工程结构。验收内容：新仓库不依赖旧目录即可完成源码、测试和文档检查；删除清单逐项标明已归档、无需保留或待确认，删除动作取得维护者明确确认。
- [ ] **P0 行为契约与测试夹具**。开发内容：从 Windows 当前源码和测试提炼登录、完整 `list` 同步、强文件身份、分页失败、Ticket、Range、缓存、撤权、账号切换、拖放和退出行为，建立脱敏共享测试向量。验收内容：每项契约关联至少一个源定义、现有消费者或测试依据；Go 侧测试能使用同一组输入断言相同安全决策和稳定错误状态。
- [ ] **P1 StudioX-Desktop 仓库与工程基线**。开发内容：在新的 `StudioX-Desktop` 仓库根目录建立 Go/MyGo 模块结构、平台目录、构建脚本、版本策略、依赖锁定、许可证清单、CI、安全扫描、代码格式和文档导航，使用远端 `https://github.com/westng/StudioX-Desktop.git`，并保持旧目录不作为新仓库的长期工程结构。验收内容：CI 可在受控 Windows 与 macOS runner 构建根目录中的 MyGo 原生 UI，跨编译 Go 核心并运行测试；安装包不包含 Mock 媒体、秘密或未授权配置；旧 `StudioX-for-Windows` 与 `StudioX-for-macOS` 目录不属于新仓库的运行时依赖。当前已有模块、基础 CI、文档导航和本地交叉构建，签名发行配置、安全扫描和受控 runner 的 UI 启动检查仍未完成。
- [ ] **P1 MyGo 界面纵向原型**。开发内容：登录页、素材分页卡片、筛选、视频预览、账户状态、设置入口、诊断窗口和基于授权挂载路径的系统文件拖放已进入 Desktop 源码，使用脱敏夹具覆盖主要业务状态。验收内容：Windows 与 macOS 获得相同业务页面和可访问语义；键盘、IME、缩放、深浅色、高对比度、VoiceOver/UI Automation 和目标剪辑软件接收文件路径仍需取得证据。
- [ ] **P1 共用 Cloud 登录与素材目录**。开发内容：按现有接口实现登录/刷新/退出、当前用户、素材分页、标签和完整目录同步、generation 原子提交、会话取消与平台安全存储接口。验收内容：使用脱敏 API 合约测试验证分页失败不提交残缺目录、401 清理会话、Token 不进日志、路径冲突拒绝投影，并与 Windows 行为表一致。
- [ ] **P1 共用媒体读取引擎**。开发内容：实现素材身份绑定、读取租约、短期 Ticket、HEAD/Range、并发续期协调、严格响应校验、有界重试、块缓存、容量控制和失权失效。验收内容：针对随机偏移、重复读取、块边界、并发、取消、错误响应、Ticket 更新、缓存篡改、账号切换和清单变更的自动化测试全部通过；无完整媒体预下载和未授权回退。
- [ ] **P1 Windows 只读挂载集成**。开发内容：将 Go 读取引擎连接 WinFsp，保持 `S:`、安全路径映射、只读权限、当前账号绑定、活动句柄保护和关闭协调。验收内容：当前 Windows 支持矩阵中的普通用户可看到与 Cloud 授权目录一致的路径，剪辑软件能播放、跳转、重复读取并正确释放；全部写入类操作失败，异常和撤权行为取得证据。
- [ ] **P1 macOS 只读挂载集成**。开发内容：按 P0 决策实现 FSKit 或 macFUSE 适配、文件属性、偏移读取、用户态扩展通信、Keychain、稳定挂载点、文件 URL 拖放、睡眠恢复和卸载协调。验收内容：每个支持 macOS 版本均验证普通用户安装/运行、真实授权目录投影、剪辑软件导入/随机定位、拒写、撤权、睡眠/唤醒、更新和卸载；失败时有可诊断状态并安全关闭读取。
- [ ] **P2 双平台功能迁移与差异收口**。开发内容：迁移素材列表、标签筛选、个人合集读取、预览、播放偏好、工作区状态、更新入口、账号/诊断与窗口交互；仅在产品决策确认后实现对应业务能力。验收内容：逐页面完成需求矩阵，确认用户可见功能、键盘/无障碍行为和错误状态在两端一致；差异只限经确认的平台交互并记录依据。
- [ ] **P2 安全与故障矩阵**。开发内容：覆盖过期 Token、最终 401、素材撤权、版本/摘要变化、Ticket 到期、错误 Range、失联节点、分页失败、缓存损坏、路径冲突、进程崩溃、睡眠和活动句柄退出。验收内容：每个故障均按统一决策失败关闭，不把离线缓存、Mock、代理预览、SMB 或历史路径变成授权来源；诊断无秘密、媒体 URL、Ticket、用户媒体内容和未脱敏绝对路径。
- [ ] **P2 剪辑软件与性能验收**。开发内容：对公司确认的 Windows/macOS 剪辑软件执行首开、播放、随机定位、反复定位、多素材并发、大文件、长路径、长句柄、音视频代理或原片加载测试，采集网络、CPU、内存和缓存数据。验收内容：每个受支持组合均通过登记的性能预算和业务场景；失败运行保留并能复现；根据测量数据冻结 Range 块、预读、超时和缓存参数。
- [ ] **P3 双平台安装、更新与回滚**。开发内容：生成 Windows 签名 MSI/企业协调包和 macOS 签名、公证、DMG 或 ZIP，制定 WinFsp 与 Mac 文件系统扩展依赖安装、升级、修复、卸载、数据迁移、更新渠道和回滚策略。验收内容：在干净设备和普通员工账号完成安装到卸载全生命周期；签名、公证、摘要、版本和 Git SHA 可追溯；升级或失败恢复不破坏用户数据、不卸载共享依赖、不遗留挂载。
- [ ] **P3 迁移切换与旧客户端退役**。开发内容：定义测试用户试点、版本共存策略、配置/缓存迁移、升级路径、客服与回滚窗口，以及旧 WPF 客户端停止新增功能的时间点。验收内容：试点达到产品定义的稳定期和故障阈值；员工账户、素材集合、剪辑软件兼容和诊断完整；只有获得旧客户端停止发布及支持的业务确认后才标记退役完成。

## 7. 关键风险与处理方式

| 风险 | 影响 | 处理方式 |
| --- | --- | --- |
| MyGo Beta API 或绘制行为变化 | 页面、输入法、辅助功能或拖放回归 | 锁定 Beta 版本，建立平台 UI 契约测试，升级必须通过两端 smoke 与回归矩阵 |
| macOS 文件系统扩展实施和分发 | 客户端可能无法以可接受的员工安装体验提供文件路径 | P0 先比较 FSKit 与 macFUSE，制作真实系统扩展原型后再实施完整 UI |
| Go WinFsp 绑定与现行 .NET 行为存在差异 | 读取、撤权、句柄或卸载语义产生安全退化 | 使用统一文件系统端口和脱敏测试向量，逐项与现有实现对照 |
| 旧计划使用 SMB 代理，新 Windows 客户端读取 MediaHub Range | 媒体来源、权限、带宽和剪辑体验需求不同 | P0 冻结原片/代理策略和数据面，不在代码中隐式混用 |
| 当前 Windows 自动化结果较旧 | 无法仅依据历史测试判断 Go 迁移的功能差异 | 在 Go POC 之前重跑适用基线，记录源码 SHA、机器、环境、TRX 与实机操作证据 |
| 两套实现并行期过长 | 增加修复和需求维护成本 | 分阶段垂直迁移，冻结非关键旧 UI 开发，按明确切换窗口退役旧客户端 |
| MyGo 的 native UI 与平台原生交互存在差别 | 视觉或无障碍体验不满足员工预期 | 使用公司真实键盘、屏幕阅读器、缩放和剪辑软件进行手工验收 |

## 8. 待评审的产品决策

1. 剪辑软件应打开原片还是低码率代理素材。现行 Windows 读取架构与历史 SMB 代理素材计划不同，需明确性能和画质目标。
2. macOS 只读工作区能否以 26 为原生 FSKit 网络资源支持下限。若 macOS 15 也需挂载，需验证 macFUSE 的安装、审批与维护成本。
3. 公司正式支持的 macOS 架构、Windows 版本和剪辑软件版本清单。
4. 新 `StudioX-Desktop` 仓库的远端地址已经确定为 `https://github.com/westng/StudioX-Desktop.git`。仍需确认发布所有者和渠道，以及 Go 应用与 macOS FSKit 扩展的维护归属。
5. MyGo Beta 是否可接受作为第一阶段 UI 基础，是否要等 1.0 stable 再进入正式迁移。
6. 现有 Windows 用户数据、设置和缓存是否需要自动迁移，或由新客户端重新登录并重建目录与缓存。
7. MyGo 原生 UI 是否满足公司对 Windows/Mac 原生感、无障碍、缩放、深色模式和输入法的要求。

## 9. 资料与权威来源

- StudioX for Windows 迁移前产品基线见 [README](../../legacy/windows/development.md)、[开发记录](../../legacy/windows/development.md)、[安装说明](../../legacy/windows/it-installation.md) 和 [已确认架构](../../legacy/windows/2026-08-17-phase-1-architecture.md)。这些链接仅在旧目录删除前有效，删除前必须完成 P0 资料归档。
- StudioX for macOS 迁移前范围见 [macOS 产品摘要](../../legacy/macos/README.zh-CN.md) 与 [工程边界摘要](../../legacy/macos/README.md)。归档目录不含旧客户端源码。删除旧客户端目录前仍需完成 P0 资料清单和迁移基线核对。
- 历史 StudioX Drive 的 SMB/代理素材方向见 [项目规划](../../legacy/macos/README.zh-CN.md) 和 [macOS 第一期计划](../../legacy/history/2026-06-21-studiox-drive-desktop-macos-phase1-implementation-plan.md)。历史文档不能覆盖当前源码和后续确认的业务决策。
- MyGo 资料见 [官网](https://mygo.run/)、[Getting Started](https://mygo.run/docs/getting-started)、[架构](https://mygo.run/docs/architecture)、[无障碍](https://mygo.run/docs/ui/accessibility)、[拖放](https://mygo.run/docs/ui/drag-and-drop)、[分发](https://mygo.run/docs/distribution) 和 [GitHub Releases](https://github.com/egoist/mygo/releases)。继续使用时需重新核对当前版本和支持状态。
- Go WinFsp 预研入口见 [go-winfsp](https://github.com/winfsp/go-winfsp) 与 [包 API](https://pkg.go.dev/github.com/winfsp/go-winfsp)。
- macOS 文件系统扩展参考 [Apple FSKit](https://developer.apple.com/documentation/FSKit)、[Apple System Extensions](https://developer.apple.com/documentation/systemextensions)、[macOS 15.4 Release Notes](https://developer.apple.com/documentation/macos-release-notes/macos-15_4-release-notes) 和 [macFUSE Getting Started](https://github.com/macfuse/macfuse/wiki/Getting-Started)。

本文为计划，不构成已完成实现或验收记录。后续进入开发后，源码、自动化、目标 Windows/macOS 实机及剪辑软件证据分别更新到对应计划条目。
