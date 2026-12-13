<p align="center">
  <img src="assets/hero.png" width="820" alt="peabody: a beagle with round glasses and a bow tie">
</p>

**A Socratic tutor's ledger.** Your coding agent teaches by asking questions; peabody keeps
the evidence, computes your level per subskill, and schedules reviews over days with FSRS.

It is a ledger, not a teacher: the teaching lives in the bundled skill, which any agent that
reads skills (Claude Code, OpenCode) loads when you ask it to teach you something.

## Why

Reading a good explanation feels like understanding. It isn't. peabody makes the agent ask
instead of tell, and makes every level depend on recorded evidence:

- A level rises only on two passes at or above it, one of them answered cold (`--recall`).
- Every pass carries your own words (`--quote`), so a pass can be checked.
- Two misses in a row, or one cold miss, drop a level; what you had must be earned again.
- Reviews are spaced over days by [FSRS](https://github.com/open-spaced-repetition/py-fsrs),
  the scheduler Anki uses. The Go port is tested against py-fsrs values.

The ledger trusts the tutor, so read a level as "what was recorded and survived", not "what you
know": the quote is the trail a human can audit later. `peabody stats` is the check on that — if
the cold-check rate is not going up, the ledger is recording sessions, not learning.

## Use

```
you (in your agent):   teach me go concurrency
agent:                 four diagnostic questions, a skill map, then one question at a time

two days later, in any terminal:

$ peabody
1 review due (~3 min)
  go concurrency  goroutines  due today

→ peabody study

$ peabody study        # opens your agent on today's reviews, then offers to continue
```

```
$ peabody map "go concurrency"
go concurrency  █·········  15%
  goroutines    ██████····  3/5  review in 2d
  channels      ··········  0/5  learning
  select        ··········  0/5  not started
```

`peabody stats` shows the cold-check and review pass rates, per week and per subskill. `peabody
help` lists every command. `map`, `due` and `stats` take `--json`; `due --count` prints a bare
number for a status bar.

## The nudge

`peabody nudge` prints one line when a review is due and nothing otherwise, so a hook can try
it on every start. `peabody setup --write` installs an OpenCode plugin that runs it once a day
and adds the line to your prompt, so the agent offers the review before anything else. For
Claude Code, add the same command as a `SessionStart` hook in `~/.claude/settings.json`:

```json
{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "peabody nudge"}]}]}}
```

For a passive reminder, put `peabody due --count` in your prompt or status bar. Peabody never
opens a window or sends a desktop notification on its own.

## Install

```bash
curl -fsSL https://github.com/lucasvidela94/peabody/releases/latest/download/install.sh | sh
```

The script downloads the latest release for Linux or macOS (amd64 or arm64), checks its
sha256, installs it in `~/.local/bin` and runs `peabody setup --write` to give the skill to
the agents it finds in `$HOME`. `--dir` (or `PEABODY_INSTALL_DIR`) changes the destination,
`--version` pins a release and `--no-setup` skips the skill.

Or with Go:

```bash
go install github.com/lucasvidela94/peabody@latest
peabody setup --write
```

`peabody update` replaces the binary with the latest release and refreshes the skill. A
release build checks once a day and updates itself; `{"update": "notify"}` in the config
turns that into a one-line notice and `"off"` disables it (`PEABODY_UPDATE` overrides).
Development builds never self-update. `peabody due` skips the check (it is the status-bar
command), and a failed check waits for the next day.

`peabody study` opens the agent named in `~/.config/peabody/config.json`
(`{"harness": "opencode"}`), or the first of `claude`, `opencode` on your `PATH`.
`--with` picks one for a single run. Data lives in `~/.local/share/peabody/peabody.db`;
`PEABODY_DATA` and `PEABODY_CONFIG` override both paths.

## Credits

The teaching method in [`SKILL.md`](SKILL.md) is adapted from Jane Street's
[`socratic-tutor`](https://github.com/janestreet/agent_skills/tree/master/socratic-tutor)
skill (MIT). peabody moves its skill map, evidence rules and spaced review out of the chat
and into a ledger that survives the session.

## License

MIT
