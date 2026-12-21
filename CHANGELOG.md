# 更新日志

正式版本按 [GitHub Releases](https://github.com/winezer0/opensca/releases) 整理。仅创建 tag、未发布为 Release 的版本不单列；Unreleased 用于记录最新正式版本之后尚未发布的改动。

## [Unreleased]

- 扩展 Gradle 静态解析：常规目录 bundle、显式自定义配置继承、静态多项目引用和 Maven BOM 声明；冲突或不完整管理版本保留无版本组件并诊断，管理版本带独立来源标记。
- 修复 Gradle 变量随后续赋值漂移、三引号/常见转义导致后续依赖丢失，以及 Maven Profile 已排除仍误报“保守纳入”的问题。

- Gradle 静态回退改为按依赖块和声明解析，支持多行参数、局部字面量变量、项目属性与常规版本目录库别名；消除块外坐标误报，保留开发标记，并对无法静态解析的声明及近似元数据扩展报告诊断。

- Maven 静态 Profile 改用环境未知的保守审计策略，不再根据审计服务端的 JDK、OS、环境变量或文件状态排除依赖；显式配置仍有效，未知条件保留诊断和可能的默认 Profile。
- 服务端审计使用 `-build off` 应用该策略；外部 Maven 构建仍按其运行环境激活 Profile。

## [v3.1.13](https://github.com/winezer0/opensca/releases/tag/v3.1.13)

- Maven 根依赖保留声明事实，并按有效 scope 控制传递依赖路径。
- 合并继承和依赖管理字段时保留显式声明，避免字段覆盖导致依赖信息偏差。

## [v3.1.12](https://github.com/winezer0/opensca/releases/tag/v3.1.12)

- 普通 CLI/SDK 扫描保留依赖声明事实；未解析的版本范围以无具体版本的身份输出，不再把范围端点误当成已安装版本，因此可能跳过漏洞匹配并报告覆盖不完整。
- 增加显式的 `AuditCandidates` 版本候选分析入口；候选结果与原始依赖事实分开，不作为传递依赖证据。SDK 版本目录配置使用 `opensca/versionaudit`，任务日志通过 `TaskArg.Log` 指定。
- 扫描设置、运行资源和日志按任务隔离；共享依赖可在终端树中展开，循环遍历会结束，显示上限不会截断机器可读图。
- 改进 Maven reactor 模型请求复用和版本范围解析；Python 精确版本同时匹配声明中的全部 PEP 440 约束。
- 细化网络阶段计时与审计版本目录缓存的任务归属。

## [v3.1.11](https://github.com/winezer0/opensca/releases/tag/v3.1.11)

- 外部构建控制改为 off、auto、on 三种模式，CLI 和配置项分别使用 -build 与 optional.build。
- 内置网络请求由 offline 单独控制；外部构建工具沿用自己的网络配置。旧 dynamic 配置和参数不再支持。

## [v3.1.9](https://github.com/winezer0/opensca/releases/tag/v3.1.9)

- CycloneDX 保留真实项目模块、PURL、依赖边和共享组件身份，并通过 OpenSCA 扩展标记项目角色、已知直接性和版本来源。
- 删除旧 tanspec 扩展及 include-project 参数；消费者依据显式项目角色选择审计范围。

## [v3.1.8](https://github.com/winezer0/opensca/releases/tag/v3.1.8)

- 改进 Maven 私有仓库、父 POM、BOM 和 SNAPSHOT 解析；为仓库请求增加有限重试、超时边界及取消处理。
- 统一 CLI/SDK 任务配置与诊断。SDK 调用迁移到 `TaskArg.Config`（`opensca/settings.Config`），`TaskArg.CacheDir` 移至 `Config.CacheDir`；CLI 全局配置不再作为 SDK 配置接口，旧接口不提供兼容层。
- 内置网络由 `Config.Offline` 控制，项目构建由 `Config.Optional.Dynamic` 单独控制且默认关闭；移除 `java.fetch_remote_poms`，并支持 HTTP_PROXY、HTTPS_PROXY、NO_PROXY。

## [v3.1.7](https://github.com/winezer0/opensca/releases/tag/v3.1.7)

- 改进 Maven POM 仓库请求失败时的重试与仓库回退处理。

## [v3.1.6](https://github.com/winezer0/opensca/releases/tag/v3.1.6)

- 统一 SBOM 扫描的退出码，将结果区分为完整完成、部分完成、失败和无组件。
- 根据扫描错误、诊断信息和是否发现组件判断扫描状态，使命令行显示的状态与进程退出码一致。
- 补充退出码说明和对应测试，便于脚本识别扫描结果。

## [v3.1.5](https://github.com/winezer0/opensca/releases/tag/v3.1.5)

- Go 依赖解析现在会分别保留声明版本和解析后的版本。
- 解析 replace 和 vendor 依赖时保留 go.mod 中原始声明的版本，避免替换后的版本覆盖声明信息。

## [v3.1.4](https://github.com/winezer0/opensca/releases/tag/v3.1.4)

- 改进 JavaScript lockfile 的处理：依赖信息不完整时仍可恢复可用的依赖关系，并提供诊断信息指出缺失情况。
- 调整发布打包配置，排除压缩包中的非必要文件。

## [v3.1.3](https://github.com/winezer0/opensca/releases/tag/v3.1.3)

- 移植并补齐多生态依赖解析：Erlang `rebar.lock` 支持预发布和构建版本，npm alias 使用解析后的包名，Ruby lockfile 去除平台后缀。
- Go 模块路径从 `github.com/xmirrorsecurity/opensca-cli/v3` 迁移至 `github.com/winezer0/opensca/v3`；使用旧路径的项目需要更新 import。
- 发布构建增加 UPX 压缩。

## [v3.0.17](https://github.com/winezer0/opensca/releases/tag/v3.0.17)

- 将版本审计能力收敛到仓库内部，减少其对外部 SDK 实现的依赖。
- 解耦版本目录查询与 SDK 目录协议，使审计逻辑和版本数据访问分别由各自模块负责。

## [v3.0.16](https://github.com/winezer0/opensca/releases/tag/v3.0.16)

- 新增依赖版本范围审计候选：保留声明约束，按生态版本规则从已发布版本中选取满足范围的端点，并记录候选来源；版本目录不可用时回退到字面边界。
- 改进 Python requirements 声明解析与 PEP 440 版本规范化，并在依赖输出中保留声明版本和版本来源。

## [v3.0.15](https://github.com/winezer0/opensca/releases/tag/v3.0.15)

- 增加按扫描任务隔离的 OpenSCA 缓存，避免不同任务共用同一任务级缓存数据。

## [v3.0.14](https://github.com/winezer0/opensca/releases/tag/v3.0.14)

- 修复 OpenSCA 直接依赖导出，确保导出的依赖信息正确反映依赖关系。
- Go 解析器保留 `go.mod` 对直接与间接依赖的声明，避免图构建将间接依赖推断为直接依赖。

## [v3.0.12](https://github.com/winezer0/opensca/releases/tag/v3.0.12)

- 增加 pnpm 和 NuGet 依赖解析，并改进对独立 npm lockfile 的支持，保留 lockfile 中的依赖关系。
- 改进 Go 依赖解析：综合处理 vendor/modules.txt 与 go.mod，并修复单行 require 和 replace 的解析问题。
- 改进 SBOM 输出：修复 OSV 兼容性问题，让 SPDX 文档更易被下游工具读取，并在 CycloneDX 输出中标记缺少 PURL 的依赖。
- 扫描遇到无法识别的清单文件时提供诊断信息，帮助定位未被解析的依赖来源。
- 动态版本解析配置改为三态设置，便于区分启用、关闭和默认行为。
- 修复发布工作流，并更新项目说明文档。
