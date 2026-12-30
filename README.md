# OpenSCA

[English](README.en.md) · [更新日志](CHANGELOG.md) · [许可证](LICENSE)

OpenSCA 是一个用 Go 编写的依赖分析工具，提供命令行和 Go SDK。它从项目清单、锁文件和现有 SBOM 中提取依赖图，可导出 CycloneDX、SPDX 及 OpenSCA 报告，也可结合已配置的数据源查询漏洞。

本文说明仓库当前代码的行为。可下载的发行包以 [GitHub Releases](https://github.com/winezer0/opensca/releases) 页面为准；主分支上的功能可能尚未进入正式发行包。

## 快速开始

### 下载或构建

从 [Releases](https://github.com/winezer0/opensca/releases) 下载适合平台的发行包。源码构建需要 Go 1.25 或更高版本：

~~~sh
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca .
~~~

Windows PowerShell：

~~~powershell
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca.exe .
~~~

### 导出依赖清单

以下命令只分析依赖并导出 CycloneDX 和原生 JSON。它关闭 OpenSCA 内置网络请求，也关闭外部构建工具：

~~~sh
./opensca -path ./example -offline -build off -deps-only -out bom.cdx.json,scan.json
~~~

Windows 将 ./opensca 换成 .\opensca.exe。

- <code>-deps-only</code> 跳过漏洞查询和 SaaS 报告上传。
- <code>-offline</code> 关闭 OpenSCA 内置网络请求。
- <code>-build off</code> 禁止调用外部构建工具。<code>-offline</code> 本身不会限制 Maven、Go、Gradle 或 dotnet 等外部工具的网络行为。

需要动态解析或在线读取依赖元数据时，去掉 <code>-offline</code>，并按需要设置 <code>-build auto</code> 或 <code>-build on</code>。漏洞查询需要配置本地漏洞数据源或可用的服务凭据；只生成依赖清单时不需要 token。

## 支持的输入

扫描目录时自动识别受支持的清单。也可以用 <code>-path</code> 指向单个清单或 SBOM。支持读取常见压缩包中的项目文件。

| 生态 | 常见输入 |
| --- | --- |
| Java / Maven | pom.xml、`*.pom` |
| JVM / Gradle | build.gradle、build.gradle.kts、.groovy 文件 |
| JavaScript | package.json、package-lock.json（v1/v2/v3）、yarn.lock、pnpm-lock.yaml（v5/v6/v9） |
| .NET / NuGet | packages.config、*.csproj、*.fsproj、*.vbproj、*.sln、project.assets.json |
| Go | go.mod（存在时读取 vendor/modules.txt）、go.sum / go.work.sum（兜底）、Gopkg.toml、Gopkg.lock |
| Python | requirements.txt、requirements.in、Pipfile、Pipfile.lock、setup.py（字面量 `install_requires` 项） |
| PHP | composer.json、composer.lock |
| Ruby | Gemfile.lock、gems.locked |
| Rust | Cargo.lock |
| Erlang | rebar.lock |
| SBOM | 已支持的 CycloneDX、SPDX、SWID、DSDX 等格式 |

目录扫描默认不把已有 SBOM 当作项目清单重复导入。<code>-input-type</code> 可指定处理方式：

| 值 | 行为 |
| --- | --- |
| auto | 默认值；目录扫描排除 SBOM，单个 SBOM 文件可自动识别 |
| project | 只扫描项目清单 |
| sbom | 按 SBOM 输入解析 |

例如显式导入 SBOM：

~~~sh
./opensca -path ./existing.cdx.json -input-type sbom -deps-only -out imported.cdx.json
~~~

清单被识别不代表解析结果等同于完整构建。当前边界如下：

- Maven 静态解析采用环境未知的保守审计策略：不读取审计服务端的 JDK、OS/架构、环境变量或文件状态来决定 Profile。显式配置的 `java.jdk`、`java.properties` 和 Profile 启停仍参与判断；其余环境条件保持未知，保留可能的依赖和默认 Profile，并记录诊断。
- Gradle 外部解析仅在 `-build on` 时启用；静态回退识别依赖块内的字面量坐标、多行命名参数、按赋值时取值的文件局部变量、项目属性、常规版本目录的库别名和 bundle。支持字面量自定义配置及显式 `extendsFrom`、静态 `include`/`projectDir` 下的项目依赖，以及 Maven BOM 的 `platform`/`enforcedPlatform` 包装。保留直接/开发依赖标记；源码模块按项目关系输出，不编造发布坐标。
- BOM 仅在同一配置或显式继承链内提供管理版本，来源标记为 `gradle_bom_declaration`，不代表 Gradle 最终选择。冲突、元数据不完整或无可用管理版本时保留无版本组件并诊断。项目引用采用目标模块运行依赖声明的近似并集，排除测试、compile-only 和注解处理配置；不推断插件隐式继承、变体、发布映射、复合构建或冲突胜出版本。自定义版本目录、rich version、动态表达式和任意 DSL 仍不覆盖；Maven 元数据扩展明确标记为近似清单，不要求服务端安装 Java/Gradle，也不读取其 Gradle 用户配置。
- `setup.py` 只读取直接写在 `install_requires` 列表中的字符串项。
- 当前没有 `pyproject.toml`（包括 Poetry/uv 配置）、`poetry.lock`、`uv.lock` 或 `go.work` 解析器。

服务端使用上述静态审计策略时，设置 <code>-build off</code>；默认的 <code>auto</code> 仍可能调用本机 Maven，外部构建按其运行环境激活 Profile。未知 Profile 保守合并后的属性、版本管理和依赖图不是某个目标环境的构建锁定结果。请检查报告诊断，确认本次扫描的依赖数据是否完整。

## 常用参数

| 参数 | 说明 |
| --- | --- |
| -path PATH | 项目目录、清单文件、SBOM 或支持的远程输入 |
| -out FILE[,FILE...] | 按后缀选择输出格式，可指定多个文件 |
| -config FILE | 配置文件路径；命令行参数可覆盖对应配置 |
| -input-type auto\|project\|sbom | 选择输入类型 |
| -deps-only | 只解析依赖，不查询漏洞或上传 SaaS 报告 |
| -offline | 禁用 OpenSCA 内置网络请求 |
| -build auto\|on\|off | 控制外部构建工具；默认 auto |
| -cache-dir PATH | 覆盖依赖元数据缓存目录 |
| -log FILE | 日志文件路径 |
| -token TOKEN、-proj ID | OpenSCA 服务凭据和项目 ID |
| -version、-help | 显示版本或帮助 |

Maven 相关参数：

| 参数 | 说明 |
| --- | --- |
| -maven-repo PATH | 本地 Maven 仓库 |
| -maven-settings FILE | 用户 Maven settings 文件 |
| -maven-global-settings FILE | 全局 Maven settings 文件 |
| -maven-command PATH | Maven 可执行文件 |
| -profiles IDS | 逗号分隔的 profile；以 ! 开头的 ID 表示禁用 |
| -java-version VERSION | 用于静态 profile 激活判断的 JDK 版本 |

可运行 ./opensca -help 查看当前二进制接受的参数。配置文件使用 JSON5，可包含注释；仓库根目录的 config.json 提供完整字段示例。常用配置如下：

~~~json
{
  "path": "./project",
  "out": "bom.cdx.json,scan.json",
  "input_type": "project",
  "deps_only": true,
  "offline": true,
  "cache_dir": "",
  "optional": {
    "build": "off"
  },
  "java": {
    "local_repository": "",
    "settings": "",
    "global_settings": "",
    "profiles": [],
    "jdk": ""
  }
}
~~~

optional.build 接受 off、auto、on：

- off 不调用外部构建工具。
- auto 按生态策略尝试外部工具或复用已有解析产物；无法使用时回退并记录诊断。
- on 优先执行外部构建解析；失败时报告诊断，并尽可能保留已有解析结果。

offline 与 build 分别控制 OpenSCA 的内置网络请求和外部工具。要避免外部工具运行，请同时设置 offline: true 和 build: "off"。

## 漏洞查询

漏洞数据源在配置文件的 origin 项中设置，可使用 JSON 文件、SQLite、MySQL 或 OpenSCA 服务。下面示例使用仓库自带的演示数据，保存为 config.local.json 后执行：

~~~json
{
  "origin": {
    "json": "./db-demo.json"
  }
}
~~~

~~~sh
./opensca -path ./example -config ./config.local.json -offline -build off -out report.json,report.html
~~~

云服务查询使用 -token 和可选的 -proj 参数。添加 -deps-only 会跳过漏洞查询和 SaaS 报告上传。

## 输出与状态

| 后缀 | 内容 |
| --- | --- |
| .cdx.json、.cdx.xml | CycloneDX SBOM |
| .spdx.json、.spdx | SPDX JSON、tag-value |
| .json、.xml | OpenSCA 原生报告 |
| .html、.csv、.sqlite、.db、.sarif | 展示、表格、数据库和分析工具报告 |
| .swid.json、.swid.xml、.dsdx | 其他支持的 SBOM 格式 |

原生 JSON 报告包含任务状态和诊断信息。CycloneDX 输出也保留依赖图和可用的解析诊断。SPDX 对接请使用 .spdx.json 或 .spdx；.spdx.xml 不是标准 SPDX 输出。对接漏洞扫描器时，应检查退出码和诊断；“已生成 SBOM”不代表依赖解析完整或没有漏洞。

| 退出码 | 含义 |
| --- | --- |
| 0 | 扫描完成且发现依赖组件 |
| 1 | 有可用组件，但存在错误或诊断，结果不完整 |
| 2 | 扫描失败、有错误/诊断但没有可用组件，或报告写入失败 |
| 3 | 扫描完成，但没有识别到依赖组件 |

范围声明或动态版本无法确定具体版本时，OpenSCA 会保留可用的包身份并报告诊断；这类记录不会被伪装成已安装的具体版本，也不能直接参与依赖具体版本的漏洞匹配。

## Go SDK

模块路径为 github.com/winezer0/opensca/v3。SDK 的主要入口是 opensca.RunTask，配置按任务传入，不依赖 CLI 的全局配置：

~~~go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/winezer0/opensca/v3/opensca"
)

func scan(ctx context.Context) error {
    result := opensca.RunTask(ctx, &opensca.TaskArg{
        DataOrigin: "./project",
        InputType:  "auto",
    })
    if result.Error != nil {
        return result.Error
    }
    for _, diagnostic := range result.Diagnostics {
        fmt.Println(diagnostic)
    }
    return nil
}

func main() {
    if err := scan(context.Background()); err != nil {
        log.Fatal(err)
    }
}
~~~

TaskResult.Diagnostics 汇总任务和依赖节点诊断；即使 Error 为空，诊断也可能表示覆盖不完整。需要单独扩展版本范围候选时，可调用 opensca.AuditCandidates；它生成独立的审计候选，不会把候选版本写回原始依赖事实。详见 [Go API 文档](https://pkg.go.dev/github.com/winezer0/opensca/v3/opensca)。

## 反馈与更多信息

- [更新日志](CHANGELOG.md)
- [配置示例](config.json)
- [问题反馈](https://github.com/winezer0/opensca/issues)
- [许可证](LICENSE)

提交问题时请附上版本、命令、输入类型及诊断信息，并先移除 token、仓库密码和其他凭据。

## Maven audit public fallback

Maven 审计会在任务内熔断 DNS 或连接失败的主机，新任务重新探测；HTTP、认证或文档错误不会触发熔断。显式启用 `--maven-audit-public-fallback`、配置 `java.audit_public_fallback` 或 SDK `java.Config.AuditPublicFallback`（默认关闭）后，原有仓库均失败时再尝试阿里云公共仓库、Maven Central 的 release 元数据。这条独立审计路由不受构建镜像替换，也不携带原仓库凭据。原仓库已有有效版本目录（包括空目录）时不回退；离线模式和可变 SNAPSHOT 不增加公网路由，无法解析的私有依赖保留并记录覆盖缺口。

## 共享清单结果接口

`TaskResult.Inventory(limits)` 仍返回仅含事实的 Document；`TaskResult.InventoryResult(limits)` 返回共享 `inventory.Result`，包含扫描错误、覆盖诊断及完整图，可用 json.Marshal 保存并用 json.Unmarshal 回读。两入口复用原生图适配；不触发重新扫描或版本目录查询。

当前旧引擎未提供完整发现/解析覆盖声明，因此成功扫描经新入口发布时保持 partial/analysis_coverage_unknown，不能据此判断所有组件同时存在或无遗漏。扫描失败已有组件时继续保留为 partial。缺少版本的组件及原因保留；默认 ForMatching 不排除开发依赖或未知工具用途，需要缩小范围时显式调用 Result.ForScope。

独立根入口分别保留 Graph，跨入口复用的原生指针也生成独立实例；实际依赖文件位置放在 Evidence，框架上下文和条件声明保留。源码根、被依赖项目角色和未知直接性继续分开。

接口固定使用已发布的 scago v0.1.11（schema 1.6），独立构建和验收使用 GOWORK=off，无需本地 replace 或相邻源码。依赖解析继续由本引擎完成；共享结果接口不代表接入 scago 独立分析 SDK。现有 CLI 格式、冻结旧基线和 TanSpec 平台接入分别验收。
