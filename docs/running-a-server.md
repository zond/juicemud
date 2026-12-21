# Running a server

This guide is for the person who installs and looks after a JuiceMUD server.

## What you need

- **Go** 1.24 or newer.
- **tkrzw**, a C++ database library. The server stores the world in it. Install
  it from your package manager or from <https://dbmx.net/tkrzw/>. The build
  finds it through `pkg-config`, so `pkg-config --cflags tkrzw` must work.
- A C/C++ compiler, because parts of the server (tkrzw and the V8 JavaScript
  engine) are linked in as native code. V8 itself comes bundled with the Go
  dependency; you don't install it separately.

## Building

```bash
go build -o juicemud ./bin/server
go build -o juicemud-admin ./bin/admin
```

## Starting

```bash
./juicemud
```

Options:

| Option | Default | Meaning |
|---|---|---|
| `-ssh` | `127.0.0.1:15000` | Address and port players connect to. |
| `-dir` | `~/.juicemud` | Where the server keeps all its data. |
| `-logfile` | (none) | Write the server log to this file instead of the terminal. The file is rotated, see below. |

By default the server only accepts connections from the same machine. To let
others in, listen on all addresses: `./juicemud -ssh 0.0.0.0:15000`.

On its first start the server creates the data directory, an SSH host key, a
starting room called `genesis`, and four starter scripts.

## Connecting

```bash
ssh -p 15000 localhost
```

The server asks whether to log in or create a user. It has its own user list
and passwords; your system SSH username and keys are not used.

## Making yourself the owner

There are three kinds of users:

- **Players** can play.
- **Wizards** can also build the world with [wizard commands](wizard-commands.md).
- **Owners** are wizards who can also promote, demote, and delete other users.

A new server has no owner, and there is no command that creates the first one.
You have to mark your user as owner directly in the user database:

1. Connect and create your user as described above.
2. Run this on the server machine (it needs the `sqlite3` tool), replacing
   `yourname`:

   ```bash
   sqlite3 ~/.juicemud/sqlite.db \
     "UPDATE User SET Owner = 1, Wizard = 1 WHERE Name = 'yourname';"
   ```

3. Log out and back in. There is no logout command; close the SSH connection.

From then on you can make other users wizards from inside the game with
`/addwiz <username>`.

## The data directory

| Path | Contents |
|---|---|
| `sqlite.db` | Users and password hashes. |
| `objects.tkh` | Every object in the world. |
| `queue.tkt` | Events waiting to happen (timers, delayed messages). |
| `intervals.tkt` | Repeating timers. |
| `sourceObjects.tkt` | Which objects use which script file. |
| `gametime` | The game clock. It stands still while the server is down. |
| `audit.log` | A record of logins, failed logins, and admin actions, one JSON entry per line. |
| `privKey`, `sshPubKey` | The server's SSH host key. |
| `control.sock` | Socket used by `juicemud-admin`. Exists only while the server runs. |
| `src/` | The world's script files. See below. |

To back up a server, stop it and copy the whole directory.

The audit log and the server log file are rotated: when one reaches 100 MB it
is renamed with a timestamp and compressed, and a new file is started. The 10
newest old files are kept, for at most a year.

## Script files

The scripts that drive the world are ordinary files under `src/` in the data
directory. The server reads them from `src/current`, which is a link to a
version directory:

```
~/.juicemud/src/
├── current -> v0.1.0
└── v0.1.0/
    ├── boot.js      runs once every time the server starts
    ├── empty.js     runs the outermost container that holds everything
    ├── genesis.js   runs the starting room
    └── user.js      runs every player
```

Edit these files with any editor. An object notices that its file changed the
next time it handles an event; there is nothing to restart.

The [scripting guide](scripting-guide.md) explains how to write them.

### Releasing a new version of the world

There are two ways to get new scripts onto a running server.

**The simple way: pull in place.** Make `src/current` a git checkout of your
world and run `git pull` in it. Objects pick up changed files the next time
they handle an event. Nothing else is needed.

This is fine for small worlds, with these limits:

- The change is not applied in one step. For a moment during the pull, some
  files are new and some are old.
- Nothing checks the result. If the pull deletes a file that objects still
  use, those objects keep running their old code until the server stops, and
  then the server refuses to start until the file is back.

**The careful way: version directories.** Change the whole world in one step,
with a check first and an easy way back.

1. Put the new scripts in a new directory next to the old one:

   ```bash
   cd ~/.juicemud/src
   git clone --depth 1 <your world repository> v0.2.0
   ```

2. Point `current` at it:

   ```bash
   ln -sfn v0.2.0 current
   ```

3. Tell the running server to switch:

   ```bash
   juicemud-admin switch-sources
   ```

Before switching, the server checks that every script file used by an existing
object is present in the new directory. If something is missing it refuses and
tells you what:

```
Error: missing source files:
  /room.js (3 objects)
  /player.js (1 objects)
```

After a successful switch, each object loads its new code the next time it
handles an event.

To go back, point `current` at the old directory and run
`juicemud-admin switch-sources` again.

`juicemud-admin` options:

- `juicemud-admin switch-sources <path>` switches to a specific directory
  instead of `src/current`. A relative path is relative to the data directory.
- `juicemud-admin -socket <path> ...` is needed when the server runs with a
  `-dir` other than the default: use `<dir>/control.sock`.

The server also refuses to *start* if an object's script file is missing.

### Working on a world as a team

A setup that works well: keep the world's scripts in a git repository. Each
builder runs a private server on their own machine, with `src/current` linked
to their checkout, and tries changes there. Finished changes are merged in the
repository and released to the real server with the steps above.

```bash
./juicemud -dir ./testworld          # first start creates ./testworld/src
ln -sfn /path/to/my/checkout ./testworld/src/current
```

The checkout must contain `boot.js`, `empty.js`, `genesis.js`, and `user.js`.
Restart the test server after changing the link.

## Server settings

A few settings are stored in the game itself, as the state of the outermost
object. In wizard commands that object is written `#`.

```
/inspect # State                      show all settings
/setstate # Spawn.Container <id>      choose the room where new users start
```

If no starting room is set, or the chosen one no longer exists, new users
start in `genesis`.

Skill settings are also stored here. Scripts change them with
`setSkillConfig()`, see the [scripting API reference](scripting-api.md#skill-settings).

## Keeping an eye on the server

Wizards can watch the server from inside the game with `/stats`, described in
[wizard commands](wizard-commands.md#monitoring).

The server saves changes to disk about once a second. If saving starts to
fail, wizards see a warning when they log in and their prompt changes from
`> ` to `[!]> `. `/stats flush` shows the details. Treat this as urgent:
changes made while saving fails are lost if the server stops.

## Known limits

- Scripts are stopped after 200 milliseconds per run, and an object's saved
  state may be at most 1 MB. There is no limit on the memory a script uses
  while it runs, so only give wizard rights and script access to people you
  trust.
- `juicemud-admin` is not password protected. Anyone who can read and write
  `control.sock` (by default only the user running the server) can use it.
