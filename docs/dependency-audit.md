# Beta.5 Go 依赖安全扫描

日期：2026-12-10。平台：Windows AMD64，CGO_ENABLED=0，Go 1.27.5。
扫描器：govulncheck v1.10.0；默认数据库 https://vuln.go.dev，首次工具版本检查报告数据库更新日期 2026-12-04 UTC。

| Go 漏洞 ID | 模块及旧版本 | 可达性 | 修复版本 |
|---|---|---|---|
| GO-2026-6865 | github.com/klauspost/compress v1.18.4 | 可达 | v1.20.2 |
| GO-2026-5841 | github.com/klauspost/compress v1.18.4 | 模块级 | v1.18.7（已升级到 v1.20.2） |
| GO-2026-6778 | github.com/docker/distribution v2.8.3+incompatible | 模块级 | v2.8.4-0.20260923142519-db037680f2ac+incompatible |

按工具给出的修复版本升级两个模块后，应用源码、全部源码及测试、应用模块级三项扫描均报告 No vulnerabilities found；go mod verify 通过。GO 编号为 Go 漏洞库编号，不自行推断 CVE 别名。

执行 scripts/audit.ps1 可重复检查并将详细日志保存在 build 目录。扫描限于当前目标平台及漏洞数据库已知记录，不覆盖未公开漏洞、所有其他平台或外部系统组件。仅有模块级命中不等于应用存在可利用调用路径。
