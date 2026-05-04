---
name: engprod-daily
description: 'Generate a per-engineer daily productivity digest (HTML + JSON) for one GitHub org. Uses gh-stats to dump merged PRs and commits, fans out parallel analyzer agents for each unit, merges results, and renders a light-theme collapsible report with a per-engineer PRs merged bar chart. Invoke with "create engprod daily for yesterday" or "create engprod daily for 2026-04-22 browseros".'
argument-hint: '[yesterday | YYYY-MM-DD] [bundle-name-or-config-path]'
---

# engprod-daily

Produces a per-engineer daily productivity digest for one GitHub org, on one day. Every configured engineer gets a section (zero-activity engineers appear collapsed with `(no activity)`). PRs are scored; loose commits are classified and minimally scored.

Output:
- **`reports/<bundle>/<date>/`** — raw daily inputs, per-unit analyzer sidecars, and `daily-report.json`.
- **`reports/<bundle>/<date>/report.html`** — current date's shareable HTML report with a per-engineer PRs merged bar chart and collapsible daily sections.
- **`reports/<bundle>/<date>/report.json`** — current date's final merged structured sidecar.

This skill is **orchestration only**. The intelligence lives in two sub-skills invoked as parallel agents:
- `engprod-analyze-pr` — classifies + scores one PR.
- `engprod-analyze-commit` — classifies and minimally scores one loose commit.

Each agent writes its own `pr-<number>.json` / `commit-<sha>.json` sidecar. This skill assembles the final report from those sidecars.

## Inputs

1. **Date** — `yesterday`, `today`, or `YYYY-MM-DD`. Default `yesterday` (local TZ).
2. **Bundle** — bare name like `browseros` or a direct config path. Default `./engprod.yaml`.
   - Bare name resolves to `./configs/<name>.yaml` if that file exists, otherwise `./<name>.yaml`.

## Config file shape

YAML with three fields:

```yaml
name: browseros           # bundle name → reports/<name>/
org: browseros-ai         # GitHub org for gh-stats team queries
engineers:                # filter list — only these authors appear in the report
  - DaniAkash
  - felarof99
  - shivammittal274
```

## Process

### Step 1 — Resolve inputs

- Target date: `YYYY-MM-DD`. "yesterday" = local-TZ yesterday.
- Config path: per the lookup above.
- Read `name` and `org` from the config YAML. `name` drives output paths; `org` is passed to `gh-stats team`.
- Report dir: `reports/<bundle>/<date>/`. Create if missing.

### Step 2 — Dump the day's units

Run the CLI twice, redirecting JSON into the report dir:

```bash
gh-stats team <org> --prs --days 2 --json > reports/<bundle>/<date>/prs.json
gh-stats team <org> --commits --days 2 --json > reports/<bundle>/<date>/commits.json
```

The 2-day window (target date ± 1 day) absorbs TZ drift. Filtering to the exact target date happens in step 3.

If either command exits non-zero, stop and surface stderr.

### Step 3 — Filter to target date

Read both JSON files. Each is a `{org, window, days:[…]}` envelope where `days[].prs` (or `days[].commits`) holds the per-unit rows. Partition into:
- **Target-day PRs** — `mergedAt` falls on target date in local TZ.
- **Target-day loose commits** — commit `date` falls on target date AND the commit is not part of any target-day PR (dedupe against PR `sha` — gh-stats populates `sha` with the merge-commit OID).
- Discard everything else.

### Step 4 — Fan out analyzer agents

For each target-day PR and loose commit, spawn **one parallel `Agent` per unit**.

**PRs** → invoke sub-skill `engprod-analyze-pr`:
- Input: `{owner, repo, pr_number, sha, out: reports/<bundle>/<date>/pr-<pr_number>.json}`.
- The agent reads the diff via `gh-stats pr <owner>/<repo>/<pr_number> --json`, picks `type` / `difficulty` / `impact_score` / `judgement_multiplier`, and writes the sidecar. It does NOT compute `final_score` — render does.

**Loose commits** → invoke sub-skill `engprod-analyze-commit`:
- Input: `{owner, repo, sha, out: reports/<bundle>/<date>/commit-<sha>.json}`.
- The agent reads via `gh-stats pr <owner>/<repo>/<sha> --json` (the `pr` CLI command also accepts bare SHAs), picks `type` and writes a `summary`. It does NOT compute `final_score` — render does.

Dispatch all agents in a **single message with multiple `Agent` tool calls** so they run concurrently.

The `owner` for both is the GitHub owner of the repo as it appears in the gh-stats output (`prs[].owner` / `commits[].owner`). The `repo` is the bare repo name (`prs[].repo` / `commits[].repo`).

### Step 5 — Wait + collect

