# engprod PR scoring rubric — v2

> Authoritative rubric for `engprod-analyze-pr`. The LLM produces **judgements only** (`type`, `difficulty`, `impact_score`, `judgement_multiplier`). The deterministic 0–100 `final_score` is computed by `skills/engprod-daily/references/score.ts` at render time, **not** by the LLM. Do not write `final_score` in the sidecar.

## 1. Classification: `type`

Exactly one of the six. Pick the dominant purpose; don't dual-label.

| Type | Meaning | One-line examples |
| --- | --- | --- |
| `feature` | Adds new user-visible or API-visible capability. | New CLI subcommand; new React panel; new public function; new config knob that changes behavior. |
| `bugfix` | Restores intended behavior. Correct a crash, wrong result, regression, race, leak. | Null-check missing; off-by-one in paginator; typo in SQL; wrong default value. |
| `refactor` | Same behavior, different shape. Rename, extract, inline, restructure, dedupe. | Split a 500-line file; rename a field across the codebase; extract a helper used 4x. |
| `chore` | Plumbing that isn't user-visible. Dep bumps, CI tweaks, formatting, lints, migrations without data change. | `bun.lock` bump; add a GitHub Action; rewrite an import path; `.gitignore` update. |
| `test` | New/changed tests. Production code unchanged or only test-assist refactors. | Add unit tests for module X; pin a snapshot; fix a flaky test. |
| `docs` | Documentation, README, comments-only. | README section; JSDoc additions; spec doc; CHANGELOG. |

Tie-breakers:
- Feature **with** tests → `feature` (the test is scaffolding for the feature).
- Bugfix **with** a regression test → `bugfix`.
- Refactor that adds a shim for a forthcoming feature → `refactor`.
- "I fixed a typo in the docs and a bug in src" → split into two PRs ideally; if not, score by the larger-LOC half.

## 2. Classification: `difficulty`

| Difficulty | Rough signal |
| --- | --- |
| `trivial` | One-line change, obvious, no judgment needed. Typo, constant bump, formatting. |
| `easy` | Straightforward. Small, local, few files, pattern already established in the codebase. |
| `medium` | Multi-file or cross-concern. Needs understanding of the surrounding module. Meaningful test coverage expected. Most real PRs are `medium`. |
| `hard` | Cross-module, subtle correctness, perf-sensitive, or touches load-bearing infra. Author had to hold a lot in their head. |
| `complex` | New subsystem, nontrivial data migration, tricky concurrency, or a refactor that moves hundreds of call sites. Rare. |

Don't use `difficulty` as a proxy for LOC — a 1000-line mechanical rename is `easy` or `medium`, not `complex`. Use judgment.

## 3. Impact score: `impact_score` (integer 0–10)

How much this PR moves the product. Not how big it is. Not how hard it was.

| Score | Meaning | Anchor |
| --- | --- | --- |
| 0 | Zero user/product impact. | Pure reformat; whitespace-only; dead-code comment. |
| 1–2 | Infra hygiene. Nobody would notice. | `.gitignore` tweak; CI timing fix; dep version bump with no behavior change. |
| 3 | Small cleanup with slight payoff. | Small refactor that mildly improves readability; minor test. |
| 4 | Bugfix on a low-traffic path, or a small dev-quality improvement. | Fix a rarely-hit crash; better error message. |
| 5 | Meaningful bugfix or incremental feature. Median PR. | Fix a visible bug users hit; ship a small but complete feature. |
| 6 | Solid feature increment or substantial refactor with clear payoff. | New config knob users will use; dedupe a 5-call-site pattern. |
| 7 | Important feature or a load-bearing fix. | New panel users will reach for; fix a silent-data-corruption bug. |
| 8 | High-impact delivery. Meaningful new capability or architectural win. | Ship a v1 of a user-facing subsystem; complete a multi-PR refactor. |
| 9 | Very high impact. Strategic. | Ship a headline feature; close a critical long-standing class of bugs. |
| 10 | Exceptional. Once-a-quarter level of impact. | New product surface; platform primitive that unlocks multiple future features. |

Heuristics:
- If the PR is `chore` or `docs`, cap impact at 4 unless it's clearly load-bearing (e.g. a migration-critical doc).
- If the PR is a `feature` but behind a disabled flag, subtract 1–2 from your first instinct.
- If you can't articulate who benefits and how, impact is probably 3 or lower.

## 4. The formula (for reference — you do NOT compute this)

The render layer (`skills/engprod-daily/references/score.ts`) blends your judgements into the final integer 0–100:

```
loc          = insertions + deletions
loc_factor   = log2(loc + 1) / log2(10001)         # 0..~1
formula      = loc_factor × DIFF_WEIGHT[difficulty] × TYPE_WEIGHT[type]
impact_norm  = impact_score / 10
blended      = 0.6 × formula + 0.4 × impact_norm
final_score  = clamp(0, 100, round(blended × judgement_multiplier × 100))
```

Weights (locked in code):

