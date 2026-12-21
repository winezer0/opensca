[Go Back](/docs/README.md) | [中文](./About_OpenSCA-zh_CN.md)

# About 
> Manage Open Source Risks Through an Open Source Solution

OpenSCA is the open source realization of SCA (Software Composition Analysis) technology. As the open source version of Xmirror SCA, it has been endowed with the core abilities of mixed-source application security detection. Aiming at guarding open source security, it is competent to dig out the hiding vulnerabilities and compliance risks in all components by dependency analysis, characteristic analysis, reference identification and compliance analysis.

Unlike traditional commercial SCA tools, OpenSCA has offered an open source solution to the management of open source risks which is full of potential. Being both complete in ability and easy to use, it supports various scenarios including online/offline, IDE/CMD/SaaS, etc. while allows customized configuration such as local vulnerability databse and private repos. Generally speaking, OpenSCA is intended for outputting transparent component assets & risk list for companies, organizations and individual developers in a flexible way.

Based on OpenSCA, we've built up a global community covering industries of telecom, internet, IoV, finance, energy and so on. We sincerely hope that our project can be a stage for communication and innovation of open source stakeholders.

# Language & Package Manager

| Language | Package Manager | File |
| :--:| :--: | :-- |
| Java | Maven | `pom.xml`, `*.pom` |
| | Gradle | `.gradle`, `.gradle.kts`, `.groovy` |
| JavaScript | npm | `package-lock.json` (v1/v2/v3), `package.json`, `yarn.lock` |
| JavaScript | pnpm | `pnpm-lock.yaml` (lockfile v5, v6, v9; workspaces supported) |
| .NET | NuGet | `packages.config`, `project.assets.json`, `.csproj` / `.fsproj` / `.vbproj` / `.sln` (optional `dotnet restore`) |
| Go | Go modules / dep | `go.mod`, `vendor/modules.txt`, `go.sum` / `go.work.sum` (fallback), `Gopkg.toml`, `Gopkg.lock` |
| PHP | Composer | `composer.json`, `composer.lock` |
| Ruby | RubyGems | `Gemfile.lock`, `gems.locked` |
| Python | pip / Pipenv | `requirements.txt`, `requirements.in`, `Pipfile`, `Pipfile.lock`, `setup.py` |
| Rust | cargo | `Cargo.lock` |
| Erlang | Rebar | `rebar.lock` |
| SBOM | CycloneDX / SPDX / SWID / DSDX | Supported JSON, XML, and tag-value inputs |

Recognizing a manifest does not mean the result is equivalent to a full build. The Gradle static fallback supports literal dependency declarations, multiline arguments, local assignments, project properties, conventional catalog libraries/bundles, explicit configuration inheritance, static source-project dependencies and Maven BOM declarations. Uncertain managed versions remain versionless with diagnostics; BOM provenance and approximate project/metadata edges do not claim Gradle variant or conflict resolution. No Java/Gradle installation is required for this static path. `setup.py` reads only string entries written directly in `install_requires`. Static Maven auditing does not decide profiles from the server JDK, OS, environment variables, or filesystem. Unknown conditions retain candidates with diagnostics; explicit configuration still applies. Set `-build off` to use this policy on a server. There is currently no parser for `pyproject.toml` (including Poetry/uv configuration), `poetry.lock`, `uv.lock`, or `go.work`. See the repository [README supported-input notes](../README.en.md#supported-inputs) for the remaining static/external-tool boundaries.

# Work Flow

![DetectionProcess](/resources/DetectionProcess.png)
