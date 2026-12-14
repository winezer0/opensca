# 更新日志

以下内容按 GitHub 已发布的 Release 记录整理；仅创建 tag、未发布为 Release 的版本不单列。

## [v3.1.6](https://github.com/winezer0/opensca/releases/tag/v3.1.6)

- 统一 SBOM 扫描的退出码，将结果区分为完整完成、部分完成、失败和无组件。
- 根据扫描错误、诊断信息和是否发现组件判断扫描状态，使命令行显示的状态与进程退出码一致。
- 补充退出码说明和对应测试，便于脚本识别扫描结果。

## [v3.1.5](https://github.com/winezer0/opensca/releases/tag/v3.1.5)

- Go 依赖解析现在会分别保留声明版本和解析后的版本。
- 解析 `replace` 和 vendor 依赖时保留 `go.mod` 中原始声明的版本，避免替换后的版本覆盖声明信息。

## [v3.1.4](https://github.com/winezer0/opensca/releases/tag/v3.1.4)

- 改进 JavaScript lockfile 的处理：依赖信息不完整时仍可恢复可用的依赖关系，并提供诊断信息指出缺失情况。
- 调整发布打包配置，排除压缩包中的非必要文件。

## [v3.1.3](https://github.com/winezer0/opensca/releases/tag/v3.1.3)

- 移植适用于当前版本的依赖解析修复。
- 发布构建增加 UPX 压缩。

## [v3.0.17](https://github.com/winezer0/opensca/releases/tag/v3.0.17)

- 将版本审计能力收敛到仓库内部，减少其对外部 SDK 实现的依赖。
- 解耦版本目录查询与 SDK 目录协议，使审计逻辑和版本数据访问分别由各自模块负责。

## [v3.0.16](https://github.com/winezer0/opensca/releases/tag/v3.0.16)

- 优化依赖版本范围的处理策略，改进范围表达式在解析和判定过程中的处理。

## [v3.0.15](https://github.com/winezer0/opensca/releases/tag/v3.0.15)

- 增加按扫描任务隔离的 OpenSCA 缓存，避免不同任务共用同一任务级缓存数据。

## [v3.0.14](https://github.com/winezer0/opensca/releases/tag/v3.0.14)

- 修复 OpenSCA 直接依赖导出，确保导出的依赖信息正确反映依赖关系。

## [v3.0.12](https://github.com/winezer0/opensca/releases/tag/v3.0.12)

- 增加 pnpm 和 NuGet 依赖解析，并改进对独立 npm lockfile 的支持，保留 lockfile 中的依赖关系。
- 改进 Go 依赖解析：综合处理 `vendor/modules.txt` 与 `go.mod`，并修复单行 `require` 和 `replace` 的解析问题。
- 改进 SBOM 输出：修复 OSV 兼容性问题，让 SPDX 文档更易被下游工具读取，并在 CycloneDX 输出中标记缺少 PURL 的依赖。
- 扫描遇到无法识别的清单文件时提供诊断信息，帮助定位未被解析的依赖来源。
- 动态版本解析配置改为三态设置，便于区分启用、关闭和默认行为。
- 修复发布工作流，并更新项目说明文档。