Wait for all agents to return. Record agent failures in an `errors[]` list (don't retry automatically). Partial results are acceptable — render continues.

### Step 6 — Assemble `report.json`

Build the merged structure:

```json
{
  "config_name": "browseros",
  "target_date": "2026-04-22",
  "generated_at": "<ISO timestamp now>",
  "totals": {
    "pr_count":     <sum across engineers>,
    "commit_count": <sum across engineers>,
    "loc_added":    <sum>,
    "loc_removed":  <sum>
  },
  "engineers": [
    {
      "github": "DaniAkash",
      "has_activity": true,
      "totals": { "pr_count": 2, "commit_count": 5, "loc_added": 412, "loc_removed": 87, "median_score": 72, "top3_mean": 81 },
      "prs":           [ /* contents of pr-*.json for this engineer */ ],
      "loose_commits": [ /* contents of commit-*.json for this engineer */ ]
    }
  ],
  "errors": [ /* { unit_id, error } for each failed agent */ ]
}
```

- Engineers with no PRs AND no commits on the target day still appear, with `has_activity: false`, empty arrays, and zero totals.
- `final_score` for every PR/commit is computed deterministically by `references/score.ts` from the LLM's judgements — the analyzer agents never write it.
- `median_score` is the median of `final_score` across that engineer's PRs on the target day. Use the standard median: mean of the middle two for even counts. `null` if zero PRs.
- `top3_mean` is the mean of that engineer's top-3 PR `final_score` values. `null` if fewer than 3 PRs.
- Commit `final_score` values are not aggregated in v1 — they appear per-commit in the report only.
- Sort engineers by `totals.median_score` desc, then `totals.top3_mean` desc (nulls last), then `pr_count` desc, then alphabetically.

Write to `reports/<bundle>/<date>/daily-report.json`. The final shareable `report.json` is produced after rendering in step 7.

### Step 7 — Render HTML

Shell out to the renderer. It builds `report.json` + `report.html` from the per-date sidecars in `reports/<bundle>/<date>/` and produces a light-theme PRs merged bar chart for the report period.

1. Use the report period from the command. For the daily skill, this is exactly the target date; do not expand it to a rolling 14-day window. Pass the report period as a comma-separated `YYYY-MM-DD,...` string.
2. Run:

```bash
bun skills/engprod-daily/references/render.ts \
  reports/<bundle> \
  <config-path> \
  <targetDate>
```

3. The renderer writes `reports/<bundle>/report.html` and `reports/<bundle>/report.json` as intermediate files. Copy those final rendered files into the current date's report dir:

```bash
cp reports/<bundle>/report.html reports/<bundle>/<targetDate>/report.html
cp reports/<bundle>/report.json reports/<bundle>/<targetDate>/report.json
```

4. The current date's report dir now contains the final shareable bundle. The HTML opens with one full-width SVG chart:
   - **PRs merged** — per-engineer bar chart for the report period.

   Below the chart: the existing per-day → per-engineer collapsible layout, with the target date open by default.

`references/template.html` is retained as the CSS source the renderer extracts; do not edit it directly to swap chart logic.

### Step 8 — Print paths. Stop.

Print the absolute paths for `reports/<bundle>/<targetDate>/report.html` and `reports/<bundle>/<targetDate>/report.json`. Don't open a browser. (Sharing to Slack/CDN is out of scope for this skill in the gh-stats edition.)

## Rules

- **Target-date filtering is explicit.** A PR authored yesterday but merged today counts today. Filter on `mergedAt` for PRs, commit date for loose commits.
- **Dedupe loose commits against PRs.** A commit that's part of a target-day PR is NOT a "loose commit" — skip it from the commits list (match by SHA).
- **Parallel agents, sequential assembly.** Fan out in step 4, fan in for step 6.
- **One-shot.** Don't retry failed agents. Record and continue.
- **Overwrite.** Report files are regenerated on every run.
- **Leaf skill.** Don't invoke any extra skills beyond the two analyzer sub-skills.

## Failure modes

| Failure | Response |
| --- | --- |
| Config file not found | Stop, print expected path |
| `gh-stats team --prs` / `--commits` non-zero exit | Surface stderr, stop |
| Per-unit analyzer fails | Record in `errors[]`, render continues |
| Per-unit diff exceeds renderer's display budget | Analyzer sets `truncated: true`, notes in `reasoning` |
| Output file exists | Overwrite |

## References

- `references/template.html` — light theme, nested `<details>/<summary>` layout.
- `references/render.ts` — assembles per-unit sidecars into the final report.
- `references/score.ts` — single source of truth for `final_score`. Both PR and commit scoring formulas live here; the analyzer skills point at this file.

## Sub-skills (installed alongside)

- `engprod-analyze-pr`
- `engprod-analyze-commit`

## Prerequisites

- `gh-stats` on `PATH` (run `make install` from the repo root).
- `gh` CLI authenticated via `gh auth login` (gh-stats uses the gh token).
- `bun` for the renderer.
