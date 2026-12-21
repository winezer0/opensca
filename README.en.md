# OpenSCA

**Original project README:** [Chinese README](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/README.md) · [English README](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/.github/README.md)

**Current documentation:** [中文](README.md) · English

This is a modified version of [XmirrorSecurity/OpenSCA-cli](https://github.com/XmirrorSecurity/OpenSCA-cli), maintained at [winezer0/opensca](https://github.com/winezer0/opensca). Its Go module path is `github.com/winezer0/opensca/v3`, and the current release is **v3.1.0**. It extends the original dependency analysis, vulnerability lookup, and reporting capabilities with local and offline resolution, dependency graph and SBOM fixes, and pnpm and NuGet support.

This README describes the current implementation in this repository. **[Added], [Changed], and [Fixed] refer to differences from the imported upstream snapshot.** The original READMEs and [English](docs/README.md) / [Chinese](docs/README-zh-CN.md) manuals remain historical references; use this document for current installation sources, options, and behavior.

## Contents

- [Changes from upstream](#changes-from-upstream)
- [Installation and quick start](#installation-and-quick-start)
- [Supported inputs](#supported-inputs)
- [Usage](#usage)
- [Options and configuration](#options-and-configuration)
- [Output and diagnostics](#output-and-diagnostics)
- [Migration and limitations](#migration-and-limitations)
- [Validation and feedback](#validation-and-feedback)

## Changes from upstream

| Status | Feature | Upstream behavior | Current behavior and usage |
| --- | --- | --- | --- |
| [Added] | Offline mode | No unified offline control | `-offline` disables built-in networking; accepts local input and uses local repositories and caches, independently of build settings |
| [Changed] | Dependency-only mode | Resolution tied to vulnerability lookup | `-deps-only` skips vulnerability lookup and SaaS report upload; exports dependencies without a token. Add `-offline` to disable networking as well |
| [Added] | pnpm | No lockfile parser | Reads `pnpm-lock.yaml` layouts 5, 6, and 9, including workspaces, optional dependencies, and peer contexts, without running pnpm |
| [Added] | NuGet / .NET | No parser for this ecosystem | Reads `packages.config`, C#/F#/VB projects, solutions, and `project.assets.json`; prefers usable assets and can run `dotnet restore` when needed |
| [Changed] | External builds | Three modes | `optional.build` accepts `off` / `auto` / `on`, default `auto`; legacy dynamic keys and boolean modes are removed |
| [Added] | Local Maven configuration | No local repository selection | Adds `-maven-repo`, `-maven-settings`, `-maven-command`, `-profiles`, and `-java-version`; caches can use `-cache-dir` |
| [Fixed] | Static Maven parsing | Gaps in parent POM, local resolution, and profile activation | Improves local repository resolution, parent paths and versions, and profile conditions; reports incomplete resolution. See limitations below |
| [Fixed] | npm lockfiles | Standalone lockfiles could produce no dependencies; nested graphs could lose edges | Supports standalone `package-lock.json` v1/v2/v3, nested versions, workspaces, and development/runtime relationships |
| [Fixed] | Go module selection and classification | Historical `go.sum` versions mixed into current dependencies, vendor manifests scanned again, and indirectness was lost | Static resolution prefers `vendor/modules.txt`, then `go.mod`, with `go.sum` only as fallback; parses `// indirect` and preserves classification through `replace`, while fixing single-line statements and `+incompatible` versions |
| [Fixed] | CycloneDX | Anonymous containers confused with real modules; module identities lost | Real modules retain PURLs and dependency edges; `opensca:project` marks project modules and `opensca:direct` preserves known directness. Anonymous containers are omitted. |
| [Fixed] | SPDX / PURL | Invalid document fields, references, dependency relationships, or package identities | Repairs SPDX JSON and tag-value documents, exports `DEPENDS_ON` relationships, and centralizes PURL generation; diagnoses unknown ecosystems and unresolved versions |
| [Changed] | SBOM input | Directory scans could count existing SBOMs again | Directory scans exclude SBOMs by default; individual files can be detected automatically or imported explicitly with `-input-type sbom` |
| [Added] | Completeness diagnostics | Fallbacks, skips, and unresolved dependencies were less visible | Reports diagnostics and distinguishes success, failure, and incomplete results; an exported SBOM does not establish completeness or absence of vulnerabilities |

See [SBOM / OSV compatibility notes and tests (Chinese)](OSV兼容输出与测试说明.md). For OSV integration, OpenSCA resolves dependencies and exports SBOMs; users run `osv-scanner` separately. OpenSCA does not manage OSV databases or merge OSV findings.

## Installation and quick start

Check [this repository's Releases](https://github.com/winezer0/opensca/releases) for a suitable platform build, or build from source. Building requires **Go 1.25 or newer**, as specified in [go.mod](go.mod).

```sh
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca .
./opensca -version
./opensca -path ./example -offline -deps-only -out bom.cdx.json,report.json
```

Windows PowerShell:

```powershell
git clone https://github.com/winezer0/opensca.git
cd opensca
go build -o opensca.exe .
.\opensca.exe -version
.\opensca.exe -path .\example -offline -deps-only -out bom.cdx.json,report.json
```

Examples below use `./opensca`; use `.\opensca.exe` on Windows. Dependency-only exports need no cloud token. Go module downloads during builds, online dependency resolution, and external vulnerability scanning have separate network requirements.

## Supported inputs

`-path` accepts a directory, a single manifest, or an SBOM. Existing archive scanning remains available.

| Ecosystem / type | Main inputs | Notes for this version |
| --- | --- | --- |
| Java / Maven | `pom.xml` | [Changed] Local repositories, profiles, and dynamic Maven controls |
| Groovy / Gradle | Gradle projects | `auto` / `on` permit external tools; `off` uses static parsing |
| JavaScript / npm, Yarn | `package.json`, `package-lock.json`, `yarn.lock` | [Fixed] Standalone npm lockfiles and dependency graphs |
| JavaScript / pnpm | `pnpm-lock.yaml` | [Added] Layouts 5 / 6 / 9; directories handled by pnpm do not produce duplicate npm / Yarn graphs |
| .NET / NuGet | `packages.config`, `*.csproj`, `*.fsproj`, `*.vbproj`, `*.sln`, `project.assets.json` | [Added] PackageReference, version properties, central package management, and multi-target assets |
| Go | `vendor/modules.txt`, `go.mod`, `go.sum`, `Gopkg.lock` / `Gopkg.toml` | [Fixed] Module set selection and version parsing |
| Python, PHP, Ruby, Rust, Erlang | Their supported manifests / lockfiles | Inherited capabilities; see [upstream detection coverage](https://github.com/XmirrorSecurity/OpenSCA-cli/blob/master/.github/README.md#detection-ability) |
| SBOM | CycloneDX, SPDX, and other inherited formats | [Changed] Excluded from directory scans by default; explicit input is detected by format |

## Usage

### 1. Export dependencies and SBOMs [Added]

```sh
./opensca -path ./project -offline -deps-only -out bom.cdx.json,report.json
```

`bom.cdx.json` is CycloneDX; `report.json` is an OpenSCA native report containing task details and diagnostics. **The filename suffix selects the format: a plain `.json` file is not CycloneDX.** Omit `-offline` to allow network access during resolution while still skipping vulnerability lookup.

### 2. Local Maven resolution and profiles [Added / Changed]

```sh
./opensca -path ./java-project -offline -deps-only -maven-repo /data/m2/repository -maven-settings /data/m2/settings.xml -profiles 'prod,!test' -java-version 17 -out java.cdx.json,java-report.json
```

Local repository precedence: `-maven-repo` / `java.local_repository` → `MAVEN_REPO_LOCAL` → merged settings `localRepository` → `~/.m2/repository`. Global settings come from Maven's installation `conf/settings.xml`; user settings default to `~/.m2/settings.xml` and dominate the global layer. `-maven-settings` / `java.settings` replace the user file; `-maven-global-settings` / `java.global_settings` replace the global file. Invalid explicit files fail clearly instead of silently using a default file.

Maven audits latch DNS/dial failures for the current task and probe fresh in the next task. Explicitly enable public audit fallback with `--maven-audit-public-fallback`, JSON `java.audit_public_fallback`, or SDK `java.Config.AuditPublicFallback` (default false). After native routes fail, this separate audit route tries Aliyun public then Maven Central release metadata, independently of build mirrors and without native server credentials. Valid native catalogs, including empty catalogs, suppress fallback. Offline and mutable snapshots do not gain public routes; unresolved private facts remain with coverage diagnostics.

To attempt dynamic Maven resolution, use `--build auto` or `--build on`. Select a custom executable with `-maven-command /path/to/mvn`. `-offline` only restricts built-in requests; external Maven uses its own network configuration. See [limitations](#migration-and-limitations) for dynamic profile behavior.

### 3. npm and pnpm lockfiles [Added / Fixed]

```sh
./opensca -path ./web/package-lock.json -offline -deps-only -out npm.cdx.json
./opensca -path ./web/pnpm-lock.yaml -offline -deps-only -out pnpm.cdx.json
```

Lockfiles work as standalone input. Directory scans can also use `package.json` for project metadata. pnpm links resolve to workspace project nodes, and peer contexts determine the corresponding dependency relationships.

### 4. NuGet / .NET [Added]

```sh
# Generate assets with the .NET SDK; this may access the network and update obj
dotnet restore ./dotnet-project/App.csproj
./opensca -path ./dotnet-project -offline -deps-only -out nuget.cdx.json,nuget-report.json

# A traditional packages.config can be read independently without dotnet
./opensca -path ./dotnet-project/packages.config -offline -deps-only -out packages.cdx.json
```

Project scans prefer usable `project.assets.json`. When assets are missing, stale, or invalid, explicit `auto` / `on` modes attempt `dotnet restore`, independently of the built-in network policy. Failure or disabled restore falls back to a static PackageReference inventory with an incomplete-resolution diagnostic. A static inventory does not replace a restored transitive graph; `packages.config` itself is a flat package inventory.

### 5. OSV integration [Changed]

```sh
./opensca -path ./project -offline -deps-only -out bom.cdx.json,report.json
# Inspect OpenSCA's exit code and diagnostics, then use an installed OSV-Scanner 2.x
osv-scanner scan source --lockfile bom.cdx.json --format json --output-file osv-result.json
```

No bridge or format conversion is required. The OSV command above can access the network. For a fully offline workflow, prepare OSV-Scanner's local databases and configure its offline options separately. OpenSCA's `-offline` controls OpenSCA only; vulnerability counts in a `-deps-only` report are not OSV findings.

### 6. Import an existing SBOM [Changed]

```sh
./opensca -path ./existing.cdx.json -input-type sbom -offline -deps-only -out imported.cdx.json,imported-report.json
```

In `auto` mode, an individual SBOM file can be detected automatically. Use `-input-type sbom` to scan SBOMs within a directory, or `-input-type project` to restrict input to project manifests.

### 7. Use inherited vulnerability lookup

```sh
# Configure a local vulnerability source under origin in config.local.json first
./opensca -path ./project -config config.local.json -out report.json,report.html

# Existing cloud service; obtain a token for a usable service separately
./opensca -path ./project -token YOUR_TOKEN -out report.json,report.html
```

For a local JSON vulnerability source, save this as `config.local.json`:

```json
{
  "origin": {"json": "./db-demo.json"}
}
```

JSON / MySQL / SQLite vulnerability sources and cloud configuration remain available; see [config.json](config.json) and [db-demo.json](db-demo.json). Omit `-deps-only` when querying vulnerabilities. `-offline` can be combined with a local vulnerability source and disables cloud access.

## Options and configuration

| Option | Status | Purpose |
| --- | --- | --- |
| `-path PATH` | Inherited | Input directory, manifest, or SBOM |
| `-out FILE[,FILE...]` | Inherited | One or more reports, selected by suffix |
| `-config FILE` | Inherited | Load configuration; explicitly supplied CLI values take precedence |
| `-offline` | [Added] | Disable built-in networking; local input only; external tool networking is separate |
| `--build off\|auto\|on` | [Changed] | External tool policy, default `auto`, independent of networking |
| `-deps-only` | [Changed] | Skip vulnerability lookup and SaaS upload |
| `-input-type auto\|project\|sbom` | [Added] | Automatic detection by default; directory scans exclude SBOMs |
| `-maven-repo PATH` | [Added] | Maven local repository |
| `-maven-settings FILE` | [Added] | Maven settings read by static resolution |
| `-maven-command PATH` | [Added] | Maven executable for dynamic resolution |
| `-profiles IDS` | [Added] | Comma-separated Maven profiles; `!id` disables a profile; quote the value |
| `-java-version VERSION` | [Added] | JDK version for static profile activation |
| `-cache-dir PATH` | [Added] | Metadata cache; overrides `OPENSCA_CACHE_DIR`, otherwise uses a user cache directory |
| `-token TOKEN` / `-proj ID` | Inherited | Cloud token and project ID |
| `-log FILE` / `-version` / `-help` | Inherited | Log path, version, and full option list |

Set `origin` and `optional` settings in a **configuration file**; `--build` can override the build mode. The current CLI does not provide `-origin.*` or `-optional.*` options. Dependency-only mode uses `-deps-only` or the `deps_only` config key. The former `-dependencies-only` and `dependencies_only` names are no longer accepted. Save this example as `config.offline.json` and use `-config config.offline.json`:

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

The default is `auto`: Maven prefers external resolution; NuGet reuses valid assets and Python reuses lockfiles before external resolution. `on` prefers external tools and explicitly reports unmet build requirements on failure while retaining available data. `off` forbids external tools. `--offline` blocks only built-in requests, not external-tool networking.

## Output and diagnostics

| Suffix | Format / purpose | Notes |
| --- | --- | --- |
| `.cdx.json` / `.cdx.xml` | CycloneDX SBOM | [Fixed] Standard components and dependency graph; `.cdx.json` is recommended for OSV |
| `.spdx.json` / `.spdx` | SPDX JSON / tag-value | [Fixed] Document metadata, package references, PURLs, and relationships |
| `.json` / `.xml` | OpenSCA native report | In JSON, inspect `task_info.error` and `task_info.diagnostics` |
| `.html` / `.csv` / `.sqlite` / `.db` / `.sarif` | Existing presentation, database, and integration reports | Inherited support |
| `.swid.json` / `.swid.xml` / `.dsdx`, etc. | Other inherited outputs | See [save.go](cmd/format/save.go); `.spdx.xml` is not a standard SPDX output suitable for OSV |

[Added] CycloneDX exports diagnostics as `opensca:diagnostic` properties and task errors as `opensca:error`. Also retain a native JSON report to inspect damaged input, unresolved versions, dynamic fallbacks, and missing metadata.

| Exit code | Meaning | Recommended action |
| --- | --- | --- |
| `0` | Completed without resolution diagnostics and wrote a complete inventory with dependency components | Check the selected mode to determine whether vulnerability lookup ran |
| `1` | Resolution diagnostics with usable dependency components; this is a partial result | Inspect diagnostics and supply missing metadata; do not treat the partial inventory as complete |
| `2` | Scan failure or diagnostics without usable dependency components; report-write failures also use this code | Inspect errors, diagnostics, and logs; do not treat missing usable inventory as an empty result |
| `3` | Completed normally with no recognized dependencies; a valid empty inventory was still written | An empty inventory means no dependencies were recognized; it does not mean “no vulnerabilities” |

Starting in `v3.1.6`, exit codes are not based on vulnerability counts. Versions through `v3.1.5` may use `3` for resolution diagnostics; when supporting those versions, classify it using both usable dependency components and diagnostic properties in the report. Diagnostic and write-error coverage follows the current implementation; inherited output formats do not all have equivalent completeness validation.

## Migration and limitations

- **Update installation sources.** Upstream install scripts, Homebrew, Docker images, and IDE plugins do not establish that this fork's changes are included. Use this repository or its builds for this version.
- **Update automation.** Check exit codes and diagnostics even when an SBOM was written. Current versions use `1` for partial results with usable dependencies, `2` for failures or missing usable inventory, and `3` for successful scans with no recognized dependencies. Older versions may use `3` for diagnostics; inspect both report inventory and diagnostic properties when supporting them. Directory scans now exclude existing SBOMs, and Go no longer merges every historical `go.sum` entry, so component counts can decrease.
- **Prepare offline metadata.** Offline mode cannot populate repositories or caches. Missing Maven parent POMs / BOMs or unusable NuGet assets may yield incomplete results. Scanning a submodule without its parent in the scanned set or an available repository remains limited.
- **Distinguish static and dynamic Maven settings.** Static unknown conditions conservatively include profiles with diagnostics; explicit disables and known false conditions win. Inactive profile modules are excluded while shared modules and independent projects remain. Build mode forwards explicit profile requests, settings, local repository and properties; Maven evaluates implicit activation. `java.jdk` describes static activation and does not select the build JVM.
- **Static NuGet parsing is not full MSBuild evaluation.** Use valid assets for complex conditions, imports, version ranges, and transitive dependencies. Automatic restore can access the network and update build artifacts.
- **Use validated interchange formats.** Prefer `.cdx.json` for OSV; SPDX JSON / tag-value scenarios are also covered in the compatibility tests. Components without valid PURLs carry a warning that matching may be incomplete.

## Validation and feedback

The remediation branch passes task-local scan configuration through
`opensca.TaskArg.Config` (`opensca/settings.Config`). CLI and SDK share resource
assembly: `optional.build=off` disables builds while allowing metadata downloads;
`offline=true` disables only built-in network requests without changing build mode.
Defaults allow networking and select build auto. External tools use their own network settings. TLS verification is
enabled by default; explicit TLS opt-out uses `common.ExecutionOptions.TLSVerify`
as a `*bool`. Empty repository lists use the same parser-owned defaults. A failed
proxy never enables direct fallback.

Each repository shares a 30-second budget across requests, body reads and retry
waits. TLS/connection timeouts, interrupted connections and HTTP
408/429/502/503/504 permit at most one extra application attempt, after at least
250 ms or a longer Retry-After. A wait beyond the remaining budget skips the
retry. Authentication, certificate, 404 and content errors are not retried.
Failure permits only configured repository fallback; cancellation stops further
attempts and waits. Published-version audit directory requests retain their
10-second deadline. Caller-owned clients and TLS verification are unchanged.
Debug logs report connection acquisition, DNS, TCP, TLS, first byte, read and
total timings, plus retry count and wait. Timings can overlap and reused
connections can have zero timings; they must not be added together. Endpoint
logs omit user info, query and fragment, credentials and response content.
These deadlines do not cap source archive downloads.

`TaskResult.Diagnostics` contains sorted, unique task and graph-node issues.
Nonempty diagnostics indicate potentially incomplete coverage even when `Error`
is nil. CLI and embedded callers consume this field directly. Node `Issues`
remain available as evidence and must not be aggregated a second time.

Maven SNAPSHOT resolution tries the plain POM, then the same repository's metadata
and unclassified POM entry before falling back to another repository. Timestamped
filenames stay in the base `*-SNAPSHOT` directory. Legacy timestamp/buildNumber
metadata and explicitly pinned timestamps are supported. Global lastUpdated does
not filter POM entries. The local Maven repository remains first priority. After a
local miss, online mutable SNAPSHOT reads refresh remotely; failed refreshes retain
but do not return the old cache. Offline reads may reuse valid cached POMs. Release
and pinned timestamp caches remain reusable. Only complete, parsed POMs matching
the requested coordinates update the cache.

The existing `java.DownloadPomFromRepo` API now returns a boolean indicating that
the consumer accepted a POM. Consumers must reject invalid content; callers check
success and task cancellation before publishing results. The downloader owns the
response body; consumers may read it only during the callback.

Private POMs are supported through the local Maven repository or HTTP(S), including
parents, imported BOMs, transitive dependencies and SNAPSHOTs. Configure repository
URL and BasicAuth through task `repo.maven` entries (`id`, `url`, `username`, `password`),
identically for CLI/SDK. POM repositories follow the dependency path; task repositories
retain priority while respecting mirrors. Settings support user/global ID-based merging,
active profiles/properties, mirrors, servers, proxies and nonProxyHosts. Authentication
uses the final mirrored repository ID and cannot follow cross-origin redirects.
Raw credentials never become POM/cache metadata; remote caches are partitioned by
repository and authentication context. Release/snapshot enabled policies are retained.
Offline mode only uses local repositories and cache.

Maven networking precedence is an explicit caller client/proxy, then settings proxy,
then environment routing. Empty settings proxies preserve routing; failed proxies do
not fall back to direct connections. Encrypted server credentials disable the affected
repository with a diagnostic; encrypted proxy credentials fail clearly. Settings support
user.home/environment interpolation and reject unresolved expressions. Maven 4 project
settings, credential decryption, key authentication, non-HTTP(S) repositories, plugin
repositories and complete update/checksum policy emulation remain outside this scope.

Static Maven parsing separates module-wide nearest/first version mediation from
dependency edges. Equal exclusion/effective-scope/development/repository contexts share expansion;
different contexts remain independent. Cyclic edges are rejected with diagnostics.
Root declarations, including optional/provided, remain audit facts. Transitive
optional/provided/test/system/import declarations are excluded; compile/runtime
children inherit their parent path scope. Root system dependencies remain visible
without remote POM expansion. Only test paths are development dependencies;
provided is not a development marker. Standard Maven type/classifier defaults
apply, with explicit classifiers taking precedence. Inheritance and management
merge individual fields, distinguishing omitted optional from explicit false. CLI JSON keeps its tree
shape: shared descendants expand on their first occurrence and later occurrences
retain component references. CycloneDX/SPDX preserve component edges without duplicate
packages; component counts and indirect vulnerability reachability use identity rather
than display occurrences. Automatic JDK probing runs at most once per task and is never
cached across tasks. Explicit java.jdk takes precedence. Module-wide hard ranges are
intersected and the highest matching published version is selected; a hard pin can
select directly. Version changes rebuild the graph and discard abandoned descendants
and constraints. Conflict, missing catalogs or nonconvergence preserve an unversioned
qualified component and diagnostics; audit endpoint expansion does not invent a
replacement graph. Parent/imported-BOM range references reuse the native selector
and repository policy. A matching relative parent satisfying its range takes
precedence; missing models produce diagnostics. A child of a ranged parent must
declare an independent version; otherwise its version stays unknown with a model
diagnostic rather than borrowing the selected parent's version.

Reactor module paths support bounded recursive property interpolation using actual
parent inheritance, active Profile properties and explicit user overrides. Inactive
Profile properties identify module ownership without enabling those modules.
Unresolved/cyclic paths retain independently discovered projects with diagnostics.
JDK prefixes, negation, numeric ranges and unions are supported; unknown expressions
conservatively enable the Profile, while explicit disables remain authoritative.
Missing management BOMs can change selected versions even when concrete POMs are
available. Check partial diagnostics; an explicit independent backup may improve
availability but does not guarantee complete coverage during remote throttling or
timeouts.

Versionless inventory identities retain type/classifier and verified edges, with a
coverage diagnostic; version matching still requires a concrete version. CycloneDX/SPDX
imports and exports share this identity contract. API changes: Pom.Repositories/Mirrors
use []java.Repository; SpdxDocument.AddPackage accepts an ID and model.DepGraph.

This directly changes the existing API without compatibility adapters:
`TaskArg.CacheDir` moves to `TaskArg.Config.CacheDir`; global repository registration
and `SetOffline` are removed. POM readers and `cache.Path` take a context. Custom
origin registration returns a task context and callbacks receive that context.
Standalone parser callers assemble their context with `settings.Assemble` and
release resources after all workers finish; `RunTask` does this automatically.
Custom callbacks remain responsible for observing cancellation and network policy.
The CLI accepts `--build off` to prohibit external builds while allowing metadata
networking. This flag is reapplied after loading the configuration and overrides
`optional.build`; `auto` and `on` are also accepted, and invalid values stop the
CLI. Omitting the flag uses the file configuration; if that also omits the mode,
builds default to auto, as in the SDK. This changes previous behavior: `-offline`
no longer disables explicitly enabled builds. Use `-offline --build off` to disable both.
Invalid configuration aborts the CLI instead of retaining partial configuration.
Report/UI/audit options remain CLI responsibilities; Maven dynamic-argument limits
above still apply.

Focused dependency and format tests:

```sh
go test ./cmd/config ./cmd/format ./opensca/model ./opensca/sca/java ./opensca/sca/javascript ./opensca/sca/golang ./opensca/sca/nuget
go test . -run '^(TestOSVCompatibility|TestPackageLockSBOMOSV)$' -count=1
```

Without `OSV_SCANNER`, the second command skips external consumer checks while still testing local dependency and output assertions. See the [compatibility notes (Chinese)](OSV兼容输出与测试说明.md) and [NuGet restore test](nuget_restore_test.go) for external OSV checks and live NuGet restore validation.

Report issues in [this repository](https://github.com/winezer0/opensca/issues), including the version, command, input manifest, and diagnostics, after removing credentials. We acknowledge the upstream project and its contributors. This project retains the [Apache-2.0](LICENSE) license.

### CycloneDX v3.1.9 contract

Anonymous scan containers are omitted. Real project modules retain PURLs and carry `opensca:project=true`. A named root project occupies `metadata.component`; other modules occupy `components`, preserving module and dependency edges. Application type alone does not imply project ownership. Known directness and version evidence use `opensca:direct`, `opensca:declared-version`, and `opensca:version-source`. The `-include-project` / `include_project` option and `tanspec:*` output are removed. Consumers decide audit scope from explicit roles, without destroying identities. This export contract change has no legacy compatibility layer.

Build controls are now `--build` / `optional.build` / `ExecutionOptions.Build`. Engine CLI/SDK default to `auto`; TanSpec explicitly selects `off`. Unmet `on` requirements are reported through existing Diagnostics without discarding parsed data. No legacy flag alias is provided.
