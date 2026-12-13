# LayerFerry 详细使用指南

[返回中文 README](../README.zh-CN.md) · [English README](../README.md)

以下命令均在项目根目录执行。

Windows 独立 Docker / OCI 容器镜像管理、传输和同步工具，不依赖 Docker Engine。

Move images. Bridge registries.

## 直接运行

将 Windows AMD64 1.0.0 便携包完整解压至可写目录，双击 LayerFerry.exe。无需 Docker、Go 或安装程序。生产迁移前请先在测试仓库验证；升级软件前请退出程序并备份数据目录。

## 开发

Go Module 为 `layerferry`，程序入口为 `cmd/layerferry`。

使用 Go 1.26+；支持项目内 .tools/go/bin/go.exe。执行：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

生成 build/LayerFerry.exe 和 build/LayerFerry.ico；EXE 包含应用图标和版本资源。程序默认在 EXE 同目录 data/ 保存配置数据库，可用 LAYERFERRY_DATA_DIR 覆盖。

## 界面

GUI 使用 [Viva](https://github.com/vivaui/viva)（当前依赖版本 `v0.6.12`）。它是 Go 原生 GPU 桌面框架，Windows 后端使用 Win32 和 Direct3D 11，无需 WebView 或捆绑浏览器运行时。LayerFerry 通过 Viva 的 Go 布局和控件实现主题、弹窗、原生文件对话框及离屏 GUI 测试，并以无 CGO 的方式构建 Windows AMD64 EXE。框架的开发指南、API 和组件示例见 [Viva 官方文档](https://vivaui.dev/)。Viva 的其他平台支持不代表 LayerFerry 已支持对应平台。

1.0.0 延续参考 [Motty](https://github.com/t8y2/motty) 的原生桌面风格：中性深浅色主题、灰蓝选中态、分组设置卡片、统一弹窗字段高度和间距、字段旁感叹号悬停说明。仓库卡片的类型徽标顶部对齐，浏览镜像位于左侧，编辑和移除位于右侧。可通过 LAYERFERRY_PREVIEW_DIR 环境变量启用 TestAppearancePreview 离屏渲染截图（仅合成样例数据）。

Beta.19 支持 English（默认）和简体中文。在 Settings → Language（设置 → 界面语言）下拉选择后立即切换，语言设置保存至 SQLite。Windows 原生文件对话框的系统按钮、外部服务的原始错误及日志内容可能仍使用其自身语言。

Beta.7 在设置 → 外观提供深色、浅色、跟随系统三种主题，切换立即生效并保存在现有 SQLite settings 表，默认使用深色主题。跟随系统监听 Windows 应用模式变化；未知偏好回退深色。原生系统标题栏及系统文件对话框仍遵循 Windows 自身的外观规则。

## 仓库配置

类型支持 registry、harbor、nexus、dockerhub；留空等同 registry。Harbor 使用授权目录 API；Nexus 需指定 Docker 仓库名及管理 API 地址（如 HTTPS 8081，与镜像端口可不同）；Docker Hub 使用官方公开命名空间目录（如 library），私有镜像可手动查询完整名称。所有 Tag / Manifest 操作统一使用 Registry V2。

在左侧远程仓库页面点击添加仓库或编辑，通过下拉框选择仓库类型和鉴权方式（匿名、用户名/密码、用户名/Access Token、保留已保存凭据）。高级设置中配置管理 API 地址与 CA 文件。测试连接及鉴权可填写有读取权限的测试镜像名称；公共镜像读取成功不等同于账户鉴权成功或写权限验证。凭据保存至 Windows Credential Manager，浏览已挂载 HTTPS 仓库时自动加载；编辑并保存匿名方式会清除该地址的旧凭据，移除挂载不会删除凭据。HTTP 仅支持匿名访问。Registry 认证默认仅向相同 HTTPS origin 发送凭据，Docker Hub 官方 auth.docker.io:443 为固定例外；独立域名或端口的私有 Token 服务可在仓库高级设置中填写明确可信 HTTPS origin（逗号分隔，不允许通配符、路径、查询参数或内嵌凭据）；只有确认可信的服务才应加入。REST 管理 API 认证仅允许同一主机 HTTPS，可使用用户明确配置的不同端口。CA PEM 路径保存在配置数据库中，不复制证书文件。

## 本地镜像

远程镜像页面使用统一搜索栏，格式为 `[仓库地址/]镜像路径[:Tag]`，例如 `nginx:1.31`、`library/nginx`、`registry-1.docker.io/library/nginx:1.31`、`https://harbor.example.com:5000/project/app:dev`。带地址时自动匹配已挂载仓库（或当前连接）；未匹配拒绝请求，多个匹配时需指定协议。仓库切换会隔离凭据并使用匹配仓库的配置。Docker Hub 官方地址自动补全无命名空间的路径为 `library/`，也识别 docker.io 与 index.docker.io 别名。

目录可用时按路径进行不区分大小写的包含匹配；目录不可用时尝试精确镜像路径查询。Docker Hub 的目录查询限定公开命名空间，私有镜像仍可按精确路径查询。Tag 同样支持包含匹配，优先选中精确值，无 Tag 时优先 latest；只有一个匹配项时自动选中，否则手动选择。支持回车查询。仓库与 Tag 列表按 6:4 分配宽度，内容左对齐，长文本末尾省略并支持悬停查看。结果列表最多展示前 500 项，可进一步缩小搜索条件。选择镜像与 Tag 后自动查询 Manifest 详情，并提供完整路径复制与拉取到本地操作。

拉取按钮固定保留完整源名称，下载全部平台及原始 Index，使用详情已确认的 Digest 入队，不再提供平台与本地名称输入框。同名不同 Digest 不覆盖；下载进度在任务中心查看。拉取单平台/多平台子集的底层存储能力保留，但此页面不再提供该入口。

镜像保存在数据目录的 images/oci-layout、images/index.json 和 images/blobs/sha256/。只有完整且校验成功的镜像才登记引用；已完成 Blob 可被后续任务复用。系统文件锁禁止多个实例同时打开同一镜像目录。指定平台从顶层 Index 直接匹配子镜像。

本地镜像页支持查看平台、引用及逻辑大小，添加 Tag、删除引用、预览并确认垃圾回收。任务中心持久化最近 100 条操作记录，支持取消可中断操作；重新启动会把上次未结束的任务标记为 interrupted，不自动重放。为了避免认证信息意外落盘，持久化记录仅保留类型、状态、时间、进度和通用结果，原始标签及详细错误只在当次会话显示。拉取、归档、上传、同步和本地管理已接入有界任务队列。调度器最多 3 个运行槽、32 个等待项；当前 GUI 使用 CAS 与远程两个互斥执行通道，同一 CAS 上的操作串行，独立远程同步可与本地拉取同时运行。拉取支持加入多个等待任务；本次会话中已解析源 Digest 的失败或取消任务可按原 Digest 重试（挂载仓库重新读取系统凭据，未挂载的临时鉴权任务不保留重试凭据）。任务定义不落盘，重启后不自动重放。

## 镜像传输

镜像传输页顶部提供导入镜像、导出镜像、上传镜像按钮，下方为统一的左对齐多选镜像列表（20 px 圆角复选框）。未选镜像时禁用导出和上传。点击导入直接打开原生文件选择窗，选择一个或多个文件后立即入队，无需二次确认；取消不创建任务。导出弹窗选择 Docker Archive（单平台）或 OCI Archive（支持多平台并保留 Digest）、.tar 或 .tar.gz 和保存目录。每个选中镜像单独打包，文件名为镜像名称_Tag.后缀，镜像命名空间的 / 替换为 _，如 library_nginx_latest.tar.gz。Windows 保留设备名称加下划线前缀。批次内重名或已有输出文件时拒绝执行，不覆盖。导入支持多选归档文件，单文件事务登记引用；发生错误后停止后续文件，已成功文件保持有效。自动识别 gzip、Docker/OCI 格式，拒绝危险 TAR 路径、链接、重复文件及名称冲突。外层解压后每个归档上限 64 GiB；Docker Archive 中不同层文件解压后的累计大小同样限制为 64 GiB，暂不支持 Zstandard 层；导入需要额外的临时磁盘空间，失败后已完成的无引用 Blob 可由 GC 清理。

上传使用主列表已选择的多个镜像，弹窗仅指定已挂载目标仓库及可选临时鉴权。保留源镜像名称（含命名空间）和 Tag，替换仓库地址；批次内目标 Tag 重复时拒绝提交。HTTPS 可自动加载保存的凭据，也可填写始终显示的临时用户名及密码/Token，或选择匿名。批量导出与上传按镜像逐项执行，遇错误停止后续项，已完成项保留，任务中心显示完成数量。默认拒绝不同 Digest 的已存在 Tag；相同 Digest 跳过。上传后重新检查目标 Digest。非覆盖式上传遇临时网络故障或 HTTP 408/429/5xx 时最多进行 3 次应用层尝试，每次重新检查目标，覆盖操作不自动进行应用层重试。冲突检查不是仓库端原子 CAS，在有其他客户端并发写入时需启用仓库 Tag 不可变策略。上传进度为协议库的逻辑处理量（含复用），不等同实际网络流量。

Docker Archive 不支持多平台 Index、无 Tag 导入及非 gzip/未压缩层的导出；OCI Archive 支持有名称注解的完整镜像布局。实际 Docker load/save 和私有仓库兼容性尚需验收。

## 跨仓库同步

使用独立下拉框选择已挂载源 A 和目标 B；两侧“使用保存凭据”开关默认开启，关闭时匿名访问。同步模式及冲突策略分别使用分段式互斥选择器。镜像列表支持拖动调整高度，每行一个选择表达式：`library/nginx:latest`（单 Tag）、`library/nginx:*`（整个 Repository）、`project/*`（命名空间）、`*`（全部可枚举目录）、`library/nginx:1.28 => mirror/nginx:stable`（显式路径及 Tag 映射）。前缀配置使用成对映射行（最多 32 行），点击添加增加左右两个单行输入框，垃圾桶删除本行。无映射配置时默认保留一行双空白输入框，删除最后一行自动补回空行，双空行不写入模板。按完整路径边界选择最长匹配源前缀，仅移除该行源前缀并添加该行目标前缀，不再交叉展开。源留空为兜底规则，目标留空仅移除，双空行忽略；重复源前缀报错，没有匹配且无兜底规则时报错。无映射时保留名称；显式映射不应用前缀规则。不同源映射同一目标时报错，相同源 Tag 固定同一 Digest。每次最多预览 2000 项，通过可滚动的同步计划弹窗确认执行；配置变化要求重新预览。旧单前缀模板兼容，旧多前缀模板按原列表顺序配对、不足补空并显示检查提示，原交叉展开语义不再保留。

默认流式直传，数据经过本机但不写入本地 CAS；本地中转模式使用 `sync-<sha256>` 本地 Tag 留存完整镜像，后续可复用或手动删除并 GC。同步保留完整镜像 Index，不筛选平台。相同 Digest 跳过；不同 Digest 默认报告冲突，可选跳过或明确允许覆盖。执行固定预览时的源 Digest，并复查目标变化；无法提供仓库端原子 CAS，并发写入时仍应使用 Tag 不可变策略。不会删除目标镜像。

顶部“同步规则模板”标签下方的下拉框默认临时模板，选择其他模板时自动加载已保存配置，未保存修改不会自动保存。保存立即更新当前模板（临时模板也持久化至 settings 表，重启恢复）；另存为弹窗输入新名称，重名拒绝覆盖。模板可以保存未完成的草稿，执行时校验。模板存储于 SQLite，不保存密码；加载成功不显示额外状态提示，但旧计划会清除，执行前仍需重新预览。同步为逐镜像执行，取消时已经完成的目标保留。失败或取消后可按原计划重试未完成的写入项，源/目标 Digest 不改变，覆盖项需再次明确确认；原跳过和冲突报告项不会自动转换为写入。进度为当前镜像的逻辑处理字节数，非真实网络流量。

## 系统设置与日志

设置页分为语言与外观、存储目录、容量与网络保护及运行日志四个区块，可查看元数据目录、镜像目录及结构化日志。修改镜像目录后下次启动生效，不自动迁移、复制或删除原有数据；留空并保存恢复默认。退出程序后可自行复制完整 OCI images 目录至新路径。元数据仍保存在默认 data 目录（或 LAYERFERRY_DATA_DIR）。独立系统文件锁防止多实例同时操作同一元数据目录或镜像目录。

任务记录保存在 SQLite，数据库 schema 自动升级至 5（增加可信认证服务配置，原有数据保留）。日志位于 data/logs/layerferry-YYYY-MM-DD.jsonl，按启动日期写入，启动时清理 30 天前的匹配日志；不记录密码、请求体或原始任务错误。设置页可查看当前启动日志最后 16 KiB。

### 容量与网络保护

Beta.5 默认开启镜像目录 100 GiB 配额、单次拉取 20 GiB、磁盘保留 2 GiB、响应体读取空闲超时 60 秒。可在设置页修改，保存后下次启动生效。目录用量按普通文件逻辑字节统计，包括无引用 Blob、归档导入临时文件和索引；新 Blob 和导入暂存写入前及写入中检查容量和可用空间。索引初始化和缩减引用在超配额时仍允许，以便恢复和清理。文件系统分配开销、目录外导出及其他进程的写入不受此配额控制。GC 可预览并清理符合内部命名规则的崩溃残留临时文件。

拉取前遍历选定镜像 Manifest/Index，按不同 Digest 统计压缩存储尺寸，包含缓存数据，不重复计算共享 Layer；超过上限则不开始 Blob 下载。本地中转同步适用相同规则，流式直传不受本地存储及单次拉取配额限制。预检查依据描述符大小，实际写入仍校验长度和 SHA256。超限不会自动删除已有镜像；未登记引用的完整 Blob 可复用或由 GC 回收。

网络保留 30 秒响应头等待限制；Registry/Provider 客户端的响应体阻塞读取超过配置时限会取消请求。正常连续传输不限总时长，客户端处理数据的时间不计入空闲超时；此机制不是上传请求体的写入空闲超时。

### Blob 断点续传

Registry 下载采用按 Digest 命名的 .resume- 临时文件。网络中断、空闲超时或取消后保留已写入的部分；同一 Digest 后续拉取从实际文件偏移发送 HTTP Range。206 必须严格匹配 Content-Range 和剩余长度；服务器忽略 Range 返回 200 时从头写入。最终重新计算整个文件的 SHA256，并核对长度后才提交为正式 Blob。每个 Blob 的临时网络故障最多 3 次应用层尝试（含首次），认证失败、配额不足和哈希不匹配不自动重试。部分文件计入存储配额，显式 GC 可将其清理；重新启动后重新提交相同镜像即可复用残留部分。传输进度统计本次实际读取字节数；重试重新读取可能重复计数。流式直传和上传请求体不提供本地字节级断点续传。

### 真实仓库只读验收

在已有挂载仓库后，可用以下 PowerShell 命令检查 Harbor/Nexus 目录、Tag、Manifest、抽样小 Config Blob 的 SHA256 与 HTTP Range。使用现有数据库只读打开和已保存的凭据，不迁移数据库、不写入远程镜像，不打印凭据或 Blob 内容。

    $env:LAYERFERRY_LIVE_DB = Join-Path (Get-Location) 'build/data/metadata.db'
    & .tools/go/bin/go.exe test -count=1 -v ./cmd/layerferry -run '^TestMountedRegistryReadOnly$'

没有对应类型挂载时跳过；远程写入兼容性需要独立测试仓库。

### 依赖漏洞检查

运行 powershell -ExecutionPolicy Bypass -File scripts/audit.ps1 -BinaryPath build/LayerFerry.exe。脚本固定 govulncheck v1.10.0，使用 Go 漏洞数据库扫描 Windows AMD64 应用源码、全项目源码及测试、应用模块及指定 EXE，并执行 go mod verify。结果写入 build/govulncheck-*.txt；有漏洞或扫描失败会返回错误。可通过 -Database 指定兼容漏洞数据库镜像。这是已公开 Go 漏洞检查，不是完整安全认证。

## 版本打包

执行 powershell -ExecutionPolicy Bypass -File scripts/release.ps1 -Version 1.0.0，生成 build/LayerFerry.exe、build/LayerFerry.ico、对应 ZIP 和 ZIP 的 .sha256 文件。构建脚本通过 Viva winres 为 EXE 添加九尺寸 ICO 和 PE 文件版本/产品版本资源，并核对发布版本。运行时窗口也使用相同的三层镜像叠层品牌图案。无需资源编译器或额外 SDK。包中不包含本机数据目录、数据库、日志或 Go 工具链；未进行代码签名。

详见 [开发路线](roadmap.md)。

## 重新生成文档截图

在 Windows 环境下执行以下命令。测试使用独立临时数据库和本地模拟 Registry，不读取实际用户数据或凭据。截图自动在输出目录的 en/ 和 zh-CN/ 子目录中分别生成。确认截图内容后，将选中的 PNG 更新至 docs/screenshots/en/ 和 docs/screenshots/zh-CN/；英文及中文 README 分别引用对应语言的截图。

```powershell
$env:LAYERFERRY_PREVIEW_DIR = Join-Path (Get-Location) 'build/readme-preview'
go test -count=1 ./cmd/layerferry -run '^(TestAppearancePreview|TestRemoteBrowserFlow|TestLocalImageManagementFlow|TestSyncControls|TestSyncPreviewConfirmation)$'
Remove-Item Env:LAYERFERRY_PREVIEW_DIR
```