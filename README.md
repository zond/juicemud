# JuiceMUD

JuiceMUD is a game server for text-based multiplayer worlds (a MUD,
"Multi-User Dungeon"). Players connect with any SSH client and type commands.
Everything in the world - rooms, items, creatures, players - is an object
driven by a small JavaScript file that you can edit while the server runs.

The server is written in Go. The world is written in JavaScript.

## What you get

- **SSH login.** No special client needed: `ssh` is enough.
- **A scriptable world.** Each object runs a JavaScript file. Save the file
  and the object picks up the new code the next time it does something.
- **A world that survives restarts.** Objects, their state, and their timers
  are stored on disk.
- **Skills and challenges.** What a character can see and do can depend on
  skills that improve with use and fade when neglected.
- **Tools for world builders.** Trusted users ("wizards") get commands to
  create, inspect, move, and debug objects from inside the game.

Combat is being built. See the [combat design](docs/combat-system.md) for what
exists so far.

## Quick start

You need Go and the [tkrzw](https://dbmx.net/tkrzw/) C++ library installed.
[Running a server](docs/running-a-server.md) has the details.

```bash
# Build the server and the admin tool
go build -o juicemud ./bin/server
go build -o juicemud-admin ./bin/admin

# Start the server. It listens for SSH on 127.0.0.1:15000
# and keeps its data in ~/.juicemud
./juicemud
```

Then connect from another terminal:

```bash
ssh -p 15000 localhost
```

Choose `create user`, pick a name and a password, and you are standing in the
starting room. Try `look`.

To build things you need to be a wizard. The first wizard has to be set up by
hand, which is described in
[Running a server](docs/running-a-server.md#making-yourself-the-owner).

## A taste of scripting

World files live in `~/.juicemud/src/current/`. Create `lamp.js` there:

```javascript
addCallback('created', ['emit'], (msg) => {
    state.lit = false;
    setDescriptions([{Short: 'brass lamp', Long: 'A dented brass lamp. It is dark.'}]);
});

addCallback('rub', ['action'], (msg) => {
    state.lit = !state.lit;
    setDescriptions([{
        Short: 'brass lamp',
        Long: state.lit ? 'A dented brass lamp, glowing warmly.' : 'A dented brass lamp. It is dark.',
    }]);
});
```

As a wizard, type `/create /lamp.js` in the game. A brass lamp appears in the
room. Anyone in the room can now type `rub`, and `look lamp` shows whether it
is lit.

Three ideas carry most of the engine:

1. **Objects contain objects.** A room contains players and items; a player
   contains their belongings.
2. **Objects react to events.** `addCallback` says which events an object
   handles. Events come from player commands, from other objects, and from
   timers.
3. **`state` is remembered.** Whatever a script puts in `state` is saved and
   is there the next time the script runs.

The [scripting guide](docs/scripting-guide.md) explains these properly.

## Documentation

| If you want to... | Read |
|---|---|
| Install, run, and maintain a server | [Running a server](docs/running-a-server.md) |
| Build a world from inside the game | [Wizard commands](docs/wizard-commands.md) |
| Learn to write object scripts | [Scripting guide](docs/scripting-guide.md) |
| Look up a script function or event | [Scripting API reference](docs/scripting-api.md) |
| Understand how skills and challenges are calculated | [Skill system](docs/skill-system.md) |
| See the combat design and its progress | [Combat system](docs/combat-system.md) |
| Understand how the server is put together | [Architecture](docs/architecture.md) |
| Work on the Go code | [Development](docs/development.md) |

## License

See [LICENSE](LICENSE).
