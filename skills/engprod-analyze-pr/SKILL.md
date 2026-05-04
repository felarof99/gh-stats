---
name: engprod-analyze-pr
description: Analyze one merged PR — read its diff, classify (type, difficulty), score impact 0–10, pick a judgement multiplier (0.7 / 1.0 / 1.3), write reasoning/highlights/concerns to a sidecar JSON. The 0–100 final_score is computed deterministically by the daily render layer from these judgements. Invoked per-PR in parallel by engprod-daily. Do not call directly unless testing.
argument-hint: <owner>/<repo>/<pr_number> --out <sidecar-path>
---

# engprod-analyze-pr

Per-PR analyzer. Reads one merged PR's combined diff, applies the rubric in `references/scoring-rubric.md`, and writes a structured sidecar JSON. Designed to run in parallel — one `Agent` invocation per PR.

## Inputs

Passed as arguments or in the calling `Agent` prompt:

- `owner/repo` — full repo slug (e.g. `browseros-ai/BrowserOS`).
- `pr_number` — PR number. If unknown (e.g. a squash-merged commit with no `(#NNN)` subject), pass the SHA and the CLI resolves it.
- `out` — absolute path to write the sidecar JSON (e.g. `reports/browseros/2026-04-22/pr-1234.json`).

## Process

### Step 1 — Fetch the diff

```bash
gh-stats pr <owner>/<repo>/<pr_number> --json
```

(If a SHA was passed instead of a PR number, the same CLI form accepts it.)

Output shape from the CLI:

```json
{
  "metadata": {
    "repo": "…", "number": 1234, "sha": "…", "branch": "…",
    "merged_at": "…", "author": "…", "subject": "…",
    "insertions": 300, "deletions": 40, "pr_url": "…"
  },
  "diff": "==== full combined diff text ====",
  "truncated": false
}
```

If `truncated: true`: read the first N files listed in the patch header by size (stop at ~40 KB of diff text). Note the truncation in `reasoning`.

If the CLI exits non-zero: write an error sidecar (see step 4) and stop.

### Step 2 — Read the rubric

Open `references/scoring-rubric.md`. That file has the authoritative:

- Type definitions + one-line examples.
- Difficulty definitions + one-line examples.
- Impact score (0–10) calibration with anchor examples.
- The deterministic formula (for reference — render computes it, you do not).
- `judgement_multiplier` rubric (when to use 0.7 / 1.0 / 1.3).
- Worked examples showing inputs → final.
- Long-diff handling.

You produce judgements only. **Do not compute or write `final_score`** — `skills/engprod-daily/references/score.ts` blends your inputs deterministically.

### Step 3 — Classify and judge

Reason over the diff:

- **`type`** — one of `feature`, `bugfix`, `refactor`, `chore`, `test`, `docs`.
- **`difficulty`** — one of `trivial`, `easy`, `medium`, `hard`, `complex`.
- **`impact_score`** — integer 0..10. Apply the calibration table.
- **`judgement_multiplier`** — one of `0.7`, `1.0`, `1.3`. Default `1.0`. Use `0.7` or `1.3` only with a one-sentence justification in `reasoning`. See §5 of the rubric.
- **`reasoning`** — 1–2 sentences grounded in the diff. What changed, why it matters, at what difficulty. If the multiplier is not `1.0`, name the reason.
- **`highlights`** — 1–3 short bullets on strengths (clean API, tests included, good naming, nice refactor, atomic commits).
- **`concerns`** — 0–3 short bullets on risks (missing tests, scope creep, TODO bombs, copy-paste, leaked secrets, large unscoped deletions).

### Step 4 — Write the sidecar

Write to `--out`. Success shape:

```json
{
  "unit_type": "pr",
  "status": "ok",
  "repo": "browseros-main",
  "number": 1234,
  "sha": "abc123…",
  "branch": "main",
  "merged_at": "2026-04-22T18:03:11Z",
  "author": "DaniAkash",
  "subject": "Add Slack posting",
  "pr_url": "https://github.com/browseros/browseros/pull/1234",
  "insertions": 300,
  "deletions": 40,
  "truncated": false,
  "type": "feature",
  "difficulty": "medium",
  "impact_score": 7,
  "judgement_multiplier": 1.0,
  "reasoning": "…",
  "highlights": ["…"],
  "concerns": []
}
```

Error shape (CLI failed or diff unreadable):

```json
{
  "unit_type": "pr",
  "status": "error",
  "repo": "…",
  "number": 1234,
  "sha": "…",
  "error": "<stderr excerpt or exception message>"
}
```

### Step 5 — Return

Return a short one-line success message with the sidecar path. The orchestrator (`engprod-daily`) collects these return messages.

## Rules

- **Don't run more `gh-stats` commands than necessary.** One `gh-stats pr` call per PR; that's it.
- **Don't open repo files.** The diff is the source of truth. Opening repo files mid-analysis breaks parallelism.
- **No cross-unit reasoning.** This skill sees one PR. Comparison to other PRs happens in the orchestrator (or not at all for v1).
- **Always write the sidecar**, even on error (`status: "error"`). Silence breaks the orchestrator's fan-in.
- **Leaf skill.** No chaining.

## References

- `references/scoring-rubric.md` — the authoritative rubric.
