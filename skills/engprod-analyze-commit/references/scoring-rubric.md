# engprod commit scoring rubric — v2

> Reference for how loose commits are scored. The formula lives in `skills/engprod-daily/references/score.ts` (`computeCommitScore`); the LLM analyzer does **not** compute or write `final_score`. The analyzer writes `type` + `summary` only — the render layer fills in the score.

## 1. Formula

```
loc          = insertions + deletions
loc_factor   = log2(loc + 1) / log2(10001)        # 0..~1
final_score  = clamp(0, 100, round(loc_factor × TYPE_WEIGHT[type] × 100))
```

Commits are intentionally cheaper to score than PRs — no `difficulty`, no `impact_score`, no `judgement_multiplier`. Loose commits aren't aggregated on the dashboard in v1; the score appears per-commit only.

## 2. Type weights

Shared with the PR rubric.

| type | weight |
| --- | --- |
| `feature` | 1.0 |
| `bugfix` | 0.8 |
| `refactor` | 0.7 |
| `docs` | 0.6 |
| `test` | 0.5 |
| `chore` | 0.3 |

## 3. Worked examples

| Scenario | type | LOC | loc_factor | type_weight | final_score |
| --- | --- | --- | --- | --- | --- |
| 30-line null-check fix | `bugfix` | 30 | 0.37 | 0.8 | 30 |
| 200-line test addition | `test` | 200 | 0.58 | 0.5 | 29 |
| 5000-line formatting cleanup | `chore` | 5000 | 0.92 | 0.3 | 28 |
| 1200-line refactor direct to `dev` | `refactor` | 1200 | 0.77 | 0.7 | 54 |
| 5000-line feature direct to main | `feature` | 5000 | 0.92 | 1.0 | 92 |
| Bump `bun` ~8 LOC | `chore` | 8 | 0.24 | 0.3 | 7 |
