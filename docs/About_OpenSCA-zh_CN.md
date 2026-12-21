---
title: About OpenSCA
author: Cyber Chen
date: 2023-11-29T11:22:00+08:00
---

[返回目录](/docs/README-zh-CN.md) | [English](./About_OpenSCA.md)

# 关于 OpenSCA
> 用开源的方式做开源风险治理

OpenSCA 是 SCA 技术原理的开源实现。作为[悬镜安全](https://www.xmirror.cn)旗下[源鉴SCA开源威胁管控产品](https://oss.xmirror.cn/)的开源版本，OpenSCA继承了源鉴SCA的多源SCA开源应用安全缺陷检测等核心能力，通过软件成分分析、依赖分析、特征分析、引用识别、合规分析等方法，深度挖掘组件中潜藏的各类安全漏洞及开源协议风险，保障应用开源组件引入的安全。

不同于传统企业版SCA工具，OpenSCA为治理开源风险提供了充满可能性的开源解决方案。它轻量易用、能力完整，支持漏洞库、私服库等自主配置，覆盖IDE/命令行/云平台、离线/在线等多种使用场景，可灵活地接入开发流程，为企业、组织及个人用户输出透明化的组件资产及风险清单。

围绕OpenSCA，我们搭建起了聚集上万开源项目维护者和使用者的全球极客开源数字供应链安全社区，社区涵盖信息通信、泛互联网、车联网、金融、能源等众多行业用户，为万千中国数字安全实践者们构筑起交流的平台与创新的基地。

# 支持语言 & 包管理器

| 语言 | 包管理器 | 特征文件 |
| :--:| :--: | :-- |
| Java | Maven | `pom.xml`、`*.pom` |
| | Gradle | `.gradle`, `.gradle.kts`、`.groovy` |
| JavaScript | NPM | `package-lock.json`（v1/v2/v3）、`package.json`、`yarn.lock` |
| JavaScript | pnpm | `pnpm-lock.yaml`（锁格式 v5、v6、v9，支持 workspace） |
| .NET | NuGet | `packages.config`、`project.assets.json`、`.csproj` / `.fsproj` / `.vbproj` / `.sln`（可选 `dotnet restore`） |
| Go | Go modules / dep | `go.mod`、`vendor/modules.txt`、`go.sum` / `go.work.sum`（兜底）、`Gopkg.toml`、`Gopkg.lock` |
| PHP | Composer | `composer.json`, `composer.lock` |
| Ruby | RubyGems | `Gemfile.lock`、`gems.locked` |
| Python | pip / Pipenv | `requirements.txt`、`requirements.in`、`Pipfile`、`Pipfile.lock`、`setup.py` |
| Rust | cargo | `Cargo.lock` |
| Erlang | Rebar | `rebar.lock` |
| SBOM | CycloneDX / SPDX / SWID / DSDX | 支持的 JSON、XML、tag-value 等输入格式 |

清单识别不代表完整构建解析：Gradle 静态回退支持字面量依赖、多行参数、局部赋值、项目属性、常规版本目录库别名和 bundle、显式配置继承、静态源码项目引用及 Maven BOM 声明。管理版本不确定时保留无版本组件并诊断；BOM 来源与近似项目/元数据关系不等同于 Gradle 变体和冲突解析。该静态路径不要求安装 Java/Gradle。`setup.py` 只读取直接写在 `install_requires` 列表中的字符串项。Maven 静态审计不以服务端 JDK、OS、环境变量或文件状态决定 Profile；环境未知时保守纳入并记录诊断，显式配置仍有效。服务端使用该策略需设置 `-build off`。当前未实现 `pyproject.toml`（含 Poetry/uv 配置）、`poetry.lock`、`uv.lock` 和 `go.work` 解析。其余静态/外部工具边界见仓库 [README 支持范围](../README.md#支持的输入)。

# 检测流程

![DetectionProcess](/resources/DetectionProcess-zh_CN.png)
