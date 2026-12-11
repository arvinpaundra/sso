# Agent rules for sso

sso is a monorepo: the Go service in `be/` (one module; `go.work` at the root, so Go commands run from there), our API contract in `contract/` and the sign-in app in `fe/` (TypeScript, Bun workspaces). Specs live in `docs/`; the workflow scripts in `scripts/` are TypeScript run with Bun. The decision thread's process (dispatch, merging, trunk rules) is in `docs/agents/loop.md`.

## If you were given a task (a GitHub issue)

1. The dispatcher has prepared your worktree: your branch, created from the dispatch commit (never from `master`), with modules downloaded. Don't switch branches.
2. Read the issue (`gh issue view <N>`) and its context pack. Read the `locked` tests: they are the spec. Make them pass; never edit them.
3. **Fail fast:** run the locked tests before writing code. Every failure must come from your own stubs (`not implemented: <your task>`). If one fails for any other reason (a 401, another task's stub, a wrong expectation, a compile error), stop and reply `disputed: <test>: <why>`.
4. Change only files matching the issue's `allow` globs. Never edit the issue.
5. Run the VERIFY command from the issue (`bun scripts/verify.ts --issue <N> --hash <hash>`, where the hash is the limits hash from your task message) until it ends with `verify: all green`. Fix the first error first. Write logs to `/tmp`, never into the repo. Run each command from the worktree root, on its own: a `cd … &&` prefix or a pipe into another tool (`| tail`) no longer matches the allowed commands, and a headless session has no one to approve it. Never weaken or skip a test to pass it.
6. Commit, push, and open a PR to `master`: title `[Type] Title`, body following `.github/pull_request_template.md` with `Closes #<N>`, and `gh pr create --assignee @me`. Reply with `{pr, green, disputed, couldNotDo}`.
7. Your PR stays yours until it merges. Findings come back to you: a CI failure, a conflict with `master`, the owner's review (`gh pr view <PR> --comments`). Fix them on the same branch, run VERIFY, and push; after a rebase onto `master`, push with `--force-with-lease`. If a finding looks wrong, reply `disputed: …` instead of working around it. If the same check fails 3 rounds in a row, stop and report.

If the spec or a locked test looks wrong, **stop and report it**. `docs/01-functional-requirements.md` and `docs/design/` belong to the product role; the rest of `docs/`, and `be/migrations/` (unless your task allows them), `scripts/`, `.golangci.yml`, `.github/`, `.githooks/`, `.claude/` and this file belong to the decision thread.

## Code and commits

- Write for the reviewer: a blank line between logical steps, one statement per line, and long argument lists, literals, chains and conditions broken across lines.
- Comments follow normal Go practice: doc comments where a name is not enough, and why, never what. Never cite ADRs, FRs, tasks or `docs/` in code: say the reason itself (`bun run lint` refuses it).
- Commit message: the header only, `type(scope): subject`. One logical change per commit. No attribution.
- Never `--no-verify`, never plain `--force`, never push to `master`, never merge, never edit an issue, never commit `.env` or secrets. `.claude/hooks/guard.ts` refuses these; if it blocks you, report it.

## Code rules

Read [docs/conventions.md](docs/conventions.md) before writing Go, and use the words in [docs/glossary.md](docs/glossary.md). The essentials:

- Layers: `interfaces` → `application` → `domain` ← `infrastructure`. Lint enforces it.
- Use cases are `New<UseCase>` + `Execute`, one per file. Aggregates change only through their methods.
- `net/http` only. GORM stays in `infrastructure`; name the columns you update and lock rows you read to write.
- Store only hashes of tokens, codes and secrets; never log them.
- Add or upgrade a dependency only if your task says so.
- `contract/` and `fe/`: Effect, Effect UI; see conventions "Contract and app".
- Reference slice to copy: TODO, the first feature names it here.

## Commands

| Command | What |
|---|---|
| `bun scripts/verify.ts [--issue N --hash H] [--fast] [--all]` | the gate: path guard, `go mod tidy -diff`, build, lint, tests, then `tsc`, ast-grep and `bun test` |
| `go test ./be/path/...` | the tests of the Go packages you touched |
| `golangci-lint run ./be/path/...` / `golangci-lint fmt` | lint / format |
| `bun run --cwd fe test` / `bun run --cwd contract test` | the app's or the contract's tests |
| `bun test scripts/` | the agent-loop scripts' own tests |
