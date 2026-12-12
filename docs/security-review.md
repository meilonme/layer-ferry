# 第一轮代码安全审查（0.9.0-beta.2）

本轮是针对源码及协议库实现的定向审查，不是完整渗透测试或正式安全认证。

| 风险 | 原有问题 | 本次修复 |
|---|---|---|
| 高 | Registry Bearer challenge 可指定任意 HTTPS Token 服务，协议库可能转发 Basic 凭据 | 认证限定同 origin；Docker Hub 官方认证服务固定例外；阻止带凭据 URL。Beta.6 支持用户显式配置可信 HTTPS origin，默认仍拒绝未经授权的跨源认证。 |
| 高 | 缺少 index.json 时自动建立空索引，非空 CAS 随后可能被 GC 当作无引用数据删除 | 存储非空时拒绝初始化，保留数据。 |
| 高 | 重复 Digest 跳过描述符校验 | 检查大小及结构角色，允许相同普通 Blob 使用 OCI/Docker 不同媒体标签。 |
| 中高 | GC 检查 Layer 大小但未核验全部存活 Blob 哈希 | 清理前核验全部存活 Blob SHA256。 |
| 中高 | Docker Archive 内部压缩层可能早于原有限制被展开 | 预检不同层文件的累计展开预算 64 GiB；仅支持 gzip/未压缩层。 |
| 中 | 全平台拉取未解析镜像配置 | 限制 Config 大小、解析 JSON，验证普通 rootfs 层数量。 |
| 中 | GUI 子系统启动失败只有 stderr | 显示原生错误对话框。 |

新增跨 origin Bearer challenge（合成凭据、本地 TLS 模拟端点）、正常同 origin Bearer、描述符冲突、非空存储索引缺失、GC 同大小损坏、嵌套 gzip 累计预算测试。

## 尚存风险和验收限制

- Registry V2 不提供通用 Tag 原子比较并交换；并发写入仍应启用仓库不可变 Tag 策略。
- Beta.5 已加入可配置 CAS 逻辑容量配额、磁盘剩余空间保护、单次拉取预算及响应体空闲超时；外部进程占用空间、文件系统分配开销及目录外导出不属于应用配额。
- 匿名跨主机 HTTPS 下载/重定向仍允许，适配对象存储及 CDN；不是面向不可信仓库的网络沙箱。
- REST 管理 API 明确配置的同主机其他端口被视为用户信任的服务；Beta.6 已增加 Token 服务白名单；管理 API 独立凭据仍待完善。
- Docker Archive 导入仍有多次扫描及临时空间开销；64 GiB 预算不保证所有输入的 CPU/内存消耗受控。
- Beta.5 已运行 Go 依赖漏洞扫描并升级受影响依赖，详见 dependency-audit.md。Beta.6 已增加安全重试、分通道队列、断点续传、ENOSPC 模拟和实际子进程强制终止恢复测试；真实 Harbor 只读验收通过。尚需真实 Docker Engine/Nexus、真实私有仓库写入、取消期间完整桌面关闭、实际磁盘耗尽与更多故障注入验收。
- 无 Tag 归档、OCI referrers 与嵌套 Index 的指定平台筛选仍有限制。

Beta 不宜直接用于未经测试的生产仓库批量迁移；先备份数据并在测试仓库验证。
