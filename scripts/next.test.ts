import { expect, test } from "bun:test"
import { type Facts, firstError, route } from "./next.ts"

// Run with `bun test scripts/`.
const clean: Facts = {
  ci: "success",
  conflicting: false,
  problems: [],
  reasons: [],
  reply: { pr: 12, worktree: "/w", green: true, disputed: null, couldNotDo: "" },
  rounds: 0,
  failure: undefined
}

test("a clean, green, small PR is merged", () => {
  expect(route(clean)).toEqual({ kind: "merge" })
})

test("the worker's own flags go to the owner before anything else", () => {
  expect(route({ ...clean, ci: "failure", reply: { ...clean.reply!, disputed: "test x is wrong" } }).kind).toBe("owner")
  expect(route({ ...clean, reply: { ...clean.reply!, couldNotDo: "timed out" } }).kind).toBe("owner")
})

test("CI still running waits", () => {
  expect(route({ ...clean, ci: "pending" })).toEqual({ kind: "wait" })
})

test("a conflict, a red CI or a stub left is repaired, until the rounds run out", () => {
  const failure = { finding: "CI fails: x", files: ["internal/a.go"] }

  expect(route({ ...clean, conflicting: true }).kind).toBe("heal")
  expect(route({ ...clean, ci: "failure", failure })).toEqual({ kind: "heal", ...failure })
  expect(route({ ...clean, problems: ["stubs left:\ninternal/a.go:3"] }).kind).toBe("heal")
  expect(route({ ...clean, ci: "failure", failure, rounds: 4 })).toEqual({ kind: "stopped" })
})

test("critical paths or size go to the owner; only being behind master is rebased", () => {
  expect(route({ ...clean, reasons: ["3. touches critical paths: go.mod"] }).kind).toBe("owner")
  expect(route({ ...clean, reasons: ["4. 12 files (max 8)", "1. the branch is 2 commit(s) behind master"] }).kind).toBe("owner")
  expect(route({ ...clean, reasons: ["1. the branch is 2 commit(s) behind master"] })).toEqual({ kind: "rebase" })
})

test("an unlinked PR goes to the owner", () => {
  expect(route({ ...clean, problems: ["not linked to a task issue"] }).kind).toBe("owner")
})

test("the first CI error is cut from the failed log, with the files it names", () => {
  const log = [
    "verify\tverify\t2026-11-21T10:00:00.0Z ✓ go.mod is tidy",
    "verify\tverify\t2026-11-21T10:00:01.0Z ✗ build",
    "verify\tverify\t2026-11-21T10:00:01.0Z internal/session/a.go:3:1: undefined: x",
    "verify\tverify\t2026-11-21T10:00:01.0Z internal/session/a.go:9:1: undefined: y",
    "verify\tverify\t2026-11-21T10:00:01.0Z Fix the FIRST error above, then re-run"
  ].join("\n")

  expect(firstError(log)).toEqual({
    finding: "CI fails:\n✗ build\ninternal/session/a.go:3:1: undefined: x\ninternal/session/a.go:9:1: undefined: y",
    files: ["internal/session/a.go"]
  })
})

test("test failures print bare file names; they are mapped to the failing package", () => {
  const log = [
    "verify\tverify\t2026-11-21T10:00:01.0Z ✗ test",
    "verify\tverify\t2026-11-21T10:00:01.0Z ok  \tgithub.com/arvinpaundra/sso/internal/core\t0.1s",
    "verify\tverify\t2026-11-21T10:00:01.0Z --- FAIL: TestSignOut (0.00s)",
    "verify\tverify\t2026-11-21T10:00:01.0Z     sign_out_test.go:12: got 500",
    "verify\tverify\t2026-11-21T10:00:01.0Z FAIL\tgithub.com/arvinpaundra/sso/internal/session\t0.2s",
    "verify\tverify\t2026-11-21T10:00:01.0Z Fix the FIRST error above, then re-run"
  ].join("\n")

  const result = firstError(log)

  expect(result.files).toEqual(["be/internal/session/sign_out_test.go"])
  expect(result.finding).not.toContain("ok  ")
})
