---
name: peabody-dev
description: How to add or change a peabody command end to end, with tests first. Contributor workflow for this repository.
disable-model-invocation: true
---

# peabody-dev

Use this when adding or changing something an agent or a user can invoke.
`AGENTS.md` is the contract; this is the order that keeps the slice small.

## The slice

1. **Red test.** Write the failing test through `app.run` with the fixed clock in
   `main_test.go`. Assert the text and, for agent-facing commands, the `--json` shape.
2. **Domain.** A pure rule (a level, a date, a schedule) goes in `internal/` and is tested
   through its public function. The CLI never computes a level or a due date.
3. **CLI.** Add the flag set and the command case in `main.go`. Output stays in `main`:
   `internal/` returns strings and errors. Reference: `cmdRecord` and `cmdDue`.
4. **Docs.** Update `usage` in `main.go`, the README, and `SKILL.md` when the agent calls
   the command.
5. **Gate.** `make check` (gofmt, vet, golangci-lint, tests -race), then `make agent-check`,
   then read the whole diff.

## Traps

- A level comes from `mastery.Level`, never from a stored value.
- Only a recall pass starts the FSRS calendar; later recall failures move it.
- Days count in the learner's time zone; timestamps are stored in UTC.
- Evidence without a verbatim quote is refused.
