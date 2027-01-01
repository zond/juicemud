# CLAUDE.md

Rules of engagement for AI agents working in this repository. This file holds
rules only. Project overview lives in `README.md`, everything else in `docs/`.

## How to behave

- Give honest, direct advice and opinions. If a request, a design, or existing
  code is a bad idea, say so and say why, before doing the work. Don't soften a
  problem into a suggestion, and don't agree just to be agreeable.
- Say what you don't know. Mark guesses as guesses. Never claim something works
  unless you ran it; if you could not build or test, say that plainly.
- Report problems you notice outside the task (bugs, stale docs, dead code)
  rather than silently ignoring or silently fixing them.
- Push back on scope creep, including your own. Do what was asked, then stop.

## Code

The goal is clean, maintainable, minimal code.

- Write the least code that solves the problem. No speculative features, no
  abstractions with a single user, no configuration nobody asked for.
- Prefer deleting code to adding it. Remove dead code, unused parameters, and
  stale files instead of leaving them "just in case" - git remembers.
- Reuse what exists before writing something new. Look first.
- Keep functions short and single-purpose. If a function needs section
  comments to be readable, split it.
- Follow the patterns of the surrounding code, unless they are the thing being
  fixed.
- Never edit generated files (`structs/schema.go`, `structs/decorated.go`,
  `storage/dbm/schema.go`, `storage/dbm/decorated.go`). Change the `.benc`
  schema and run `go generate`.
- Go structs never have JSON rename tags (`json:"name"`). The only JSON tag
  allowed is `omitempty`, on fields that can be unset or nil.
- When creating JSON from Go, use proper structs, not `map[string]any`, and
  keep the Go PascalCase field names.
- Data passed to scripts follows the rules in `docs/development.md`
  ("Data passed to scripts").
- Always fix hints reported by gopls.

## Comments

- Comments explain *why*, never *what*. The code already says what it does.
  Good subjects: a non-obvious constraint, a trade-off, a lock ordering, a
  rejected alternative, a risk that was accepted.
- Delete comments that restate the code, and never leave comments that narrate
  a change ("now uses X", "moved from Y").
- Exported identifiers get a doc comment. So does any function whose name
  can't fully describe its behavior. A doc comment states the contract:
  what callers may rely on and what they must do.
- A comment that has become wrong is a bug. Fix it in the same change.

## Testing

- New behavior comes with unit tests. A bug fix comes with a test that fails
  without the fix.
- Test behavior through the public surface of the package, not implementation
  details, so refactors don't break tests.
- Cover edge cases and error paths, not only the happy path.
- Run `go test ./...` before calling work done. If the tests can't run in your
  environment (the build needs the tkrzw C++ library), say so explicitly.
- Never weaken, skip, or delete a test to make it pass. If a test is wrong,
  explain why and fix the test.

### Integration tests

- Integration tests use the SSH interface for all interaction with the server,
  because that is how players and wizards use the game. Direct calls on the
  test server or client objects are allowed only where going through SSH would
  be unreasonably difficult or messy.
- Never sleep for a fixed time to wait for something. Wait for a notification,
  or if that is impossible, poll in a loop with a short sleep.

## Documentation

All documentation is written in clear, plain language: short sentences, common
words, concrete examples, no marketing tone, no jargon without an explanation.
The closer a document is to a new developer or a regular user, the stricter
this rule is.

- `README.md` is the front page for new users: what the project is, how to get
  it running, a small taste of how the engine works, and links into `docs/`.
  It is held to the strictest standard. It must not grow into a reference
  manual; details belong in `docs/`.
- `docs/` holds the detailed documentation, one file per subject. Guides for
  server operators and wizards are held to nearly the same standard as the
  README. Internal design documents may be more technical, but must still be
  plain.
- `CLAUDE.md` holds rules for agents and nothing else.
- Documentation must match the code. Check claims against the source before
  writing them down - names, limits, defaults, and payload shapes all drift.
  Never document behavior that isn't implemented without clearly marking it
  as planned.
- Update the README and the relevant `docs/` file in the same change that makes
  them out of date. Remove redundant or outdated text instead of adding to it.
- State each fact in one place and link to it from elsewhere.

## Workflow

- Commit at natural boundaries: not so often that the history is noise, not so
  seldom that a commit is hard to understand.
- Commit messages say what changed and why.
- Every change gets an adversarial review before it is committed: a
  fresh agent that did not write it, and is not told what to conclude,
  tries to find what is wrong with it. Fix what it finds, or say why not.
- Every change must leave a coherent structure that can be defended. If it
  only works as a special case next to the existing rules, change the
  rules or drop the change.
- Every change must keep to three ideals that hold for the whole project:
  cheap to run, open to scripts, and working with sane defaults when
  nothing is configured.
- Review the whole rule system the engine supports, skills and combat
  together, at regular points and not only change by change: at least
  each time a build step in `docs/combat-system.md` is about to be marked
  accepted. Look for rules that do the same job in different ways, rules
  that cannot name their purpose, and text that no longer matches the
  code. Put what is found in `docs/combat-issues.md`. The agent that
  directs the work does this review itself, by reading the code and the
  documents, and does not hand it to a helper: it is the one that has to
  keep the whole in its head.

### Go MCP server

- If there is no gopls MCP server, run `claude mcp add gopls -- gopls mcp` to
  install it.
- Run `gopls mcp -instructions` to learn how to use it.
