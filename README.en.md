# OpenSCA

[中文](README.md) · [Changelog](CHANGELOG.md) · [License](LICENSE)

OpenSCA is a dependency analysis tool written in Go. It provides a CLI and a Go SDK. It extracts dependency graphs from project manifests, lockfiles, and existing SBOMs. It can export CycloneDX, SPDX, and native OpenSCA reports, and can query vulnerabilities through configured data sources.

This guide describes the code in this repository. Downloadable binaries are listed on [GitHub Releases](https://github.com/winezer0/opensca/releases). Features on the main branch may not yet be included in a published release.

## Quick start

### Download or build

Download a binary for your platform from [Releases](https://github.com/winezer0/opensca/releases). Building from source requires Go 1.25 or later:

~~~sh
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca .
~~~

Windows PowerShell:

~~~powershell
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca.exe .
~~~

### Export a dependency inventory

This command analyzes dependencies and writes CycloneDX and native JSON reports. It disables built-in network requests and external build tools:

~~~sh
./opensca -path ./example -offline -build off -deps-only -out bom.cdx.json,scan.json
~~~

On Windows, replace ./opensca with .\opensca.exe.

- <code>-deps-only</code> skips vulnerability lookup and SaaS report uploads.
- <code>-offline</code> disables OpenSCA built-in network requests.
- <code>-build off</code> prevents external build tools from running. <code>-offline</code> alone does not restrict network access by tools such as Maven, Go, Gradle, or dotnet.

For dynamic resolution or online dependency metadata, omit <code>-offline</code> and choose <code>-build auto</code> or <code>-build on</code> as needed. Vulnerability lookup requires a configured local vulnerability source or usable service credentials. A token is not needed to export a dependency inventory.

## Supported inputs

Scan a directory for supported manifests, or point <code>-path</code> to a single manifest or SBOM. OpenSCA can also scan project files in supported archives.

| Ecosystem | Common inputs |
| --- | --- |
| Java / Maven | pom.xml, *.pom |
| JVM / Gradle | build.gradle, build.gradle.kts, .groovy files |
| JavaScript | package.json, package-lock.json (v1/v2/v3), yarn.lock, pnpm-lock.yaml (v5/v6/v9) |
| .NET / NuGet | packages.config, *.csproj, *.fsproj, *.vbproj, *.sln, project.assets.json |
| Go | go.mod (uses vendor/modules.txt when present), go.sum / go.work.sum (fallback), Gopkg.toml, Gopkg.lock |
| Python | requirements.txt, requirements.in, Pipfile, Pipfile.lock, setup.py (literal `install_requires` entries) |
| PHP | composer.json, composer.lock |
| Ruby | Gemfile.lock, gems.locked |
| Rust | Cargo.lock |
| Erlang | rebar.lock |
| SBOM | Supported CycloneDX, SPDX, SWID, DSDX, and other supported formats |

When scanning a directory, existing SBOMs are excluded by default so they are not imported as project manifests. Select an input mode with <code>-input-type</code>:

| Value | Behavior |
| --- | --- |
| auto | Default; excludes SBOMs in directory scans and detects a single SBOM file |
| project | Scans project manifests only |
| sbom | Parses SBOM input only |

To import an existing SBOM explicitly:

~~~sh
./opensca -path ./existing.cdx.json -input-type sbom -deps-only -out imported.cdx.json
~~~

Recognizing a manifest does not mean the result is equivalent to a full build. Current boundaries:

- Static Maven parsing uses conservative audit semantics: it does not use the audit host JDK, OS/architecture, environment variables, or filesystem to decide profile activation. Explicit java.jdk, java.properties, and profile selections still apply; other environment conditions remain unknown, retaining possible dependencies and default profiles with diagnostics. With `-build auto/on` and Maven available, Maven performs native profile activation.
- External Gradle resolution requires `-build on`. Static extraction supports literal coordinates, multiline named arguments, file-local assignments evaluated at assignment time, project properties, conventional catalog libraries/bundles, literal custom configurations with explicit `extendsFrom`, project dependencies from static `include`/`projectDir`, and Maven BOM `platform`/`enforcedPlatform` wrappers. Direct/development evidence is retained; source modules remain project relationships without invented publication coordinates.
- BOM versions apply only within the same configuration or an explicit inheritance chain and carry `gradle_bom_declaration` provenance, rather than a final Gradle selection claim. Conflicting/incomplete management leaves versionless components with diagnostics. Project references use an approximate runtime declaration union, excluding test, compile-only and annotation-processing configurations. Plugin-created inheritance, variants, publication mappings, composite builds, conflict winners, custom catalogs, rich versions and arbitrary/dynamic DSL remain unsupported. Maven metadata expansion is explicitly approximate. Static extraction requires no server Java/Gradle installation and does not read its Gradle user configuration.
- `setup.py` parsing reads only string entries written directly in the `install_requires` list.
- There is currently no parser for `pyproject.toml` (including Poetry/uv configuration), `poetry.lock`, `uv.lock`, or `go.work`.

Set <code>-build off</code> to use these static audit semantics on a server. The default <code>auto</code> can still invoke local Maven; external builds activate profiles in their execution environment. Conservatively merged profile properties, dependency management, and graphs do not represent a locked build for any single target environment. Check report diagnostics to assess whether dependency data from a scan is complete.

## Common options

| Option | Description |
| --- | --- |
| -path PATH | Project directory, manifest, SBOM, or supported remote input |
| -out FILE[,FILE...] | Select output formats by suffix; accepts multiple paths |
| -config FILE | Configuration file; CLI options override matching settings |
| -input-type auto\|project\|sbom | Select the input type |
| -deps-only | Resolve dependencies without vulnerability lookup or SaaS upload |
| -offline | Disable OpenSCA built-in network requests |
| -build auto\|on\|off | Control external build tools; default is auto |
| -cache-dir PATH | Override the dependency metadata cache directory |
| -log FILE | Log file path |
| -token TOKEN, -proj ID | OpenSCA service credentials and project ID |
| -version, -help | Print version or help |

Maven options:

| Option | Description |
| --- | --- |
| -maven-repo PATH | Local Maven repository |
| -maven-settings FILE | User Maven settings file |
| -maven-global-settings FILE | Global Maven settings file |
| -maven-command PATH | Maven executable |
| -profiles IDS | Comma-separated profiles; prefix an ID with ! to disable it |
| -java-version VERSION | JDK version for static profile activation checks |

Configuration files use JSON5 and may contain comments. The repository-root config.json lists all fields. A small example:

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

optional.build accepts off, auto, or on:

- off disables external build tools.
- auto follows ecosystem policy, trying external tools or reusing existing resolution data as appropriate; failures fall back with diagnostics.
- on prefers external build resolution. Failures are reported while preserving available parsed results where possible.

offline and build control OpenSCA built-in networking and external tools independently. To avoid running external tools as well, set both offline: true and build: "off".

## Vulnerability lookup

Configure a vulnerability source under origin in the configuration file. Supported sources include a JSON file, SQLite, MySQL, and the OpenSCA service. The example below uses the repository's demo data. Save it as config.local.json and run:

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

Use -token and the optional -proj option for the hosted service. Adding -deps-only skips vulnerability lookup and SaaS report upload.

## Outputs and status

| Suffix | Content |
| --- | --- |
| .cdx.json, .cdx.xml | CycloneDX SBOM |
| .spdx.json, .spdx | SPDX JSON and tag-value |
| .json, .xml | Native OpenSCA report |
| .html, .csv, .sqlite, .db, .sarif | Presentation, tabular, database, and analysis reports |
| .swid.json, .swid.xml, .dsdx | Other supported SBOM formats |

Native JSON reports contain task status and diagnostics. CycloneDX output also preserves dependency relationships and available parser diagnostics. Use .spdx.json or .spdx for SPDX interchange; .spdx.xml is not a standard SPDX output. When integrating with a vulnerability scanner, check the exit code and diagnostics. Writing an SBOM does not prove that dependency resolution was complete or that the project has no vulnerabilities.

| Exit code | Meaning |
| --- | --- |
| 0 | Scan completed and dependency components were found |
| 1 | Usable components were found, but errors or diagnostics make the result incomplete |
| 2 | Scan failed, errors/diagnostics occurred without usable components, or report writing failed |
| 3 | Scan completed without recognizing dependency components |

When a range declaration or dynamic version cannot be resolved to a concrete version, OpenSCA preserves the available package identity and reports a diagnostic. It does not present that record as an installed concrete version; it cannot be used for matching against advisories for a specific version.

## Go SDK

The module path is github.com/winezer0/opensca/v3. The primary SDK entry point is opensca.RunTask; configuration is passed per task and does not depend on CLI global state:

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

TaskResult.Diagnostics includes task and dependency-node diagnostics. A nonempty list can indicate incomplete coverage even when Error is nil. To separately expand version-range candidates, call opensca.AuditCandidates. It produces independent audit candidates and does not write candidate versions back into the original dependency facts. See the [Go API documentation](https://pkg.go.dev/github.com/winezer0/opensca/v3/opensca).

## Feedback and more information

- [Changelog](CHANGELOG.md)
- [Example configuration](config.json)
- [Issue tracker](https://github.com/winezer0/opensca/issues)
- [License](LICENSE)

When filing an issue, include the version, command, input type, and diagnostics. Remove tokens, repository passwords, and other credentials first.

## Maven audit public fallback

Maven audits latch DNS/dial failures for the current task and probe fresh in the next task. Explicitly enable public audit fallback with `--maven-audit-public-fallback`, JSON `java.audit_public_fallback`, or SDK `java.Config.AuditPublicFallback` (default false). After native routes fail, this separate audit route tries Aliyun public then Maven Central release metadata, independently of build mirrors and without native server credentials. Valid native catalogs, including empty catalogs, suppress fallback. Offline and mutable snapshots do not gain public routes; unresolved private facts remain with coverage diagnostics.
