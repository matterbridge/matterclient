# Agent Instructions — matterclient

## Scope of Changes

Aim for small, focused commits by default so changes are easy to review. Prioritize engineering quality over diff size, and never force a band-aid patch when a broader fix is clearly better. Do not hunt for unrelated refactors; only expand scope or push back when you directly hit an obvious structural problem during the task.

- **Go small:** Use a localized fix or addition when it solves the problem cleanly without adding technical debt.
- **Go big:** Propose a rewrite, new architecture, reusable module, or meaningful cleanup when a localized fix would clearly degrade maintainability. Get user approval before starting unapproved broad work. Subagents should treat delegated work as already authorized, proceed within scope, and report out-of-scope refactors to the orchestrator instead of starting them so it can decide or get user approval.
- **Precedence:** This section overrides any rule, skill, or default that forces small changes at the expense of engineering quality. It never overrides safety rules, approval or git guardrails, or hard prohibitions on what may be modified. If the user or orchestrator knows the trade-off and still confirms a narrow fix, implement it.

## Environment & Formatting

- Target: Go 1.26+.
- Use hard tabs for indentation and adhere strictly to standard `gofmt` / `goimports`.
- Enforce `golangci-lint` compliance:
  - `noinlineerr`: Never inline error assignment with checking (do not use `if err := ...; err != nil`, including `if e, ok := errors.AsType[T](err); ...` where `T` implements `error`). Always assign on its own line first.
  - `wsl_v5`: Maintain proper statement separation, particularly ensuring empty lines/whitespace precede variable assignments (avoid "invalid statement above assign") and control blocks.

## Diff Hygiene

- Within the chosen scope (see **Scope of Changes** above), keep diffs clean and focused on the task.
- Do not add, remove, or modify blank lines or whitespace in untouched lines to keep diffs clean and easy to review.
- Preserve existing comments and structural flow unless invalidated by the change or superseded by an approved refactor.
- Avoid speculative flexibility and unrelated drive-by cleanups; propose meaningful broader refactors upfront rather than sneaking them into an unrelated patch.
- Avoid excessive defensive over-engineering where standard repository flow suffices.
- Keep public APIs backward compatible unless breaking changes are explicitly requested.

## Git & Version Control Rules (Strict)

