# Scripting guide

This guide teaches you to write the JavaScript files that make a JuiceMUD world
do things. It assumes you know a little JavaScript and that you are a wizard on
a running server. For a complete list of functions and events, see the
[scripting API reference](scripting-api.md).

## Objects and scripts

Everything in the world is an *object*: a room, a sword, a rat, a player.
Each object:

- has an **ID**, shown as `#abc123` in wizard commands;
- sits **inside** one other object (its *location*), and may **contain**
  objects itself;
- is run by one **script file**. Many objects can share a file: a hundred rats
  can all run `/mobs/rat.js`;
- has its own **state**, a place where its script keeps what it needs to
  remember.

Script files live in the server's `src/current` folder. Their paths start with
`/` at that folder, so `src/current/mobs/rat.js` is `/mobs/rat.js`.

You make an object from a script with the wizard command `/create /mobs/rat.js`.

## Your first object

Save this as `/items/lamp.js`:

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

Type `/create /items/lamp.js`, then `look`, `rub`, and `look lamp`.

What happened:

- `addCallback(event, tags, function)` tells the server "when this event
  arrives, call this function".
- The server sends `created` once, when an object is made. That is the place
  to set an object up.
- `rub` is not a built-in command. When a player types a word the server
  doesn't know, it asks the objects nearby whether they handle it.
- `state.lit` is still there the next time the script runs, even after a
  server restart.

## The one rule you must know

**The whole file runs again every time an event is handled.** The server does
not keep your script in memory between events. For each event it:

1. runs the file from top to bottom,
2. calls the one function registered for the event,
3. saves `state`.

So ordinary variables are forgotten between events; only `state` survives. And
anything at the top level of the file happens again and again.

Keep the top level to `addCallback()` calls, and do the work inside them:

```javascript
// Good
addCallback('created', ['emit'], (msg) => {
    state.ticks = 0;
    state.timer = setInterval(5000, 'tick', {});
});

addCallback('tick', ['emit'], (msg) => {
    state.ticks++;
});
```

```javascript
// Bad: starts a new timer every time any event is handled
state.timer = setInterval(5000, 'tick', {});

addCallback('tick', ['emit'], (msg) => {
    state.ticks = (state.ticks || 0) + 1;
});
```

Top-level code is fine when repeating it does no harm, such as setting a fixed
description. The built-in `genesis.js` does this.

If an object already existed before you added set-up code, it will never get
`created` again. Guard the set-up instead:

```javascript
if (!state.ready) {
    state.ready = true;
    state.ticks = 0;
}
```

Scripts run in JavaScript's strict mode. What a script declares at its top
level (`var`, `let`, `const`, functions) belongs to that run only; other
objects' scripts can't see it.

A run may take at most 200 milliseconds. After that the server stops it, and
its changes to `state` are not saved.

When you save a changed file, each object using it runs the new code the next
time it is used.

## Events and tags

An event has a name and a *tag*. The tag says where the event came from. A
callback only receives events whose tag is in its list.

| Tag | The event came from |
|---|---|
| `command` | The player who *is* this object typed it. |
| `action` | A player in the same room typed it, or a player inside this room typed it. |
| `emit` | The server, a timer, or another script. |

The tags keep players from faking events. A player can type `created`, but
that arrives as a `command` or `action`, never as an `emit`, so a callback
registered for `['emit']` won't run.

### How a typed command is handled

When a player types a line, the server takes the first word as the event name
and looks for something to handle it, in this order:

1. Wizard commands, if the player is a wizard.
2. The player's own object, with tag `command`.
3. The objects the player named in the rest of the line, with tag `action`.
4. The room the player is in, with tag `action`.
5. The room's exits. If the word, or the whole line, names an exit, the
   player tries to go there.
6. The other objects in the room, with tag `action`, in no fixed order.
7. The built-in commands `look` and `scan`.

The search stops at the first object that has a callback for the word. What
the callback returns does not matter.

Step 3 is what makes `open chest` open the chest and not something else that
also handles `open`. Objects are named the same way as for `look`: by a word of
their name, a `*` pattern, or a quoted full name. When two things match, the
player picks one with a number, as in `open 1.door`; without the number,
neither is treated as named. Players can only name what they can perceive.

The callback receives `{Name, Line, CallerID}`: the first word, the whole line,
and the ID of the player who typed it.

```javascript
// In /user.js: every player can now type "say hello there"
addCallback('say', ['command'], (msg) => {
    var words = msg.Line.replace(/^say\s+/, '');
    print('You say: ' + words);
});
```

```javascript
// A statue that answers whoever touches it
addCallback('touch', ['action'], (msg) => {
    emit(msg.CallerID, 'message', {Text: 'The stone is cold.'});
});
```

## Describing things

`setDescriptions` takes a list. The first entry's `Short` is the object's name.

```javascript
setDescriptions([{
    Short: 'rusty sword',
    Long: 'A sword covered in rust.',
}]);
```

The game puts "a" or "an" in front of names. For a proper name, add
`Unique: true` so it says "Gandalf" and not "a Gandalf".

Entries can be hidden behind a skill check. Players only see the entries they
pass:

```javascript
setDescriptions([
    {Short: 'ordinary rock', Long: 'A plain gray rock.'},
    {
        Short: 'glittering rock',
        Long: 'Something sparkles in a crack in the rock.',
        Challenge: {Skills: {perception: true}, Level: 50},
    },
]);
```

If every entry is hidden and the player passes none, they don't see the object
at all.

## Rooms and exits

