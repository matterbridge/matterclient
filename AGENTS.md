# Agent Instructions — matterclient

## Environment & Formatting

- Target: Go 1.26+.
- Use hard tabs for indentation and adhere strictly to standard `gofmt` / `goimports`.
- Enforce `golangci-lint` compliance:
  - `noinlineerr`: Never inline error assignment with checking (do not use `if err := ...; err != nil`). Always assign `err` on its own line first.
  - `wsl_v5`: Maintain proper statement separation, particularly ensuring empty lines/whitespace precede variable assignments (avoid "invalid statement above assign") and control blocks.

## Diff Hygiene & Scope

- Keep changes minimal, surgical, and scoped strictly to the task.
- Do not add, remove, or modify blank lines or whitespace in untouched lines to keep diffs clean and easy to review.
- Preserve existing comments and structural flow unless invalidated by the change.
- Never introduce speculative flexibility, broad refactoring, or unrelated cleanups.
- Avoid excessive defensive over-engineering where standard repository flow suffices.
- Keep public APIs backward compatible unless breaking changes are explicitly requested.

## Git & Version Control Rules (Strict)

- **NEVER** run `git commit`, `git push`, `git tag`, or any command that modifies Git history or remote repositories (including `git commit --amend`, `git rebase`, or `git push --force`).
- **Read-only Git & GitHub CLI commands are allowed:** `git status`, `git diff`, `git log`, `git show`, and `gh pr view` (or read-only `gh api` queries) for PRs against `42wim/matterircd` and `matterbridge/*` repositories (e.g., `googlechatclient`, `matrixclient`, `matterclient`, `msteamsclient`, `rocketchatclient`, `slackclient`, `signalclient`, and any other supported chat protocol clients). Always use `gh pr view` or `gh api` for fetching GitHub PR details and review comments rather than `curl` or Python scripts.
- **When a task is complete:** Leave all edits in the working tree (unstaged), run `git status` to verify the changed files, and provide a concise summary of the changes plus a suggested commit message for the human to review and commit. Include a suggested GitHub PR title & description only on the first change in a conversation or when explicitly requested (do not repeat it on subsequent follow-up changes).
- **Commit message format:** Provide a detailed commit message with a concise `<scope>: <imperative summary>` subject line (≤72 chars) followed by a blank line and a wrapped body (~72 chars) explaining the motivation/problem, key changes (using bullet points when multiple distinct changes are included), important design trade-offs or edge cases, and tests added. Keep the PR title a concise, simplified one-line summary.
- **PR description format:** Provide GitHub PR descriptions in Markdown with the following sections:
  - `## Summary`: concise overview (referencing the originating/related GitHub PR number(s), e.g. `#123`, when fixing a regression or following up on an earlier change so GitHub links them) followed by a `### Changes` subsection with a numbered list of changes using bolded titles and affected file names in backticks (e.g., ``1. **Short title (`file.go`):** what changed and why.``).
  - `## Risks & Potential Regressions`: risk level (e.g., Very Low / Low / Medium / High) and concrete potential fallout, edge cases, or behavioral changes reviewers should watch for.
  - `## Verification`: bulleted list of tests, linters (`golangci-lint`, `go test -race`), and checks run.
  - `## Notes for Reviewers`: related downstream/upstream PRs (e.g., `matterircd`, sibling `matterbridge/*` clients), API/compatibility notes, follow-up work, or anything else reviewers should know.

## Workspace & File Access Rules (Strict)

- **Restrict file access to this repository:** Only read, inspect, or modify artifacts, files, and data within the checked-out source code directory. Do **not** access files outside the repository unless explicitly approved by the user, except for temporary storage of artifacts, files, and data fetched from remote sources (e.g., scratch/artifact directories).

## Idioms, Networking & Performance

- Zero-Allocation Mindset: Aim for zero (or single) allocations in hot networking paths, line parsers, slice slicing, and protocol message transformations.
- Concurrency & Deadlocks:
  - Check lock ordering and mutex scopes rigorously to prevent deadlocks.
  - Ensure goroutines terminate cleanly on connection drops or context cancellation; never leak goroutines or leave channels unbuffered if blocking is fatal.
  - Prevent time-of-check to time-of-use (TOCTOU) race conditions on shared state, session maps, and channel metadata.
  - Verify that changes do not introduce regressions into daemon connection loops.
- Serialization: Prefer `json.Unmarshal([]byte)` over `json.NewDecoder(strings.NewReader())`.
- Comments: Document only intent, invariants, protocol quirks, and non-obvious constraints. Do not restate obvious code.
- Consistency: Match the existing package conventions for naming, options, error handling, and method signatures.

## Client Ecosystem Consistency

- `matterclient` is the primary reference implementation for the `matterbridge/*` chat protocol clients ([matrixclient](https://github.com/matterbridge/matrixclient), [msteamsclient](https://github.com/matterbridge/msteamsclient), [rocketchatclient](https://github.com/matterbridge/rocketchatclient), [slackclient](https://github.com/matterbridge/slackclient), [signalclient](https://github.com/matterbridge/signalclient), [googlechatclient](https://github.com/matterbridge/googlechatclient), and [whatsappclient](https://github.com/matterbridge/whatsappclient)).
- Keep public APIs, semantics, logging levels (e.g. `SetLogLevel` / `SetLogAPICalls`, where `"warn"` shows API calls), and naming consistent so sibling clients and downstream consumers (such as `matterircd`) can mirror `matterclient` cleanly without downstream workarounds.

## When Reviewing Pull Requests

- Lead with the most critical issue first. Do not bury blockers under minor nits or formatting notes.
- Distinguish blockers (must fix before merge) from suggestions (nice-to-have / non-blocking).
- Explain *why* a change is needed, not just *what* to change (e.g., protocol desync, race conditions, goroutine leaks, or memory growth).
- Reference project conventions from this document and the existing repository rather than invoking personal preferences.

## Review Tone & Feedback Style

- Direct and respectful. Avoid "you should" — prefer objective framing like "this function could", "consider", or "handling this here avoids a race condition".
- Provide concrete Go code examples in review comments whenever suggesting non-trivial logic, error-handling flows, or synchronization adjustments.

## What to Always Check

- Concurrency & Goroutine Lifecycles: Are mutexes unlocked in all exit paths? Could a channel send or receive block indefinitely on network teardown?
- Error Handling Completeness: Are network read/write errors, WebSocket disconnects, and API error payloads surfaced and handled without silently dropping state?
- Memory & Unbounded Growth: Do message caches, backlog queues, user maps, or channel buffers grow unbounded without eviction or size limits?
- Protocol Fidelity: Do changes adhere to IRC RFCs / Mattermost REST & WebSocket API expectations without breaking existing IRC client parsers?
- TOCTOU & State Consistency: Is shared state re-checked or held under lock across multi-step API and networking operations?
