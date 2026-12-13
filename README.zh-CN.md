# LayerFerry（镜渡）

**自由流转镜像，连接不同仓库。**

[English](README.md) | 简体中文

LayerFerry 是一款独立的 Windows Docker / OCI 容器镜像管理工具，无需安装 Docker Engine 或运行 Docker Daemon，即可浏览仓库、拉取镜像、离线导入导出以及跨仓库同步。

![LayerFerry 深色主题仓库管理界面](docs/screenshots/zh-CN/registry.png)

**Windows AMD64 · 绿色便携 · Go + Viva 原生 GUI · v1.0.0**

[快速开始](#快速开始) · [功能特性](#功能特性) · [界面截图](#界面截图) · [GUI 框架](#gui-框架) · [源码构建](#源码构建) · [当前限制](#当前限制)

## 功能特性

| 模块 | 功能 |
| --- | --- |
| 仓库管理 | Docker Registry V2、Docker Hub、Harbor、Nexus；保存凭据、自定义 CA、可信 Token 服务 |
| 镜像查询 | 仓库与 Tag 搜索、自动匹配仓库、Docker Hub `library/` 补全、Manifest 及平台详情 |
| 本地镜像 | OCI Image Layout、SHA-256 内容寻址存储（CAS）、共享 Blob 复用、完整多架构拉取、添加 Tag、垃圾回收 |
| 批量传输 | Docker/OCI 归档导入、逐镜像独立导出 `.tar` 或 `.tar.gz`、保留源名称和 Tag 的批量上传 |
| 仓库同步 | 流式直传或本地中转、同步模板、配对前缀映射、固定 Digest 的预览计划及冲突策略 |
| 稳定性 | 有界任务队列、取消、安全重试、Blob 断点续传、磁盘配额与网络空闲超时 |
| 桌面体验 | 中英文界面、原生文件选择窗口、深色/浅色/跟随系统主题、便携 EXE、持久化设置 |

## 快速开始

### 直接运行

1. 在 [GitHub Releases](https://github.com/meilonme/layer-ferry/releases) 查看 Windows AMD64 发布包。如果尚未发布，可[自行构建](#源码构建)。
2. 将 ZIP 完整解压到可写目录。
3. 双击 `LayerFerry.exe`，无需 Docker Engine、Go 或额外运行环境。

执行大规模迁移前请备份数据，并先在非生产仓库测试。

### 浏览及拉取镜像

进入「远程仓库」，添加仓库并配置类型、鉴权信息。Docker Hub 地址使用 `https://registry-1.docker.io`，类型选择 Docker Hub，公开命名空间可填写 `library`。

进入「远程镜像」，搜索格式为 `[仓库地址/]镜像路径[:Tag]`：

```text
nginx:latest
library/nginx:alpine
registry-1.docker.io/nginx:latest
harbor.example.com/project/backend:v1
```

输入仓库地址时自动匹配已配置的仓库。支持目录查询时进行路径及 Tag 模糊匹配，目录不可用时支持精确镜像查询。仓库和 Tag 列表按 6:4 比例展示，内容左对齐。选择 Tag 后自动显示详情，点击拉取到本地即可下载完整平台镜像，并保留完整源引用。

### 镜像传输

在「镜像传输」页面通过圆角复选框选择一个或多个镜像。导入选择文件后立即执行；导出将每个选中的引用分别打包；上传至目标仓库时保留源镜像名称及 Tag。

| 归档格式 | 适用场景 |
| --- | --- |
| Docker Archive | 单架构镜像、Docker 风格归档 |
| OCI Archive | 多架构镜像、保留原始 OCI Digest |

两种格式均支持 `.tar` 和 `.tar.gz`。导出文件名为 `{镜像名称}_{Tag}.{后缀}`，名称中的命名空间分隔符替换为下划线，例如 `library_nginx_latest.tar.gz`。不覆盖已有文件。

### 跨仓库同步

选择同步规则模板、源仓库和目标仓库，每行输入一个同步表达式：

```text
library/nginx:latest
library/redis:*
project/*
library/nginx:1.28 => mirror/nginx:stable
```

按需添加前缀映射：

| 移除源前缀 | 添加目标前缀 | 映射结果 |
| --- | --- | --- |
| `library` | `mirror` | `library/nginx:latest` → `mirror/nginx:latest` |
| `project` | `backup` | `project/backend:v1` → `backup/backend:v1` |

多个源前缀匹配时选择最长项，仅应用同一行目标前缀；显式映射不使用前缀规则。源前缀留空为兜底规则，目标留空仅移除，两侧均为空的行忽略，重复源前缀报错。镜像列表输入框支持拖动调整高度。

配置可保存为可复用模板，临时模板也支持持久化。选择流式直传或本地中转，并设置冲突策略。**先预览同步计划，再确认执行。** 相同 Digest 自动跳过，未明确允许时不覆盖冲突 Tag。

## 界面截图

以下截图来自 Viva GUI 实际渲染，使用隔离测试仓库及模拟镜像数据，不包含真实仓库凭据。软件界面支持 English（默认）和简体中文，可在 Settings → Language（设置 → 界面语言）即时切换，重启后保留选择。本页所有截图均使用简体中文界面。

### 仓库配置

![仓库配置弹窗](docs/screenshots/zh-CN/registry-editor.png)

### 远程镜像查询

![远程镜像搜索、Tag 及多架构详情](docs/screenshots/zh-CN/remote-images.png)

### 批量镜像传输

![多选镜像传输页面](docs/screenshots/zh-CN/transfer.png)

| 导出归档 | 上传镜像 |
| --- | --- |
| ![批量导出弹窗](docs/screenshots/zh-CN/export.png) | ![批量上传弹窗](docs/screenshots/zh-CN/upload.png) |

### 跨仓库同步

![同步模板和配对前缀映射](docs/screenshots/zh-CN/sync.png)

![固定 Digest 的同步计划预览](docs/screenshots/zh-CN/sync-plan.png)

### 本地存储及外观

| 垃圾回收 | 浅色主题 |
| --- | --- |
| ![本地镜像垃圾回收确认窗口](docs/screenshots/zh-CN/local-gc.png) | ![浅色主题仓库管理](docs/screenshots/zh-CN/registry-light.png) |

### 语言与设置

![简体中文语言及存储设置](docs/screenshots/zh-CN/settings-light.png)

## 存储与安全

- 仓库凭据保存至 Windows Credential Manager，不写入 SQLite。鉴权要求 HTTPS，跨域 Token 服务须显式加入可信地址，Docker Hub 官方认证地址为内置例外。
- 本地存储在登记引用前校验 Blob 长度及 SHA-256。删除引用不立即删除共享 Blob，垃圾回收需要确认。
- 支持 HTTP Range 的仓库可断点续传。排队任务支持取消，重启时未完成任务标记为中断，不自动重放。
- 默认数据目录为 EXE 同目录的 `data/`，可通过 `LAYERFERRY_DATA_DIR` 覆盖。镜像存储目录可以独立配置。

| 资源保护 | 默认值 |
| --- | --- |
| 本地镜像存储上限 | 100 GiB |
| 单次拉取上限 | 20 GiB |
| 磁盘保留空间 | 2 GiB |
| 响应体读取空闲超时 | 60 秒 |

以上参数可在设置页面修改，重启后生效。存储配额属于应用级限制，不是操作系统硬配额。

## 自动构建与发布

GitHub Actions 在 `main` 分支推送、Pull Request 及手动运行时自动编译和测试 Windows AMD64 包。发布版本时，在目标提交上创建版本 Tag 并推送：

```bash
git tag -a v1.0.0 -m "LayerFerry v1.0.0"
git push origin v1.0.0
```

后续发布请使用尚未使用的新版本号。工作流校验 Tag，使用 Go 1.27.5 构建，执行测试和 Go Vet，校验便携 ZIP，然后将 ZIP 及 `.sha256` 文件自动发布到 [GitHub Releases](https://github.com/meilonme/layer-ferry/releases)。带预发布后缀的版本自动标记为预发布，正式版本正常发布。普通分支构建仅生成 Actions 构建产物，不覆盖已有 Release。

在 [Actions](https://github.com/meilonme/layer-ferry/actions/workflows/build-release.yml) 查看执行进度。

## GUI 框架

LayerFerry 基于 [Viva](https://github.com/vivaui/viva) 开发。Viva 是一个以 Go 为核心、采用原生 GPU 渲染的桌面 GUI 框架，在 Windows 上通过 Win32、Direct3D 11 及系统文字渲染能力绘制界面。LayerFerry 直接使用 Go 组件构建桌面界面，不依赖 HTML/CSS 页面、WebView、Electron 或内置浏览器运行时。

Viva 为 LayerFerry 提供布局与控件、主题、原生文件对话框和 GUI 离屏测试能力。当前项目在 `go.mod` 中固定使用 Viva `v0.6.12`，禁用 CGO 构建 Windows AMD64 便携程序。Viva 框架本身还面向 macOS 和 Linux，但 LayerFerry 当前仅支持 Windows AMD64。

- [Viva GitHub 开源项目](https://github.com/vivaui/viva)
- [Viva 官方文档及组件示例](https://vivaui.dev/)

## 源码构建

开发环境：Windows AMD64、Go 1.26 或更高版本。脚本也支持项目内的便携工具链 `.tools/go/bin/go.exe`。

```powershell
git clone https://github.com/meilonme/layer-ferry.git
cd layer-ferry
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

构建生成 `build/LayerFerry.exe` 和 `build/LayerFerry.ico`。

生成带版本号及 SHA-256 校验值的便携 ZIP：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/release.ps1 -Version 1.0.0
```

回归测试及依赖漏洞检查：

```powershell
go test ./...
go vet ./...
powershell -ExecutionPolicy Bypass -File scripts/audit.ps1 -BinaryPath build/LayerFerry.exe
```

发布脚本禁用 CGO，并通过 Viva 添加 Windows 图标及版本资源。依赖扫描使用 govulncheck，覆盖指定范围内的已知 Go 漏洞。

## 项目结构

```text
cmd/layerferry/       桌面程序及 GUI 测试
cmd/winresources/    Windows EXE 资源生成
internal/registry/   仓库协议、认证及 Provider
internal/store/      OCI 内容存储、归档及传输
internal/syncer/     同步计划及执行
internal/task/       任务调度、取消及历史
internal/database/   SQLite 元数据及模板
scripts/             构建、发布和漏洞扫描脚本
docs/                使用指南、验收报告及截图
```

## 当前限制

- 当前桌面目标为 Windows AMD64，不负责 Docker Engine 或容器运行管理。
- Docker Archive 仅支持单架构导出，完整多架构镜像请使用 OCI Archive。暂不支持无 Tag 归档导入、OCI referrers 及部分镜像层编码。
- Docker Hub 私有目录暂不支持枚举，具备相应权限时可通过精确路径查询私有镜像。
- 同步冲突检查并非仓库端原子比较交换，并发写入场景建议使用 Tag 不可变策略。
- 断点续传适用于本地 Blob 下载，不适用于远程上传或流式直传。真实 Nexus、生产仓库写入及物理磁盘耗尽仍待验收。
- EXE 尚未进行代码签名。漏洞扫描通过不代表不存在其他安全问题。

## 项目文档

- [English README](README.md)
- [详细使用指南](docs/user-guide.zh-CN.md)
- [开发路线](docs/roadmap.md)
- [安全审查报告](docs/security-review.md)
- [依赖漏洞审查](docs/dependency-audit.md)
- [P1 验收报告](docs/p1-acceptance.md)

## 致谢

基于 [Go](https://go.dev/)、[Viva](https://github.com/vivaui/viva)、[go-containerregistry](https://github.com/google/go-containerregistry) 及 SQLite 开发。桌面布局参考 [Motty](https://github.com/t8y2/motty)。