A room is an object that contains others and has exits. Each exit leads to
another object's ID.

```javascript
// /rooms/cellar.js
addCallback('created', ['emit'], (msg) => {
    setDescriptions([{Short: 'Damp cellar', Unique: true, Long: 'Water drips from the ceiling.'}]);
    setExits([{
        Descriptions: [{Short: 'up'}],
        Destination: 'genesis',
    }]);
});
```

`genesis` is the ID of the starting room. Other objects get random IDs when
they are created.

A new room starts inside whatever room you are standing in. Find its ID with
`/tree`, then go there with `/enter #<id>`. Typing `up` takes you back.

Players use an exit by typing its name. A one-word name may be followed by
other words (`north quickly`). A name of several words, like `heavy door`,
must be typed exactly.

Exits can have two skill checks:

```javascript
setExits([{
    Descriptions: [{Short: 'heavy door'}],
    Destination: 'abc123',
    UseChallenge: {Skills: {strength: true}, Level: 60, Message: 'The door will not budge.'},
    TransmitChallenge: {Skills: {perception: true}, Level: 30},
}]);
```

- `UseChallenge` must be passed to go through. `Message` is shown on failure.
- `TransmitChallenge` makes it harder to notice things on the other side.

To make a secret exit, put a `Challenge` on the exit's description, as with any
other description.

## Talking to players and other objects

- `print(text)` writes to the terminal of the player who is this object. It
  does nothing for other objects.
- `emit(id, event, data)` sends an event to one object. It arrives a moment
  later with tag `emit`.
- A player's terminal shows any `message` event sent to them that has a `Text`:

  ```javascript
  emit(playerId, 'message', {Text: 'The merchant nods at you.'});
  ```

- `emitToLocation(roomId, event, data)` sends an event to everything in a
  room and in the rooms next to it, except the sender. Receivers get the data
  wrapped as `{Data, Perspective}`, where `Perspective` says whether it
  happened in their own room or beyond one of their exits.

  Because of the wrapping, `emitToLocation(room, 'message', {Text: ...})` does
  **not** print on players' terminals. Send your own event name and let the
  player script print it:

  ```javascript
  // Sender
  emitToLocation(getLocation(), 'heard', {Text: 'A bell rings.'});

  // In /user.js
  addCallback('heard', ['emit'], (msg) => {
      if (msg.Perspective.Here) {
          print(msg.Data.Text);
      } else {
          print('From somewhere nearby: ' + msg.Data.Text);
      }
  });
  ```

Both `emit` and `emitToLocation` take an optional challenge as a last
argument. Only receivers who pass it get the event.

## Timers

```javascript
setTimeout(5000, 'explode', {});               // once, in 5 seconds
state.timer = setInterval(5000, 'tick', {});   // every 5 seconds
clearInterval(state.timer);                    // stop it
```

Timers send an event to the object that set them. They are saved, so they
survive restarts. Repeating timers can't be faster than once a second, and an
object can have at most 100.

A repeating timer's callback gets `{Data, Interval}`. `Data` is what you
passed to `setInterval`. `Interval.Missed` tells you how many turns were
skipped because the server was down.

## Reacting to movement

When something enters, leaves, or is created or removed, the objects that can
perceive it get a `movement` event with `{Object, Source, Destination}`.
`Source` and `Destination` are IDs, or `null` when the object was just created
or removed.

```javascript
// A shopkeeper who greets arrivals
addCallback('movement', ['emit'], (msg) => {
    if (msg.Destination === getLocation()) {
        emit(msg.Object.ID, 'message', {Text: 'Welcome to my shop!'});
    }
});
```

`movement` depends on perception: an object that fails to notice a sneaking
thief gets no event. When a container must know exactly what it holds, use
`received` and `transmitted` instead. The container always gets those.

Players see a line such as "A rat scurries south" when something moves. Set
the verb with `setMovement({Active: true, Verb: 'scurries'})`. The
[API reference](scripting-api.md#events-the-server-sends) covers how to
replace that line completely (`renderMovement`) and how to stop or redirect a
player's own move (`handleMovement`).

## Making and removing objects

```javascript
var id = createObject('/mobs/rat.js', getLocation());
moveObject(id, someRoomId);
removeObject(id);
removeObject(getId());   // an object may remove itself
```

One object can create at most 10 objects a minute. An object that still
contains others can't be removed.

A new object gets a `created` event with `{CreatorID}`: the ID of the object
that called `createObject`, or of the wizard who typed `/create`.

## Sharing code between files

A line that says `// @import` followed by a path pulls another file in before
this one:

```javascript
// @import /lib/util.js
// @import ./helpers.js

addCallback('greet', ['command'], (msg) => {
    print(util.greet('traveller'));
});
```

- Paths starting with `/` count from the script folder. Paths starting with
  `./` or `../` count from the importing file.
- The line must contain nothing else. A comment after the path breaks it.
- Each file is included once, even if several files import it.
- Files may not import each other in a circle.

Imported files are simply pasted in front, so they share one space of names
with the importing file.
A common way to avoid name clashes:

```javascript
// /lib/util.js
var util = util || {};
util.greet = function(name) { return 'Hello, ' + name + '!'; };
```

## Finding out what went wrong

- `log(...)` writes to the object's debug console. See it with `/debug <target>`.
  Errors in the script show up there too.
- `/inspect <target>` shows an object's state, descriptions, exits, skills,
  and registered callbacks.
- `/emit` sends a test event to an object.
- `/stats errors recent` lists the latest script errors across the world.

All of these are described in [wizard commands](wizard-commands.md).
