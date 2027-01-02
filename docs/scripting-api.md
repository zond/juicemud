# Scripting API reference

Everything a script can call, and every event the server sends. For an
introduction, read the [scripting guide](scripting-guide.md) first.

In this page, "this object" means the object whose script is running.

## Callbacks

### `addCallback(event, tags, handler)`

Call `handler` when an event named `event` arrives with one of the `tags`.

- `event`: string.
- `tags`: list containing any of `'emit'`, `'command'`, `'action'`.
- `handler`: function taking the event's data.

An object has one handler per event name. Registering the same name again
replaces the earlier handler.

### `removeCallback(event)`

Stop handling `event`.

## State

### `state`

A global object. Whatever it holds when a run ends is saved, and loaded again
before the next run. It must be convertible to JSON, and may be at most 1 MB.
Otherwise the run fails, and the previously saved state is kept.

## Output

### `print(text)`

Write a line to the terminal of the player who is this object. Does nothing if
no player is connected to this object.

### `log(...values)`

Write to this object's debug console, which wizards read with `/debug`.

## This object

| Function | Returns or sets |
|---|---|
| `getId()` | This object's ID. |
| `getLocation()` | ID of the object this one is inside. |
| `getContent()` | The objects inside this one, as `{id: true, ...}`. |
| `getDescriptions()` / `setDescriptions(list)` | List of [Description](#description). |
| `getExits()` / `setExits(list)` | List of [Exit](#exit). |
| `getSkills()` / `setSkills(map)` | Skills by name. See [Skill](#skill). |
| `getLearning()` / `setLearning(bool)` | Whether this object's skills change with use. New objects start with `false`; the built-in `user.js` turns it on for players. |
| `getMovement()` / `setMovement(m)` | How this object's moves are shown. See [Movement](#movement). |
| `getSourcePath()` / `setSourcePath(path)` | The script file running this object. |

A setter replaces the whole value and keeps nothing of the old one:

| Call | What is left |
|---|---|
| `setSkills({climbing: {...}})` | Only `climbing`. Every skill not named is dropped. |
| `setDescriptions([...])`, `setExits([...])` | Only the entries given, and in each only the fields given. |
| `setMovement({Verb: 'hops'})` | `Active` is `false`. |
| `setMovement({Active: true})` | `Verb` is empty. |

To change one thing, get the value, change it and set it. The two calls are
not one step: what a roll did to the skills in between (a new skill, training,
the time a skill was last used) is undone by the set.

A setter refuses `null`, `undefined`, `NaN` and anything that cannot be
written as JSON, and keeps the old value. To empty a value, set `{}`, `[]`
or `''`.

There are no setters for location and content. Use `moveObject`.

### `getNeighbourhood()`

Returns this object's surroundings in full:

```javascript
{
    Location: {
        Container: {...},              // the room this object is in
        Content: {id: {...}, ...},     // everything in that room
    },
    Neighbours: {                      // one entry per exit of the room
        destinationId: {Container: {...}, Content: {...}},
    },
}
```

Each `{...}` is a whole object as `/inspect` shows it. This is not filtered by
skill checks: the script sees everything, hidden or not.

## Other objects

### `createObject(scriptPath, locationId)`

Make a new object inside `locationId`, run by `scriptPath`. Returns its ID. The
new object gets a `created` event. Limited to 10 calls a minute per object.

### `removeObject(id)`

Delete an object. Fails if the object contains others, or if it is this
object's location. An object may remove itself.

### `moveObject(id, destinationId)`

Put an object inside another. If the moved object is a connected player, they
are shown their new surroundings.

### `emit(id, event, data, [challenge])`

Send an event to one object. It arrives about a tenth of a second later with
tag `emit`. Fails if the target doesn't exist. With a
[Challenge](#challenge), the event is dropped unless the target passes it.

### `emitToLocation(locationId, event, data, [challenge])`

Send an event to every object in a location and in the locations its exits
lead to, except this object. With a [Challenge](#challenge), only objects that
pass receive it; exits' `TransmitChallenge` adds to the difficulty for
neighbouring locations.

Receivers get:

```javascript
{
    Data: ...,                         // what you sent
    Perspective: {Here: true}          // it happened where the receiver is
              // {Here: false, Exit: {...}}  beyond that exit of the receiver's room
              // {Here: false, Exit: null}   nearby, direction unknown
}
```

## Timers

### `setTimeout(ms, event, data)`

Send `event` to this object once, `ms` milliseconds from now.

### `setInterval(ms, event, data)`

Send `event` to this object every `ms` milliseconds. Returns an interval ID.
`ms` must be at least 1000. An object can have at most 100 intervals.

The handler gets:

```javascript
{
    Data: ...,                         // what you passed
    Interval: {ID: '...', Missed: 0},  // Missed: turns skipped while the server was down
}
```

### `clearInterval(intervalId)`

Stop an interval started by this object.

Timers are saved and survive restarts. Time is game time, which stands still
while the server is stopped.

## Skill settings

Settings are per skill name and apply to the whole game. How they are used is
described in the [skill system](skill-system.md).

### `getSkillConfig(name)`

Returns `{Recharge, Reuse, Forget}`. A skill that has no settings of its own
returns the defaults: `Recharge` 0, `Reuse` 0, `Forget` 5184000 (60 days).

- `Recharge`: seconds until the skill is fully ready after use.
- `Reuse`: how much of the skill is available when used again immediately,
  from 0 to 1.
- `Forget`: seconds without use until the practical level has lost half of
  what can be forgotten. Half the theoretical level is never forgotten, so a
  skill at 20 of 20 is at 15 after this time.

### `setSkillConfig(name, config)`

Set a skill's settings. Pass all three fields. Pass `null` to go back to the
defaults.

These two functions are also available in `boot.js`.

## Data shapes

Every name the server gives to a script starts with a capital letter, exactly
as shown: in the data shapes below, in event data, and in what handlers return.
A name ending in `ID` holds an object's ID; a name without it holds the whole
object.

### Description

```javascript
{
    Short: 'golden key',               // name, shown in lists
    Long: 'A small golden key.',       // shown when looked at
    Unique: false,                     // true for proper names: no "a"/"an"
    Challenge: {...},                  // optional: needed to perceive this entry
    Tags: [],                          // free for scripts to use
}
```

### Exit

```javascript
{
    Descriptions: [{Short: 'north'}],  // first Short is what players type
    Destination: 'room-id',
    UseChallenge: {...},               // optional: needed to go through
    TransmitChallenge: {...},          // optional: makes perceiving through it harder
    Tags: [],                          // free for scripts to use
}
```

### Challenge

```javascript
{
    Skills: {perception: true},        // which skills are tested
    Level: 50,                         // how hard it is
    Message: 'You fail to notice.',    // optional: shown on failure where relevant
}
```

With several skills, the average of them is used.

### Skill

```javascript
{Name: 'perception', Theoretical: 50, Practical: 30, LastUsedAt: 0, LastBase: 0}
```

`Theoretical` is the best level the object has reached. `Practical` is its
current level, which falls without practice. The other two fields are
bookkeeping for the server.

### Movement

```javascript
{Active: true, Verb: 'scurries'}
```

With `Active: true`, observers see a standard line using the verb, such as "A
rat scurries south". With `Active: false`, the server asks this object's
`renderMovement` handler for the line instead.

## Events the server sends

All of these arrive with tag `emit`, except typed commands.

| Event | Sent to | When | Data |
|---|---|---|---|
| a typed word | see the [guide](scripting-guide.md#how-a-typed-command-is-handled) | A player types a line. Tag is `command` or `action`. | `{Name, Line, CallerID}`: the first word, the whole line, and the ID of the player who typed it |
| `created` | The new object | It was created. | `{CreatorID}`: ID of the object that called `createObject`, or of the wizard who ran `/create` |
| `connected` | A player's object | The player logs in, or the user is first created. | `{Remote, Username, ObjectID, Cause}`; `Cause` is `'login'` or `'create'` |
| `message` | Any object | A script emits it. If the receiver is a connected player, `Text` is printed on their terminal. | `{Text}` |
| `movement` | Objects that perceive the mover | Something moved, appeared, or was removed nearby. | `{Object, Source, Destination}`; the last two are IDs or `null` |
| `received` | A container | Something was put in it. Always sent. | `{Object}` |
| `transmitted` | A container | Something left it. Always sent. | `{Object}` |
| `renderMovement` | The moving object | A player sees it move, and its `Movement.Active` is `false`. | `{ObserverID, Source, Destination}` |
| `handleMovement` | A player's object | The player uses an exit and passed its `UseChallenge`. | `{Exit, Score}` |
| `renderExitFailed` | The room | A player failed an exit's `UseChallenge`. | `{Subject, Exit, Score, Challenge, BlamedSkill}` |
| `exitFailed` | The room | Same, sent afterwards. | same |

### `renderMovement`

Return `{Message: '...'}` with the line the observer should see. `Source` and
`Destination` are perspectives as in `emitToLocation`
(`{Here, Exit}`), or `null` when the observer can't see that end of the move.
If the handler is missing, fails, or returns nothing, the standard line is
used.

```javascript
setMovement({Active: false, Verb: ''});

addCallback('renderMovement', ['emit'], (msg) => {
    if (msg.Source && msg.Source.Here) {
        return {Message: 'The ghost fades away.'};
    }
    return {Message: 'A chill runs down your spine as a ghost appears.'};
});
```

### `handleMovement`

If a player's object handles this event, the server does not move the player.
The handler decides, and moves the player itself if it wants to. If the
handler throws an error, the player is moved as usual.

```javascript
addCallback('handleMovement', ['emit'], (msg) => {
    if (state.stuck) {
        print('You struggle but cannot move!');
        return;
    }
    moveObject(getId(), msg.Exit.Destination);
});
```

### `renderExitFailed` and `exitFailed`

`renderExitFailed` runs first. Return `{Message: '...'}` to choose what the
player is told. If the room has no such handler, the player sees the exit's
`UseChallenge.Message`.

`exitFailed` is sent afterwards so the room can react, for example by telling
others.

In the data, `Subject` is the player's object, `Exit` the exit, `Score` how
badly they failed (zero or below), and `BlamedSkill` one of the challenge's skills,
picked at random with weaker skills more likely.

```javascript
addCallback('renderExitFailed', ['emit'], (msg) => {
    return {Message: 'Your ' + msg.BlamedSkill + ' is not up to the task.'};
});
```

## Limits

| Limit | Value |
|---|---|
| Time for one run of a script | 200 ms |
| Size of saved `state` | 1 MB |
| `createObject` calls | 10 a minute per object |
| Shortest `setInterval` | 1000 ms |
| Intervals per object | 100 |
| Import chain depth | 100 files |
| Files in one import tree | 1000 |
