# engprod-daily — install

Three skills ship together (now hosted in the gh-stats repo):

- `engprod-daily` (this directory) — main orchestrator.
- `engprod-analyze-pr` — per-PR analyzer (parallel sub-skill).
- `engprod-analyze-commit` — per-commit classifier (parallel sub-skill).

Claude Code auto-discovers skills from `~/.claude/skills/`. Symlink all three from the repo:

```bash
cd "$(git rev-parse --show-toplevel)"
for s in engprod-daily engprod-analyze-pr engprod-analyze-commit; do
  ln -sfn "$(pwd)/skills/$s" ~/.claude/skills/$s
done
```

Idempotent. Re-run after pulling upstream changes is a no-op because `-f` replaces the symlink in place.

## Prerequisites

- `gh-stats` on `PATH` (run `make install` from the gh-stats repo root).
- `gh` CLI authenticated via `gh auth login` (gh-stats uses the gh token).
- `bun` for the renderer.
- A config YAML in the working directory describing the bundle:
  ```yaml
  name: browseros
  org: browseros-ai
  engineers:
    - DaniAkash
    - felarof99
    - shivammittal274
  ```

## Invocation

Natural language from any Claude Code prompt:

- `create engprod daily for yesterday`
- `create engprod daily for 2026-04-22`
- `create engprod daily for yesterday cursor` — uses `./configs/cursor.yaml` or `./cursor.yaml`.
- `create engprod daily for 2026-04-22 ./competitors/windsurf.yaml` — explicit path.

## Output

Writes per-day sidecars under `reports/<bundle-name>/<date>/`, then renders the
current date's final report files into that same date directory:

- `prs.json`, `commits.json` — raw CLI dumps from `gh-stats team`.
- `pr-<number>.json` — one per PR (written by analyzer agents).
- `commit-<sha>.json` — one per loose commit.
- `daily-report.json` — current date's assembled analyzer output.
- `report.json` — merged final structure.
- `report.html` — single-file light-theme report with a per-engineer PRs merged bar chart.

## Upgrade

Pull the gh-stats repo. The symlink still points to the canonical copy, so no reinstall needed.
