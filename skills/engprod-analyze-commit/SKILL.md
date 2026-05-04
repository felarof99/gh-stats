---
name: engprod-analyze-commit
description: Lightly classify one loose commit (non-PR) — pick a `type` and write a one-line plain-English summary, then write a sidecar JSON. The 0–100 final_score is computed deterministically by the daily render layer from `type` + LOC. Invoked per-commit in parallel by engprod-daily. Do not call directly unless testing.
argument-hint: <owner>/<repo>/<sha> --out <sidecar-path>
---

# engprod-analyze-commit

Per-commit classifier for loose (non-PR) commits. Reads the commit diff, picks a `type`, and writes a one-line summary. The render layer scores the commit deterministically from `type` + LOC.

## Inputs

- `owner/repo` — full repo slug (e.g. `browseros-ai/BrowserOS`).
- `sha` — 40-char commit SHA.
- `out` — absolute path for the sidecar JSON.

## Process

### Step 1 — Fetch the diff

```bash
gh-stats pr <owner>/<repo>/<sha> --json
```

The `gh-stats pr` CLI accepts bare SHAs; it returns `metadata` + `diff` just like the PR case.

If the CLI exits non-zero, write an error sidecar (step 4) and stop.

### Step 2 — Read the taxonomy

Open:

- `references/classification.md` — six `type` values with short definitions + examples.
- `references/scoring-rubric.md` — formula reference (the render layer applies it; you don't compute scores).

### Step 3 — Classify + summarize

- **`type`** — one of `feature`, `bugfix`, `refactor`, `chore`, `test`, `docs`. Use the same taxonomy as PR analysis (kept consistent on purpose).
- **`summary`** — one short sentence in plain English describing what the commit does. 8–20 words. Grounded in the diff, not the commit message.
- **No difficulty, no impact, no highlights, no concerns, no `final_score`.** This is a classifier; the render layer scores from `type` + LOC.

If the commit subject is already a crisp one-line summary (Conventional Commits style), you can use it directly — but cross-check against the diff.

### Step 4 — Write the sidecar

Success shape:

```json
{
  "unit_type": "commit",
  "status": "ok",
  "repo": "browseros-main",
  "sha": "abc123def456…",
  "sha_short": "abc123d",
  "branch": "main",
  "date": "2026-04-22T14:22:03Z",
  "author": "DaniAkash",
  "subject": "chore: bump bun to 1.2.3",
  "insertions": 4,
  "deletions": 4,
  "type": "chore",
  "summary": "Bump bun from 1.2.2 to 1.2.3 in bun.lock and package.json."
}
```

Error shape:

```json
{
  "unit_type": "commit",
  "status": "error",
  "repo": "…",
  "sha": "…",
  "error": "<stderr excerpt>"
}
```

### Step 5 — Return

One-line success message with sidecar path. Orchestrator collects it.

## Rules

- **No scoring.** You write `type` + `summary`. The render layer derives `final_score` from `type` + LOC.
- **No difficulty, no impact judgement.** Loose commits don't get the PR-level rubric.
- **Short summaries.** One sentence. Loose commits appear in a dense list in the HTML; long prose clutters the report.
- **Always write the sidecar**, even on error.
- **Don't chase the diff upstream.** If a commit references other commits ("part 2 of …"), don't go read the others. Classify based on what this commit does.
- **Leaf skill.** No chaining.

## References

- `references/classification.md` — `type` definitions + examples.
- `references/scoring-rubric.md` — formula reference (executed by the render layer, not by you).
