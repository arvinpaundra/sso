import { Glob } from "bun"
import { existsSync, writeFileSync } from "node:fs"
import { parseArgs } from "node:util"

const { values: opt } = parseArgs({
  options: { "print-locked": { type: "string", multiple: true }, body: { type: "string" }, issue: { type: "string" }, hash: { type: "string" }, "print-hash": { type: "boolean", default: false }, fast: { type: "boolean", default: false }, all: { type: "boolean", default: false } }
})
const run = (cmd: string[]) => {
  const p = Bun.spawnSync(cmd, { stdout: "pipe", stderr: "pipe", env: { ...process.env, NO_COLOR: "1" } })
  const out = `${p.stdout}${p.stderr}`.trim()
  return { ok: p.exitCode === 0, out }
}

const fail = (step: string, out: string): never => {
  writeFileSync(".verify-last.log", `${new Date().toISOString()} ✗ ${step}\n${out}\n`)
  const lines = out.split("\n").filter((line) => !/^=== (RUN|PAUSE|CONT)|^\s*--- PASS|^ok\s|^\?\s|^##\[endgroup\]|^\s*$/.test(line))
  console.log(`✗ ${step}\n${lines.slice(0, 80).join("\n")}${lines.length > 80 ? `\n… ${lines.length - 80} more lines` : ""}`)
  console.log(`\nFix the FIRST error above, then re-run: bun scripts/verify.ts ${process.argv.slice(2).join(" ")}`)
  process.exit(1)
}

const fileHash = (path: string) => {
  const r = run(["git", "hash-object", path])
  return r.ok ? r.out.slice(0, 8) : "missing"
}
if (opt["print-locked"]) {
  // Quoted: YAML reads a hash like 22712e89 as a number in scientific notation, and the path guard then never matches it.
  for (const path of opt["print-locked"]) console.log(`  ${path}: "${fileHash(path)}"`)
  process.exit(0)
}

const step = (name: string, cmd: string[]) => {
  const r = run(cmd)
  if (!r.ok) fail(name, r.out)
  console.log(`✓ ${name}`)
}

type Task = { allow?: string[]; locked?: Record<string, string> }
const loadTask = async (n: string): Promise<Task> => {
  const r = opt.body ? { ok: true, out: await Bun.file(opt.body).text() } : run(["gh", "issue", "view", n, "--json", "body", "-q", ".body"])
  if (!r.ok) fail("task issue", `cannot read issue #${n} (needs network and \`gh auth login\`):\n${r.out}`)
  const block = /```ya?ml\n([\s\S]*?)```/.exec(r.out)?.[1]
  if (!block) fail("task issue", `issue #${n} has no \`\`\`yaml limits block`)
  const hash = new Bun.CryptoHasher("sha256").update(block!.trim()).digest("hex").slice(0, 8)
  if (opt["print-hash"]) {
    console.log(hash)
    process.exit(0)
  }
  if (hash !== opt.hash) fail("task issue", `limits block of #${n} changed (hash ${hash}, dispatched ${opt.hash ?? "none"}). Do not edit the issue; report it.`)
  return Bun.YAML.parse(block!) as Task
}
const task: Task | undefined = opt.issue || opt.body ? await loadTask(opt.issue ?? opt.body!) : undefined

const base = run(["git", "merge-base", "HEAD", "origin/master"])
const changed = base.ok
  ? [...new Set([
      ...run(["git", "diff", "--name-only", base.out]).out.split("\n"),
      ...run(["git", "ls-files", "--others", "--exclude-standard"]).out.split("\n")
    ])].filter(Boolean)
  : undefined

if (task) {
  if (!changed) fail("path guard", "cannot find merge-base with origin/master; run `git fetch origin master`")
  const allow = (task.allow ?? []).map((g) => new Glob(g))
  const locked = task.locked ?? {}
  if (Array.isArray(locked)) fail("path guard", "`locked` must map each path to its content hash (`bun scripts/verify.ts --print-locked <path>`); report it")
  const bad = [
    ...Object.entries(locked).flatMap(([f, want]) =>
      fileHash(f) === String(want) ? [] : [`${f}  locked: its content differs from what the decision thread wrote; restore it, never edit it`]
    ),
    ...(changed ?? []).flatMap((f) =>
      f in locked || allow.some((g) => g.match(f)) ? [] : [`${f}  outside the task's allow list; revert it, or report why the task needs it`]
    )
  ]
  if (bad.length) fail("path guard", bad.join("\n"))
  console.log("✓ path guard")
}

const docsOnly = changed !== undefined && changed.length > 0 && changed.every((f) => /^docs\/|\.md$/.test(f))
if (docsOnly && !opt.all) {
  console.log("✓ nothing to verify (docs only)")
  process.exit(0)
}

// be/: the Go module, run from the root through go.work.
step("go.mod is tidy", ["go", "-C", "be", "mod", "tidy", "-diff"])
step("build", ["go", "build", "./be/..."])
step("lint (golangci-lint)", ["golangci-lint", "run", "./be/..."])
step("test", ["go", "test", ...(opt.fast ? ["-short"] : []), "./be/..."])

// contract/ and fe/: the Bun workspaces, once they exist.
if (existsSync("contract/package.json") || existsSync("fe/package.json")) {
  step("typecheck (tsc)", ["bun", "run", "typecheck"])
  step("lint (ast-grep)", ["bun", "run", "lint"])
  step("test (contract, fe)", ["bun", "run", "test"])
}
if (opt.all || !changed || changed.some((f) => f.startsWith("scripts/"))) step("test scripts", ["bun", "test", "scripts/"])
console.log("\nverify: all green")
