# Development

For people working on the Go code. Read [architecture.md](architecture.md)
first for how the pieces fit.

The rules for code, comments, tests, and documentation are in
[CLAUDE.md](../CLAUDE.md). They are written for AI agents but apply to
everyone.

## Setting up

You need Go 1.24 or newer, a C/C++ compiler, and the tkrzw library. See
[Running a server](running-a-server.md#what-you-need).

If you use [Nix](https://nixos.org/), `nix develop` in the repository gives you
a shell with all of it, and you can skip installing anything by hand.

```bash
go build ./...
```

## Tests

```bash
go test ./...                          # everything
go test ./structs                      # one package
go test -v ./structs -run TestLevel    # one test
go test ./integration_test             # only the integration tests
```

Unit tests sit next to the code they test. The integration tests in
`integration_test/` start a real server and drive it over SSH, the way players
and wizards do.

## Playing the game from scripts

`juicemud-pipe` connects to a server over SSH and turns the session into two
files. Everything the game prints is added to an output file. Every line
written to a fifo is typed into the game. This lets a script or an AI agent,
which can't use an interactive terminal, try things out in a running game.

```bash
go build -o juicemud-pipe ./bin/pipe
./juicemud-pipe -addr 127.0.0.1:15000 -in game.in -out game.out &

echo "login user" > game.in
echo "myname"     > game.in
echo "mypassword" > game.in
echo "look"       > game.in
tail game.out
```

It does not check the server's host key, so only use it against your own test
servers. Stopping the program logs the user out.

## Data passed to scripts

Scripts see Go data as JSON. To keep that predictable for script authors:

- Build every payload from a named Go struct with a doc comment, never from a
  `map[string]any`. The struct is the documentation of the payload.
- Don't rename fields with JSON tags. Scripts see the Go field names, so every
  name starts with a capital letter.
- A field that holds an object's ID ends in `ID` (`CallerID`, `ObserverID`).
  A field that holds a whole object is named for what it is (`Subject`).
  Fields that mirror an object's own fields keep those names: `Location`,
  `Source`, and `Destination` hold IDs.
- An event has one payload shape, whoever sends it.
- Values that handlers return to the server follow the same rules
  (`{Message: '...'}`).
- When a payload changes, update [scripting-api.md](scripting-api.md) in the
  same change.

## Changing the data types

Objects and the other saved types are defined in `.benc` schema files:

- `structs/schema.benc`
- `storage/dbm/schema.benc` (test types only)

After changing one, regenerate the Go code:

```bash
go generate ./structs ./storage/dbm
```

This needs the `bencgen` tool, version 1.1.3. Newer versions use a different
schema syntax.

```bash
go install github.com/deneonet/benc/cmd/bencgen@v1.1.3
```

It produces two files per package, which you must never edit by hand:

- `schema.go`: the binary encoding.
- `decorated.go`: a wrapper type with a lock and locked getters and setters,
  made by `decorator/decorator.go`. A getter of a map or a list returns a
  copy, one level deep, so the caller can read it after the lock is let go.
  What the entries point to is still shared: replace such things whole,
  never write into them.

Saved data has no version number. Only add fields with new numbers; never
reuse or renumber existing ones, or existing worlds will not load.

## Dumping and loading objects

`loader` copies all objects between a data directory and a JSON file. Stop the
server first.

```bash
go run ./loader -dir ~/.juicemud -backup -data objects.json
go run ./loader -dir ~/.juicemud -restore -data objects.json
```

Restoring only adds objects that don't exist yet. It does not include users or
script files.

## Open work

- [TODO.md](TODO.md): known issues and research.
- [simplification-todo.md](simplification-todo.md): code that should be
  simplified.
- [combat-system.md](combat-system.md): the combat design, with a build list.
