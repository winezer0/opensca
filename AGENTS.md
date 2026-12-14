# Project Collaboration Guidelines

This file is the entry point for repository collaboration. For general engineering requirements, see [AGENTS.common.md](AGENTS.common.en.md). A project may add, in this file, the paths to its project-specific guidelines on architecture, data contracts, build and testing, deployment, and so on. An `AGENTS.md` in a subdirectory only supplements its scope of applicability and local differences.

## Task Startup

1. After starting a task, restoring context, or switching worktrees, re-check the root guidelines and the project-specific guidelines the task involves. When entering a subdirectory, read the `AGENTS.md` files applicable along the path.
2. Clarify the goal, the deliverable form, the acceptance criteria, and the scope of impact. For ambiguities that affect external contracts, compatibility, or delivery scope, list the viable options together with a recommended option and the rationale, and implement only after confirmation.
3. Before making changes, confirm the repository, branch, worktree, current commit, and uncommitted diffs. Preserve existing changes and keep modifications within the task scope. Read and write documents in UTF-8; if garbled text appears, determine the original encoding first.
4. Maintain each rule in a single guideline and have other documents reference that location. Module rules take effect within their declared scope; if requirements cannot be satisfied at the same time, confirm before proceeding.

## Search and Changes

1. If the repository already has a CodeGraph index, prefer CodeGraph for symbols, call paths, and source code. Supplement it with text search where the index does not cover the code. Use the command proxy per project convention; in projects that use RTK, run unwrapped commands or inspect raw output through `rtk proxy`.
2. Before changing anything, trace the feature entry points, data flow, module dependencies, persistence, and downstream callers. Look for reusable implementations, contracts, and test data first, then decide where to change and how to verify.
3. When a change touches more than 10 code files, isolate the implementation per project convention. If you are already in a separate worktree, you may use it directly. When a branch and worktree must be created, first confirm the baseline and the ownership of uncommitted changes; after acceptance, the user confirms the merge and cleanup.

## Investigating Recurring Issues

1. Check the current version and the history, read the related proposals, implementation notes, and acceptance results, and confirm whether the fix has been merged, whether it exists only on a branch, and which verification it passed.
2. Collect the original input, the actual contracts, the error records, and the final persisted results. Check rotated log segments and protect credentials and raw artifacts. Replay through a copy or a read-only entry point when necessary.
3. Distinguish intermediate failures, corrective retries, the final execution state, and the persisted results. Check independent units of work and their aggregate status. Before changing a statistic's or coverage's definition, consult its authoritative definition.
4. Verify the contract end to end, from entry point to output, including the initial request, retries, validation, persistence, and re-reading. Rule out differences caused by configuration, dependencies, caches, paths, and the supported input boundaries before determining the root cause.
5. Regress against the originally failing input plus a successful control case. Record the root cause, the approaches attempted and their results, the final trade-off, the affected scope, and the actual acceptance boundary.

## Acceptance and Delivery

Run verification according to [the testing requirements of the general development guidelines](AGENTS.common.en.md#vi-testing-and-acceptance). The delivery notes must state what changed, the key decisions, the scope of impact, what was actually verified, and what remains to be verified. Long-term decisions not covered by the guidelines are recorded in the project's existing implementation notes.
