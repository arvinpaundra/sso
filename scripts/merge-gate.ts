export const CRITICAL = [
  "be/migrations/**", "be/go.mod", "be/go.sum", "go.work", "Makefile", ".golangci.yml",
  "package.json", "bun.lock", "sgconfig.yml", "lint/**", "fe/functions/**", "fe/public/_headers",
  "scripts/**", ".github/**", ".githooks/**", ".claude/**",
  "be/internal/infrastructure/oidc/**", "be/internal/interfaces/rest/middleware/**",
  "be/internal/interfaces/rest/handler/**", "be/internal/interfaces/rest/web/**",
  "AGENTS.md", "docs/13-decisions.md", "docs/conventions.md", "docs/glossary.md"
]
export const MAX_FILES = 8
export const MAX_LINES = 300

export interface PrFacts {
  readonly ciGreen: boolean
  readonly behindMaster: number
  readonly linkedTaskIssue: boolean
  readonly files: ReadonlyArray<{ readonly path: string; readonly lines: number }>
  readonly locked: ReadonlyArray<string>
}

export const assess = (pr: PrFacts): Array<string> => {
  const reasons: Array<string> = []
  if (!pr.ciGreen) reasons.push("1. CI `verify` is not green on the current head")
  if (pr.behindMaster > 0) reasons.push(`1. the branch is ${pr.behindMaster} commit(s) behind master: rebase first`)
  const critical = pr.files.filter((f) => CRITICAL.some((g) => new Bun.Glob(g).match(f.path)))
  if (critical.length) reasons.push(`3. touches critical paths: ${critical.map((f) => f.path).join(", ")}`)
  const counted = pr.files.filter((f) => !pr.locked.includes(f.path))
  const lines = counted.reduce((n, f) => n + f.lines, 0)
  if (counted.length > MAX_FILES) reasons.push(`4. ${counted.length} files (max ${MAX_FILES})`)
  if (lines > MAX_LINES) reasons.push(`4. ${lines} changed lines (max ${MAX_LINES})`)
  return reasons
}

const gh = (...args: Array<string>) => {
  const p = Bun.spawnSync(["gh", ...args], { stdout: "pipe", stderr: "pipe" })
  if (p.exitCode !== 0) {
    console.error(`gh ${args.join(" ")} failed:\n${p.stderr}`)
    process.exit(2)
  }
  return p.stdout.toString()
}

export const prFacts = (n: string): PrFacts => {
  type Pr = {
    headRefOid: string
    baseRefName: string
    statusCheckRollup: Array<{ name?: string; conclusion?: string }>
    closingIssuesReferences: Array<{ number: number }>
    files: Array<{ path: string; additions: number; deletions: number }>
  }
  const pr = JSON.parse(gh("pr", "view", n, "--json", "headRefOid,baseRefName,statusCheckRollup,closingIssuesReferences,files")) as Pr
  const behind = Number(gh("api", `repos/{owner}/{repo}/compare/${pr.baseRefName}...${pr.headRefOid}`, "-q", ".behind_by").trim())

  let linkedTaskIssue = false
  const locked: Array<string> = []
  for (const { number } of pr.closingIssuesReferences) {
    const issue = JSON.parse(gh("issue", "view", String(number), "--json", "labels,body")) as { labels: Array<{ name: string }>; body: string }
    if (!issue.labels.some((l) => l.name === "task")) continue
    linkedTaskIssue = true
    const block = /```ya?ml\n([\s\S]*?)```/.exec(issue.body)?.[1] ?? ""
    const parsed = Bun.YAML.parse(block) as { locked?: Record<string, string> }
    locked.push(...Object.keys(parsed?.locked ?? {}))
  }

  return {
    ciGreen: pr.statusCheckRollup.some((c) => c.name === "verify" && c.conclusion === "SUCCESS"),
    behindMaster: behind,
    linkedTaskIssue,
    files: pr.files.map((f) => ({ path: f.path, lines: f.additions + f.deletions })),
    locked
  }
}

if (import.meta.main) {
  const n = process.argv[2]
  if (!n) {
    console.error("usage: bun scripts/merge-gate.ts <pr number>")
    process.exit(2)
  }
  const reasons = assess(prFacts(n))
  console.log(reasons.length ? `merge: needs the owner\n${reasons.map((r) => `  - ${r}`).join("\n")}` : "merge: ok")
  process.exit(reasons.length ? 1 : 0)
}
