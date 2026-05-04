# engprod commit classification — v1

> Lightweight type taxonomy for loose commits. Same `type` values as PR analysis. Commits also get a minimal score from `scoring-rubric.md`, but no difficulty or impact judgement.

## `type` values

Exactly one of six. Pick the dominant purpose.

| Type | Meaning | Quick examples |
| --- | --- | --- |
| `feature` | Adds new user-visible or API-visible capability. | New helper exposed publicly; new behavior path. |
| `bugfix` | Restores intended behavior. | Null-check added; off-by-one corrected; wrong SQL default fixed. |
| `refactor` | Same behavior, different shape. | Rename, extract, inline, move, dedupe. |
| `chore` | Plumbing that isn't user-visible. | Dep bumps, CI tweaks, formatting, lockfile refreshes, `.gitignore`. |
| `test` | New/changed tests. | Add unit tests; pin a snapshot; fix a flaky test. |
| `docs` | Documentation, README, comments-only. | README section; JSDoc; spec doc. |

## Tie-breakers

- Conventional-Commits prefix on the subject? Prefer it when it matches the diff. `fix:` → `bugfix`, `feat:` → `feature`, `refactor:` → `refactor`, `chore:` → `chore`, `test:` → `test`, `docs:` → `docs`.
- Commit with both a fix and a tiny refactor: classify by LOC majority.
- Commit that "adds a function + adds tests for it": `feature` (tests are scaffolding).
- Empty merge commit (no code changes, just merge parents): `chore`.
- Revert commit: match the type of the commit being reverted (if clear), otherwise `bugfix`.
- `wip:` / `WIP` / `tmp:` / fixup commits that slipped to a shared branch: `chore`.

## Subject-line heuristics (fast pass)

| Subject pattern | Likely type |
| --- | --- |
| `fix:`, `fix ` | `bugfix` |
| `feat:`, `add ` | `feature` |
| `refactor:`, `rename ` | `refactor` |
| `chore:`, `bump `, `update deps`, `ci:` | `chore` |
| `test:`, `tests ` | `test` |
| `docs:`, `readme`, `comments` | `docs` |

**Always verify against the diff.** Subject lines lie often enough that they're hints, not ground truth.

## Summary field

Format: one sentence, 8–20 words, plain English.

Good examples:
- "Bump bun from 1.2.2 to 1.2.3 in bun.lock and package.json."
- "Add null-check in paginator to prevent crash on empty result sets."
- "Rename `getUserById` to `findUserById` across six call sites."
- "Split 600-line `cli.ts` into `cli.ts`, `dispatch.ts`, `args.ts`."
- "Add README section describing `engprod zoom` output format."

Bad examples:
- "Various improvements." *(vague)*
- "See PR description for details." *(references non-existent PR)*
- "Fix the bug we talked about on Slack." *(off-source)*
- "A very long summary that keeps going and going and includes every single file touched and every edge case considered in excruciating detail." *(too long)*

## What not to do

- Don't add PR-style scoring dimensions. No `impact_score`, no `difficulty`.
- Don't editorialize. "Nice fix!" or "Sloppy commit" don't belong in `summary`.
- Don't speculate about the author. "Likely rushed before standup" is not allowed.
- Don't read other commits. One commit, one classification.
