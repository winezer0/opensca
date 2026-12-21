# OpenSCA

**原项目 README：** [中文 README](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/README.md) · [English README](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/.github/README.md)

**新版文档：** 中文 · [English](README.en.md)

本项目是 [XmirrorSecurity/OpenSCA-cli](https://github.com/XmirrorSecurity/OpenSCA-cli) 的修改版，维护于 [winezer0/opensca](https://github.com/winezer0/opensca)。Go 模块路径为 `github.com/winezer0/opensca/v3`，当前发布版本为 **v3.1.0**。在原有依赖分析、漏洞查询和报告能力上，重点增加本地与离线解析，修复依赖图和标准 SBOM 输出，并增加 pnpm、NuGet 支持。

本文对应本仓库当前实现。**【新增】、【修改】、【修复】均相对于仓库导入的原版快照**；旧版 README、[中文手册](docs/README-zh-CN.md)和[英文手册](docs/README.md)保留作历史参考，安装地址、参数和行为以本文为准。

## 导航

- [与原项目的差异](#与原项目的差异)
- [安装与快速开始](#安装与快速开始)
- [支持的输入](#支持的输入)
- [新版用法](#新版用法)
- [参数与配置](#参数与配置)
- [输出与诊断](#输出与诊断)
- [迁移说明与限制](#迁移说明与限制)
- [验证与反馈](#验证与反馈)

## 与原项目的差异

| 标记 | 功能 | 原版行为 | 本版变化与使用方式 |
| --- | --- | --- | --- |
| 【新增】 | 离线模式 | 缺少统一的离线控制 | `-offline` 禁用内置网络请求；只接受本地输入，使用本地仓库与已有缓存，构建由独立参数控制 |
| 【变更】 | 仅依赖分析 | 原参数较长 | 使用 `-deps-only` 跳过漏洞查询和 SaaS 报告上传，可免 token 导出依赖报告；配置键为 `deps_only`；需要完全离线时再加 `-offline` |
| 【新增】 | pnpm | 无锁文件解析器 | 直接解析 `pnpm-lock.yaml` 的 5、6、9 版布局，处理 workspace、optional dependencies 和 peer 上下文，无需运行 pnpm |
| 【新增】 | NuGet / .NET | 无对应生态解析器 | 支持 `packages.config`、C#/F#/VB 项目、解决方案及 `project.assets.json`；优先使用有效 assets，必要时可调用 `dotnet restore` |
| 【修改】 | 外部构建 | 三态控制 | `optional.build` 支持 `off` / `auto` / `on`，默认 `auto`；删除旧 dynamic 配置和布尔值形式 |
| 【新增】 | Maven 本地配置 | 缺少本地仓库选择 | 增加 `-maven-repo`、`-maven-settings`、`-maven-command`、`-profiles`、`-java-version`；缓存目录支持 `-cache-dir` |
| 【修复】 | Maven 静态解析 | 父 POM、本地解析及 profile 激活存在缺漏 | 补充本地仓库解析、父 POM 路径和版本处理、profile 条件判断；无法完整解析时保留诊断，见下方限制 |
| 【修复】 | npm 锁文件 | 单独输入锁文件可能无结果，嵌套依赖图可能丢失 | 支持无 `package.json` 的 `package-lock.json` v1/v2/v3，保留嵌套多版本、workspace 及开发/运行时依赖关系 |
| 【修复】 | Go 依赖选择与分类 | 将 `go.sum` 的历史版本混入当前依赖，重复扫描 vendor 内清单，未保留间接依赖标记 | 静态解析优先 `vendor/modules.txt`，其次 `go.mod`，`go.sum` 仅兜底；解析 `// indirect` 并在 `replace` 后保留分类，修复单行语句及 `+incompatible` 版本处理 |
| 【修复】 | CycloneDX | 匿名容器与真实模块混淆、模块身份丢失 | 真实模块保留 PURL 与依赖边；`opensca:project` 标记工程模块，`opensca:direct` 保留已知直接性；省略匿名容器 |
| 【修复】 | SPDX / PURL | 文档字段、包引用、依赖关系或包身份可能不被消费者接受 | 修复 SPDX JSON 与 tag-value 文档，导出 `DEPENDS_ON` 关系并统一 PURL 生成；无法确定生态或具体版本时报告诊断 |
| 【修改】 | SBOM 输入 | 扫描目录可能把已有 SBOM 再算一次 | 默认目录扫描排除 SBOM；单文件输入可自动识别，也可用 `-input-type sbom` 显式导入 |
| 【新增】 | 完整性诊断 | 降级、跳过和未解析依赖不够直观 | 报告记录诊断，CLI 区分成功、失败和不完整；不能把“输出了 SBOM”视为“完整解析或无漏洞” |

实现与兼容性测试说明见 [OSV 兼容输出与测试说明](OSV兼容输出与测试说明.md)。OpenSCA 负责依赖解析及 SBOM 输出；对接 OSV 时由用户独立运行 `osv-scanner`，本项目不会代为管理 OSV 数据库或合并其漏洞结果。

## 安装与快速开始

从[本仓库 Releases](https://github.com/winezer0/opensca/releases)选择所需平台的构建；若没有适用构建，从源码编译。构建要求 **Go 1.25 或更高版本**，以 [go.mod](go.mod) 为准。

```sh
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca .
./opensca -version
./opensca -path ./example -offline -deps-only -out bom.cdx.json,report.json
```

Windows PowerShell：

```powershell
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca.exe .
.\opensca.exe -version
.\opensca.exe -path .\example -offline -deps-only -out bom.cdx.json,report.json
```

下文以 `./opensca` 为例，Windows 改为 `.\opensca.exe`。仅解析依赖不需要云平台 token；构建下载 Go 模块、在线依赖解析及外部漏洞扫描的网络需求分别配置。

## 支持的输入

除目录外，可通过 `-path` 指定单个清单或 SBOM。原有压缩包扫描能力保留。

| 生态 / 类型 | 主要输入 | 本版备注 |
| --- | --- | --- |
| Java / Maven | `pom.xml` | 【修改】本地仓库、profile 和动态 Maven 解析控制 |
| Groovy / Gradle | Gradle 工程 | `auto` / `on` 允许尝试外部工具，`off` 仅静态解析 |
| JavaScript / npm、Yarn | `package.json`、`package-lock.json`、`yarn.lock` | 【修复】npm 锁文件单独输入及依赖图 |
| JavaScript / pnpm | `pnpm-lock.yaml` | 【新增】锁文件布局 5 / 6 / 9；同目录由 pnpm 解析后不再重复生成 npm / Yarn 图 |
| .NET / NuGet | `packages.config`、`*.csproj`、`*.fsproj`、`*.vbproj`、`*.sln`、`project.assets.json` | 【新增】PackageReference、版本属性、中央包管理及多目标框架 assets |
| Go | `vendor/modules.txt`、`go.mod`、`go.sum`、`Gopkg.lock` / `Gopkg.toml` | 【修复】依赖集合选择及版本解析 |
| Python、PHP、Ruby、Rust、Erlang | 对应清单 / 锁文件 | 保留原有能力，范围见[原项目检测能力](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/README.md#检测能力) |
| SBOM | CycloneDX、SPDX 等原有支持格式 | 【修改】目录默认排除；显式输入按格式识别 |

## 新版用法

### 1. 仅导出依赖与 SBOM【新增】

```sh
./opensca -path ./project -offline -deps-only -out bom.cdx.json,report.json
```

`bom.cdx.json` 是 CycloneDX，`report.json` 是 OpenSCA 原生报告，含任务信息与诊断。**文件名后缀决定格式：普通 `.json` 不是 CycloneDX。** 去掉 `-offline` 可允许依赖解析联网，仍不查询漏洞。

### 2. Maven 本地解析与 profile【新增 / 修改】

```sh
./opensca -path ./java-project -offline -deps-only -maven-repo /data/m2/repository -maven-settings /data/m2/settings.xml -profiles 'prod,!test' -java-version 17 -out java.cdx.json,java-report.json
```

本地仓库选择顺序：`-maven-repo` / `java.local_repository` → `MAVEN_REPO_LOCAL` → 合并 settings 的 `localRepository` → `~/.m2/repository`。全局配置来自 Maven 安装目录的 `conf/settings.xml`，用户配置默认 `~/.m2/settings.xml`；用户层优先。`-maven-settings` / `java.settings` 替换用户文件，`-maven-global-settings` / `java.global_settings` 替换全局文件；明确指定的文件无效时报告错误，不静默改用默认文件。离线扫描前需准备父 POM、BOM 和依赖元数据。

Maven 审计会在任务内熔断 DNS 或连接失败的主机，新任务重新探测；HTTP、认证或文档错误不会触发熔断。显式启用 `--maven-audit-public-fallback`、配置 `java.audit_public_fallback` 或 SDK `java.Config.AuditPublicFallback`（默认关闭）后，原有仓库均失败时再尝试阿里云公共仓库、Maven Central 的 release 元数据。这条独立审计路由不受构建镜像替换，也不携带原仓库凭据。原仓库已有有效版本目录（包括空目录）时不回退；离线模式和可变 SNAPSHOT 不增加公网路由，无法解析的私有依赖保留并记录覆盖缺口。

若希望尝试动态 Maven 解析，使用 `--build auto` 或 `--build on`；自定义命令可用 `-maven-command /path/to/mvn`。`-offline` 仅限制引擎内置请求，外部 Maven 沿用自身网络配置。动态路径的 profile 行为见[限制](#迁移说明与限制)。

### 3. npm 与 pnpm 锁文件【新增 / 修复】

```sh
./opensca -path ./web/package-lock.json -offline -deps-only -out npm.cdx.json
./opensca -path ./web/pnpm-lock.yaml -offline -deps-only -out pnpm.cdx.json
```

锁文件可单独输入；扫描整个目录时可结合 `package.json` 补充工程信息。pnpm 的链接会映射到 workspace 工程节点，peer 上下文用于解析对应依赖关系。

### 4. NuGet / .NET【新增】

```sh
# 先由 .NET SDK 生成 assets；此步骤可能联网并更新项目的 obj 目录
dotnet restore ./dotnet-project/App.csproj
./opensca -path ./dotnet-project -offline -deps-only -out nuget.cdx.json,nuget-report.json

# 传统 packages.config 也可独立读取，无需 dotnet
./opensca -path ./dotnet-project/packages.config -offline -deps-only -out packages.cdx.json
```

扫描项目时优先读取有效的 `project.assets.json`。缺失、过期或不可用时，显式 `auto` / `on` 模式会尝试 `dotnet restore`，不受引擎内置网络开关影响；失败或被禁用则回退到静态 PackageReference 清单并标记不完整。静态清单不能代替恢复后的完整传递依赖图；`packages.config` 本身仅提供扁平包清单。

### 5. 对接 OSV【修改】

```sh
./opensca -path ./project -offline -deps-only -out bom.cdx.json,report.json
# 检查 OpenSCA 的退出码和诊断后，再由已安装的 OSV-Scanner 2.x 扫描
osv-scanner scan source --lockfile bom.cdx.json --format json --output-file osv-result.json
```

无需 bridge 或格式转换。以上 OSV 命令可联网；若需全流程离线，须另行准备 OSV-Scanner 的本地数据库并配置其离线参数。OpenSCA 的 `-offline` 只控制 OpenSCA；`-deps-only` 输出中的漏洞数量不代表 OSV 扫描结果。

### 6. 显式读取已有 SBOM【修改】

```sh
./opensca -path ./existing.cdx.json -input-type sbom -offline -deps-only -out imported.cdx.json,imported-report.json
```

`auto` 模式下单个 SBOM 文件可自动识别；目录中需要扫描 SBOM 时显式使用 `-input-type sbom`。使用 `-input-type project` 可限定为工程清单。

### 7. 沿用原有漏洞查询

```sh
# 原有本地漏洞库：先在 config.local.json 的 origin 中配置来源
./opensca -path ./project -config config.local.json -out report.json,report.html

# 原有云平台查询，需要自行取得可用服务的 token
./opensca -path ./project -token YOUR_TOKEN -out report.json,report.html
```

本地 JSON 漏洞库示例，保存为 `config.local.json`：

```json
{
  "origin": {"json": "./db-demo.json"}
}
```

原有 JSON / MySQL / SQLite 漏洞源和云平台配置保留，字段见 [config.json](config.json) 与 [db-demo.json](db-demo.json)。执行漏洞查询时不要添加 `-deps-only`；`-offline` 可配合本地漏洞库使用，会禁用云端访问。

## 参数与配置

| 参数 | 标记 | 说明 |
| --- | --- | --- |
| `-path PATH` | 原有 | 输入目录、清单或 SBOM 路径 |
| `-out FILE[,FILE...]` | 原有 | 按文件后缀输出一个或多个报告 |
| `-config FILE` | 原有 | 加载配置；命令行指定的同名项优先 |
| `-offline` | 【新增】 | 禁用内置网络请求，仅接受本地输入；不限制外部工具联网 |
| `--build off\|auto\|on` | 【修改】 | 独立控制外部工具，默认 `auto` |
| `-deps-only` | 【变更】 | 跳过漏洞查询与 SaaS 上传 |
| `-input-type auto\|project\|sbom` | 【新增】 | 默认自动识别，目录默认排除 SBOM |
| `-maven-repo PATH` | 【新增】 | Maven 本地仓库 |
| `-maven-settings FILE` | 【新增】 | 静态解析读取的 Maven settings 文件 |
| `-maven-global-settings FILE` | 【新增】 | 替代 Maven 全局 settings 文件 |
| `-maven-command PATH` | 【新增】 | 动态解析使用的 Maven 可执行文件 |
| `-profiles IDS` | 【新增】 | 逗号分隔的 Maven profile；`!id` 表示禁用，建议加引号 |
| `-java-version VERSION` | 【新增】 | 静态 profile JDK 激活条件使用的版本 |
| `-cache-dir PATH` | 【新增】 | 依赖元数据缓存，优先于 `OPENSCA_CACHE_DIR`，默认位于用户缓存目录 |
| `-token TOKEN` / `-proj ID` | 原有 | 云平台 token 与项目 ID |
| `-log FILE` / `-version` / `-help` | 原有 | 日志、版本、完整参数列表 |

`origin` 和 `optional` 下的选项通过**配置文件**设置，构建模式也可由 `--build` 覆盖；当前 CLI 不提供 `-origin.*`、`-optional.*` 参数。仅依赖模式使用 `-deps-only` 或配置键 `deps_only`；旧名称 `-dependencies-only` / `dependencies_only` 已停用。示例保存为 `config.offline.json` 后使用 `-config config.offline.json`：

```json
{
  "offline": true,
  "deps_only": true,
  "input_type": "project",
  "cache_dir": "./.opensca-cache",
  "out": "bom.cdx.json,report.json",
  "optional": {
    "build": "off",
    "progress": false,
    "dev": true,
    "ignore": ["build/", "dist/"]
  },
  "java": {
    "local_repository": "/data/m2/repository",
    "settings": "/data/m2/settings.xml",
    "profiles": ["prod", "!test"],
    "jdk": "17",
    "properties": {"env": "prod"}
  }
}
```

默认 `auto`，允许按生态策略选择外部工具，失败后诊断并回退。Maven 优先工具解析；NuGet 优先复用有效 assets；Python 优先复用已有锁文件。`on` 优先外部工具，失败明确报告构建要求未满足并保留可用数据；`off` 禁止外部工具。`--offline` 只禁止内置网络请求，不隔离外部工具网络。

## 输出与诊断

| 后缀 | 格式 / 用途 | 备注 |
| --- | --- | --- |
| `.cdx.json` / `.cdx.xml` | CycloneDX SBOM | 【修复】标准组件与依赖图；推荐 `.cdx.json` 对接 OSV |
| `.spdx.json` / `.spdx` | SPDX JSON / tag-value | 【修复】文档头、包引用、PURL 与关系 |
| `.json` / `.xml` | OpenSCA 原生报告 | JSON 中查看 `task_info.error` 和 `task_info.diagnostics` |
| `.html` / `.csv` / `.sqlite` / `.db` / `.sarif` | 原有展示、数据库与集成报告 | 沿用原有能力 |
| `.swid.json` / `.swid.xml` / `.dsdx` 等 | 其他原有输出 | 具体分派见 [save.go](cmd/format/save.go)；`.spdx.xml` 不属于可供 OSV 使用的标准 SPDX 输出 |

【新增】CycloneDX 的诊断通过 `opensca:diagnostic` 属性输出，任务错误通过 `opensca:error` 输出。建议同时保存原生 JSON，检查输入损坏、版本不确定、动态解析回退、元数据缺失等问题。

| 退出码 | 含义 | 使用建议 |
| --- | --- | --- |
| `0` | 流程完成且生成了含依赖组件的完整清单 | 仍需按所选模式判断是否执行了漏洞查询 |
| `1` | 有解析诊断且报告中存在可用依赖组件，属于部分结果 | 检查诊断并补齐依赖元数据；不要把部分结果当作完整清单 |
| `2` | 扫描失败或有诊断，但没有可用依赖组件；报告写入失败也返回此码 | 检查错误、诊断和日志；不要把无可用清单当成空结果 |\n
从 `v3.1.6` 起，退出码不以漏洞数量为依据。`v3.1.5` 及更早版本可能用 `3` 表示有解析诊断；兼容旧版时，只有报告中有可用依赖组件才能把它当作部分结果，且必须结合报告诊断识别旧版语义。诊断和写入错误的覆盖范围以当前实现为准，不应假定所有旧输出格式都具备同等完整性校验。

## 迁移说明与限制

- **更新安装来源。** 旧版的一键安装、Homebrew、Docker 和 IDE 插件入口属于原项目，不能据此认定已包含本仓库修改；本版使用上文仓库或构建。
- **更新自动化判断。** SBOM 文件生成后仍要检查退出码和诊断；当前版本用 `1` 表示带可用依赖的部分结果，用 `2` 表示失败或没有可用依赖，用 `3` 表示正常完成但没有识别到依赖。旧版可能用 `3` 表示有诊断，需结合报告中的依赖组件和诊断属性判断。目录默认忽略已有 SBOM，Go 不再把 `go.sum` 全量历史条目并入依赖，组件数量可能减少。
- **准备离线数据。** 离线不会自动补齐本地仓库或缓存；Maven 父 POM / BOM 缺失、NuGet assets 不可用时，结果可能不完整。仅扫描子模块且父 POM 不在扫描集合或可用仓库中，仍存在解析限制。
- **区分 Maven 静态与动态配置。** 静态 profile 支持显式启停、activeByDefault、常用 JDK / OS / 属性 / 文件条件；未知条件保守纳入并保留诊断，显式禁用和已知不满足条件优先。未激活 profile 的模块不作为独立项目扫描，共享模块和独立项目保留。动态路径只传递明确的 profile 请求，由 Maven 判断隐式激活；settings、本地仓库和属性传入本次命令。`java.jdk` 只描述静态激活环境，不更换构建 JVM。
- **NuGet 静态解析不等于完整 MSBuild 求值。** 复杂条件、导入、版本范围及传递依赖以有效 assets 为准；允许自动 restore 时可能联网并更新项目构建产物。
- **优先选用已验证的交换格式。** 对接 OSV 使用 `.cdx.json`，也可参考测试中的 SPDX JSON / tag-value 场景；缺少有效 PURL 的组件会提示匹配可能不完整。

## 验证与反馈

本次整改分支的 SDK 使用逐任务配置，与 CLI 共用扫描配置装配：

```go
cfg := settings.Config{
    Offline: false,
    Optional: common.ExecutionOptions{Build: common.BuildOff},
}
result := opensca.RunTask(ctx, &opensca.TaskArg{
    DataOrigin: projectDir,
    InputType: "project",
    Config: cfg,
})
```

仓库元数据每个仓库共用 30 秒预算，包含请求、读取和重试等待。TLS/连接超时、连接中断及 HTTP 408/429/502/503/504 最多额外重试一次；默认等待 250 毫秒，尊重更长的 `Retry-After`，超出剩余预算时不重试。401/403/404、证书和内容错误不重试。失败后仍只尝试已配置的下一仓库，任务取消立即停止。版本审计目录每次请求最多 10 秒。这些期限不限制源码归档下载，也不修改调用方客户端或 TLS 校验。调试日志记录每次请求的连接获取、DNS、TCP、TLS、首字节、读取及总耗时，以及重试次数和等待时间；阶段可能重叠，不能相加，复用连接的阶段可为零。端点日志去除用户信息、查询和片段，不记录凭据或响应内容。

`TaskResult.Diagnostics` 统一包含任务诊断与节点问题，排序、去重后返回；即使 `Error == nil`，有诊断也表示解析覆盖可能不完整。CLI 和嵌入式调用方直接消费此字段，节点 `Issues` 仍保留用于定位原因，无需再次汇总。

Maven SNAPSHOT 按仓库顺序尝试普通 POM 文件名，再读取该仓库的元数据，选择无 classifier 的 POM 条目；时间戳文件仍位于基础 `*-SNAPSHOT` 目录。支持旧式 timestamp/buildNumber 元数据和显式时间戳版本。元数据中的全局更新时间不用于过滤 POM 条目。本地 Maven 仓库始终优先；未命中本地仓库时，在线读取可变 SNAPSHOT 会重新获取，刷新失败保留旧缓存但不返回旧内容；离线允许读取已有有效缓存。固定发布版及显式时间戳版本继续复用缓存。缓存仅在完整下载、解析和坐标校验通过后更新。

`java.DownloadPomFromRepo` 原接口现在返回 `bool`，表示消费回调是否成功接受 POM；回调应拒绝无效内容，调用方必须检查返回值及任务取消状态后再发布结果。下载器拥有响应体，回调只在调用期间读取它。

私有 POM 支持本地 Maven 仓库和 HTTP(S) 仓库，包括父 POM、BOM、传递依赖和 SNAPSHOT。`repo.maven` 支持 `id`、`url`、`username`、`password`；明确的任务仓库优先，仍遵守 settings 镜像规则。POM 仓库保留 ID 和 release/snapshot 启用策略，沿依赖路径传递。settings 支持 user/global 按 ID 合并、activeProfiles/属性、mirrors、servers、代理和 nonProxyHosts。镜像失败不绕过镜像，认证按最终仓库 ID 选择，认证请求不跨源重定向；原始凭据不写入 POM 或缓存，远程缓存按仓库和认证上下文隔离。

Maven 请求的网络优先级为调用方显式 HTTP Client/代理 → settings 代理 → 环境代理；空代理保留已有行为，失败代理不自动直连。加密 server 凭据仅识别并诊断，相应仓库不发送请求；加密代理凭据报告不支持。settings 插值支持 `${user.home}` 和 `${env.NAME}`，其他未解析表达式明确报错。Maven 4 项目级 settings、密码解密、私钥认证、非 HTTP(S) 仓库、插件仓库和完整更新/checksum 策略不在本次支持范围。

静态 Maven 构图将模块内的版本选择与引用关系分开：按最近、同层先声明的顺序选择固定版本，保留各父节点的有效依赖边；版本范围硬约束按模块汇总交集，选择满足所有要求的最高已发布版本；硬指定可直接选版。版本变化后重建子图，清除旧版本的依赖和约束。冲突、元数据不足或不收敛时保留无版本限定身份并诊断，后置审计不再将其展开为候选子图。父 POM 与导入 BOM 自身的范围引用也使用原生选版器和现有仓库规则；满足范围的相对父 POM 优先，模型缺失明确诊断。父 POM 使用范围时，子项目必须声明独立版本，否则保留未知版本和模型诊断。相同排除项、有效 scope、开发范围和仓库路径共享展开；不同上下文分别处理，循环边被拒绝并产生诊断。根项目显式依赖（包括 optional/provided）保留为审计事实；传递 optional、provided、test、system、import 不继续引入。compile/runtime 子依赖按父路径传播有效 scope，根 system 组件保留但不查询远程 POM。只有 test 路径标记开发依赖；provided 不等同于开发依赖。type/classifier 使用 Maven 标准默认值，显式 classifier 优先。继承和版本管理按字段合并，optional 未声明与显式 false 分开处理。CLI 沿用树形 JSON，首次出现共享节点时展开子图，后续出现保留组件引用；CycloneDX/SPDX 按组件身份保留边并去重。组件统计按身份计数，间接漏洞按组件图可达性计数，不按树形展示次数累加。自动 JDK 探测在每个任务中最多执行一次，不跨任务缓存；`java.jdk` 优先于环境和自动探测。

模块路径支持有边界的递归属性插值，包括真实父 POM、已激活 Profile 和用户覆盖属性；未激活 Profile 的属性仅用于识别其模块归属。路径无法求值时保留独立发现的项目并诊断。JDK 激活支持前缀、否定前缀、范围和并集；未知表达式保守启用，显式禁用优先。联网时 BOM 缺失也会改变受管版本，因此必须检查 partial 诊断；显式备用仓库可提高可用性，但不能保证远端超时或限流时仍得到完整清单。

无版本组件保留含 type/classifier 的 PURL、限定身份和已验证依赖边，并报告版本审计缺口；不进入具体版本漏洞匹配。CycloneDX/SPDX 导入导出复用同一身份规则。直接调整的模型 API：`Pom.Repositories`/`Mirrors` 改用带 ID 和策略的 `[]java.Repository`；`SpdxDocument.AddPackage` 接收 ID 和 `model.DepGraph`，不再分散传递坐标字段。

包路径为 `github.com/winezer0/opensca/v3/opensca`、其下的 `settings` 和 `common`。默认联网、构建模式 auto。`build=off` 禁止外部构建命令；`offline=true` 仅禁止内置网络请求，不改写构建模式。外部工具沿用自身网络配置。未指定 `tls` 时默认验证证书，显式关闭使用 `ExecutionOptions.TLSVerify` 的 `*bool` 值。空仓库列表使用解析器提供的默认顺序，CLI 和 SDK 一致；代理失效不会自动直连。

原接口直接调整：`TaskArg.CacheDir` 移至 `TaskArg.Config.CacheDir`，SDK 不再读取 CLI 全局配置。全局仓库注册及 `SetOffline` 已删除；`ReadPom`、`ReadPomAt`、`cache.Path` 接收上下文。自定义数据源注册返回任务上下文，回调也接收上下文。直接调用解析器时先用 `settings.Assemble` 装配，在全部工作结束后释放资源；`RunTask` 自动完成这些工作。自定义回调须遵守传入的上下文和网络策略。

CLI 使用 `--build off` 禁止外部构建并保留元数据联网。命令行覆盖文件 `optional.build`，未指定时使用文件值；文件省略时默认 `auto`，SDK 相同。`--offline --build off` 同时禁止内置联网和外部构建。旧 `--dynamic` 和 `optional.dynamic` 不再支持；布尔 build 值无效。

配置加载失败会中止 CLI，不再继续使用部分解析的配置。报告、UI 和漏洞查询配置仍由 CLI 管理；此处统一的是依赖扫描配置，Maven 动态参数的限制仍见上文。代理控制内置 HTTP 请求；允许外部构建时，构建工具的网络设置仍由其自身管理。

依赖解析和格式相关的针对性测试：

```sh
go test ./cmd/config ./cmd/format ./opensca/model ./opensca/sca/java ./opensca/sca/javascript ./opensca/sca/golang ./opensca/sca/nuget
go test . -run '^(TestOSVCompatibility|TestPackageLockSBOMOSV)$' -count=1
```

第二条命令未设置 `OSV_SCANNER` 时会跳过外部消费者检查，仍验证本地依赖与输出断言；外部 OSV 检查和实际 NuGet restore 验证方式见[兼容性测试说明](OSV兼容输出与测试说明.md)及 [NuGet restore 测试](nuget_restore_test.go)。

问题反馈请到[本仓库 Issues](https://github.com/winezer0/opensca/issues)，附版本、命令、输入清单和诊断信息，提交前移除凭据。原项目及贡献者的工作在此致谢；本项目沿用 [Apache-2.0](LICENSE) 许可证。

### CycloneDX v3.1.9 契约

匿名扫描容器不导出为项目；真实模块始终保留 PURL，并通过 `opensca:project=true` 标识。命名根工程放在 `metadata.component`，其余模块放在 `components`，保留真实模块边。应用类型本身不代表工程模块。直接性与版本证据使用 `opensca:direct`、`opensca:declared-version`、`opensca:version-source`。删除 `-include-project` / `include_project`，不再输出 `tanspec:*`。消费方按模块角色确定审计范围，不删除身份信息。本次变更不增加旧协议兼容层。

构建参数已直接更名为 `--build` / `optional.build` / `ExecutionOptions.Build`。引擎 CLI/SDK 默认 `auto`；TanSpec 显式使用 `off`。`on` 失败通过现有 Diagnostics 标记要求未满足，不丢弃已解析数据。旧参数不提供兼容别名。

### Dependency facts and explicit candidate auditing

`opensca.RunTask` and CLI dependency exports retain parser facts and verified edges. Range declarations without a resolved release remain versionless; they do not become installed boundary versions. Catalog configuration is evaluated only by the explicit `opensca.AuditCandidates` API. Its independent graphs are audit projections, not dependency evidence. Public catalog configuration belongs to `opensca/versionaudit`. `TaskArg.Log` receives task-local log events; callbacks must support concurrent invocation. `TaskResult.Arg` contains a normalized copy, and custom parsers remain responsible for their own shared state.

The terminal tree materializes shared descendants separately when selected and stops ancestor cycles. Expand-all affects already materialized nodes. The default catalog cache is `opensca/version-directory` under the OS user cache, without copying the historical TanSpec directory.