| difficulty | weight | | type | weight |
| --- | --- | --- | --- | --- |
| `trivial` | 0.2 | | `feature` | 1.0 |
| `easy` | 0.5 | | `bugfix` | 0.8 |
| `medium` | 1.0 | | `refactor` | 0.7 |
| `hard` | 1.5 | | `docs` | 0.6 |
| `complex` | 2.0 | | `test` | 0.5 |
| | | | `chore` | 0.3 |

Knowing the formula helps you sanity-check your inputs — but the math happens in code, not in your reasoning.

## 5. `judgement_multiplier` ∈ {0.7, 1.0, 1.3}

The override lever. The formula is calibrated for *typical* PRs; the multiplier is your single dial for nudging away from typical when the diff demands it. Default is `1.0`. Use the other values sparingly — they exist to capture LLM judgement the formula can't see.

| Multiplier | When to use |
| --- | --- |
| `0.7` | The formula overstates. PR is behind a disabled flag and won't take effect; scope creep delivers little of the claimed value; large LOC mostly mechanical/auto-generated; risky change with weak test coverage on a load-bearing path. |
| `1.0` | **Default.** Formula reflects reality. Use unless you have a clear, articulable reason otherwise. |
| `1.3` | The formula understates. Once-a-quarter exceptional delivery; decisive infra win that unblocks multiple downstream bets; surgical bugfix on a tiny diff that shipped real value to users. |

Rule of thumb: if you can't write the reason for `0.7` or `1.3` in one sentence inside `reasoning`, default to `1.0`.

## 6. Worked examples

These mirror the calibration anchors. The "final" column is what `score.ts` will compute — you don't write it.

| Scenario | type | difficulty | impact | mult | final (computed) |
| --- | --- | --- | --- | --- | --- |
| Fix typo in CLI help (~3 LOC) | `docs` | `trivial` | 0 | 1.0 | 1 |
| Bump `bun` no code change (~2 LOC) | `chore` | `trivial` | 1 | 1.0 | 4 |
| Add unit test for pure function (~80 LOC) | `test` | `easy` | 3 | 1.0 | 19 |
| Clean 200 ESLint warnings ~400 LOC, mechanical | `chore` | `easy` | 2 | 1.0 | 14 |
| Mechanical migration — rename across ~5000 LOC | `refactor` | `easy` | 3 | 1.0 | 31 |
| Fix off-by-one in paginator, ~30 LOC, regression test | `bugfix` | `medium` | 6 | 1.0 | 42 |
| Same fix, but it stops a known data-corruption class | `bugfix` | `medium` | 6 | 1.3 | 54 |
| Split 600-line file into four modules | `refactor` | `medium` | 4 | 1.0 | 45 |
| New CLI subcommand ~250 LOC w/ tests | `feature` | `medium` | 7 | 1.0 | 64 |
| Fix silent data-corruption bug ~40 LOC, tricky | `bugfix` | `hard` | 9 | 1.0 | 65 |
| Same data-corruption fix, marked exceptional | `bugfix` | `hard` | 9 | 1.3 | 85 |
| New React panel + server wiring ~700 LOC | `feature` | `hard` | 8 | 1.0 | 96 |
| Same panel, behind a disabled flag | `feature` | `hard` | 8 | 0.7 | 67 |
| Ship v1 of major subsystem ~2500 LOC | `feature` | `complex` | 9 | 1.0 | 100 (clamped) |

If a PR you're judging looks wildly different from any of these, re-check `type`, `difficulty`, and `impact_score` before reaching for the multiplier.

## 7. Workflow

1. Read the diff.
2. Pick `type` (§1).
3. Pick `difficulty` (§2).
4. Pick `impact_score` (§3).
5. Pick `judgement_multiplier` (§5). Default `1.0`. Only use `0.7` or `1.3` with a one-sentence justification in `reasoning`.
6. Write `reasoning`, `highlights`, `concerns`.
7. Write the sidecar. **Do not write `final_score`.** The render layer computes it.

## 8. Long-diff handling

If `engprod pr --json` returns `truncated: true`:

1. Read the first N files by size from the patch header (stop accumulating at ~40 KB of diff text).
2. Write a one-clause note in `reasoning`: e.g. `"Diff truncated at 40 KB; scoring based on first 6 files."`
3. Lean toward the pessimistic side of each dimension — you didn't see the whole picture. If you suspect material risk you couldn't see, reach for `judgement_multiplier: 0.7` rather than fudging difficulty/impact.
4. Set `truncated: true` in the sidecar.

If the diff is so large that even the first file exceeds 40 KB: read only the file metadata (filenames, LOC per file), set `difficulty` from the file count and naming ("likely `hard` or `complex`"), set `impact_score` from the subject line + file set, and judge defensively.

## 9. What not to do

- Don't compute or write `final_score`. The render layer owns it.
- Don't score on author identity. The rubric is diff-only.
- Don't use `difficulty` as a proxy for LOC.
- Don't double-count: a refactor shouldn't also get credit as a feature.
- Don't inflate `impact_score` for PRs behind disabled flags. Use `judgement_multiplier: 0.7` once, in the multiplier lane.
- Don't use the multiplier as a back-door to re-score. It's a once-per-PR override with a sentence-long reason, not a fine-tuning knob.
