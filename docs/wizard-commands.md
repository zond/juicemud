# Wizard commands

Wizards are users who are trusted to build the world. They get extra commands
that all start with `/`. This page lists them.

To become a wizard, an owner must run `/addwiz <your username>`. See
[Running a server](running-a-server.md#making-yourself-the-owner) for how the
first owner is made.

## Commands everyone has

| Command | What it does |
|---|---|
| `look` or `l` | Describe the room you are in. |
| `look <target>` | Describe one thing. |
| `scan` | Describe your room and the rooms next to it. |
| an exit name, such as `north` | Go through that exit. |

The short forms `n`, `s`, `e`, `w`, `ne`, `nw`, `se`, `sw`, `u`, and `d` work
for exits named `north`, `south`, and so on.

Any other word you type is offered to the objects around you, which may react
to it. See [how commands are handled](scripting-guide.md#how-a-typed-command-is-handled).

## Pointing at things

Many commands take a *target*: the thing to act on. You can write a target in
these ways:

| You write | It means |
|---|---|
| `torch` | The thing here whose name contains the word "torch". |
| `dust*` | A name or word matching the pattern. `*` stands for any letters. |
| `"dusty tome"` | The thing whose whole name is "dusty tome". |
| `1.torch` | The second torch, when several match. Counting starts at `0`. |
| `self` | Yourself. |
| `#abc123` | The object with that ID, wherever it is. Wizards only. |
| `#` | The outermost object, which contains the whole world. Wizards only. |

Names are matched against things in your room, and the room itself. If several
things match and you don't pick one by number, the game asks you to.

Capital letters count first: `Pip` means Pip and not an apple pip. If nothing
matches that way, the game looks again without caring about capitals, so `pip`
still finds Pip when he is the only one.

Every object has an ID. `/tree` and `/inspect` show them.

## Creating and removing

| Command | What it does |
|---|---|
| `/create <script path>` | Make a new object in your room, run by that script. Example: `/create /items/lamp.js`. |
| `/remove <target>...` | Delete objects. An object that contains other objects can't be removed; empty it first. You can't remove yourself or the room you are in. |

## Moving things and yourself

| Command | What it does |
|---|---|
| `/move <target>` | Bring the target to your room; use its `#id`, since names only find things that are already here. If it is already here, push it out to whatever contains your room. |
| `/move <target>... <destination>` | Put one or more targets inside the destination. |
| `/enter <target>` | Go inside the target. Rooms are objects too, so `/enter #<room id>` takes you to any room. |
| `/exit` | Step out of your room into whatever contains it. |

## Looking inside

| Command | What it does |
|---|---|
| `/inspect [target]` | Show everything the server knows about the target. Without a target, shows you. |
| `/inspect <target> <path>` | Show one part. Example: `/inspect #abc123 Skills.perception`. |
| `/tree [target]` | List what the target contains. Without a target, lists your room. |
| `/tree [target] -r [depth]` | Also list what those things contain, and so on. Depth is 5 unless you give one. |
| `/ls [path]` | List script files and folders. After each file is the number of objects using it. Given a single file, lists the objects using it. |
| `/ls [path] -r [depth]` | Also list sub-folders. Depth is 10 unless you give one. |

## Changing things

| Command | What it does |
|---|---|
| `/setstate <target> <path> <value>` | Change one value in the target's remembered `state`. |
| `/skills [target]` | Show the target's skills. Without a target, shows yours. |
| `/skills <target> <skill> <theoretical> <practical>` | Set a skill's two levels. |

In `/setstate`, the path is a list of names joined by dots, like `Door.Locked`.
Use `.` as the path to replace the whole state. The value is read as JSON
(`42`, `true`, `"text"`, `{"A": 1}`); anything that isn't valid JSON is taken
as plain text.

```
/setstate #abc123 Door.Locked true
/setstate #abc123 Greeting "Well met"
/skills #abc123 perception 50 30
```

What the two skill levels mean is explained in the
[skill system](skill-system.md).

## Testing scripts

| Command | What it does |
|---|---|
| `/emit <target> <event> <tag> <json>` | Send an event to an object, as if the game had sent it. The tag is `emit`, `command`, or `action`. |
| `/debug [target]...` | Start showing you what the target's script writes with `log()`, and its errors. Without a target, debugs yourself. |
| `/undebug [target]...` | Stop showing it. |
| `/intervals` | List every repeating timer in the world. |
| `/intervals <object id>` | List one object's repeating timers. |
| `/intervals clear <interval id>` | Stop a repeating timer. |

When you start debugging an object you first see what it logged recently: up
to 64 lines, no older than 10 minutes.

```
/emit #abc123 tick emit {}
/emit self message emit {"Text": "Hello!"}
```

## Monitoring

`/stats` shows how the server and the scripts are doing.

| Command | What it shows |
|---|---|
| `/stats` | A summary: how many scripts run, how fast, how many fail. |
| `/stats errors [summary\|categories\|locations\|recent]` | Script errors, grouped in different ways. |
| `/stats perf [summary\|scripts\|slow]` | Script speed. |
| `/stats scripts [sort] [n]` | The top `n` script files. |
| `/stats script <path>` | One script file in detail. |
| `/stats objects [sort] [n]` | The top `n` objects. |
| `/stats object <id>` | One object in detail. |
| `/stats intervals [sort] [n]` | The top `n` repeating timers. |
| `/stats users [filter] [sort] [n]` | The user list. |
| `/stats flush` | Whether saving to disk is working. |
| `/stats reset` | Forget all statistics and start counting again. |

For scripts, objects, and intervals, `sort` is one of `time`, `execs` (number
of runs), `slow`, `errors`, or `errorrate`.

For users, `filter` is `all`, `owners`, `wizards`, or `players`, and `sort` is
`name`, `id`, `login` (most recent first), or `stale` (longest absent first).

## Owner commands

Only owners can use these.

| Command | What it does |
|---|---|
| `/addwiz <username>` | Make a user a wizard. |
| `/delwiz <username>` | Make a wizard an ordinary player again. |
| `/deluser <username>` | Delete a user and their character. Owners can't be deleted, and you can't delete yourself. |

A change made with `/addwiz` or `/delwiz` takes effect the next time that user
logs in.