- **NEVER** run `git commit`, `git push`, `git tag`, or any command that modifies Git history or remote repositories (including `git commit --amend`, `git rebase`, or `git push --force`).
- **Read-only Git & GitHub CLI commands are allowed:** `git status`, `git diff`, `git log`, `git show`, and `gh pr view` (or read-only `gh api` queries) for PRs against `42wim/matterircd` and `matterbridge/*` repositories (e.g., `googlechatclient`, `matrixclient`, `matterclient`, `msteamsclient`, `rocketchatclient`, `signalclient`, `slackclient`, `whatsappclient`, and any other supported chat protocol clients). Always use `gh pr view` or `gh api` for fetching GitHub PR details and review comments rather than `curl` or Python scripts.
- **When a task is complete:** Leave all edits in the working tree (unstaged), run `git status` to verify the changed files, and provide a concise summary of the changes, a suggested commit message for the human to review and commit, and a suitable git branch name (if not already suggested for the current PR). Include a suggested GitHub PR title & description on the first change for each new PR or when explicitly requested (do not repeat it on follow-up edits/review fixes to the same PR) — except for performance or profiling-driven improvements, where you should wait until both before and after profiling data are available (or when explicitly asked) and then automatically provide the GitHub PR title & description with the before-and-after results.
- **Branch naming format:** Always suggest flat, hyphen-separated branch names (e.g., `fix-reconnect-backoff`, `zero-alloc-user-count`) rather than slash-separated prefixes (e.g., `fix/...`, `feat/...`), to avoid Git ref path collisions with existing single-component local or remote branches.
- **Commit message format:** Provide a detailed commit message with a concise `<scope>: <imperative summary>` subject line (≤72 chars) followed by a blank line and a wrapped body (~72 chars) explaining the motivation/problem, key changes (using bullet points when multiple distinct changes are included), important design trade-offs or edge cases, and tests added. Keep the PR title a concise, simplified one-line summary.
- **PR description format:** Provide GitHub PR descriptions in Markdown with the following sections:
  - `## Summary`: concise overview (referencing real GitHub PR/issue numbers individually and without backticks, e.g. #180, #181, #182 for this repo and 42wim/matterircd#1297 or matterbridge/matrixclient#90 for cross-repo PRs — never wrapped in backticks like `#180, #181`, never shorthand like `matterircd#1297`, and never as a range like `#180-#182` — so GitHub auto-links every real PR; conversely, ALWAYS wrap non-PR `#N` references such as audit/checklist item numbers in backticks, e.g. `` `#4` `` and `` `#6` ``, so GitHub does not accidentally auto-link them to unrelated issues/PRs) followed by a `### Changes` subsection with a numbered list of changes using bolded titles and affected file names in backticks (e.g., ``1. **Short title (`file.go`):** what changed and why.``).
  - `## Performance / Profiling Results` *(when making performance or profiling-driven improvements)*: before-and-after comparison (e.g., Markdown table or summary of `go tool pprof` / `go tool trace` metrics, `go test -bench -benchmem` numbers, CPU/allocation deltas, or wakeup/contention counts) showing the measured impact of the change.
  - `## Risks & Potential Regressions`: risk level (e.g., Very Low / Low / Medium / High) and concrete potential fallout, edge cases, or behavioral changes reviewers should watch for.
  - `## Verification`: bulleted list of tests, linters (`golangci-lint`, `go test -race`), and checks run.
  - `## Notes for Reviewers`: related downstream/upstream PRs (referenced bare as `owner/repo#num`, e.g. 42wim/matterircd#1297, matterbridge/matrixclient#90, without backticks so GitHub auto-links them), API/compatibility notes, follow-up work, or anything else reviewers should know.

## Workspace & File Access Rules (Strict)

- **Restrict file access to this repository:** Only read, inspect, or modify artifacts, files, and data within the checked-out source code directory. Do **not** access files outside the repository unless explicitly approved by the user, except for temporary storage of artifacts, files, and data fetched from remote sources (e.g., scratch/artifact directories).
- **Avoid doomed sandbox commands:** If you already know a command will fail due to sandbox restrictions (e.g., network access, external paths, or restricted binaries), do not run it just to confirm the failure—request permission upfront (or ask the user to run it) to avoid wasted tool loops and token usage.
- **Use built-in file tools instead of `sed`/`awk`/`perl`:** Do **not** use `sed`, `awk`, or `perl` via the terminal to read or edit files. Always use the built-in file reading and editing tools instead.

## Idioms, Networking & Performance

- Zero-Allocation Mindset: Aim for zero (or single) allocations in hot networking paths, line parsers, slice slicing, and protocol message transformations.
- Concurrency & Deadlocks:
  - Check lock ordering and mutex scopes rigorously to prevent deadlocks.
  - Ensure goroutines terminate cleanly on connection drops or context cancellation; never leak goroutines or leave channels unbuffered if blocking is fatal.
  - Prevent time-of-check to time-of-use (TOCTOU) race conditions on shared state, session maps, and channel metadata.
  - Verify that changes do not introduce regressions into client connection and event loops.
- Serialization: Prefer `json.Unmarshal([]byte)` over `json.NewDecoder(strings.NewReader())`.
- Comments: Document only intent, invariants, protocol quirks, and non-obvious constraints. Do not restate obvious code.
- Consistency: Match the existing package conventions for naming, options, error handling, and method signatures.

## Client Ecosystem Consistency

- `matterclient` is the primary reference Go client package for the `matterbridge/*` ecosystem — directly for workspace chat clients ([matrixclient](https://github.com/matterbridge/matrixclient), [msteamsclient](https://github.com/matterbridge/msteamsclient), [rocketchatclient](https://github.com/matterbridge/rocketchatclient), and [slackclient](https://github.com/matterbridge/slackclient)), and for shared API/logging conventions across personal / instant messaging clients ([signalclient](https://github.com/matterbridge/signalclient) as the IM reference, plus [googlechatclient](https://github.com/matterbridge/googlechatclient) and [whatsappclient](https://github.com/matterbridge/whatsappclient)).
- Keep public APIs, semantics, logging levels (e.g., `SetLogLevel` / `SetLogAPICalls`, where `"warn"` shows API calls), and naming consistent so sibling client packages and downstream consumers (such as `matterircd`) can treat them uniformly without downstream workarounds.

## When Reviewing Pull Requests

- **Use adversarial code review practices:** Whenever a code or PR review is requested, treat the change as guilty until proven safe — do not take PR descriptions, author intent, or happy-path tests at face value. Actively try to break the change by reading callers and surrounding context (not just the diff hunk) and constructing concrete failure scenarios: hostile or malformed inputs, nil/zero/boundary values, out-of-order events, partial failures, disconnect/reconnect races, and lock-order inversions.
- **Challenge test quality:** Verify that tests actually fail without the fix and exercise real edge cases, error paths, and concurrency (`-race`), rather than only asserting tautological mocks or happy paths.
- **Keep findings concrete and high-signal:** Be tough on the code while staying objective and respectful; report verified defects and real risks, and do not manufacture speculative nits if the code holds up under scrutiny.
- Lead with the most critical issue first. Do not bury blockers under minor nits or formatting notes.
- Distinguish blockers (must fix before merge) from suggestions (nice-to-have / non-blocking).
- Explain *why* a change is needed, not just *what* to change (e.g., protocol desync, race conditions, goroutine leaks, or memory growth).
- Reference project conventions from this document and the existing repository rather than invoking personal preferences.

## Review Tone & Feedback Style

- Direct and respectful. Avoid "you should" — prefer objective framing like "this function could", "consider", or "handling this here avoids a race condition".
- Provide concrete Go code examples in review comments whenever suggesting non-trivial logic, error-handling flows, or synchronization adjustments.

## What to Always Check

- Concurrency & Goroutine Lifecycles: Are mutexes unlocked in all exit paths? Could a channel send or receive block indefinitely on network teardown?
- Error Handling Completeness: Are network read/write errors, WebSocket/stream/sync disconnects, and API error payloads surfaced and handled without silently dropping state?
- Memory & Unbounded Growth: Do message caches, backlog queues, user maps, or channel buffers grow unbounded without eviction or size limits?
- Protocol Fidelity: Do changes adhere to Mattermost REST & WebSocket API expectations without breaking downstream consumers (such as `matterircd`)?
- TOCTOU & State Consistency: Is shared state re-checked or held under lock across multi-step API and networking operations?
