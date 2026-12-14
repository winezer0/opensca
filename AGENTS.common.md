# General Development Guidelines

This file defines development requirements that can be reused across projects. The root project and every independently openable subproject must explicitly reference this file in their own `AGENTS.md`; subprojects record only their differences and specific requirements. Project architecture, data contracts, fixed paths, and project-specific commands are maintained by the project-specific guidelines, whose single entry point is [`AGENTS.md`](AGENTS.en.md).

## I. General Principles

1. Before implementing, clarify the problem, the expected behavior, the input boundaries, and the acceptance conditions. When fixing a defect, locate the root cause along the entry point, business rules, storage, and downstream callers, and assess the impact on the normal flow, the error flow, and existing data.
2. While implementing a guideline or proposal, keep maintaining `implementation-notes.md`, recording the decisions that the guidelines did not specify but had to be made, what was changed, and the trade-offs.
3. Before writing code, clarify the responsibility, ownership, and dependency direction of any new file. Prefer delivering within existing modules; introduce a new directory only when a stable boundary exists.

## II. Files and Documents

1. Each hand-written code file should preferably stay under 500 lines; when it exceeds that, review its responsibilities first and split it if necessary. Generated code files (proto, ORM, mocks, etc.) are not subject to the line limit. Document files are not limited.
2. The number of hand-written non-test source files in a single package is an early-warning indicator: as the file count approaches 20, the review must assess whether the package has a single responsibility and a reasonable boundary. There is no hard limit; if responsibilities are genuinely cohesive, exceeding it is allowed; if responsibilities are mixed, split the package.
3. Module partitioning principle: partition packages by **domain or capability responsibility**, not by file count. First avoid packages that mix unrelated responsibilities, then avoid over-splitting that produces a proliferation of small packages and complicated dependencies. A package should expose as few interfaces as possible externally and should avoid exporting its internal detail types.
4. Use lowercase names with underscores for Go file names, `xxx_test.go` for test files, and camel case for functions.
5. Where a project defines no formatting rules, imports may be grouped in the order of standard library, third-party libraries, and project-internal libraries.
6. README files use the language agreed in the project. Chinese teams may default to Chinese.
7. For projects that use status prefixes on proposal file names: once a TODO proposal has been implemented and its closure confirmed, prefix the file name with `[Implemented]` (or the repository's existing localized marker, if it already uses one) and update references in the repository accordingly. A document that is not fully implemented must not use that prefix in advance.

## III. Package Structure

1. Partition packages by business capability and responsibility; keep closely related behavior and data in the same package. Do not mechanically split packages by technical type such as `model`, `service`, `helper`, or `util`.
2. Implement simple functionality directly in a single package; do not pre-create layered directories such as `domain/application/adapter`. Split into subpackages only when a stable business boundary, an independent lifecycle, a need to isolate external dependencies, a size overrun, or a risk of circular dependencies exists.
3. Package dependencies must be unidirectional, and circular dependencies are prohibited. Business rules must not depend on concrete external implementations; define interfaces in the consuming package, place external implementations in a separate package or `internal`, and have the entry point or composition root perform the assembly.
4. The root package serves as the external entry point and the composition point; it holds only lightweight orchestration and stable DTOs. Complex business rules, storage details, and protocol parsing belong in the packages responsible for them.
5. When the file-count warning is reached or the recommended line count is exceeded, review responsibilities first; if a split is truly needed, split by business sub-capability. Do not hide mixed responsibilities by adding `xxx_helper.go` or `xxx_util.go`.
6. Before adding a business package, refactoring across packages, or integrating an external dependency, state the package responsibility, the public API, and the dependency direction. Record important package-boundary decisions in `implementation-notes.md`.

## IV. Code Guidelines

1. Use structured, functional, and loosely coupled programming approaches to keep code clear and maintainable.
2. Nesting of `if`, `for`, and `switch` must not exceed 3 levels; split complex logic into single-responsibility functions.
3. A function must not take more than 5 parameters; use a struct to encapsulate more parameters. Do not abuse global variables; pass data through parameters.
4. Use structs to aggregate data and interfaces to define behavior. Do not ignore any error.
5. Logging, error diagnostics, and developer command-line output follow project convention. Product UI, user content, and localized copy follow the product's language requirements.
6. New or modified production logic must never scatter hard-coded strings. Protocol enums, states, error codes, syntax node names, evidence reference formats, prompts, and error messages must be defined as semantically meaningful string constants. Reuse existing contract constants; values of cross-layer protocols are defined centrally by the contract package that owns them, and layers must not redeclare constants with the same value. This requirement targets semantic values in production logic, not syntactic fragments without independent business meaning, such as empty strings or formatting placeholders; do not create meaningless constants merely to eliminate literals.
7. Source or protocol positions must specify the line and column base, the column unit, and the semantics of interval endpoints explicitly. Protocol coordinates may be converted only at the adapter boundary, and must use the source snapshot corresponding to that coordinate. Unknown or invalid positions must not be silently clamped to valid coordinates.
8. For operations that may fail, be retried, or run concurrently, specify when state is written, how resources are cleaned up, and under what conditions retries occur. Verify the results of partial failures, duplicate requests, and re-reads after recovery.

## V. Comment Guidelines

1. Comment language follows project convention. When modifying existing comments, preserve their valid information and unify the wording within the task scope.
2. Public API documentation should state the purpose, parameter and return constraints, errors, and resource ownership. Exported declarations in Go projects follow GoDoc convention and begin with the declared name.
3. Add concise comments to critical logic; redundant or meaningless comments are prohibited.
4. When modifying code, preserve the valid information expressed by existing comments.

## VI. Testing and Acceptance

1. Every code module must have accompanying unit tests.
2. Data for isolated unit tests uses hard-coded constants and does not read external files; complete, reusable, or cross-file tests manage fixtures per the project-specific guidelines and must not be maintained redundantly.
3. Assertions cover business outcomes. For stable text contracts, prefer comparing the full string. For structured output, check the key fields, their order, and the state. Where persistence is involved, re-read through the actual entry point and verify.
4. The coverage definition, threshold, and aggregation scope are determined by the project-specific guidelines. For example, a Go project may use package-level statement coverage with an 80% threshold. Cover normal scenarios, boundary values, error branches, and all public functions. Acceptance reports state the package scope, the test command, and the coverage; do not claim compliance without measurement, report insufficient legacy coverage truthfully, and do not lower the threshold or expand into unrequested full-suite testing.
5. Go projects use table-driven tests and `t.Run()` to organize clearly named subtests.
6. Acceptance of a new feature must check the relevant package tests, package dependency direction, circular dependencies, and size warnings.
7. By default run the targeted tests related to the change; run the full suite and race tests when the user requests them. Fast mode, external-environment dependencies, and skipped scopes follow the project-specific guidelines, and the report must state the actual verification scope.

## VII. Unified Configuration Architecture Guidelines

This section applies only to projects that use a root-level `config` package for unified configuration loading and dependency assembly; projects without that architecture are not required to adopt it.

1. Adopt the "Config Facade + Composition Root" pattern: the root-level `config` package is the only configuration entry point that external entry points such as CLI, WebUI, and SDK may depend on.
2. The `config` package is responsible only for loading and parsing configuration files, merging defaults, validating cross-domain configuration, and assembling dependencies at application startup.
3. Each business domain package defines and owns its own configuration structs; the `config` package only aggregates and reuses domain configuration types and must not copy existing fields or define duplicate domain configuration structs.
4. The `config` package may define structures that belong solely to the configuration-loading layer, including the configuration root struct, file paths, environment-variable overrides, and loading options.
5. Package dependencies must remain unidirectional: external entry point -> `config` -> domain packages -> infrastructure. Domain and infrastructure packages must not import `config` in reverse, and circular dependencies are prohibited.
6. Do not expose implementation details such as runtime objects, interface instances, connections, or callback functions directly as file configuration; use lightweight DTO configuration and convert it into runtime configuration in the assembly layer.
7. All public configuration types, loading functions, and validation functions must have accompanying unit tests covering defaults, valid configuration, invalid configuration, cross-module validation, and environment-variable overrides.
8. Configuration models belong to business domains first; only genuinely cross-domain fields may be placed in the `config` root struct.

## VIII. Checking for Duplicate Implementations First

1. Before adding a feature, interface, configuration field, data structure, or test fixture, search the repository for existing symbols, call paths, and equivalent behavior to confirm whether a reusable implementation already exists.
2. The search must at least cover the current package, the same business domain, and cross-module shared packages. Do not copy existing business rules, validation, normalization, deduplication, traversal, serialization, or DTO mapping logic merely because the callers differ.
3. Establish a single authoritative implementation for each capability: business rules belong to the business package, cross-domain foundational capabilities belong to shared packages, and entry points and adapters are responsible only for parameter conversion, dependency assembly, and result mapping.
4. When duplicate implementations are found, prefer reuse or extraction into a shared implementation. Keep a separate implementation only when semantics, lifecycle, or dependency boundaries genuinely differ, and explain the difference in the code or in `implementation-notes.md`.
5. Do not copy implementations through vague files such as `helper`, `util`, or `common`. Shared functions must have a clear responsibility, a stable API, and corresponding tests.
6. After a modification, search again for the old entry points, duplicate branches, and duplicate fields to confirm that no second implementation has been added. During acceptance, also check whether callers have migrated and whether tests cover the unified entry point.
7. Distinguish "behavioral duplication" from "checking duplication": local parameter validation, precondition checks, permission boundaries, and defensive checks may remain at each entry point to preserve error context and clear boundaries. Do not introduce a shared abstraction merely to eliminate a few similar lines of checking code.
8. Checking code must be unified only when it contains the same business rules, state transitions, or data processing. Simple `nil`, empty-value, range, and dependency-existence checks are not considered duplicate business implementations. If extracting a shared checking function genuinely unifies the rules without losing context, record its scope of application and provide tests.

## IX. Principles for Evolving API Interfaces

1. Unify configuration and avoid interface bloat: when adding optional configuration to an existing capability, prefer extending the existing configuration struct over adding parallel interfaces such as `WithOptions`, `V2`, or `Ex`.
2. Separate entry points by responsibility: keep a separate entry point only when the purpose, return contract, or resource ownership genuinely differs. Do not add an interface merely because the parameters differ, and do not mix different responsibilities just to reduce the number of functions.
3. Share internal implementations: public entry points reuse a single core implementation. Do not copy execution logic or maintain two lifecycles.
4. Do not accumulate interfaces for compatibility: for projects still in development and not explicitly required to preserve compatibility, modify the original interface directly, migrate all callers, and delete the old interface and its adapter layer. Breaking changes must be stated explicitly.
5. Keep a single source of truth for configuration: define each configuration item once and avoid expressing it repeatedly across parameters or configuration structs; keep defaults, validation, and platform limits consistent.
6. Changes must be fully closed out: update callers, tests, examples, documentation, and implementation notes in sync, search for and remove old entry points and duplicate implementations, and run the targeted tests and the static checks required by the project.

## X. UI Control Style Consistency

This section supplements the reuse requirements in Section VIII and the verification requirements in "Testing and Acceptance", and applies to adding or modifying UI as well as to writing UI development prompts or implementation plans.

1. Before adding or modifying UI, inspect the existing shared components, design tokens, global styles, component styles, and page styles; map out the sources of each control's styles, the override order, and the affected pages, and prefer reusing existing implementations.
2. Controls of the same kind must reuse shared components and semantically meaningful tokens, and unify height, font family, font size, font weight, line height, and spacing. Visual variants such as color must not implicitly change size or typography; only explicitly defined size variants such as standard, compact, and icon may change those properties.
3. Pages must not redefine the size and typography of shared controls, and must not conceal style inconsistencies through broad selectors, cascading overrides, or `!important`. When conflicting legacy rules are found, prefer converging on a single authoritative source; before refactoring across pages, state the scope and impact.
4. A UI development prompt or implementation plan must specify the components and tokens to reuse, the size and typography specifications of controls, the variants and disabled/focus states, the responsive requirements, the style-override chain to check, and the method for verifying consistency among similar controls. Before coding, list the conflicting rules found and the authoritative source to be retained.
5. After modification, check the actual computed styles of controls of the same kind on the affected pages, verifying at least height, font family, font size, line height, padding, and disabled states, and cover the relevant responsive layouts. For pure style changes, run the closest available verification, such as a frontend build or a browser style check; report the pages, controls, states, responsive scope, and verification method actually checked. A successful build must not be treated as equivalent to consistent computed styles.
6. When a project has no shared components or design tokens yet, establish a unified shared-control entry point and semantic style variables within the existing frontend directory and technology stack, as the single authoritative source for size, typography, and variants. Converge control by control for the scope of this change; do not create a separate set inside each page. Record the specific paths and scope of application in the implementation plan or in the corresponding module's `implementation-notes.md`.
