# AGENTS.md

## What this is

`peabody` is a Go CLI that keeps a Socratic tutor's ledger: topics, subskills, evidence,
misconceptions and FSRS review dates. The agent teaches, guided by the embedded `SKILL.md`;
the CLI records and computes. It never teaches and never judges an answer.

## Commands

```bash
make check        # gofmt + vet + golangci-lint + tests -race (run before saying "done")
make race         # go test -race ./...
make agent-check  # gox bug-tier analyzers (skips errcheck: it wants a comment on every _ = drop)
make build        # ./peabody
make hooks        # install .githooks as the repo's core.hooksPath
```

## Map

```
main.go              CLI: flags, usage, output (no domain logic)
study.go             agent choice and launch for `peabody study`
skill.go             embeds SKILL.md and installs it in `peabody setup --write`
update.go            release download, checksum check and self-update
internal/mastery     the level rule: evidence -> level 0-5 (pure)
internal/fsrs        FSRS-6 scheduler, default parameters, no learning steps, no fuzz (pure)
internal/course      domain: record, due, focus, study prompt, text views
internal/store       SQLite for topics, subskills, evidence, notes
```

## Invariants

1. A level is computed from evidence by `mastery.Level`, never stored or set by hand.
2. Evidence without a verbatim quote is refused.
3. A recall pass starts the FSRS schedule and later recall evidence moves it; failures before
   the first pass and prompted evidence affect levels only.
4. `internal/fsrs` matches py-fsrs (`Scheduler(learning_steps=(), relearning_steps=(),
   enable_fuzzing=False)`): new expected values come from running py-fsrs, never from this code.
5. Days are counted in the learner's time zone; timestamps are stored in UTC.
6. The repo is English-only: code, strings, docs, commit messages.

## Rules

- No comments unless the code cannot say it, and no package-level mutable state.
- No printing from `internal/`: return strings; `main` writes them.
- Dependencies: stdlib and `modernc.org/sqlite` only.
- Tests go through public seams: `mastery.Level`, `fsrs.Next`, `app.run` with a fixed clock,
  and the argv `study` would launch. Every bug fix gets a test that fails without it.
- A new or changed command updates `usage` in `main.go`, the README, and `SKILL.md` if the
  agent calls it.
- No `utils`/`common`/`helpers` packages, no interface without two real implementations,
  no `init()`, no mutable globals.
- The end-to-end slice for a new command is in `skills/peabody-dev/SKILL.md`.
- Read the whole diff before calling it done. Green checks prove the asserted properties,
  not that the change is right; for a non-trivial change, ask a second agent to review it.
