import { expect, test } from "bun:test"
import { assess, type PrFacts } from "./merge-gate.ts"

// Run with `bun test scripts/`.
const base: PrFacts = {
  ciGreen: true, behindMaster: 0, linkedTaskIssue: true,
  files: [{ path: "internal/application/session/sign_out.go", lines: 80 }, { path: "internal/application/session/sign_out_test.go", lines: 150 }],
  locked: ["internal/application/session/sign_out_test.go"]
}

test("a small, green, up-to-date feature PR may be merged by the agent", () => {
  expect(assess(base)).toEqual([])
})

test("red CI or a stale branch needs the owner", () => {
  expect(assess({ ...base, ciGreen: false })).toHaveLength(1)
  expect(assess({ ...base, behindMaster: 2 })[0]).toContain("behind master")
})

test.each([
  "be/migrations/20260101000000_x.up.sql", "be/go.mod", "be/go.sum", "go.work", "Makefile",
  "package.json", "bun.lock", "fe/functions/api/[[path]].ts", "fe/public/_headers",
  ".golangci.yml", "scripts/verify.ts", ".github/workflows/ci.yml", ".claude/hooks/guard.ts", "AGENTS.md",
  "docs/13-decisions.md", "docs/conventions.md", "docs/glossary.md"
])("a critical path needs the owner: %s", (path) => {
  expect(assess({ ...base, files: [...base.files, { path, lines: 1 }] })[0]).toContain("critical")
})

test("docs other than decisions are not critical", () => {
  expect(assess({ ...base, files: [{ path: "docs/agents/loop.md", lines: 4 }], locked: [] })).toEqual([])
})

test("size: locked tests don't count, everything else does", () => {
  const many = Array.from({ length: 9 }, (_, i) => ({ path: `internal/application/x${i}.go`, lines: 10 }))
  expect(assess({ ...base, files: many, locked: [] })[0]).toContain("9 files")
  expect(assess({ ...base, files: [{ path: "internal/a.go", lines: 301 }], locked: [] })[0]).toContain("301 changed lines")
  expect(assess({ ...base, files: [{ path: "internal/big_test.go", lines: 900 }], locked: ["internal/big_test.go"] })).toEqual([])
})
