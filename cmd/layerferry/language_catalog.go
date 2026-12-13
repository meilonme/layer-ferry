package main

// English translations of UI labels and application messages. Keys remain
// stable Chinese source messages; they are not persisted as locale settings.
const translationCatalog = `远程仓库|Registries
远程镜像|Remote images
本地镜像|Local images
镜像传输|Image transfer
镜像同步|Synchronization
任务中心|Tasks
设置|Settings
镜像管理|IMAGES
系统管理|SYSTEM
镜像管理工具|Image manager
管理镜像仓库连接、访问凭据与证书|Manage registry connections, credentials and certificates
搜索镜像与标签，查看详情并拉取完整镜像到本地|Search repositories and tags, inspect details and pull complete images
查看、标记与管理本地 OCI 镜像|Inspect, tag and manage local OCI images
导入、导出镜像归档，或上传至远程仓库|Import, export and upload image archives
在仓库之间预览并执行镜像同步|Preview and synchronize images between registries
查看传输进度、历史任务与执行结果|Track transfer progress, task history and results
管理存储目录与运行日志|Manage appearance, storage and logs
就绪|Ready
正在处理任务|Working
活动任务 %d|Active tasks: %d
远程仓库 %d  ·  本地镜像 %d|Registries %d  ·  Local images %d
 启动失败| failed to start
取消|Cancel
确认|Confirm
关闭|Close
保存|Save
刷新|Refresh
添加|Add
名称|Name
用户名|Username
密码|Password
密码 / Token|Password / Token
仓库名称|Registry name
仓库类型|Registry type
仓库地址|Registry address
仓库用户名|Registry username
管理 API 地址|Management API URL
管理 API 地址（可选）|Management API URL (optional)
CA 证书路径|CA certificate path
CA PEM 证书路径（可选）|CA PEM path (optional)
PEM 证书|PEM certificates
可信认证服务（HTTPS origin）|Trusted token service (HTTPS origin)
可信认证服务（可选，逗号分隔 HTTPS origin）|Trusted token origins (optional, comma-separated HTTPS origins)
命名空间 / 仓库名称|Namespace / repository
命名空间 / 仓库：|Namespace / repository:\x20
Docker Hub 命名空间|Docker Hub namespace
Nexus Docker 仓库名称|Nexus Docker repository name
基本信息|General
操作确认|Confirm operation
回收预览|Reclamation preview
镜像引用|Image reference
归档设置|Archive settings
模板信息|Template details
计划概览|Plan overview
计划明细|Plan details
结果概览|Result overview
结果明细|Result details
高级设置|Advanced settings
测试链接|Connection test
身份认证与测试链接|Authentication and connection test
身份认证|Authentication
鉴权方式|Authentication method
保留已保存凭据|Keep saved credentials
用户名 / 密码|Username / password
用户名 / Access Token|Username / access token
匿名访问|Anonymous
匿名时留空|Leave blank for anonymous access
使用保存凭据|Use saved credentials
使用 Windows Credential Manager 中的现有凭据。|Use existing credentials in Windows Credential Manager.
凭据仅保存至 Windows Credential Manager，不写入 SQLite。|Credentials are stored in Windows Credential Manager, not SQLite.
保存匿名配置时将删除该地址原有的凭据。|Saving anonymous access removes existing credentials for this address.
输入凭据|Enter credentials
展开高级设置|Advanced settings
收起高级设置|Hide advanced settings
选择 CA 文件|Choose CA file
选择 CA 证书|Choose CA certificate
仅填写确认可信的认证服务器；允许向这些地址发送本仓库凭据。不要填写不可信地址。|Only enter trusted authentication services. Registry credentials may be sent to these origins.
测试镜像名称|Test repository
可信认证服务（可选）|Trusted token origins (optional)
使用逗号分隔 HTTPS origin。仅填写确认可信的认证服务器；允许向这些地址发送本仓库凭据。不要填写不可信地址。|Separate HTTPS origins with commas. Only enter trusted authentication services. Registry credentials may be sent to these origins.
测试镜像名称（鉴权测试必填）|Test repository (required for authentication test)
测试连接及鉴权|Test connection
添加仓库|Add registry
添加远程仓库|Add registry
编辑远程仓库|Edit registry
保存仓库|Save registry
确认移除仓库|Remove registry?
取消移除|Cancel
确认移除|Remove
移除 %s 的本地挂载配置？不会删除远程镜像或已保存的系统凭据。|Remove registry configuration for %s? Remote images and saved credentials will remain.
浏览镜像|Browse images
编辑|Edit
移除|Remove
搜索仓库|Search registries
按名称或地址搜索|Search by name or address
没有匹配的仓库|No matching registries
点击添加仓库，配置 Registry V2 或 Docker Hub。|Add a registry to get started with Registry V2 or Docker Hub.
例如：公网仓库|e.g. Public registry
仓库配置已保存|Registry saved
仓库配置已保存，但凭据操作失败：|Registry saved, but credential update failed:\x20
已移除本地仓库配置|Registry configuration removed
读取已保存凭据失败：|Could not load saved credentials:\x20
请输入仓库名称|Enter a registry name
HTTP 仓库不能配置可信认证服务|HTTP registries cannot configure trusted token services
HTTP 仓库只能匿名访问|HTTP registries allow anonymous access only
请输入用户名及密码或 Token|Enter a username and password or token
无效的鉴权模式|Invalid authentication method
请填写一个有权限读取的镜像名称，用于鉴权测试|Enter a repository you are authorized to read for the authentication test
正在测试连接...|Testing connection...
连接失败：|Connection failed:\x20
仓库可达，但需要认证；尚未验证读权限。|Registry is reachable but requires authentication. Read access has not been verified.
Registry V2 连接成功；尚未验证镜像读写权限。|Registry V2 connection succeeded. Image read/write permissions have not been verified.
镜像读取测试失败：|Image read test failed:\x20
镜像读取成功：%s，共 %d 个 Tag。公共镜像可匿名读取，不代表账户或写权限已验证。|Read test succeeded: %s, %d tags. Public image access does not verify account or write permissions.
编辑仓库与鉴权|Edit registry
连接设置|Connection
收起连接设置|Hide connection
切换仓库|Switch registry
临时仓库|Temporary registry
未配置地址|No address
加载凭据|Load credentials
保存凭据|Save credentials
删除凭据|Delete credentials
凭据已保存至系统凭据管理器|Credentials saved to Windows Credential Manager
已加载保存的凭据|Saved credentials loaded
已删除保存的凭据|Saved credentials deleted
未保存凭据，可匿名浏览|No saved credentials; anonymous browsing is available
连接配置已变更，请重新查询镜像|Connection changed. Search again.
查询镜像|Search
查询中...|Searching...
镜像搜索|Image search
nginx:latest 或 registry-1.docker.io/nginx:latest|nginx:latest or registry-1.docker.io/nginx:latest
当前选择镜像|Selected image
尚未选择镜像及 Tag|Select an image and tag
复制|Copy
拉取到本地|Pull locally
取消操作|Cancel
镜像仓库（%d）|Repositories (%d)
Tags（%d）|Tags (%d)
已回收%d个Blob、%d个残留临时文件，%.2fMiB|Reclaimed %d blobs, %d leftover temporary files, %.2f MiB
预计可回收%d个Blob、%d个残留临时文件，%.2fMiB|Estimated reclaimable: %d blobs, %d leftover temporary files, %.2f MiB
找到 %d 个镜像；目录不可用，已直接查询镜像|Found %d repositories; catalog unavailable, used direct lookup
输入镜像路径并查询。|Enter an image path and search.
选择镜像后显示匹配的 Tag。|Select a repository to view matching tags.
选择镜像及 Tag 后自动加载详情。|Select an image and tag to load details.
仅展示前 500 项，请缩小搜索范围。|Showing the first 500 items. Narrow the search to see more.
仅展示前 500 项，请在搜索中追加 :Tag 关键字。|Showing the first 500 tags. Add a :tag filter to narrow results.
已复制完整镜像路径|Full image reference copied
%s · %d 个匹配 Tag|%s · %d matching tags
找到 %d 个镜像|Found %d repositories
 · %d 个匹配 Tag| · %d matching tags
；目录不可用，已直接查询镜像|; catalog unavailable, used direct lookup
没有匹配的镜像|No matching repositories
找到 %d 个镜像 · %d 个匹配 Tag|Found %d repositories · %d matching tags
找到 %d 个镜像；目录不可用，已直接查询镜像 · %d 个匹配 Tag|Found %d repositories; catalog unavailable, used direct lookup · %d matching tags
平台: |Platforms:\x20
子 Manifest: %d|Child manifests: %d
压缩数据大小: %.2f MiB|Compressed data: %.2f MiB
镜像路径仅支持小写字母、数字及 . _ - /|Repository paths support lowercase letters, digits and . _ - /
匹配到多个仓库，请在搜索中明确协议或仓库地址|Multiple registries match; specify the scheme or registry address
请输入镜像路径|Enter an image path
请输入镜像路径或 [仓库地址/]镜像路径[:Tag]，不支持 URL 查询、凭据或 Digest|Enter [registry/]repository[:tag]; URL queries, credentials and digests are not supported
未匹配到已挂载仓库，请先添加仓库|No configured registry matches. Add the registry first.
未找到匹配镜像；直接查询失败: %w|No matching repository; direct lookup failed: %w
无效的仓库地址|Invalid registry address
无效镜像路径|Invalid image path
Tag 格式无效|Invalid tag format
仓库配置已改变，请重新提交拉取|Registry configuration changed. Submit the pull again.
仓库配置已移除|Registry configuration was removed
请先选择镜像及 Tag，并等待详情加载完成|Select an image and tag, then wait for details to load
已保存 %s · %s|Saved %s · %s
已加入拉取队列 #%d，可在任务中心查看进度|Pull queued (#%d). Track progress in Tasks.
已加入重试任务 #%d（固定源 Digest）|Retry queued (#%d), using the pinned source digest
仓库地址必须为明确的主机地址（可包含端口）|Registry address must specify an explicit host (optional port)
请输入有效的镜像名称和 Tag|Enter a valid repository name and tag
已保存镜像：%d|Saved images: %d
导入 / 导出 / 上传|Import / Export / Upload
垃圾回收|Garbage collection
添加Tag|Add tag
取消传输|Cancel transfers
取消当前运行及排队中的镜像传输任务|Cancel running and queued image transfer tasks
删除引用|Delete reference
尚无本地镜像，请先拉取或导入。|No local images. Pull or import an image first.
地址 (base url)|Registry address
保留原镜像引用，仅创建新的本地引用。|Create a new local reference without removing the original.
确认执行|Confirm
确认执行垃圾回收？仅清理无引用 Blob 和残留临时文件，不影响远程仓库。执行时重新检查引用。|Run garbage collection? Only unreferenced blobs and leftover temporary files are removed. Remote registries are unaffected. References are checked again before cleanup.
本地列表已刷新|Local image list refreshed
已删除引用：|Deleted reference:\x20
已添加本地 Tag：|Added local tag:\x20
已回收|Reclaimed
预计可回收|Estimated reclaimable:\x20
%s%d个Blob、%d个残留临时文件，%.2fMiB|%s %d blobs, %d leftover temporary files, %.2f MiB
%s\nDigest: %s\nMediaType: %s\n平台：%s\nBlob：%d · %.2f MiB|%s\nDigest: %s\nMediaType: %s\nPlatforms: %s\nBlobs: %d · %.2f MiB
正在处理...|Working...
正在计算预计可回收空间...|Estimating reclaimable space...
正在加载镜像详情...|Loading image details...
导入镜像|Import images
导出镜像|Export images
上传镜像|Upload images
选择本地镜像（可多选）|Select local images (multiple allowed)
已选 %d / %d|Selected %d / %d
归档格式|Archive format
Docker Archive（单架构）|Docker Archive (single platform)
OCI Archive（多架构）|OCI Archive (multi-platform)
输出文件格式|File format
保存目录|Output directory
请选择目录|Choose a directory
选择目录|Choose folder
选择镜像导出目录|Select image export directory
文件名：名称_Tag.后缀（命名空间 / 替换为 _）；不覆盖已有文件。|Filename: repository_tag.extension (namespace / becomes _). Existing files are not overwritten.
确认导出|Export
确认上传|Upload
目标仓库|Destination registry
源仓库|Source registry
请选择目标仓库|Select destination registry
请选择仓库|Select registry
匿名上传|Anonymous upload
临时鉴权设置（可选）|Temporary credentials (optional)
临时用户名|Temporary username
临时密码 / Token|Temporary password / token
留空使用已保存凭据|Leave blank to use saved credentials
未填写临时凭据时使用目标仓库已保存凭据；同名不同 Digest 不覆盖。|Leave temporary credentials blank to use saved credentials. Conflicting tags are not overwritten.
已选择 %d 个镜像，每个镜像独立打包。|%d selected images; each is exported separately.
已选择 %d 个镜像，保留源镜像名称和 Tag。|%d selected images; source names and tags are preserved.
导入镜像归档|Import image archives
TAR 镜像包|TAR image archives
已加入队列 #%d|Queued (#%d)
%d 个镜像|%d images
%d 个归档|%d archives
%s：%d/%d · 已处理 %.2f MiB · %.2f MiB/s|%s: %d/%d · Processed %.2f MiB · %.2f MiB/s
已完成 %d/%d 项|Completed %d/%d items
已完成 %d/%d 项导出|Exported %d/%d images
已完成 %d/%d 项导入，新增 %d 个引用|Imported %d/%d archives, added %d references
已完成 %d/%d 项上传（包含相同 Digest 跳过）|Uploaded %d/%d images (including matching digest skips)
导出|Export
导入，新增 %d 个引用|Imported, added %d references
上传（包含相同 Digest 跳过）|Uploaded (including matching digest skips)
；已停止后续操作：|; remaining items stopped:\x20
；刷新列表失败：|; failed to refresh list:\x20
保存路径不是目录|Output path is not a directory
导出文件名过长|Export filename is too long
导出文件已存在，不覆盖：%s|Output file already exists, refusing overwrite: %s
多架构镜像请选择 OCI Archive：|Use OCI Archive for multi-platform images:\x20
镜像名称不能生成有效的 Windows 文件名|Repository name cannot produce a valid Windows filename
临时鉴权需同时填写用户名和密码 / Token，或全部留空|Enter both temporary username and password/token, or leave both blank
目标 Tag 重复：|Duplicate destination tag:\x20
目标名称冲突：%s 与 %s|Destination name conflict: %s and %s
请选择有效的保存目录|Choose a valid output directory
请选择有效的目标仓库|Choose a valid destination registry
请至少选择一个本地镜像|Select at least one local image
无效的归档格式|Invalid archive format
无效的输出文件格式|Invalid file format
模板|Template
同步规则模板|Sync rule template
拖动调整镜像列表高度|Drag to resize the image list
临时模板|Temporary template
（已保存）| (saved)
另存为|Save as
另存为模板|Save template as
模板名称|Template name
请输入新模板名称|Enter a new template name
请输入其他有效模板名称|Enter a different valid template name
模板不存在|Template not found
模板内容过大|Template is too large
模板已保存|Template saved
模板已保存；列表刷新失败：|Template saved; list refresh failed:\x20
新模板已保存；列表刷新失败：|New template saved; list refresh failed:\x20
已保存为新模板：|Saved as new template:\x20
旧版多前缀已按顺序配对，原多目标展开规则不再使用，请检查每行映射|Legacy prefixes paired by position. Review each mapping.
模板中的仓库已移除，请重新选择|A registry in the template was removed. Select it again.
；模板中的仓库已移除，请重新选择| A registry in the template was removed. Select it again.
镜像列表（每行一项）|Images (one per line)
前缀映射|Prefix mappings
移除源前缀（可选）|Remove source prefix (optional)
添加目标前缀（可选）|Add target prefix (optional)
移除源前缀|Remove source prefix
添加目标前缀|Add target prefix
删除前缀映射|Delete mapping
删除本行前缀映射|Delete this prefix mapping
未配置前缀映射，保留原镜像名称。|No mappings configured; original repository names are retained.
最长源前缀优先，仅使用同一行目标前缀；源留空为兜底，目标留空仅移除；两侧均为空时不参与映射。|Longest source prefix wins; only its paired target is applied. Blank source is a fallback; blank target removes only. Rows with both fields blank are ignored.
同步模式|Sync mode
流式直传|Streaming
本地中转|Local staging
冲突策略|Conflict policy
报告冲突|Report
跳过冲突|Skip
允许覆盖|Overwrite
预览同步计划|Preview plan
预览重试计划|Preview retry
查看执行结果|View results
取消同步|Cancel sync
配置已变化，请重新预览同步计划。|Configuration changed. Preview the plan again.
请重新选择有效的源和目标仓库|Select valid source and destination registries again
配置已改变，请重新预览|Configuration changed. Preview again.
正在执行...|Running...
任务已取消|Task cancelled
已复制 %d · 相同 %d · 跳过 %d · 冲突 %d · 失败 %d · 取消 %d · 未执行 %d|Copied %d · Same %d · Skipped %d · Conflicts %d · Failed %d · Cancelled %d · Pending %d
共 %d 项：新增 %d · 相同 %d · 覆盖 %d · 跳过 %d · 冲突 %d|%d items: New %d · Same %d · Overwrite %d · Skipped %d · Conflicts %d
；可按原 Digest 重试 %d 项（重新检查目标）|; %d items can be retried with pinned digests (targets rechecked)
同步计划|Sync plan
正在生成计划，请稍候...|Generating plan...
共 %d 项 · %s → %s|%d items · %s → %s
配置已变化，请重新预览。|Configuration changed. Preview again.
允许覆盖：确认执行后可能覆盖预览中列出的目标 Tag。|Overwrite enabled: confirming may replace destination tags listed in the plan.
源 |Source\x20
\n目标 |\nTarget\x20
取消预览|Cancel preview
确认重试|Confirm retry
（允许覆盖）| (overwrite)
确认执行（允许覆盖）|Confirm overwrite
确认重试（允许覆盖）|Retry with overwrite
同步结果|Sync results
新增|New
相同|Same
覆盖|Overwrite
跳过|Skip
冲突|Conflict
排队中|Queued
执行中|Running
取消中|Cancelling
已完成|Completed
失败|Failed
已取消|Cancelled
已中断|Interrupted
任务历史：%d|Task history: %d
取消 #%d|Cancel #%d
重试 #%d|Retry #%d
等待调度|Waiting for scheduling
开始：|Started:\x20
 · 结束：| · Ended:\x20
下载 %.2f MiB · 复用 %.2f MiB · %.2f MiB/s|Downloaded %.2f MiB · Reused %.2f MiB · %.2f MiB/s
已处理 %.2f MiB · %.2f MiB/s|Processed %.2f MiB · %.2f MiB/s
任务历史写入失败；本次任务记录可能未保存。|Task history write failed; this session's records may not be saved.
保留最近 100 条任务；队列最多 32 个等待项。拉取失败可在本次会话按固定 Digest 重试，重启不自动重放。|Keeps the latest 100 tasks and up to 32 queued items. Failed pulls can be retried with pinned digests in this session; restart does not replay tasks.
外观|Appearance
语言与外观|Language and appearance
应用版本|Application version
选择界面语言，修改立即生效。|Choose a display language. Changes apply immediately.
存储目录|Storage directories
下次启动镜像目录|Image directory on next launch
留空恢复默认。切换目录不会搬迁原有数据；请选择空目录或已有 OCI Layout。|Leave blank to restore the default. Changing the directory does not move data; choose an empty directory or an existing OCI layout.
如需迁移，请退出程序后自行复制完整 images 目录。|To migrate images, close the app and copy the complete images directory manually.
元数据目录|Metadata directory
当前镜像目录|Current image directory
保存仓库配置、同步模板和任务记录。|Stores registry configurations, synchronization templates and task history.
当前使用的本地 OCI 镜像存储位置。|Location of the active local OCI image store.
本地镜像内容存储的容量上限。|Maximum capacity of the local image content store.
限制单次镜像拉取占用的空间。|Maximum space used by a single image pull.
为系统和其他应用保留可用磁盘空间。|Keep free disk space for the system and other applications.
网络连续未收到响应数据时的超时限制。|Time limit when no response data is received.
保护设置|Resource limits
运行日志|Runtime logs
日志文件|Log file
应用主题|Theme
深色|Dark
浅色|Light
跟随系统|System
跟随系统使用 Windows 的默认应用模式；未知系统偏好时使用深色。|System follows the Windows app theme, defaulting to dark if unknown.
未知的主题配置|Unknown theme setting
无效的主题|Invalid theme
已保存，立即生效|Saved and applied
界面语言|Language
语言设置|Language
元数据目录：|Metadata directory:\x20
当前镜像目录：|Image directory:\x20
下次启动使用的镜像目录（留空恢复默认）|Image directory on next launch (blank restores default)
选择镜像存储目录|Select image storage directory
保存目录设置|Save directory
恢复默认路径|Reset path
保存成功，下次启动生效；不会迁移或删除原有镜像|Saved; applies on restart. Existing images will not be moved or deleted.
切换目录不会搬迁原有数据。请选择空目录或已有 OCI Layout；如需迁移，请退出程序后自行复制完整 images 目录。|Changing the directory does not move data. Choose an empty directory or an existing OCI layout. Close the app before manually copying the complete images directory.
任务历史写入异常，请检查磁盘及数据库。|Task history write failed. Check disk and database.
日志：|Log:\x20
刷新日志|Refresh logs
当前启动日志（最后 16 KiB）|Current session log (last 16 KiB)
点击刷新日志|Click Refresh logs
不能将镜像目录设为元数据根目录|Image directory cannot be the metadata root
不能使用磁盘根目录|Cannot use a drive root
镜像目录必须是绝对路径|Image directory must be an absolute path
镜像目录不是文件夹|Image directory is not a folder
请选择空目录或已存在的 OCI 镜像目录|Select an empty directory or existing OCI image layout
容量与网络保护|Storage and network protection
镜像存储上限|Storage limit
单次拉取上限|Per-pull limit
磁盘保留空间|Reserved disk space
镜像存储上限 (GiB)|Storage limit (GiB)
单次拉取上限 (GiB)|Per-pull limit (GiB)
磁盘保留空间 (GiB)|Reserved disk space (GiB)
读取空闲超时 (秒)|Read idle timeout (s)
保存保护设置|Save limits
恢复保护默认值|Reset limits
查看磁盘用量|Check disk usage
当前生效：存储 %d GiB · 单次拉取 %d GiB · 保留 %d GiB|Active: storage %d GiB · pull %d GiB · reserve %d GiB
镜像目录已用 %.2f GiB / %.2f GiB · 所在磁盘剩余 %.2f GiB|Image storage %.2f / %.2f GiB · disk free %.2f GiB
保存成功，下次启动生效；不会自动清理已有镜像。|Saved; applies on restart. Existing images will not be deleted.
已恢复输入框默认值，请保存。|Default values restored. Save to apply.
超限将拒绝新数据写入，不自动删除已有镜像；已存在的完整 Blob 可复用。修改需重启。|Limits reject new writes without deleting existing images. Complete blobs can be reused. Changes require restart.
网络读取空闲超时必须为 1–3600 秒|Read idle timeout must be 1–3600 seconds
%s 必须为有效整数 GiB|%s must be a valid integer in GiB
请输入有效的网络空闲超时秒数|Enter a valid network idle timeout in seconds
日志片段过长（%d bytes）|Log excerpt is too long (%d bytes)
保存的凭据格式无效|Invalid saved credential format
仅允许为 HTTPS 仓库保存凭据|Credentials can only be saved for HTTPS registries
请输入用户名及密码/访问令牌|Enter username and password/access token
不支持数据库版本 %d|Unsupported database version %d
配置不存在或仓库地址已改变；请新建仓库|Configuration missing or registry address changed; create a new registry
模板名称重复|Template name already exists
同步模板名称或内容无效|Invalid template name or content
打开 CA 文件: %w|Open CA file: %w
加载系统 CA: %w|Load system CA: %w
镜像目录查询失败（仓库可能未开放 _catalog，可手动输入镜像名称）: %w|Catalog lookup failed (the registry may disable _catalog; use an exact image name): %w
拒绝向未授权的外部认证服务发送凭据|Refusing to send credentials to an untrusted external authentication service
请输入仓库内的镜像名称，不含主机、Tag 或 Digest|Enter a repository name without host, tag or digest
自定义 CA 仅适用于 HTTPS|Custom CA requires HTTPS
CA 文件不含有效 PEM 证书|CA file contains no valid PEM certificate
CA 文件超过 4 MiB|CA file exceeds 4 MiB
HTTP 仓库不允许发送用户名和密码，请使用 HTTPS|HTTP registries cannot receive credentials; use HTTPS
Tag 查询失败: %w|Tag lookup failed: %w
不支持同步的 Manifest 类型: %s|Unsupported manifest type for sync: %s
需要 SHA256 摘要|SHA-256 digest required
源镜像 Digest 不匹配|Source image digest mismatch
网络空闲超时必须大于零|Network idle timeout must be positive
网络响应体读取超时：长时间未收到数据|Response read timed out: no data received
仓库地址必须是 HTTP(S) origin，不包含路径、凭据、查询或片段|Registry address must be an HTTP(S) origin without path, credentials, query or fragment
连接仓库失败: %w|Registry connection failed: %w
请输入仓库地址|Enter a registry address
HTTP 401 未返回认证挑战|HTTP 401 returned without an authentication challenge
Registry V2 探测失败: HTTP %d|Registry V2 probe failed: HTTP %d
%s API 返回 HTTP %d|%s API returned HTTP %d
目录超过分页上限，请缩小查询范围|Catalog pagination limit reached. Narrow the search.
目录响应过大|Catalog response is too large
未知仓库类型|Unknown registry type
无效的 Docker Hub 命名空间|Invalid Docker Hub namespace
Docker Hub 使用固定官方 API 地址|Docker Hub uses its official API endpoint
Docker Hub 需要指定命名空间，如 library|Docker Hub requires a namespace, such as library
Nexus 分页令牌重复|Repeated Nexus pagination token
Nexus 需要指定 Docker 仓库名称|Nexus requires a Docker repository name
REST API 凭据仅允许发送至同一主机的 HTTPS 地址|REST API credentials can only be sent to HTTPS on the same host
目标 Tag 已存在且 Digest 不同: %s|Destination tag exists with a different digest: %s
目标在预览后发生变化|Destination changed after preview
目标在预览后已被删除|Destination was deleted after preview
上传后目标 Digest 不匹配|Destination digest mismatch after upload
可信认证服务必须为明确 HTTPS origin，不支持通配符|Trusted token services must be explicit HTTPS origins; wildcards are not supported
最多配置 16 个可信认证服务|At most 16 trusted token services
Docker Archive 解压层总大小超过限制（%d bytes）|Docker Archive unpacked layers exceed limit (%d bytes)
Docker Archive 暂不支持 Zstandard 压缩层，请使用 OCI Archive|Docker Archive does not support Zstandard layers; use OCI Archive
本地 Blob 校验失败: %s|Local blob verification failed: %s
本地名称冲突: %s|Local reference conflict: %s
不安全的 TAR 路径: %q|Unsafe TAR path: %q
不能导出到内部镜像存储目录|Cannot export into the internal image store
导出文件已存在，不覆盖|Output file already exists; refusing overwrite
发布归档失败（目标必须不存在）: %w|Archive publication failed (destination must not exist): %w
归档 Blob 校验失败|Archive blob verification failed
归档 Config 缺失或过大|Archive config missing or too large
归档包含不支持的链接或特殊文件|Archive contains unsupported links or special files
归档包含重复镜像 Tag: %s|Archive contains duplicate image tag: %s
归档包含重复文件: %s|Archive contains duplicate file: %s
归档解压后超过 64 GiB 上限|Unpacked archive exceeds 64 GiB
归档缺少 Layer %s|Archive missing layer %s
归档文件数量过多|Archive contains too many files
归档元数据过大|Archive metadata is too large
归档中没有可导入的镜像|Archive contains no importable images
镜像不存在: %s|Image not found: %s
请输入导出路径|Enter an export path
请选择至少一个镜像|Select at least one image
未识别 Docker Archive 或 OCI Archive|Unrecognized Docker or OCI archive
未知归档格式|Unknown archive format
Docker Archive 包含无 Tag 镜像，暂不支持自动命名|Docker Archive contains untagged images; automatic naming is unsupported
Docker Archive DiffID 校验失败或层超过限制|Docker Archive DiffID verification failed or layer exceeded limit
Docker Archive layer 数量不匹配|Docker Archive layer count mismatch
OCI Archive 版本无效|Invalid OCI Archive version
OCI Archive 缺少 Blob %s|OCI Archive missing blob %s
导出名称冲突|Export name conflict
Docker Archive 不支持层类型 %s，请使用 OCI Archive|Docker Archive does not support layer type %s; use OCI Archive
Docker Archive 仅支持单平台镜像；多架构请导出 OCI Archive|Docker Archive supports single-platform images only; use OCI Archive for multi-platform images
%w：当前 %.2f GiB，本次还需 %.2f GiB，上限 %.2f GiB|%w: current %.2f GiB, required %.2f GiB, limit %.2f GiB
%w：剩余 %.2f GiB，至少保留 %.2f GiB|%w: free %.2f GiB, reserve %.2f GiB
本地 Blob 不是普通文件|Local blob is not a regular file
磁盘可用空间不足|Insufficient free disk space
存储和拉取上限必须大于零，保留空间不能为负数|Storage and pull limits must be positive; reserved space cannot be negative
单次镜像拉取容量超过上限|Single pull exceeds size limit
镜像存储容量达到上限|Image storage limit reached
镜像描述符数量超限|Image descriptor count limit exceeded
镜像目录包含非普通文件: %s|Image directory contains a non-regular file: %s
Manifest 元数据超过 64 MiB|Manifest metadata exceeds 64 MiB
镜像数据目录正在使用或无法加锁: %w|Image data directory is in use or cannot be locked: %w
本地镜像不存在|Local image not found
请输入有效的本地镜像名称|Enter a valid local image name
无效镜像名称: %w|Invalid image name: %w
源镜像不存在|Source image not found
Tag 重复：目标镜像引用已存在|Duplicate tag: destination image reference already exists
index.json 缺失但镜像存储非空；拒绝初始化，以免垃圾回收误删数据|index.json is missing but the image store is not empty; refusing initialization to protect data
第 %d 行目标前缀: %w|Row %d target prefix: %w
第 %d 行源前缀: %w|Row %d source prefix: %w
第 %d 行源前缀重复: %q|Row %d duplicates source prefix: %q
镜像不属于配置的源命名空间: %s|Repository does not match a configured source namespace: %s
无效命名空间前缀: %s|Invalid namespace prefix: %s
最多配置 32 行前缀映射|At most 32 prefix mapping rows
%d 项失败或冲突|%d items failed or conflicted
本地存储不可用|Local store unavailable
不支持的源镜像类型 %s|Unsupported source image type %s
读取源 %s:%s: %w|Read source %s:%s: %w
多个源镜像映射到同一个目标: %s|Multiple source images map to the same destination: %s
检查目标 %s: %w|Inspect destination %s: %w
没有可同步的镜像|No images to synchronize
目标 Tag 冲突，未写入|Destination tag conflict; nothing written
目标在预览后发生变化，请重新生成计划|Destination changed after preview. Regenerate the plan.
请输入镜像列表|Enter an image list
同步计划超过 2000 个镜像 Tag，请缩小范围|Plan exceeds 2000 image tags. Narrow the selection.
无效冲突策略|Invalid conflict policy
无效镜像名称: %s|Invalid image name: %s
无效同步动作|Invalid synchronization action
无效同步计划|Invalid synchronization plan
无效同步模式|Invalid synchronization mode
显式映射不支持通配符|Explicit mappings do not support wildcards
需要 repo:tag 格式: %s|Expected repo:tag: %s
映射格式为 repo:tag => repo:tag|Mapping format is repo:tag => repo:tag
任务取消|Task cancelled
任务失败（详细错误仅在当次会话显示）|Task failed (details available only in the current session)
任务完成|Task completed
上次运行中断；请检查目标状态后重新发起任务|Previous run interrupted. Inspect the destination before submitting again.
上次运行中断；请重新发起任务|Previous run interrupted. Submit again.
任务调度器正在关闭|Task scheduler is shutting down
任务队列已满（32 项）|Task queue is full (32 items)
`
