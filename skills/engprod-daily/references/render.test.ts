import { describe, expect, test } from 'bun:test'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { computePrScore } from './score'

describe('engprod-daily render.ts', () => {
  test('aggregates PR scores with median and top-3 mean', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'engprod-daily-render-'))
    try {
      const reportsRoot = join(dir, 'reports')
      const reportDate = '2026-04-24'
      const dayDir = join(reportsRoot, reportDate)
      await mkdir(dayDir, { recursive: true })
      const configPath = join(dir, 'engprod.yaml')
      await writeFile(
        configPath,
        `name: browseros
engineers:
  - DaniAkash
  - shadowfax92
`,
      )

      // Inputs chosen so the formula yields 55, 72, 81, 90 / 60, 70 — same
      // medians and top-3 mean the previous fixture asserted.
      await writePr(dayDir, 101, 'DaniAkash', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 5,
        insertions: 180,
        deletions: 20,
        judgement_multiplier: 1.0,
      })
      await writePr(dayDir, 102, 'DaniAkash', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 7,
        insertions: 800,
        deletions: 50,
        judgement_multiplier: 1.0,
      })
      await writePr(dayDir, 103, 'DaniAkash', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 7,
        insertions: 3000,
        deletions: 500,
        judgement_multiplier: 1.0,
      })
      await writePr(dayDir, 104, 'DaniAkash', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 9,
        insertions: 3500,
        deletions: 500,
        judgement_multiplier: 1.0,
      })
      await writePr(dayDir, 201, 'shadowfax92', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 5,
        insertions: 400,
        deletions: 50,
        judgement_multiplier: 1.0,
      })
      await writePr(dayDir, 202, 'shadowfax92', {
        type: 'feature',
        difficulty: 'medium',
        impact_score: 7,
        insertions: 500,
        deletions: 100,
        judgement_multiplier: 1.0,
      })

      await runRender(reportsRoot, configPath, reportDate)

      const report = JSON.parse(
        await readFile(join(reportsRoot, 'report.json'), 'utf8'),
      )
      const [dani, shadowfax] = report.days[0].engineers
      expect(dani.github).toBe('DaniAkash')
      expect(dani.totals).toMatchObject({
        pr_count: 4,
        median_score: 76.5,
        top3_mean: 81,
      })
      expect(dani.totals.avg_score).toBeUndefined()
      expect(shadowfax.totals).toMatchObject({
        pr_count: 2,
        median_score: 65,
        top3_mean: null,
      })

      const html = await readFile(join(reportsRoot, 'report.html'), 'utf8')
      expect(html).toContain('median 76.5')
      expect(html).toContain('top-3 81')
      expect(html).not.toContain('avg ')
      // Header chart: PRs merged by engineer for the report period only.
      expect(html).toContain('PRs merged')
      expect(html).not.toContain('last 14 days')
      expect(html).not.toContain('LOC churn')
      expect(html).not.toContain('Daily score by engineer')
      expect(html).not.toContain('PR difficulty distribution')

      const prChart = extractChartSvg(html, 'PRs merged')
      expect(prChart).toContain('fill="#ffffff"')
      expect(prChart).toContain('DaniAkash')
      expect(prChart).toContain('shadowfax92')
      expect(prChart).toContain('class="bar"')
      expect(prChart).toContain('DaniAkash · 4 PRs')
      expect(prChart).toContain('shadowfax92 · 2 PRs')
      expect(prChart).not.toContain('<polyline')
    } finally {
      await rm(dir, { recursive: true, force: true })
    }
  })

  test('judgement_multiplier 1.3 lifts a borderline score', async () => {
    const baseline = computePrScore({
      type: 'bugfix',
      difficulty: 'medium',
      impact_score: 7,
      insertions: 102,
      deletions: 150,
      judgement_multiplier: 1.0,
    })
    const lifted = computePrScore({
      type: 'bugfix',
      difficulty: 'medium',
      impact_score: 7,
      insertions: 102,
      deletions: 150,
      judgement_multiplier: 1.3,
    })
    expect(baseline.final_score).toBe(57)
    expect(lifted.final_score).toBe(74)
    expect(lifted.multiplier).toBe(1.3)
  })

  test('clamps over-100 inputs to 100', async () => {
    const massive = computePrScore({
      type: 'feature',
      difficulty: 'complex',
      impact_score: 9,
      insertions: 4260,
      deletions: 1749,
      judgement_multiplier: 1.3,
    })
    expect(massive.final_score).toBe(100)
  })
})

async function writePr(
  dayDir: string,
  number: number,
  author: string,
  inputs: {
    type: string
    difficulty: string
    impact_score: number
    insertions: number
    deletions: number
    judgement_multiplier: number
  },
): Promise<void> {
  await writeFile(
    join(dayDir, `pr-${number}.json`),
    JSON.stringify({
      unit_type: 'pr',
      status: 'ok',
      repo: 'browseros-main',
      number,
      sha: `sha-${number}`,
      branch: 'main',
      merged_at: '2026-04-24T10:00:00Z',
      author,
      subject: `PR ${number}`,
      pr_url: `https://github.com/browseros/browseros/pull/${number}`,
      insertions: inputs.insertions,
      deletions: inputs.deletions,
      truncated: false,
      type: inputs.type,
      difficulty: inputs.difficulty,
      impact_score: inputs.impact_score,
      judgement_multiplier: inputs.judgement_multiplier,
      reasoning: 'Test fixture.',
      highlights: [],
      concerns: [],
    }),
  )
}

async function runRender(
  reportsRoot: string,
  configPath: string,
  reportDate: string,
): Promise<void> {
  const proc = Bun.spawn(
    [
      'bun',
      resolve('skills/engprod-daily/references/render.ts'),
      reportsRoot,
      configPath,
      reportDate,
    ],
    {
      cwd: resolve('.'),
      stdout: 'pipe',
      stderr: 'pipe',
    },
  )
  const [code, stderr] = await Promise.all([
    proc.exited,
    new Response(proc.stderr).text(),
  ])
  if (code !== 0) {
    throw new Error(stderr)
  }
}

function extractChartSvg(html: string, title: string): string {
  const svgs = [...html.matchAll(/<svg\b[\s\S]*?<\/svg>/g)].map(
    (match) => match[0],
  )
  const svg = svgs.find((candidate) => candidate.includes(title))
  if (!svg) throw new Error(`Chart not found: ${title}`)
  return svg
}
