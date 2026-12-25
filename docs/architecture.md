# Architecture

How the server is put together. Read this before changing the Go code.

## The big picture

```
   players (SSH)
        │
        ▼
┌──────────────────┐   commands,    ┌──────────────────┐
│  game            │   events       │  js              │
│  sessions,       │ ─────────────▶ │  runs scripts in │
│  commands,       │ ◀───────────── │  V8              │
│  script API      │   API calls    └──────────────────┘
└──────────────────┘
        │
        ▼
┌──────────────────┐
│  storage         │   objects, event queue, intervals,
│                  │   users, audit log, script files
└──────────────────┘
```

A player's line of text becomes an event. An event makes one object's script
run. The script calls back into the game to change the world. Changes are
saved by the storage layer.

## Packages

| Package | Job |
|---|---|
| `bin/server` | The server program. Reads options and starts `server`. |
| `bin/admin` | The `juicemud-admin` program. Talks to the running server over a socket. |
| `bin/pipe` | The `juicemud-pipe` program. Bridges a game session to a file and a fifo, for scripts and agents. |
| `bin/combatsim` | Runs many fights without a server and reports how they ended. Used to check the combat rules. |
| `server` | Starts and stops everything: storage, game, SSH listener, admin socket. |
| `game` | The engine. Logins, command handling, the functions scripts can call, movement, script statistics. |
| `js` | Runs one script once in V8 and returns its new state, registered callbacks, and return value. |
| `js/imports` | Resolves `// @import` lines into one combined source. |
| `structs` | The data types (objects, skills, challenges, exits, events) and the rules that work on them: skill checks, what a viewer can perceive, combat damage. |
| `storage` | Everything saved on disk: objects, users, script files, audit log. |
| `storage/dbm` | Typed wrappers around the tkrzw database files, including the write-behind object store. |
| `storage/queue` | The saved, time-ordered event queue and the game clock. |
| `lang` | English helpers: articles, plurals, lists. |
| `crypto` | Creates the SSH host key. |
| `decorator` | Code generator used by `go generate`. |
| `loader` | A small tool that dumps all objects to a JSON file or loads them back. |
| `integration_test` | Tests that drive a real server over SSH. |

## Objects

An object (`structs.Object`) holds its ID, location, content, state (a JSON
string), script path, descriptions, exits, skills, and the set of callbacks its
script registered last time it ran.

Objects form a tree. The root has the empty ID `""` and contains everything.
Its state holds the server settings (`structs.ServerConfig`).

The fields are defined in `structs/schema.benc`. From that file the build
generates the binary encoding (`schema.go`) and locked getters and setters
(`decorated.go`). Code outside the generated accessors that touches
`Object.Unsafe` directly must hold the object's lock.

## How a script run works

`game.run` in `game/processing.go` is the single path for running an object's
script:

1. Take the object's JS lock, so one object never runs two scripts at once.
2. If the event has no registered callback on the object, and the script file
   hasn't changed since the object last ran, stop. This is why the object
   stores its callbacks: most events are rejected without starting V8.
3. Load the script with its imports resolved.
4. Run the whole script, then the matching callback, in a V8 isolate borrowed
   from a pool (one isolate per CPU). The time limit is 200 ms.
5. Store the new state, callbacks, and script timestamp on the object.

The V8 contexts in the pool are reused, because creating one costs far more
than running a typical script. To keep one run's top-level names out of the
next run, each script is wrapped in a strict-mode function. A script can still
leak on purpose, by writing to `globalThis` or changing built-in objects.

Because the whole script runs each time, a script is stateless code plus a
JSON state. That makes live code updates trivial: the next run simply uses the
new file. The cost is that every event pays for parsing and running the file.

Because the contexts are reused, everything a run hands from V8 to Go is
released when the run ends. Otherwise the leftovers would slowly fill the heap.

V8 gives no way (through the Go binding used) to limit a script's memory. The
time limit and the 1 MB state limit are the only defences, so script authors
have to be trusted. The comment in `js/js.go` has the details.

## Events

Events that should happen later go into the queue (`storage/queue`): a
database ordered by time. A single loop pops due events and hands them to a
pool of 64 workers, each of which runs the target object's script. When all
workers are busy the loop waits, which keeps load bounded.

`emit`, `setTimeout`, and movement notifications all go through the queue.
Player commands do not: they run directly in the player's session.

Repeating timers are stored separately (`storage/intervals.go`). Each firing
is a queue event; after it runs, the next one is queued. On start, the server
re-queues intervals and counts the turns that were missed.

Queue time is *game time*: a clock that is saved every second and continues
from where it stopped when the server restarts. Skill decay and recharge use
the same clock, so downtime doesn't make characters forget things.

## Commands

For each line a player types, `Connection.Process` in `game/connection.go`
tries in order: wizard commands, the scripts around the player
(`objectAttempter`), then the built-in `look` and `scan`. The script order is
described in the
[scripting guide](scripting-guide.md#how-a-typed-command-is-handled).

## Perception

What a player sees is never the raw world. `Filter` methods in `structs`
produce a copy of a room, or of a room and its neighbours, containing only the
descriptions and exits the viewer passes the skill checks for. `look`, `scan`,
and target matching all work on filtered copies. Movement and
`emitToLocation` use the same checks to decide who gets an event.

The rules are in [skill-system.md](skill-system.md).

## Storage

| What | Where | Why there |
|---|---|---|
| Objects | tkrzw hash file | Looked up by ID, very often. |
| Event queue, intervals, script-to-objects index | tkrzw tree files | Need ordered keys. |
| Users | SQLite | Small, and listed and sorted in several ways. |
| Audit log | Text file, one JSON entry per line | Append-only, easy to read with other tools. |
| Scripts | Plain files | Edited with normal tools, kept in git. |

Objects are held in memory while in use and written behind: changed objects
are flushed to disk about once a second, all together. A crash can lose the
last second of changes. Failed flushes are retried with growing delays, and
reported to wizards.

The script-to-objects index lets the server answer "which objects use this
file?", which `/ls` shows and which the missing-file checks at start-up and in
`switch-sources` rely on.

## Users and security

- Passwords are stored as Argon2id hashes.
- Failed logins are slowed down per username.
- Wizard and owner are flags on the user. Wizard commands are only offered to
  wizards; owner-only actions are checked again in `storage`.
- The admin socket has no password. It is protected by file permissions only.
- Scripts are trusted code. Anyone who can write script files can do anything
  a script can do.

## Combat

An early draft of bodies, body parts, damage types and wounds exists in
`structs`. Nothing in the script API or the commands uses it yet.
[combat-system.md](combat-system.md) is the design, with a build list at the
end that says what exists.
