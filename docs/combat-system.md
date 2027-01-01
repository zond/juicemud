# Combat system

**This document is a plan.** It describes how combat is meant to work. The
rules are built and simulated step by step; the [build list](#build-list)
at the end says which, and what is still missing.

What is built so far cannot be reached from the game: scripts have no
functions for it and nothing in the server calls it. It runs in tests and in
the simulation program.

Combat is built on the skill system. Read
[skill-system.md](skill-system.md) first.

## Design goals

1. **The engine owns the rules, wizards own the content.** Combat maths runs
   in Go. Wizards describe bodies, weapons, armour and damage types as data.
   Scripts are for flavour and exceptions, not for the normal path.
2. **It works with almost no setup.** Give an object a body and health and it
   can be hurt. Give it something to attack with and it can fight. Every
   further layer is optional.
3. **Everything is a skill.** Combat has no stats of its own. Speed, attack,
   defence, armour use and recovery all come from the skill system, so
   fighters improve by fighting and tire by repeating. The goals of the skill
   system itself are in [skill-system.md](skill-system.md#design-goals).
4. **Bodies are real.** Any shape can fight: a person, an octopus, a car.
   Parts have their own health, can be disabled, bleed and be cut off, and
   what happens to a part changes what its owner can do.
5. **Fights run in real time.** There are no rounds. Each attack has its own
   timing, set by skill. Any number of fighters can attack any number of
   targets, and a target need not fight back.
6. **Choices have a price.** A stance, a second target, a heavy weapon in one
   hand: each helps when done well and hurts when done badly.
7. **Gear wears out.** Weapons and armour lose condition as they work.
8. **No skill level can break the maths.** Skill results have no upper limit,
   so combat maps them to bounded effects. A roll is made at level 2,900
   at most: not far above that the numbers no longer fit.
9. **It is cheap to run.** Values are worked out when needed instead of by
   timers, and no script runs while an attack is worked out.
10. **Death belongs to the world.** The engine reports it. Scripts decide
    what it means.
11. **It can be simulated.** Whole fights can be run in a tool, with a fake
    clock and a chosen source of randomness, and without a server, players
    or waiting. This is how the rules are checked: run many fights and see
    that they end the way a reasonable person would expect.

Two tests apply to every rule in the design.

**Every rule serves a purpose.** Each rule must follow from a well-founded
assumption about how fighting works. A rule that cannot name its assumption
does not belong.

**Simple and logical first.** A rule that is easy to state and follows from
the others is less likely to break something nobody wrote down.

Open questions are listed in [combat-issues.md](combat-issues.md).
What the numbers are tuned towards, and the research behind it, is in
[combat-targets.md](combat-targets.md).

Three rules follow from the goals and apply to every part of the design.

**No data means nothing special.** An object with no part records is whole
and healthy. A config with no healing challenge does not heal. Nothing is a
weapon unless a wizard says so. Objects and configs store only what differs
from the plain case.

**Time.** A value that is a known function of time is lazy: stored as a few
numbers and worked out when read. If something must happen when such a value
crosses a threshold, the moment is worked out in advance and put in the event
queue, and its condition is checked again when it comes due. Everything else
is simply an event. All events are in the queue. There are no tickers and no
sleeping background tasks. All stored times are game time, the engine's clock
that stops while the server is down.

**Maps for unique things.** If something must be unique, it is stored in a
map keyed by it. A list is only for things where duplicates are intended,
such as wounds. Order is not a reason for a list: use a sort field. Wherever
the order of walking a map can change an outcome or what a player sees, the
keys are walked in sorted order.

## Rolls

Every skill-based effect in combat is a roll, so every skill used in a
fight trains and tires. The one rule that reads a level without rolling is
the choice of the [main attack](#distance).

A roll is made against one of two things: an opponent's roll, or a fixed
level such as the weight of a weapon or the awkwardness of a suit of mail.
A set of skills plus a fixed level is a *challenge*, as in the skill system.

Three things recur below.

- **Modifiers are skill levels.** Anything that makes a roll better or worse
  is a number of levels added to the skill level before the roll. Ten levels
  always means ten times better.
- **Two kinds of modifier.** A *skill modifier* is broad: it changes one
  skill for everything the fighter does with it, as a hurt foot lowers
  footwork. It counts for less where that skill is rolled together with
  others. See [skill modifiers](skill-system.md#skill-modifiers). A *roll
  modifier* is narrow: it changes only the rolls of the actions it is
  about, and is not averaged with anything. Distance, a weapon in too few
  hands or on [hurt legs](#hurt-legs), damaged gear, a stance, the defence penalty, what a weapon
  takes off the defences against it, moving before a shot, what effort,
  handicaps, aiming and protecting cost, the opening after a parry, a
  blow coming from the side or behind and being [held](#holds) are of
  this kind. The narrow kind is
  used wherever a rule can say which actions it means: a hurt hand hampers
  the weapon it [holds](#holding), not swordsmanship.
- **Quality.** Where a roll decides "how well", its score is squeezed into a
  number from 0 to 1, with 0.5 for an even result. This is the roll's
  *quality*.

Every roll in combat turns into an effect in one of seven ways. Which one
depends on what the skill is to the action.

| The skill... | Rule | Used for |
|---|---|---|
| is what the action is made of | **Amount.** The skills are rolled together, and the roll is the amount. | The force of an attack, and what a parry, dodge or block, or the warding off of a [hold](#holds), takes off it |
| pulls against someone else's | **Contest.** Both roll. The winner's lead, as a share of both rolls together, says how far things move their way: not at all on an even result. | Footwork |
| is needed, but does not make the action better | **Requirement.** No cost at an even roll or better, rising to a written penalty at the worst roll. | Effort, multi wielding, multi targeting, armour use |
| buys a gain at a price | **Trade.** The gain is as written at an even roll, nothing at the worst and double at the best. The price is the other way round. | Stances, aiming, protecting |
| can spare what it uses | **Finesse.** Nothing up to an even roll, rising towards a written share the better it is. | Weapon wear (from the force of the attack roll), armour deflection (from the same roll as armour use) |
| sets how fast, between two ends | **Rate.** The quality picks a place between the slowest and the fastest. For healing the slowest is not at all, and for taking a stance the fastest is no time. | Healing, time to take a stance |
| sets how fast or how much, with no top | **Stretch.** An even roll gives the written speed or damage. Each level better is worth the same share more, and each level worse the same share less: ten levels are 26%, and a hundred are ten times, which is also the most a roll can do. The hundred is one number in the combat rules, and damage has its own, 40. | The time a blow takes, movement speed, damage by power |

One effect is not a roll's own: a parry that stops a blow outright
leaves the attacker [open](#phases) for a fixed number of levels. It
follows from the result of rolls already made, and nothing more is rolled.

A challenge that is not written means no roll, and counts as an even one:
a requirement costs nothing, a trade applies as written. The exception is
[healing](#healing): a body with no healing challenge does not heal.

Rolls are made at the moment of the action they affect:

| Roll | When |
|---|---|
| Attack | Once per attack |
| Footwork | Once each time the [movement](#distance) of two who contest a distance is worked out, if they do not want to go the same way and either is [pressed](#distance), and so once per step, 1.5 seconds, between the same two, or sooner after one has won their way out of reach. |
| Parry, dodge, block | Once each per attack that reaches them. Against a [hold](#holds) the warding off it names is rolled in place of the parry, and there is no block |
| Effort | Once when a blow begins, once per blow defended against, and once each time a fighter's [movement](#distance) is worked out and they move or struggle, if the body has an effort challenge. Each attack, parry or block with a weapon in too few hands counts for more |
| Power | Once per blow that gets through, if the attack names power skills |
| Speed | Once when a blow begins, to time it |
| Movement speed | Once each time a fighter's [movement](#distance) is worked out and they move, the loser of the footwork too |
| Armour use | Once per layer, per hit that reaches it with a damage type the layer protects against |
| Multi wielding | Once when a blow begins, except with the main attack, while attacking with more than one part |
| Multi targeting | Once when a blow begins, except with the main attack, while attacking more than one target |
| Healing | Once per hit taken |
| Stance | Once per attack made if the stance changes attacks, once per attack received if it changes a defence the fighter has, and once when the stance is taken |
| Aim | Once per attack made while aiming at parts |
| Protect | Once per attack received while protecting parts |

## An attack

### Force

The attacker rolls once, at their skill level for that attack plus modifiers.
The result is the attack's *force*.

Each attack has written damage per damage type. That is the damage of an
unopposed blow. A [critical hit](#critical-hits) does more, and so does
a blow with more [power](#damage) behind it.

### Effort

Fighting is work, and more work the more a fighter carries. A body type may
have an *effort challenge*: normally the fighter's stamina against a level
for fighting with nothing wielded or worn. A body without one never tires.

Every weapon type and every piece of armour has a *load*: how much work it
is to fight with, where 1 is as much again as fighting bare. The loads of
everything the fighter wields and wears are added up, and the total raises
the level of the challenge. A load of 1 doubles the work, which is 3
levels; a load of 9 is 10 levels. A suit that covers several parts counts
once, and a broken item weighs what a whole one does. A natural attack
has no load: the body's own level is for fighting bare. A shield is carried
while attacking and mail while parrying, so the one challenge is used for
everything a fighter does in a fight.

It is rolled once for every blow, when it begins, once for
every blow defended against, however many defences the blow gets
through, and once by each fighter who [moves or struggles over the
distance](#distance) each time their movement is worked out. What it
costs comes off the roll it belongs to: for a blow, its attack roll.
Timing a blow takes none. One
roll covers all the defences against a blow: warding it off is one
piece of work.

It is a [requirement](#rolls), with a written penalty: how many levels
being worn out can cost at most.

- An even roll or better changes nothing.
- A worse one lowers the attack, every defence against that blow, the
  footwork roll, or the speed roll of one who only moves, by more the
  worse it is, up to the penalty.

Work tires by the time it takes. Each piece of work covers a stretch of
time, and a fighter pays for the part of it they have not paid for
already. A second of it is one [use](skill-system.md#actions) of the
effort skills.

| Work | The stretch it covers |
|---|---|
| A blow, for the attacker | From when it begins until it lands, as [rolled](#timing) when it begins |
| Warding off a blow | From when it lands, for as long as the blow took |
| Warding off a [missile](#missiles) | A second from when it lands, or the time of the shot if that is less: it presses nobody, and the time is the shooter's own |
| Moving | From now for as long as the movement worked out now lasts, see [distance](#distance) |
| A struggle over the distance | From now for a step, 1.5 seconds, for both, or until the winner is as far as they won if that is out of the reach of both |

Standing at the distance one wants is no work.

So a fighter in the thick of it tires by the clock, whatever they do in
those seconds. A move during a blow is paid for once, and so are an
arrow between two blows and a second blow in the same instant.
Many opponents wear a fighter down by making the fight long and leaving
no pause in it, not by each costing more.

A fighter remembers only the time they have paid up to, so all work is
paid for ahead, from the moment it is rolled: a blow when it begins,
moving when it is worked out, warding off when the blow lands. Stamina
does not come back during work. One who is stopped early has paid for
a little they did not do, and the next work they do is free for as
long. That holds for the effort skills only.

What tiredness costs a blow is rolled when it begins, with its time,
and kept for the blow: it comes off the attack roll when it lands.
Warding off is rolled when the blow lands, so a defender who did
nothing else while it was on its way has rested for that time.

A blow is not begun at a target out of reach, so nothing is rolled or
paid for it. One that is begun and falls short was swung all the same:
its attack skills are rolled, and train as by a blow at an equal. Aim
and stance are not rolled for it.

Stamina is an ordinary skill with a long recharge time, and a reuse near
1, so that a second of work takes little of it. With the reuse of 0 that a skill
has when none is set, any work spends it all. A rested fighter
with trained stamina almost never rolls below even. Each use wears stamina
down a little, and when it has sunk to the level of the challenge half the
rolls cost something. So tiring does nothing for a while and then weighs on
every attack and defence, and a higher stamina level lasts longer.

A weapon held in fewer parts than it wants is more work: with one
[missing part](#holding) the time of the blow is added once more, with
two twice, and with half a part by half. That is on top of the seconds
the fighter pays for anyway, so it costs the same whatever else they
did in them. Warding off with it adds the time of the blow in the same
way, for each parry or block the blow gets to: for a missile, its
second. It makes no roll harder
now, but wears stamina down, so the fighter tires sooner.

Stamina is kept out of the skill lists of the attack and the defences.
Skills rolled together are averaged, which would make stamina count as
much as the weapon skill at all times.

### Distance

Each attack has a *best distance* in metres: about 0.6 for a dagger, 1.2 for
a sword, 2.5 for a long spear.

A room has no shape, so a fight gets a flat floor of its own, the
*plane*: each fighter has a place on it, two numbers in metres, and the
distance between two is the straight way between their places. So the
distances between many fighters agree with each other, a step back
from a swordsman is a step away from the one beside him too, and one
can be [surrounded](#surrounding). What the plane does not show is
left out: it has no walls and is as large as the fight needs, nobody
is in anybody's way, and two can walk through each other.

A distance measured on the plane is never quite exact, so the rules
take two distances within a thousandth of a millimetre of each other
for the same: nobody steps that far. That holds wherever a measured
distance meets a limit: what a fighter wants, a reach and the range of
an attack. It holds between the limits too: a reach and a wanted
distance that close are the same place, wherever the two fighters
start from.

[The fight](#the-fight) brings a fighter onto the plane when they
first take a target. The plane knows no sides, so where a newcomer
stands is for whoever runs the fight to say. If they say nothing, the
newcomer comes in the start distance of the combat rules from the one
they are to fight: people who meet are a few steps apart whatever they
hold, and that distance is 3 metres. In the simulation a team comes in
side by side, a metre apart, that far from the enemy. Whoever runs
the fight can also set a fighter down at a place at any time. That is
not walking there, so it does not spoil an attack that is
[spoilt by moving](#missiles). A script function for placing
fighters is planned with the [server wiring](#build-list).

Where a fighter is on the plane is worked out, not stored again and
again. Each has a place, a velocity and a time until which they move
so, and where they are at any moment takes no event. When two who are
moving will be at a given distance is worked out directly, so the
moment a target comes into reach can be put in the
[queue](#attacks-in-the-queue) ahead of time.

A fighter moves for one opponent: the target of their main attack, or
if they [flee](#fleeing) the nearest pursuer they are not
[clear](#fleeing) of. One who flees [keeps theirs](#fleeing) for a
step. One who
does not flee wants that opponent at the best distance of their main
attack. Their other attacks are made from wherever that leaves them. Two *contest* a
distance when each is the one the other moves for. Their movement is
then worked out together. The distance between two is settled along
the straight way between them, as if nobody else were there.

Working out a fighter's movement rolls how they move from now on:

- If both are where they want to be, nothing is rolled and nobody
  moves. Two swordsmen spend effort on distance only to get to each
  other. Where one wants to be is a distance and, with several on one
  opponent, a side of them: see [surrounding](#surrounding).
- A fighter is *pressed* while inside the reach of a weapon the
  opponent holds, which is its best distance and its outer band
  together, unless it is a [missile](#missiles) or the
  opponent [flees](#fleeing). If the two
  do not want to go the same way and either is pressed, footwork
  decides. Both roll their footwork skills. The winner goes towards the
  distance they want: not at all on an even result, nearly all the way
  on a much better one. Nobody wins more than their *stride* so, 2
  metres for a body type that names none, however far off they want to
  be: an archer with a sword at their throat gets out of its reach a
  stride at a time, like anybody. The loser gives ground against
  that, less the more clearly they lost: as far as the distance changes if they nearly
  held, and not at all if they lost outright. The winner goes that far
  more. So both move, and the two end up further along the way
  the winner went: one who closes follows the loser back, one who backs
  off is followed. That holds for a *step*, 1.5 seconds, one number in
  the combat rules, and then it is rolled again. If the step is over
  before the distance is what the winner won, it has not changed as
  far. If what the winner won is out of the reach of both, footwork
  decides no longer once they are there, and the movement of the two
  is worked out again at that moment: one who backed out of reach to
  get away turns and runs, and the pursuer runs after them.
  Either can win, so a spear fighter can keep backing away from a knife
  fighter.
- A pressed fighter who wins and closes gets 80% as far. They do it
  inside the reach of the other's weapon, so a long weapon is easier to
  keep at its distance than to get inside of.
- Otherwise nothing is in anybody's way, and each moves at their
  *speed* towards the distance they want, with no footwork rolled. A
  weapon is only in the way of someone its holder wants to keep off.
  One who has the distance they want keeps it, as far as they are quick
  enough. So an archer who backs away from a swordsman is caught if the
  swordsman is quicker, and nobody holds off a runner by footwork from
  20 metres away.
- That movement lasts until the first of the two has the distance they
  want, or one of them comes to the edge of a reach, and no longer than
  a step. Then it is worked out again. One who runs at a weapon whose
  holder backs away so stops at the edge of its reach: getting inside
  it is for footwork.
- If the opponent does not contest the distance with this fighter, the
  fighter goes where they want, and the opponent keeps moving as they
  were.
- A body with no footwork skills moves like any other, and rolls its
  footwork at level 0.

A body moves on the parts that carry it. A person's feet do. One with
no speed left cannot move: [hurt legs](#hurt-legs) and being
[held](#holds) each take a share of it, and a body type with no such
part, a crate or a plant, has none. Neither can one who is
unconscious. One who cannot move stands where they are, rolls no
footwork and cannot flee. Whoever fights them picks the distance.

A fighter's movement is worked out again when its time is up, when what
they want changes, when the reach of the weapon they are up against
changes, and when the one they move for was set moving anew. A blow
that lands moves nobody.

Footwork is rolled in one case only: two who move for each other want
the distance changed different ways, one of them is pressed, and no
struggle between them stands. What it decided stands until its time is
up, a step at the most, whatever either of the two wants meanwhile:
one who turns to flee in the middle of it, or picks another opponent,
moves for that when the time is up, and until then moves for and faces
the one they struggle with. It ends sooner only if one of the two
leaves the fight, passes out or is set down somewhere else: then both
are worked out again. Everything else that is worked out again rolls a
new pace at the most.

A blow can change how fast somebody is, though: a wound to a
[leg](#hurt-legs), or a [hold](#holds) that takes or ends, changes the
share of their speed a fighter has left at once. So does passing out
or coming to. The fight acts on each when it happens, and rolls
nothing for it:

- One whose speed changes on the way goes on to where they were going
  from where they are, and is there as much later or sooner. So one
  who is slowed and then let go has lost time and no ground, and
  nobody runs past the place they were going to. One who is held fast
  is stopped on the way, and goes on when they can again.
- If footwork decided how they move, that is all: the other goes on
  as they went, and the struggle stands until its time is up. The
  distance can then be up to a step's worth off what the footwork won.
- If nothing was in their way, their movement is worked out again at
  once, and so is that of those who move for them, such as a pursuer.
  That rolls a new pace and no footwork, unless the two now struggle
  and did not before.

Speed that comes back by degrees, as a leg heals, is not acted on when
it happens: it counts the next time the fighter's movement is worked
out for another reason. Three things are known ahead, and the fight
looks when they are due: an effect that slows ends, one who cannot
move has the use of a part back by healing, and one who passed out
comes to.

A change the fight did not make and was not told of, such as an effect
a script puts on, is seen the next time the fight is settled for any
reason if it decides whether the fighter can move at all. Otherwise it
is seen when the caller says that something has changed, or when the
fighter's movement is next worked out, which is within a step for one
who moves.

Speed is one server setting: the skills rolled for it, `running` unless a
wizard names others, and the metres per second of an even roll, 5.3,
about what an armed man was measured to run. A better roll is faster and
a worse one slower, by the [stretch](#rolls) rule. Backing away goes at
70% of it, as running backwards was measured to. The speed is rolled
each time a fighter's movement is worked out, and holds until the next
time. Hurrying is work: each fighter who moves rolls their
[effort](#effort), and what it costs comes off the speed roll.
[Hurt legs](#hurt-legs) and a [hold](#holds) take their share off the
speed that was rolled. After
footwork it has come off the footwork roll, and is not taken again. Scripts
are planned to get the same roll, for travel or sprinting.

Each attack works in a band of distances around its best one. The band
has two numbers, both in metres:

- *Outer* is how much further away than the best distance the attack
  still reaches.
- *Inner* is how much closer than the best distance the attack is as bad
  as it is at the end of its reach.

The attack roll is lowered for the distance that is still wrong. At
either edge of the band it loses the *edge penalty*, 6 levels. The loss
grows with the square of how far off the distance is: half way to an edge
costs a quarter of the penalty, 1.5 levels, and twice as far as the inner
edge costs four times, 24 levels. So a weapon is nearly as good a little
off its best distance and falls off quickly after that.

The two sides are not alike. A weapon cannot hit what it cannot touch:
no blow is begun at a target beyond the outer edge. A blow that was
begun in reach and lands with the target beyond it falls short, and the
defender does not have to parry, dodge or block. So stepping back out
of reach is a defence of its own, and it costs the attacker the blow.
Closer than the inner edge the attack is only worse and worse, since a
cramped weapon can still be shortened, or cut with.

The inner number is what tells weapons apart once an opponent is past the
point. A sword still cuts up close, so its inner band is wide. A spear in
two hands can slide shorter, less well. A spear in one hand cannot. An
attack that names no band gets 0.5 m outer and 1.2 m inner, which suits a
sword. A fist or a dagger is best closer than 1.2 m, so with that inner
band it never loses much for being too close. A server that sets a default
band to 0 turns that side off: such an attack then loses nothing there,
and with no outer band it reaches anywhere.

The edge penalty, the two default band numbers, the closing pace, the
backing pace, the defence penalty, the
[opening after a parry](#phases), the
[behind penalty](#surrounding), the [recovery](#timing) share, the
two [stretch](#rolls) numbers, the step and the start distance are the server's
*combat rules*: a wizard
can set them, and a server that sets none gets these values.

A fighter with several attacks wants one distance, that of their main
attack, and contests it with the target of that attack. A swordsman does
not step in to punch: the fist waits until the fight is within its reach.
While it waits it rolls nothing.
The main attack is the one the fighter can expect the most damage from:
its written damage, critical damage included, at the level they have
learnt its skills to, less what a bad grip and [hurt legs](#hurt-legs)
cost the weapon. A [hold](#holds) counts as no damage, so it leads
only when nothing else does. A dagger master leads
with the dagger though a sword hits harder. Of equals it is the one whose
part comes first in sorted order. Nothing is rolled for the choice, and
tiredness, a worn weapon and whatever raises or lowers a skill for a
time do not change it, so the lead does not move from blow to blow.
Letting a fighter choose is not designed. A spear and a dagger against
one fighter always have one of the two at the right distance.

### Surrounding

Several who fight the same opponent spread out evenly around them.
One place is straight in front of the opponent, where the one the
opponent moves for is, and the rest are even round from it: opposite
for two, a third of the way round on either side for three. The
attackers take the places in the order they already stand in, so each
works out the same places and nobody has to plan it.

A fighter who is not held up by a footwork struggle goes straight for
their place: the spot at their distance from the opponent and that far
round. Nobody gets round in a struggle, which is why the place in
front goes to the one the opponent has to do with. One who has their
place beside an opponent who moves for somebody else goes with that
opponent as far as they are quick enough.

Nobody tries to get round an opponent who has turned to
[run](#fleeing): the pursuers go after them.

A fighter faces the one they move for, and one who has turned to
[run](#fleeing) faces the way they run. A blow from anywhere else comes
from the side or from behind, and is harder to stop: the parry, dodge
and block against it lose up to the *behind penalty*, 3 levels for a
blow from straight behind. The loss grows smoothly from nothing in
front: a seventh of it an eighth of a turn round, half of it from the
side, three quarters of it a third of a turn round. So the second of
two attackers, who stands opposite the first, meets defences 3 levels
lower, and the second and third of three meet them 2.25 lower. A
pursuer straight behind one who runs meets them 3 lower, and so does
an arrow shot after them.

Only what the defender does to stop the blow is lowered, see
[Phases](#phases). A body's dodge bonus is the same from anywhere: one
who is out, or a crate, is not hit more easily from behind. One who
moves for nobody faces no way, and no blow at them is lowered.

### Missiles

A bow or a thrown knife is an attack like any other, with a far best
distance and a long reach. Three things on the attack set it apart, and
each can be used alone:

- **It is a missile.** It presses nobody, so an opponent simply runs at
  it, see [Distance](#distance), or [leaves](#fleeing): an archer
  holds nobody in a fight, and can only shoot at their back. A parry of it
  [opens](#phases) nobody, and warding it off is at most a second of
  [work](#effort).
- **It is worse on the move.** The attack loses a number of levels for
  each metre the attacker has moved since their last attack. So an archer
  does best standing still, and lets the opponent choose the distance.
- **It is harder to defend against.** An attack can name levels taken off
  the defender's roll in each [phase](#phases): for an arrow much off the
  parry, and some off the dodge and the block.

A missile can also be the weapon itself, *thrown*: a net, bolas, a
javelin. What is thrown is always a missile. Such an attack is made once. Whether it lands or not, the item
is then out of the hand, and the hand is free for what it can do
empty. The engine does not keep what is in a hand, so whoever runs the
fight takes the item out of it when [the fight](#the-fight) tells them
of the blow.

Ammunition, where a thrown weapon ends up and shooting into another
room are for scripts and the server wiring, and not built.

### Phases

The force is worn down in phases, in this order: parry, dodge, block, then
one phase for each layer of armour on the part that was hit, from the
outermost in. An attack that [holds](#holds) has other phases: a
warding off in place of the parry, the dodge, and nothing more.

Each phase produces an amount and compares it with the force that is left.

- If the amount is at least as large, the attack is stopped there. That
  phase gets the credit in the fight text, and later phases do not happen:
  they are not rolled, do not train and do not tire.
- If it is smaller, the amount is taken out of the force and the rest goes
  on.

For parry, dodge and block the amount is a roll of the defender's skill.

- Dodge rolls at the dodge skill plus the body's *dodge bonus*, one number
  on the body type for size and shape: negative for a horse, positive for a
  rat.
- Parry and block roll at the skill plus a bonus written on the item used:
  negative for a dagger parrying, positive for a large shield blocking.
- A parry or block has a *recovery time*, set by the [pace](#timing) of
  the weapon it is made with. A defence whose skill was used less than
  that long ago rolls lower: a sword that recovers in 2 seconds parries
  a second blow after 1 second at a quarter of its strength. This is how a fast weapon, or a second
  opponent, gets past a slow one. It is the skill's own
  [recharge rule](skill-system.md), with the weapon's recovery time used
  when it is longer than the skill's. A dodge is not made with a weapon. It
  can have a recovery time of its own, which no body type sets yet.
- A parry that stops a blow outright leaves the attacker *open*: their
  weapon is knocked out of line and they are off balance. For as long as
  the parried blow took to make, they lose 3 levels off their dodge
  and off the parry and block of that weapon. Their own blows are not
  lowered: it is their guard that is open.
  Anyone can use the opening, not only the one who parried. What they
  hold in the other hand is where it was, so a shield or second weapon
  is not affected, and a fighter with two weapons parries with the other
  one meanwhile. A parried fist is the hand it is on, and that hand
  parries worse. A parried missile
  opens nobody: nothing the attacker holds was knocked aside. Openings
  do not add up: the one that lasts longest counts. Only a parry does this. A
  dodge or block that stops a blow does not: a parry turns the blow
  aside, the others only keep it off. The mark is a
  temporary effect named `opened` on the fighter and on the weapon. For a
  natural weapon it is on the fighter, named `opened/` and the part.
- Attacks have no recovery time, see [Timing](#timing). Weakening
  attacks made soon after a parry was tried, and let a dagger beat a
  sword 98% of the time.
- Four things make a defender do less against a blow: being tired,
  see [Effort](#effort), being open after a parry, a blow that comes
  from the side or behind, see [Surrounding](#surrounding), and an
  effect that says so, as being [held](#holds) or holding somebody.
  Each costs its levels, and they add up. Together with whatever has
  lowered the skill itself, as [hurt legs](#hurt-legs) do, they take
  no more than the skill of the defence gives. What stops a blow
  without the defender doing anything is left: the size of the body,
  and what the shape of a weapon or shield adds to a parry or block.
  So a rat that is held, tired and struck from behind is still as
  small, and one who has no skill at a defence loses nothing by any
  of it. A parry that is still recovering is not lifted by this: a
  weapon that is elsewhere stops nothing by its shape.
- Every one of these rolls is then lowered by the *defence penalty*, 3
  levels. Stopping a blow is harder than striking one. Without the penalty
  a fighter with several defences is almost never hit; see
  [step 2](#what-the-simulations-showed).

A phase the defender cannot use is skipped: no weapon to parry with, nothing
to block with, no armour on that part.

A defender who cannot defend gets only the dodge phase, at the body's dodge
bonus alone, with no skill used and nothing learned. This covers a crate,
someone unconscious, and a defender who
[does not perceive the attacker](#what-you-cannot-perceive). The text then
says "misses", not "dodges".

There is no other "to hit" check and no separate damage roll. A great attack
against a poor defence is the heavy blow.

### Armour

An armour type has:

- a protection level per damage type,
- a use [requirement](#rolls): the wearer's skills against how awkward the
  armour is, and a penalty in levels,
- a [load](#effort): how much work it is to fight in,
- a deflection share, from 0 to 1.

When the force reaches a layer that protects against any of its damage
types, the wearer rolls the use requirement. Each
protection level is lowered by what it costs, by the
armour's [condition penalty](#condition), and by the attack's penetration for
that damage type (a number of levels written on the attack).

The layer then removes a set amount of force for each damage type: what a
defence roll at that level removes on average, half of 10^(level/10). A
type the armour has no level for is not protected against. The armour
itself does not roll. Armour worn
well is a wall, and the fight is about wearing it down or hitting somewhere
else.

An attack with several damage types is split here. Each type's share of the
force is reduced by its own amount, so a flaming sword against mail loses
most of its slashing and little of its fire. The attack is stopped by armour
only if every type is reduced to nothing.

Armour never protects better than its written levels, whoever wears it.

The use roll does two things, one after the other. An even roll is where the
wearer's skill matches the armour's awkwardness.

| Use roll | Protection | Deflection |
|---|---|---|
| Hopeless | Written level less the whole use penalty | None |
| Halfway to even | Less half the penalty | None |
| Even | Full | None |
| Halfway to perfect | Full | Half the deflection share |
| Perfect | Full | The whole deflection share |

So a wearer first learns to be protected, and the last of their mastery
spares the armour, not themselves. What is deflected does not
[wear the armour](#condition). An unconscious wearer gets the hopeless
roll.

### Damage

The damage is the written damage times the share of the original force that
is left. It goes to the part that was hit, as described under
[Bodies](#bodies).

| Attack roll | Removed by defences | Share left | Damage from 20 written |
|---|---|---|---|
| 50 | 45 | 10% | 2 |
| 50 | 25 | 50% | 10 |
| 50 | 5 | 90% | 18 |

Skill levels keep their meaning through this. A defence far below the attack
removes almost nothing, and one close to it removes most of it. Several
defences add up, mildly: three defences equal to the attacker's skill are
about as good as one defence eight levels higher.

Getting a blow home and putting weight behind it are different
abilities, so an attack can name *power* skills beside its attack
skills: strength and sword for a sword, say. They are rolled when a blow
gets through, against the attack's [handling level](#weapons), and the
result [stretches](#rolls) the damage, the critical damage with it. An
even roll gives the damage as above. Ten levels better give 78% more,
with 40 levels for ten times. That is steeper than for speed, because
hitting counts for much more than hitting hard: at the 100 of speed,
strength was hardly worth training. What a weapon loses
[in too few hands](#holding) or on [hurt legs](#hurt-legs) comes off
this roll too. An attack that
names no power skills rolls nothing.

### Critical hits

The share of force left says how clean a blow was, so a very clean blow is
the critical hit. There is no separate roll for it.

An attack may have a *critical share* written on it: 0.7 for a sword's
slash, 0.95 for a pen knife's stab. A hit is critical when the share of
force left is above it. An attack with none written is never critical, so a
pebble never opens an artery. The *severity*, from 0 to 1, is how far above
the mark the blow came.

An attack with a critical share also has *critical damage*, per damage
type. It comes on top of written damage: an attack with none does
nothing. A critical hit does its ordinary damage plus the critical damage times
the severity. The total is applied as any hit: the part is disabled if its
health runs out, the wound bleeds by the damage, and the part comes off if
the overkill is enough. So a pen knife with 1 damage and 8 critical damage
scratches nearly every time, and now and then opens an artery.

The `hit` event says that the hit was critical and how severe, so scripts
can add what the engine does not know about, such as blindness.

Skill decides how often it happens. Between equal fighters with only dodge,
the chance per attack is about 1 − the critical share: one blow in ten at
a share of 0.9. A master leaves
most blows nearly untouched, so most of their hits on a novice are critical.
Everything a defence or a layer of armour takes off the force lowers the
share, so armour protects against critical hits on the parts it covers.

### Holds

An attack can hold whoever it lands on instead of hurting them: a
thrown net, bolas, a grip. It names an effect type, a time, and the
skills that ward it off. It can also name an effect type for the one
who holds.

- It is not parried or blocked, and armour does nothing against it.
  The defender *wards* it off with the skills the attack names, for a
  grip their own wrestling. That is a parry made with the body instead
  of a weapon: it is rolled where the parry would be and opens the
  holder as a parry does, unless the hold was a missile. It recovers
  as its skills recharge, and no weapon in the hand and no hurt hand
  makes it better or worse. [Effort](#effort) lowers it like every
  defence, and so do a blow from behind, a stance, being open, and
  an effect that says so. One effect does not count: the effect type
  the hold itself puts on. A hold does not make itself easier to take
  again, or holds would feed themselves. One who is held is still
  easier to take hold of in another way: their own blows are worse, so
  more of them are parried, and a parried blow leaves them open.
  A hold that names no such skills, like a net, has no such roll.
- It is then dodged as any attack.
- Nothing is aimed or protected, and the plain damage written on it
  is not done.
- The share of the force left after the defences is the *strength* of
  the hold, above 0 and at most 1. The defender gets the effect for
  the time, at that strength. A hold for no time, or of an effect type
  that does not exist, takes no hold.
- Each weapon of each holder has its own hold on the defender, stored
  under the effect type, the holder and the item or body part, with
  slashes between: `held/` the holder `/leftHand`. A slash in a name
  is written `%2F`, so no name is taken for two.
- If the attack names an effect type for the holder, the holder gets
  that effect too, as strong and for as long as the hold, and it ends
  when the hand lets go. It *spares* the one who is held: what it
  takes off the holder's defences does not count against them. One
  who holds somebody has their hands full, and it is the others who
  find them easy to hit. What was thrown or shot never does this to
  the one who threw it, whatever it names: a net in the air holds by
  itself. A hand that takes hold again with an attack that names
  nothing is free of what its first hold named.
- A hand or an item that holds somebody can hold on or let go. Taking
  hold again while the hold lasts is *holding on*: the hold is then as
  strong as the stronger of the two and lasts as long as the longer.
  One that is warded off or dodged leaves the hold as it was. Any
  other attack with that hand or item on the one it holds lets go
  first, whether it then lands or not: nobody punches with the hand
  they hold with. A hold of another effect type is another attack, so
  a hand or an item has one hold on somebody at most.
- [The fight](#the-fight) lets go for a hand that turns to somebody
  else or no longer attacks: it is aimed at nobody, it is cut off, or
  its holder has passed out, turned to run, died or left. It lets go
  of one who has died or left the fight, at that moment: nothing is
  written to them afterwards. It also lets go for a hand whose hold
  no longer reaches, whatever the hand does now: nobody walks off with
  a grip on somebody who stays. The fight is looked at as the two get that far apart. What
  was thrown is in no hand
  and holds however far off its thrower is.
- The hold of a bare hand is stored under the hand, and that of an
  item under the item. It is not ended by a blow with what the hand
  has since picked up, and the fight reads which it is from what the
  hand holds now. So whoever has a hand pick something up, or put
  down what it held, lets go for it first.
- A hold that takes at a strength above the attack's
  [critical share](#critical-hits) also *hurts*, as a joint lock does.
  It does the attack's critical damage, by how far above the share it
  is, as a critical hit does, to a part picked by hit weight. Armour
  does nothing against it, and the weapon is not worn. A hold with no
  critical damage only holds.
- Effects of one effect type do not add up, whoever put them there.
  The strongest counts while it lasts, and then the next: one in a net
  who is also gripped for a moment is back in the net when the grip is
  gone. Effects of different types do add up, and each that slows
  takes its share off what the others leave.
- The holder is not held, and not slowed: a holder who walks away
  lets go.

An effect type says four things about the one the effect is on, each
at full strength. A hold at half strength does half of it.

- What share of their speed they lose. A type may be written to take
  more than all of the speed, and then holds in place from a lower
  strength.
- Which skills change by how many levels.
- How many levels worse their own attacks are, at the holder as at
  anybody else. One who is held cannot strike properly.
- How many levels worse they parry, block and dodge a blow, against
  everybody but the one the effect spares. Being held spares nobody:
  the holder's other hand finds the one it holds as easy to hit as
  anybody does. What holding does to the holder spares the one who is
  held. Of several effects of a type, the strongest that does not
  spare the attacker counts against the attacker. These levels are
  among [what a defender loses](#phases), which never takes more than
  the skill of the defence gives.

The last two are losses: a number below 0 is read as 0, as for the
speed. The skills are changes, so there a loss is written below 0.

The built-in type `held` takes twice all of the speed, so it slows at
a strength below a half and holds in place from there up. It takes 6
levels from the attacks and 9 from the defences. It changes no skill:
one held fast rolls no footwork, and a looser hold costs speed. The
built-in type `holding` is for the one who holds: it takes 6 levels
from the defences and nothing else. Both
are built in: a server that has no effect type of that name gets
these, and one that has uses its own. No effect is read as stronger
than 1, and none takes more than all of the speed.

One with no speed left [cannot move](#distance), like one with no foot
to stand on, until an effect ends. What an effect leaves of the speed
and what [hurt legs](#hurt-legs) leave of it are multiplied. They can
still be fought, and still fight whoever is in reach.

The built-in `fist` can `grab` as well as `punch`, see
[Weapons](#weapons): a hold of the `held` type for 6 seconds, made and
warded off with the `wrestling` skill, from the distance of a punch.
It puts the `holding` type on the one who grabs. Warding it off is 5
levels harder, as hard as knocking a punch aside with a hand. It
hurts above a strength of 0.8, for up to 8 bludgeoning.

Not built: breaking free as an action of its own.

### Timing

A weapon type has one number for how quick it is: its *pace*, the time one
use of it takes. The same weight and length make a weapon slow to swing
and slow to bring back, so the pace sets both:

- A blow takes one pace from when it begins until it lands, on an even
  roll. Each attack names speed skills. They are rolled when the blow
  begins, against its [handling level](#weapons), and the result
  [stretches](#rolls) the time: ten levels better is 21% sooner, ten
  worse 26% later. What the attack's [handicaps](#targets) cost, and
  the penalties for [too few hands](#holding) and
  [hurt legs](#hurt-legs), come off the roll first.
  What the handicaps cost is kept for the blow, and comes off its
  attack roll too when it lands. So is what its [effort](#effort)
  roll costs.
- A blow begins when the weapon is free and its target is in reach: when
  the fight starts, when the target comes into reach, or when the last
  blow with it has landed. It lands when its time is up, wherever the
  target is by then. A blow on its way is given up, with nothing more
  rolled, if the fighter passes out, starts to [flee](#fleeing), takes
  another weapon or [target](#targets), or can no longer attack with
  the part or the weapon.
- Its parry and block are at full strength two thirds of a pace after
  their last use, and [weaker sooner](#phases). A weapon is back on
  guard sooner than it strikes again. The two thirds is one number in
  the combat rules.

The two work differently on purpose. An attacker chooses when to strike,
so an attack takes its time. A defender does not choose when the blow comes, so a
defence can always be tried and is only weaker when hurried.

A blow that lands is one [action](skill-system.md#actions) for both
fighters: every roll made for it. A skill that several of those rolls
name is used once: the weapon skill can be rolled for the force of a
blow and again for its power. The next blow with the weapon, if it
begins in the same instant, begins in the same action, so a skill named
for the attack and for its speed is not found spent. Each working out
of movement is an action of its own.

The [work](#effort) in an action is paid for once: each piece pays for
what the ones before it left unpaid.

Two attacks in the same instant are two actions. With two weapons, the
second finds every skill the first used spent, if the skill has a
[recharge time](skill-system.md): the weapon skill if they share it,
and the skills of aiming, the stance and the handicaps.

## Bodies

### Body types

An object can be hurt only if it has a body type and a full health above 0.
There is no implied body: rooms, exits and scenery cannot be damaged by
accident.

A body type has parts, held in a map keyed by part ID. Each part has:

| Field | Meaning |
|---|---|
| Parent | The part it is attached to. Exactly one part, the root, has none. |
| Health share | Its full health, as a share of the body's full health. |
| Hit weight | How likely a hit is to land on it. |
| Damage multiplier | Applied to damage that lands on it. |
| Vital | The body passes out when it is disabled and dies when it is severed. The root is always vital. |
| Bleed multiplier | 0 means it does not bleed. |
| Can hold | Whether it can hold things. |
| Natural attack | A weapon type for attacking with the bare part, if any. |
| Carries | The body moves on this part: a foot, a snake's belly. See [hurt legs](#hurt-legs). |
| Impairs | Skills that change as the part is hurt, and by how many levels each when it gives [no use](#holding) at all. See [skill modifiers](skill-system.md#skill-modifiers). |

The body type itself has its dodge skills and dodge bonus, an [effort](#effort) challenge and
penalty, a healing challenge, the numbers for
[bleeding](#bleeding), and a challenge and penalty each for
[multi wielding and multi targeting](#targets). It also names the skills
for footwork, the stride a won footwork struggle is measured by, how many
carrying parts it [needs to move](#hurt-legs), and the challenge
and cost for [protecting parts](#aiming-and-protecting).

Health shares need not add up to 1. Body health and part health are separate
pools, and nothing adds the parts together. Refusing a share of 0 or
below is planned, see [configs](#configs).

The engine has two built-in body types: `humanoid`, and `object`, which has
one part and does not bleed, heal or dodge. See
[Configs](#configs) for how built-in types work.

### Hurt legs

A body moves on the parts that [carry](#distance) it, and loses by how
much of their use is gone. [Use](#holding) is counted as for a hand: a
useless foot gives none, and one at half its health gives half. A leg
cut off takes its foot with it.

A body type says how many carrying parts it *needs* before it moves at
all, and the *share left* is the use its parts give beyond that, as a
share of what they give in a whole body:

| Body | Needs | Whole | One lost | Two lost | Three lost |
|---|---|---|---|---|---|
| Two feet | 0 | 1 | 0.5 | 0 | |
| Four legs | 0 | 1 | 0.75 | 0.5 | 0.25 |
| Four legs | 2 | 1 | 0.5 | 0 | 0 |

The number is 0 unless a wizard sets it, so any use moves the body. The
built-in `humanoid` keeps 0: a person on one foot hops or crawls at
half speed. A horse wants 2, or it would still walk on one leg. A body
that needs as many as it has never moves, and like a crate it has
nothing to lose here. A body carried by its root part, which cannot
be disabled while the body is awake, is never lame.

Three things go by the share left:

- **Speed.** The [speed](#distance) of the body is multiplied by it,
  whatever skills the server rolls speed with. With nothing left the
  body [cannot move](#distance).
- **Movement skills.** One server setting lists the skills that need
  moving about, each with the levels it loses when nothing is left.
  The built-in list is footwork 6 and dodge 6. Three levels halve a
  roll, so one useless foot halves a person's footwork and dodge. The
  lowering is a [skill modifier](skill-system.md#skill-modifiers), so
  it holds outside fights too: with sneaking or climbing on the list a
  lame character is worse at them wherever they are rolled. No script
  function for the list is planned yet, see A28 in the
  [issues](combat-issues.md).
- **Weapons.** A weapon type has a penalty for hurt legs, in levels
  when nothing is left. Every roll with the weapon loses it, like the
  penalty for a [missing hand](#holding). A dagger, which is all
  stepping in and out, has more of it than a bow. The built-in fist
  has 2.25. An attack that also names a movement skill loses by both.

The list is one setting for all bodies, so that a wizard does not
write it on each part that carries one. A skill bound to one part, as
flying is to a wing, goes on that part's own list instead, see
[body types](#body-types). A body type that never moves, with no
carrying part or fewer than it needs, loses no skill levels here.

### What an object stores

An object stores its body type, its current and full body health, and only
how its parts differ from an unhurt body:

- the damage each hurt part has taken,
- a severed mark on each part that was cut,
- its open wounds.

A part with no record is unhurt. A record is removed when the part has healed
fully. So when a body type gets a new part, every object of that type has it
at once, at full health. A record for a part that is no longer in the body
type is ignored and cleaned up.

### Taking damage

One hit is applied once, with all its damage types together.

1. The amounts are multiplied by the part's damage multiplier.
2. The part loses the total, as far as it can. Part health can go below
   zero, down to minus the part's full health. A part is *disabled* at 0 or
   below.
3. The body loses what the part lost, and no more. A blow that would kill
   does not kill by landing on a hand. The rest of the hit does no damage;
   it counts only towards severing.
4. The *overkill* is the part of this hit that went beyond what the part had
   left: the whole hit if the part was already at 0 or below.

A disabled part stays a target. A hit on it is all overkill, so it is easy to
sever. A severed part is no longer a target.

A damage type the server does not know does plain damage: it cannot sever
and does not bleed. Nothing written means nothing special. Saving a config
that names an unknown damage type [is to be refused](#configs), to
catch spelling mistakes.

### Unconscious and dead

Both are read from health. Nothing extra is stored.

- **Dead** means body health is 0.
- **Unconscious** means alive with at least one vital part disabled.

While unconscious a fighter cannot attack, parry or block, dodges at the body
bonus alone, and cannot move through exits. Anything else is for the world's
scripts. They wake when no vital part is disabled any more.

Attackers do not stop when their target passes out. They stop when it dies.
Whom to attack is the fighter's choice: in the simulation one whose
target passes out turns to an opponent still standing, if there is one. A
dead object cannot be attacked, and a blow under way at one
[stops](#attacks-in-the-queue) when it comes due. Only a death nobody
has seen yet is met by the blow itself: one who bled to death since
their body was last looked at is found dead as the blow lands, and it
lands on a body that stops no more of it than one that is out. What happens to the dead is for scripts: a
script that adds health to a dead body has brought it back. The dead
lose and gain no health, so the time it was dead costs nothing. Their
wounds go on closing.

### Severing

A part is severed when the overkill, times the hit's average sever
multiplier, is larger than the part's full health. So a part's health says
both how much disables it and how much more cuts it off.
The average is over the hit's damage types, weighted by amount. Adding damage
of any type never makes severing less likely, because it adds overkill.

Severing a part severs everything below it. Only the part that was cut is
marked; a part counts as severed if it or any part above it is marked. If any
lost part is vital, the body dies.

The parts that went along cost no extra health. The wound from the severing
hit sits on the parent, the stump, and wounds on the lost parts are closed.

The root is never severed. A body that can be cut in half gets a vital part
below the root, such as an abdomen under a chest, with the legs below it.

Severed parts do not heal, and what a part below the cut had taken is
forgotten. A script can restore one.

### Bleeding

A hit's *bleed amount* is each damage amount times its type's bleeding
multiplier, added up. It counts the damage that landed on the part, not
only what the part could take: a blow that takes a hand off bleeds as a
heavy blow. One hit opens at most one wound.

A wound's starting drain rate is the bleed amount, times the body type's
bleed factor, times the part's bleed multiplier. The body type has a
light rate: a hit whose starting rate is below it opens no wound. Three
more rates, up to critical, are planned. They will only name ranges of
the current rate, for text and events.

A wound stores its part, its starting rate, when it opened and when it
closes. Its rate falls in a straight line to zero over that time. A harder
hit bleeds faster, not longer: the body type has one wound duration, which
the healing roll for that hit stretches or shortens: an even roll gives
the duration as written, a perfect roll none, and the worst roll twice.

Wounds add up, and drain body health only. Nothing ticks. Health lost is
worked out when it is needed. That includes the lowest point on the way: a
body that bled out before its healing caught up is dead, even if nobody
looked until later.

### Healing

A body type with a healing challenge heals; one without does not.

Each time a fighter takes damage, the engine settles healing up to that
moment at the old rate, applies the damage, then rolls the healing challenge
for a new rate and stores it. The body type has a *heal time*: how long an
even roll takes to bring the body from nothing to full health. A perfect
roll heals twice as fast and the worst roll not at all. Between hits, health
is the time passed times the stored rate. The body and every hurt part heal together, each in
proportion to its size.

Scripts can add health to a body or to one part, and close wounds. That does
not roll.

### Body moments

A hurt body may have something coming that nobody is watching for: waking, a
wound dropping a level, the last wound closing, or death from blood loss.
Whenever a body changes, the engine works out the next such moment exactly,
queues one event for it, and stores the time on the object. There is one
pending moment per object, not one per wound.

When it comes due, the engine settles the numbers, sends the events that
apply, and queues the next moment. An event that does not match the stored
time is thrown away. An unhurt object has nothing stored and nothing queued.

## Gear

### Weapons

An object is a weapon if it names a weapon type. A weapon type has a map of
*attacks*, keyed by name, and one of them is named as the default. A dagger
has `stab` and `throw`; a rifle has `shoot` and `butt`.

Whoever runs [the fight](#the-fight) says which attack a body part makes with what it
holds, or with its natural weapon. A part with none named makes the
default. A name the weapon does not have is no attack: the weapon then
only defends. What is held in two hands goes by the first of them, in
sorted order, that has one named. Letting a player choose is for the
server wiring.

Each attack has its own verb (planned, with the
[fight text](#fight-text)), written damage and penetration per damage type,
attack skills, [power](#damage) skills, best distance and band, wear
factor and sparing share, and a *handling level*: how hard the attack is
to make well. One level does four jobs. The attack's speed skills are
rolled against it, its power skills are rolled against it, its
[aiming](#aiming-and-protecting) skills are rolled against it, and a
blow's force is measured against it to see whether the weapon is
[spared](#condition). The attack also has the cost of aiming. An
attack can also be a [missile, thrown, worse on the move and harder to
defend against](#missiles), and can [hold](#holds).

The weapon type as a whole has how many holding parts it wants, a penalty per
missing hand, a penalty for [hurt legs](#hurt-legs), how it parries and blocks, a condition penalty, its
[load](#effort) and its [pace](#timing).

A body part's natural attack is a weapon type too. A hand names `fist`, a
dragon's jaw names `dragonBite`. Punching and stabbing run through the same
rules. A part that names nothing cannot attack bare.

### Holding

A fighter stores a map from body part to the object that part holds. A part
holds one thing. A two-handed sword appears under both hands.

A weapon can be held with fewer parts than it wants. Every roll made with
it, attack, parry, block, speed, power and aim, is then lowered by its
penalty for each missing hand, and it takes
[more effort](#effort). This is one rule for losing a hand in a fight and
for choosing to swing a greatsword one-handed with a shield in the other.

A wounded part counts as part of one. How much use a part gives is the
share of health left in the worst hurt part from it up to, but not
counting, the root: a hand with half its health, or on an arm with half its
health, is half a hand. A sword held in it is missing half a hand. Wounds
to the root do not count here; they are what makes the body pass out.

A natural weapon, such as a fist, is held by the one part it is on. A
hand with half its health punches and parries as a fist missing half a
hand. The built-in fist loses 3 levels for a missing hand.

Holding something that is not a weapon is allowed. That part is busy and has
no attack.

A part holds and attacks only while it works, and it works only if every
part between it and the root works too. A hand on a disabled arm is as
useless as a disabled hand.

### Wearing

An object is armour if it names an armour type. The armour type lists the
body parts it covers, and has a thickness and a looseness.

A fighter stores a map from worn object to the order it was put on.

- An item can be put on if, on every part it covers, the thickness already
  there adds up to less than its looseness. Two undershirts fit under a mail
  shirt; a second mail shirt does not.
- An item can be taken off only if nothing put on later covers any of the
  same parts.
- A viewer sees an item only if it is outermost on at least one part it
  covers.

Held and worn things stay in the owner's contents. The maps only point at
them, and a pointer to something no longer there is ignored and cleaned up.

### When a part is severed

- A held item stays held if a remaining part holds it, with the missing-hand
  penalty. Otherwise it falls to the room. Whoever runs
  [the fight](#the-fight) takes it from the fighter when they are told
  of the blow: until then its load still counts. What a
  disabled part holds or wears stays on the body, and so does its load.
- A worn item that covers only lost parts falls to the room.
- A worn item that covers parts on both sides of the cut stays worn and
  loses condition, by the share of its covered parts that were lost.

### Condition

An item's condition is its body health. An item that can wear out has a body
type, normally `object`, and a full health. An item without a body does not
wear out.

Condition is lost through the normal damage rule:

- A shield or weapon that blocks takes the written damage times the share of
  force it removed.
- Armour takes the same, less what the wearer's use roll
  [deflected](#armour). The deflection share is a ceiling set by the armour, so
  no wearer can make armour that never wears.
- A weapon that lands an attack takes the damage it dealt times the attack's
  wear factor. A clean cut spares the blade, and nothing more is rolled
  for it: the blow's own force is measured against the attack's
  [handling level](#weapons). A force no greater than an even roll at that
  level wears the weapon in full. A greater one spares it part of the
  attack's sparing share: a third of it at twice that force, four fifths
  at ten times. This is the same shape as armour's deflection, and like
  armour's protection the handling level does not roll. A rifle shot has
  no sparing share, so the barrel wears the same for everyone. The force
  is the blow's before any defence, so whatever weakens the attack is
  also harder on the weapon: a bad distance, tiredness, an off hand, and
  the weapon's own bad condition. A worn weapon wears faster.
- A parry costs nothing: it turns the blow aside, where a block takes it on
  the item. Natural attacks are body parts and do not wear.

Every attack, parry and block made with an item, and the protection of
armour, is lowered by its condition penalty times the share of condition
lost. At zero the item is broken: it cannot attack, parry,
block or protect. It stays held or worn.

Items do not mend by themselves. Repair is a script adding health.

## Running a fight

### The fight

The engine runs a fight: the `Fight` in `structs/fight.go`. It has the
[plane](#distance), and remembers for each fighter whom each part was
aimed at, the blows under way, where their movement stands and whether
they were reported clear. All of it names fighters by ID and is plain
data, so that a fight can be [stored](#restarts). What a fighter
attacks and defends with is worked out from the fighter each time and
is not part of it.

Whoever runs the fight, the server or the simulation, does four
things:

- They say who is in it, by the ID of each: adding fighters and taking
  them out.
- With every call they hand the fight everybody who is in it: the
  object, what is in their hands and what they wear, which part is
  aimed at whom, whether they flee and by what [margin](#fleeing), and
  a few things more. The fight keeps none of that between two calls,
  so objects can be loaded anew for each. A call that is not handed
  one of the fight panics: that is a fault in the caller. The one
  exception is taking a fighter out, which works without that
  fighter: their object may be deleted or impossible to load. Nothing
  is then known of what they held, so only their bare hands let go. A
  hold they had with an item stays until its time is up, or until the
  caller takes the effect off.
- They have the fight *settled* after anything has changed: after
  adding a fighter, taking one out, a change the fight was not told
  of, a blow landed by hand, and each time the fight has gone on.
  They say what everybody wants first.
- They ask the fight when it next needs attention, and at that time
  have it go on. That is one entry in an event queue. Whatever leaves
  the fight to be settled can make the time earlier: the caller then
  settles it, asks again and drops the entry they had. The answer can
  be never, when no blow is under way and the fight has none of the
  other reasons to be looked at, which are listed under
  [Attacks in the queue](#attacks-in-the-queue).

A fight is not safe to use from two places at once. Asking for the
time reads the fighters and what they hold and wear. Settling and
going on write to them, and so do taking a fighter out and landing a
blow: to the fighter, to those they aim at and to those who aim at
them.

Settling works the fight out for what is true now: hands
[let go](#holds), everybody's attacks are made ready, everybody's
[movement](#distance) is set where it must be, and the blows that can
begin are begun. One who was dead when they were added is taken out,
and one who flees and has got [clear](#fleeing) is said to be. When
either happens, settling stops there and returns it, so that the
caller can act first, and is called again. Settling a fight that is
settled does nothing.

Going on has the next thing happen: bodies are brought up to date,
and the blow that is due lands. It does nothing in a fight that is
not settled. Bleeding is only looked at here, so the fight asks for
attention at the time somebody's wounds will have killed them. Nobody
passes out from bleeding: wounds drain the body's health, and one is
out when a vital part is of no use, which only a blow makes it.

Both return what happened as plain records that name fighters by ID:
a blow that landed or fell short with all that came of it, a death by
a blow or by bleeding, somebody passing out from a blow, and somebody
who flees getting clear. The caller turns those into text, script
events and counts.

Tactics are not the fight's. It picks no targets, does not say when
anybody flees, and does not say that one who is clear has left: it
takes the dead out itself, and nobody else. Inventories are not its
own either. The caller takes out of a hand what was thrown, and takes
away what fell with a part that was cut off.

A fighter comes onto the plane when the fight is settled with them
aiming at somebody, or somebody at them. Where is for the caller: they
put the fighter there before, or give the fight a function that does
so when the time comes. Otherwise, and when that function places
nobody, it is the starting distance of the [combat rules](#distance)
from the one they are to fight. Fighters are placed in the order they
joined: first each toward the one their leading attack is aimed at,
then those that somebody leads at, and last those whom only a second
weapon is aimed at.

A caller can also ask the fight who a fighter moves for, who holds one
who flees, what blows somebody has under way, how far apart two are,
and have a blow land at once. Two who are not both on the plane are
endlessly far apart, and asking moves nobody. Who moves for whom, who
holds whom and a blow landed at once go by what everybody attacked
with when the fight was last settled. In a fight that was loaded and
is not yet settled that is nothing: nobody holds anybody, and no blow
lands.

### Targets

Each attacking part has its own target, and the blow it has begun if
any, kept by [the fight](#the-fight). A fighter attacks only with the parts they have chosen to.
A plain attack uses one: the main weapon. A script can switch on more parts,
and aim one of them elsewhere. How a player chooses is not designed; it
belongs with [stances](#stances), aiming and guarding.

Changing a part's target costs that part's tempo: a blow it had begun
is given up, and the next begins afresh.

Doing several things at once is two skills, each with a challenge and a
penalty on the body type:

- **Multi wielding.** While a fighter attacks with more than one part, every
  attack but the [main one](#distance) rolls the multi-wielding
  [requirement](#rolls), whose penalty counts once for each attack
  beyond the first. A sword and a free fist is two; a sword in two
  hands is one. A shield counts
  only if it has an attack of its own: blocking is not attacking.
- **Multi targeting.** While their attacks are at more than one target,
  every attack but the main one rolls the multi-targeting requirement in
  the same way, for each extra target. An attack has one target: a
  weapon in two hands goes for that of the first hand that is aimed. A
  part that cannot attack has none.

What these cost comes off the attack roll and off the
[speed roll](#timing): a clumsy off hand strikes weaker and less often. The
main attack pays no handicap: a fighter leads with one weapon and fits
the others in around it. Whether aiming at a second target should cost
the leading attack too is an open question.

Both are easy and small for an octopus, hard and large for a person. An
attack that is under both rolls both.

The engine does not pick targets and does not make anyone hit back. Scripts
decide.

### Fleeing

One who flees works their way out of the reach of every hand weapon
aimed at them, where they are [pressed](#distance), and then on by a
*margin* that whoever runs [the fight](#the-fight) asks for. A [missile](#missiles)
presses nobody: one under arrows can leave, and is shot at on the way.
They are *clear* of an opponent when they are the margin beyond the
reach of the hand weapons that opponent aims at them, and at any
distance if the opponent aims only missiles. They are *free to go*
when they are clear of everyone who aims at them. [The fight](#the-fight)
says when they are, once, and then stops before it goes on, so that
they can be taken out first. What happens then is for scripts: they take an exit, or
run on. Planned for the wiring: trying to leave a room in a fight is
fleeing, the margin comes from the room, and the exit is taken when
the fighter is clear of everyone. The simulation has no rooms and asks
for 20 metres. From archers alone it lets one go at once, so it shows
nothing of a flight under arrows. One who [cannot move](#distance) does not get away: in
the simulation they fight on where they are.

One who flees [moves](#distance) like anybody else, for the nearest
pursuer they are not clear of, and wants to be the margin beyond that
one's reach. While the weapon reaches them they want a stride beyond
it at the least, so that a win is a share of a whole stride however
small the margin. They have one way to go, in reach and out of it:
the way that keeps them furthest from all they are not clear of. From
one pursuer that is straight away, and from several on one side it is
away from the lot.
Between two on opposite sides it is out sideways. With pursuers all
round it leads through the gap where the nearest one passed is
furthest off, so one far away counts for less than one at arm's
length. It never leads towards the pursuer they are getting away
from: a quarter turn from straight away is the most they turn, and
they turn that far when no gap within it is better.

One who flees keeps the pursuer they run from for a step at the
least, while they are not clear of that one: between two pursuers who
is nearest changes with every step back from either, and their
movement would be worked out over and over in one instant. They keep
them until their movement is first worked out after the step. The way
they go is picked each time it is worked out.

- Inside the reach of the pursuer's weapon it takes footwork, their
  footwork skills against the pursuer's, and a win is a share of a
  stride like any other. They then go as far and as fast as they
  would have gone straight away, but their way: a narrow win is a
  short move whichever way it leads. The pursuer follows what that makes straight away, and goes
  beside them as far as they are quick enough. So going round costs
  some of what was won: a quarter turn round, a win takes them out
  from between two pursuers and gains nothing on the one who keeps
  beside them. One who loses gives ground straight back.
- In reach with no struggle, as from a pursuer who cannot move or
  backs off too, they go their way as well.
- Out of reach they turn and run. It is then a race: both roll their
  speed, and the one fleeing is not slowed as one who backs away is.
  They run until they are the margin beyond the reach. Clear of a
  pursuer, they keep away from one who comes at them and do not go
  after one who leaves.

A pursuer takes part only if the one fleeing is their target.

A fighter who flees does not attack, and their weapon is in nobody's
way: a pursuer needs no footwork to come in on them. They still parry,
dodge and block, and a [stance](#stances) that pays for defence with
attack costs them nothing: guarding yourself is what one who runs
does. Pursuers move and attack as usual. A pursuer who catches up begins a blow, and it falls
short if the one fleeing is out of reach again when it lands.

Chasing someone into the next room, and moving in a fight for other
reasons, are not designed.

### Attacks in the queue

A blow on its way is an event in the engine's event queue, at the time
it lands. When it comes due, Go code locks both fighters and works out
the blow. The other kind of event is a look at somebody's movement:
when its time is up, when a target comes into reach of a free weapon,
when the time one who flees [keeps a pursuer](#fleeing) is up, when a
pursuer comes near enough to hold anew one who was [clear](#fleeing),
when the target of one who backs away to shoot comes to the
[best distance](#distance) of their attack, when somebody's [speed changes](#distance) at a time known ahead,
when one who cannot move or has passed out will have healed enough to,
when a hand's [hold](#holds) no longer reaches, and when somebody's
[wounds](#bleeding) will have killed them. These are all the reasons
there are. After any event, every blow that can
begin is begun and queued. Movement is worked out again only for the
reasons given under [Distance](#distance).

The defender's parry and block are picked when the blow lands, not
when it begins: which weapon is open can change in between.

Stopping is a change of state, not a cancellation. An event that comes due
and does not match what the fight has stored is thrown away.

When a part's target dies or leaves the fight, that part has no
target from that moment, and the blow it had begun is given up the
next time the fight is worked out.

[The fight](#the-fight) does not know about the queue. It takes the
time and a source of randomness, and returns what happened, and on
request the time to look again. The server will call it from the
queue. The simulation calls it from a plain loop. The server side of
this is not built: it comes with the [server wiring](#build-list).

### Restarts

Targets, blows under way and where each fighter is on the
[plane](#distance) are saved with [the fight](#the-fight), which keeps
them as plain data for that. The queue is saved, and the game clock
resumes where it stopped. None of that storing is built: it comes with
the [server wiring](#build-list). A fight that is loaded is settled
before anything happens in it, which works out anew what everybody
attacks and defends with. It then carries on after a restart with no
special code, and nobody heals or bleeds while the server is off.

After a crash, a queued attack can find that the saved fighter does not know
about it. It is thrown away, and that part stops attacking until the fighter
attacks again. Nothing is corrupted.

### What you cannot perceive

Planned, for the server wiring: a defender who detects none of the
attacker's descriptions cannot parry or block, and dodges at the body
bonus alone. The check is the existing description check, made at each
attack. Today only an unconscious defender is treated so.

That is the engine's only rule about hiding. The rest is script, using
description challenges as they already work:

- Hiding: roll the hide skill once, and put the result on your descriptions
  as the level of their challenge. Sneaking is the same when moving.
- Giving yourself away: remove that challenge when you get the event for
  your own attack.
- Darkness and invisibility: at that same moment, add an easier description
  such as "something unseen".

The engine never changes descriptions when someone attacks.

## Scripts

### No scripts inside an attack

No script runs while an attack is worked out.

- What should change the outcome is data, set on objects beforehand.
- What reacts to an attack is an event, sent afterwards.

Thorns that hurt an attacker are a script on `hit` dealing a new, separate
hit. A ward against death is a script on `death` adding health.

### Events

These are sent through the normal queue after the locks are released.

| Event | Sent to | When |
|---|---|---|
| `attacked` | The target | An attack was made on it. Names the attacker, if perceived. |
| `attackMade` | The attacker | One of its attacks was worked out. |
| `hit` | Whoever took damage | Damage was applied. Items get it too. |
| `targetLost` | The attacker | Parts stopped because their target is dead or gone. |
| `unconscious`, `woke` | The fighter | Once each, when the state changes. |
| `severed` | The fighter | Names the part that was cut and the parts that went with it. |
| `bleedingStarted` | The fighter | A wound opened. |
| `bleeding` | The fighter | A wound dropped a level. Carries the health lost since the last one. |
| `bleedingStopped` | The fighter | The last wound closed. |
| `death` | The fighter | Body health reached 0. Carries the killing hit, or the wound that bled the most. |
| `combat` | Everyone who perceives the attack | Carries the record of the attack. Other objects get it only if they handle it. |

The names may change when they are built, to match the events that exist.

### Fight text

For connected players, Go writes the text from the record, from each
player's point of view, using the attack's verb and the names of parts,
weapons and armour. A watcher sees the attacker by whatever description they
detect, or as "something".

One object can replace the text: the weapon object, or the attacker for a
natural attack. If it has a `renderCombat` handler, the server calls it once
per attack, with the record and a map of all watching players keyed by ID.
It returns a map from watcher ID to text. A watcher left out of the map gets
the standard text, as does everyone if the handler fails or returns nothing.

Movement will be shown the same way: `renderMovement` called once per move
with a map of watchers, and no on/off flag. Today it is called once per
watcher, and `Movement.Active` chooses between it and the standard line.

### Functions

Everything the engine does in a fight can be started from a script. The names
are chosen when they are built.

| Group | What | Acts on |
|---|---|---|
| What an object is | Body type and full health, weapon type, armour type | The caller |
| Gear | Hold, let go, put on, take off | The caller |
| Fighting | Attack (optional part and attack name), stop, take a stance | The caller |
| Distance | Read how far apart two fighters are, put a fighter on the plane | Any two objects, by ID |
| Bodies | Deal damage, add health, close wounds, restore a part, read a body's state | Any object, by ID |
| Skills | Roll a set of skills and get the number | Any object, by default the caller |

Reading a body gives settled numbers as of now.

There are no built-in typed commands for combat. The repository will ship
`attack`, `wield`, `wear` and `hide` as an example script file.

### Configs

Body types, damage types, weapon types, armour types and effect types are stored with the
server. Each has a `get`, a `set` and a list function, following
`getSkillConfig` and `setSkillConfig`.

- Built-in types live in the engine. A lookup uses the wizard's saved type
  if there is one and the built-in otherwise. So an engine upgrade can
  change fights for types the wizard has not changed.
- `set` with `null` removes the wizard's version.
- `set` checks the config and throws if it is wrong, saving nothing: an
  unknown damage type, a parent that does not exist, a loop of parents, more
  or fewer than one root, a health share of 0 or below.
- The last write wins.

A damage type has a sever multiplier and a bleeding multiplier. There is no
catch-all type. Deleting a type that a config still uses is refused.

## Stances

A stance has modifiers, in skill levels, for attack, parry, dodge and block,
and a challenge. Each stance has its own skill, so a fighter learns the
stances that suit them. The challenge is rolled once per attack for each side: the
attacker's roll scales their attack modifier, the defender's scales their
defence modifiers. A side the stance does not change does not roll: a
stance for attack only on a blow received, or one for parrying only on
a fighter with nothing to parry with. Bonuses are multiplied by twice the quality, and
penalties by twice (1 − quality), so a penalty never becomes a bonus.

Taking a stance takes time, and the same challenge is rolled once to decide
how long: the stance's time on an even roll, none on a perfect one and
twice as long on the worst. Only the stance name is stored on the fighter. Having no stance is
valid: no modifiers and no rolls.

## Aiming and protecting

A fighter can aim at some body parts of their targets, and protect some of
their own. Each choice is a set of part names and a *strength* in levels,
stored on the fighter, and it stays until changed. Names the other body
does not have are ignored.

Both work on the [hit weights](#body-types) of the named parts. Aiming
raises them and protecting lowers them, by a number of levels: ten levels
is ten times. So an aimed head against an equally protected head is hit as
often as an ordinary one, and naming every part changes nothing.

Each is rolled once per attack: aim by the attacker, with skills named by
the attack against its [handling level](#weapons), and protect by the
defender, with a challenge named by the body type. Either is rolled at
its level plus the strength, so a harder try is harder to pull off. A
weapon in [too few hands](#holding) or on [hurt legs](#hurt-legs) adds
its penalty to the aim's level.
An attack can write an aim level of its own on top, for a weapon that is
harder to place than to swing.

So aiming has a price and a difficulty, and each attack sets its own: a
weapon can be cheap or dear to aim, and easy or hard. The price, the cost
below, is paid by everyone who aims. The difficulty decides who gets the
gain. The built-in punch costs 0.1 levels per level of strength on an
even roll and has no extra difficulty.

- The weights move by the strength times twice the quality of the roll.
- The fighter pays the strength, times a cost from the same config, times
  twice (1 − quality), in levels. Aiming pays from the attack roll.
  Protecting pays from every defence roll against that attack.

No parts or no strength means no roll and no cost. Neither does a try
that can change nothing: at nothing but parts the body has lost or
never had, or at every part of it that can still be hit. An attack with no aim
cost written cannot be aimed, and a body with no protect cost cannot
protect parts: nothing written must not mean doing it for free. An
unconscious fighter protects nothing.

## Not designed yet

Each of these gets its own short design round when its turn comes:
changing weapons in a fight, chasing someone who has got away, effects
that do more than [an effect type can say](#holds), cover, grappling
beyond a [hold](#holds), guarding and terrain.

Changing weapons has a direction already: a fighter drops or stows what
they hold and wields something else. How long that takes is rolled from a
quick draw skill against a difficulty that the holster or sheath names.

Reading about real fights turned up more that the design lacks. The order
is a judgement of how much each would change a fight.

1. Both fighters hitting at once. In an analysis of some 314,000
   exchanges in tournaments with blunt swords, both scored in 13% to 26%,
   depending on the rules.
2. What armour costs the wearer in movement. Its cost in stamina is its
   [load](#effort): walking in 30 to 50 kg of plate took about twice the
   energy of walking without (Askew and others, 2012).
3. Gaps within a covered part, such as a visor or an armpit, for an aim to
   find. Parts with no armour at all can be aimed at today.
4. Room: a doorway that lets one fighter meet two one at a time, a limit
   on how many can reach one fighter, and whether one who has turned
   to run can parry at all.
5. Losing the will to fight before being disabled. This probably belongs
   in scripts.

Grappling, already named above, is what a dagger is for once inside.

The engine has no pools for stamina or focus. Tiredness is skill recharge,
and stamina is a skill rolled as [effort](#effort). A wizard who wants mana
or rage keeps a number in script state.

## Build list

Combat is built in small steps. Each step that adds a rule is simulated
before the next one starts.

The simulation is a program that runs many fights between varied fighters
without a server and writes logs. The logs are read to check that fights
tend to end in unsurprising ways, and that the surprises are still
believable. Nothing is wired into the server that has not been simulated and
accepted.

Status is one of: not started, built, simulated, accepted. Each step gets a
line on what its simulation showed and what changed because of it, under
[What the simulations showed](#what-the-simulations-showed).

| Step | Adds | The simulation answers | Status |
|---|---|---|---|
| 0 | Fix: a failed check could blame a different skill each time for the same roll | | accepted |
| 1 | The duel: two fighters with only body health, one attack each, dodge, attack timing on a fake clock, death at zero, and the simulation program | Does skill difference decide fights the way it should? How long do fights last? | accepted |
| 2 | Parry and block | Are equal fights with all three defences too slow? | accepted |
| 2b | Distance and footwork | Does the longer weapon have an edge that good footwork can beat? | accepted |
| 2d | Recovery time on parry and block | Does a fast weapon get an edge over a slow one, without changing fights between like weapons? | accepted |
| 2c | Effort: a stamina roll with every attack and defence | Does tiring bring down a strong fighter who faces many, without odd winners? | accepted |
| 3 | Body parts: where a hit lands, part damage, passing out | Do fights end in believable ways? | accepted |
| 4 | Severing and the part tree | How often are limbs lost? | accepted |
| 5 | Bleeding and healing | Do the wounded die, recover or linger for sensible times? | accepted |
| 6 | Critical hits | How often do they happen, and do they make duels too short? | accepted |
| 7 | Armour | Is armour worth wearing without making fights endless? | accepted |
| 8 | Gear condition and wear | Does gear last a sensible number of fights? | accepted |
| 9 | Holding rules, natural attacks, several attacking parts | Is two fists against one sword a fair picture? | accepted |
| 10 | Several fighters, multi targeting | Do three against one and one against three come out right? | accepted |
| 11 | Stances | Do stances give real choices? | accepted |
| 12 | Fleeing | Can a fighter get away, and from whom? | accepted |
| 13 | Aiming at parts and protecting parts | Are they real choices, and for whom? | accepted |
| 14 | Skill modifiers from hurt parts and temporary effects, hurt legs and hands, more effort with fewer hands, slower closing | Does a lame fighter lose the distance and fail to get away? Is a weapon in too few hands tiring? | accepted |
| 15 | Reach, and a main attack that pays nothing for the parts beside it | Is a second weapon never worse than none? Does reach help the long weapon? | accepted |
| 16 | Effort from the body and the load of all gear, one roll per blow defended | Is armour cheap in one fight and tiring over many? | accepted |
| 17 | One pace per weapon type for attack timing and defence recovery | Do results stay the same with one number where there were three? | accepted |
| 18 | One handling level per attack for speed, aim and wear, and wear from the attack roll | Does a weapon still last a sensible number of fights? | accepted |
| 19 | Effort for the struggle over distance, no aiming without a cost, dodge on the body type, combat rules as settings | Does the lighter fighter gain where the two want different distances? | accepted |
| 20 | Every simulated fighter armed by the kit, parry and block useless when used again at once, missing hands slow and unsteady the aim, a shield that parries and bashes | Do results hold when the simulator uses only what a server uses? | accepted |
| 21 | A parried blow leaves the attacker open until their next attack | Does it shorten fights without changing which weapon wins? | accepted |
| 22 | A main attack chosen by what the fighter can expect from it, and tests that aiming is a trade | Does aiming pay where there is a reason and for the trained, and cost otherwise? | accepted |
| 23 | Two test spears: a long one for two hands and a short one for one | Is the long spear better alone, and the short one the choice beside a shield? | accepted |
| 24 | A band of distances per attack, in place of the reach and the two penalties per metre | Do the weapons win about as often as the accounts found say? | accepted |
| 25 | Missiles: speed as a server setting, movement held to speed and time, slower closing only on one who strikes, attacks that are worse on the move and harder to defend against | Does an archer win from far off and lose up close, and do shield and armour help? | accepted |
| 26 | Running: speed decides the distance when nobody is inside a weapon's reach, fleeing becomes a race out of reach, hurrying takes effort, hurt feet slow running | Is a backing archer caught? Can a fighter still get away, and not on one foot? | accepted |
| 27 | Stretch: time between attacks and movement speed grow with skill without a top | Does anything change at the built-in strength? | accepted |
| 28 | Power: skills of their own for the damage of a blow | Is strength worth training, next to skill with the weapon and speed? | accepted |
| 29 | Attack, power and speed rolls ignore recharge. Replaced by step 30 | Can a skill be rolled twice for one blow? | accepted |
| 30 | Actions: every roll of one attack uses a skill once | Does anything change but fights with skills that tire? | accepted |
| 31 | Fixes from the review before steps 25 to 29 were accepted | Does any fight change? | accepted |
| 32 | The move before an attack, and a whole step back, belong to the action | Does any fight change? | accepted |
| 33 | Charge: a roll says how many uses it is worth. Replaced by step 39 | Does any fight change? | accepted |
| 34 | Fights start 3 m apart | Who gains when nobody starts at their own distance? | accepted |
| 35 | Footwork gets the time left after a run in | Does the longer weapon lose its free first distance? | accepted |
| 36 | Footwork gets the time left after a chase to a reach | Does any fight change? | accepted |
| 37 | Work tires by the time it takes | Who tires faster, and does a short move still cost a whole use? | accepted |
| 38 | A blow and warding it off are work for the time the blow took | Does striking still cost less than warding off? | accepted |
| 39 | Each second of work is paid once: work is the time since the fighter last worked, and a second is one use | Does anything but the pace of tiring move? | accepted |
| 40 | Work covers a stretch of time, and each stretch is paid once | Does anything move? | accepted |
| 41 | A move starts from how rested the fighter was when it began | Does anything move? | accepted |
| 42 | Fighters stand on a line: one place each, and one clock for moving each | Can one flee from several, and does a duel stay as it was? | accepted |
| 43 | Distances within a thousandth of a millimetre are the same, in the rules and not on the line | Does anything move? | accepted |
| 44 | An attack out of reach rolls nothing, and only the main attack moves the fighter | Does a second weapon still pay? Do chases still end? | accepted |
| 45 | Movement is rolled forwards: fighters move along the line at a speed, a blow begins in reach and lands when its time is up | Do ordinary fights stay as they were? What does it do to fleeing and to reach? | accepted |
| 46 | The loser of the footwork gives ground instead of standing | Does the balance hold? | accepted |
| 47 | Footwork holds no longer once the winner has won their way out of reach | What does it do to fleeing? | accepted |
| 48 | One who flees keeps the pursuer they run from until their movement is next due | Is footwork still rolled over and over against several? What does it do to fleeing from several? | accepted |
| 49 | A natural weapon is held by the part it is on: a hurt hand punches worse, and a parried fist parries worse | Do fist fights change? Does a hurt hand show? | accepted |
| 50 | A body moves on the parts that carry it: without one that works it stands, rolls no footwork and cannot flee | Does anything change for fighters with feet? Does a fighter with no feet left stand? | accepted |
| 51 | Hurt legs: one list of movement skills for the server and a penalty on each weapon type, both by the share of the carrying parts that is lost | Does a fighter on hurt feet lose more? Do healthy fights stay as they were? | accepted |
| 52 | No distance at which a body has got away: one who flees out of reach runs on, and scripts say when they are gone | Does anything change in the simulation, which keeps 20 m of its own? | accepted |
| 53 | Disengaging: one who flees is free to go a margin beyond the reach of every hand weapon aimed at them | Does anything change in the simulation? | accepted |
| 54 | Fighters stand on a plane: several who fight one spread out around them, and one who flees takes the way that keeps them furthest from all who hold them | Does a duel stay exactly as it was? What changes for one against several? | accepted |
| 55 | A blow from the side or behind is harder to parry, dodge and block: up to the behind penalty, 3 levels | How much worse does one against several do? Does fleeing from several get harder? | accepted |
| 56 | Getting away by one rule: nobody wins more than a stride in a struggle, one who flees rolls footwork like anybody and has one way to go in reach and out of it | Does any fight without an archer or a runner change? Is the bow that backs away worse off? | accepted |
| 57 | The simulation no longer looks at every event whether one who flees is out of reach: the look the engine asked for says when | How many more get away? Does anything but fleeing change? | accepted |
| 58 | An attack that holds: warded off and dodged, slowing by how well it landed. A thrown net as the test | Does a net stop one who flees? Is it worth a hand in a duel? Does any fight without one change? | accepted |
| 59 | A hand that grabs: whoever runs the fight names the attack a part makes, a hand that holds can hold on or let go, and a hold that takes firmly hurts. The built-in hold holds in place from half strength | Is a grab worth a hand? Does it keep one who flees? Does any fight without one change? | accepted |
| 60 | One who is held strikes worse, and defends worse against everybody but the holder. The built-in grab hurts sooner and more | Is an equal wrestler a match for a boxer? Do two hands hold better than one? Does any fight without a hold change? | accepted |
| 61 | Hurt legs take a share of the speed, as a hold does, and a body type says how many carrying parts it needs to move | Does a wound to a leg slow a fighter when it happens? Do fights between the unhurt stay as they were? | accepted |
| 62 | Holds tuned to the [targets](combat-targets.md): one who is held is easier to hit for the holder too, holding exposes the holder to everybody else, a hold ends beyond its reach, and what a defender loses is one rule that never takes more than the skill gives | Do a wrestler and a boxer come out where the research says? Is holding among enemies a risk? Does any fight without a hold change? | accepted |
| later | The rest of [Not designed yet](#not-designed-yet), one step each | | not started |
| last | Server wiring: queue, configs, script functions, events, fight text, the perception rule, the new movement rendering, and the wizard documentation | Not simulated; tested through the game | not started |

### What exists

- `structs/attack.go` has the attack with parry, dodge and block as phases,
  the blow that begins and lands, missiles, [holds](#holds), the speed
  and power rolls, and the quality function.
- `structs/combat.go` has hits on body parts and the checks for dead and
  unconscious, severing, wounds and healing. Critical hits, effort, the
  opening after a parry, armour layers and the wear on weapons, shields
  and armour are in `structs/attack.go`.
  What is worn where is not built: a caller hands the armour in. Waking,
  wound levels and the other [body moments](#body-moments) have no events
  yet: that is the last step, the server wiring.
- `structs/combatconfig.go` has the body types, damage types, weapon
  types, effect types, combat rules and the movement skills that
  [hurt legs](#hurt-legs) lower, with one weapon type built in, `fist`,
  and one effect type, `held`.
  The speed roll is in `structs/attack.go`. Its setting and the
  movement skills are read and set in `structs/serverconfig.go`.
- `structs/kit.go` works out a fighter's attacks, parry, dodge and block
  from their body, what their parts hold, which attack each makes and whom each part is aimed at, with the
  handicaps for multi wielding and multi targeting. An object can store its
  weapon type and what each part holds, but nothing in the server sets them
  yet, and targets and blows under way per part are not stored.
- `structs/plane.go` has the plane the fighters are on and how they
  move on it.
- `structs/fight.go` has [the fight](#the-fight): it keeps the plane,
  brings fighters onto it and takes them off, decides who contests a
  distance and which way each wants to get round an opponent or run
  from several, has each fighter's movement worked out when it is
  time, and begins and lands the blows. The movement is in
  `structs/fight_move.go` and the blows in `structs/fight_blow.go`.
- Body types name the skills for footwork, and the stride. The fight
  says when one who flees is clear of everyone who aims at them. It
  also tells each working out of movement how far the other's weapon
  reaches, keeps each blow from when it begins until it lands, and
  tells each blow how far the attacker has moved and how far round the
  defender it comes from.
- Skill modifiers are in `structs/structs.go`. An object can store
  temporary effects. The engine adds the mark after a parried blow and
  the effects of a [hold](#holds), and two effect types are built in,
  `held` and `holding`.
- Aiming and protecting are in `structs/attack.go` as `Focus`. An object
  can store the parts it aims at and protects, and how hard, but nothing in
  the server sets them yet.
- Stances are in `structs/attack.go`, and an object can store the name of
  its stance. No stance is built in. The time to take a stance can be
  rolled, but nothing uses it yet.
- `bin/combatsim` runs the scenarios in `bin/combatsim/scenarios.go`.
  It is a caller of [the fight](#the-fight): it sets up the fighters,
  says where they come in, whom they attack and when they flee, and
  counts and writes down what the fight returns.

  ```sh
  go run ./bin/combatsim -logs /tmp/fights
  ```

  It prints one line per scenario and, with `-logs`, writes the first few
  fights of each to a file, blow by blow. The same `-seed` gives the same
  fights. `-only` runs the scenarios with the given text in their name.
  `bin/combatsim/invariants_test.go` checks what must hold whatever the
  tuning. Most checks are orderings: a longer weapon wins, more skill wins
  more, fewer working limbs is worse, armour and numbers help. A few are
  wide ranges, such as how long an even fight lasts. Each check about real
  fights names what it rests on: a source or common sense. It runs with
  the other tests.

Quality is the winning side's share of the two rolls: 0.5 for an even
result, about 0.91 at ten levels better.

### What the simulations showed

**Step 1.** 4,000 fights per scenario. A person has 10 health. A sword has
10 written damage, so a perfect blow kills, and is used every 2 to 4
seconds.

| Scenario | A wins | Median length |
|---|---|---|
| Equal, all skills 10 | 50% | 11 s |
| A one level better in all skills | 71% | 10 s |
| A two levels better in all skills | 87% | 9 s |
| A five levels better in all skills | 99% | 6 s |
| A two levels better at sword only | 71% | 9 s |
| A five levels better at sword only | 85% | 6 s |
| A all sword (20/0), B all dodge (0/20) | 50% | 10 s |
| A ten levels better at speed only | 64% | 9 s |
| A dagger (half damage, twice as often), B sword | 55% | 10 s |
| Equal, sword and dodge tire | 50% | 11 s |
| A against a crate with 10 health | 100% | 6 s |

- An equal duel takes about 7 attacks, half of which land. It is over in
  two to four landed blows.
- How deadly a weapon is against health sets how much luck there is. With
  the sword at a fifth of a person's health an even duel took 35 attacks,
  and a sword-only edge of two levels won 86%. At two fifths it won 78%,
  and at a perfect blow kills, 71%.
- Being better at everything is three edges at once: attack, dodge and
  speed. That is why "two levels better in all skills" is stronger than two
  levels at the sword.
- Tiring changes nothing in an even duel: both sides tire alike, and only
  the ratio of the rolls matters.
- A dagger beats a sword slightly, because the sword wastes more of its
  damage on blows that kill with health to spare.

**Step 2.** 4,000 fights per scenario, same person and sword. Everyone
dodges. Parry and block are added to both sides unless it says otherwise.

| Scenario | A wins | Median length | Attacks that land |
|---|---|---|---|
| Dodge only, equal | 50% | 11 s | 50% |
| Parry and dodge, equal | 49% | 41 s | 17% |
| Parry, dodge and block, equal | 50% | 3 min 41 s | 4% |
| Parry and dodge, A two better at sword | 84% | 23 s | 27% |
| All three, A two better at sword | 94% | 1 min 17 s | 10% |
| A has a shield, B has none | 97% | 59 s | 10% |
| A cannot parry, B can | 6% | 14 s | 34% |
| Parry and dodge, equal, skills tire | 50% | 1 min 3 s | 11% |
| All three, equal, skills tire | 47% | 14 min 38 s | 1% |

- The risk came true. Each added defence makes an even fight several times
  longer, and a longer fight is a more certain one.
- One more defence than the opponent decides the fight almost alone.
- Tiring makes it worse, not better. The attacker's skill is used on every
  attack, but dodge and block are only used when the attack reaches them,
  so they stay fresher than the attack they face. 7% of the fights with all
  three defences and tiring had no winner after half an hour.
- That rule was not accepted. Measured longsword sparring lasts about 25
  seconds to a deciding hit (8 to 89 seconds), so the fights with all three
  defences were about ten times too long.

Four changes were tried. The one kept is the defence penalty: every defence
roll is 3 levels lower.

| Scenario | A wins | Median length | Attacks that land |
|---|---|---|---|
| Dodge only, equal | 49% | 6 s | 75% |
| Parry and dodge, equal | 49% | 13 s | 50% |
| Parry, dodge and block, equal | 50% | 32 s | 27% |
| Parry and dodge, A two better at sword | 77% | 9 s | 60% |
| All three, A two better at sword | 88% | 16 s | 40% |
| A has a shield, B has none | 87% | 17 s | 39% |
| A cannot parry, B can | 16% | 8 s | 63% |
| A dagger, B sword | 53% | 13 s | 50% |
| A dagger that parries 5 levels worse, B sword | 25% | 10 s | 56% |
| Parry and dodge, equal, skills tire | 50% | 14 s | 42% |
| All three, equal, skills tire | 51% | 55 s | 15% |

- Fight lengths now match the sparring measurements, and each defence is
  clearly worth having without deciding the fight alone.
- A larger penalty makes every fight a few blows long whatever the
  defences: at 5 levels the fight with all three took 13 seconds.
- A fighter with only dodge against a sword lasts about four attacks.
- Tried and dropped: a penalty on each later defence in the same attack
  (works, but makes a shield nearly worthless); halving parry and block
  when both are used (leaves parry with dodge untouched); recharge time on
  dodge (leaves parry with block untouched). A stamina skill in every roll
  was also tried here and came back as step 2c.

**Step 2b.** 4,000 fights per scenario. Everyone parries and dodges. Best
distances are 0.6 m for the dagger, 1.2 m for the sword and 2.5 m for the
spear. The dagger does half the damage twice as often; the spear is a sword
with more reach.

| Scenario | A wins | Median length |
|---|---|---|
| A dagger, B sword | 25% | 23 s |
| A dagger that parries 5 levels worse, B sword | 6% | 13 s |
| A dagger with 5 better footwork, B sword | 78% | 19 s |
| A dagger, B sword with 5 better footwork | 1% | 19 s |
| A dagger, B dagger | 51% | 13 s |
| A spear, B sword | 79% | 32 s |
| A spear, B sword with 5 better footwork | 8% | 24 s |
| A spear, B dagger | 77% | 45 s |

- The longer weapon wins about three fights in four on even footwork.
- Footwork decides fights between unlike weapons, and does nothing when
  the weapons are alike. Five levels of it turn a match around.
- Fights between unlike weapons are longer, because many attacks are made
  from a poor distance and do little.
- A first version let only the attacker move. Whoever attacked more often
  then controlled the distance, and a dagger did as well against a spear as
  against another dagger.

**Step 2d.** Same scenarios. Sword and shield take 2 seconds to recover
after a parry or block, the dagger half a second. The parry and block
skills have a reuse value of 0.2.

| Scenario | A wins before | A wins with recovery |
|---|---|---|
| A dagger, B sword | 25% | 42% |
| A dagger that parries 5 levels worse, B sword | 6% | 13% |
| A dagger with 5 better footwork, B sword | 78% | 87% |
| A spear, B dagger | 77% | 64% |
| A spear, B sword | 79% | 79% |
| Every scenario with two swords | | unchanged |

- Fights between like weapons do not change at all, because the sword's
  recovery is no longer than its shortest time between blows.
- With a recovery of 3 seconds the dagger beats the sword 59%, so 2 seconds
  is near the top of what works.
- Two attackers against one should hurry a parry the same way. That is
  checked in step 10.

**Step 2c.** Every attack and defence has an effort challenge of stamina
against level 0. Stamina is at level 10, recharges in 10 minutes, and each
use leaves 95% of it. 4,000 fights per scenario.

| Scenario | A wins without | A wins with effort |
|---|---|---|
| Parry and dodge, equal | 49% | 50% |
| A two better at sword only | 77% | 76% |
| A has a shield, B has none | 87% | 83% |
| A cannot parry, B can | 16% | 16% |
| A dagger, B sword | 42% | 45% |
| A spear, B sword | 79% | 80% |
| A fresh, B straight from one fight | | 57% |
| A fresh, B straight from three fights | | 78% |

A strong fighter against a line of 20 fresh opponents, one after another,
keeping wounds and tiredness. The number is how many they kill on average.

| A is better at everything by | Without effort | With effort |
|---|---|---|
| 3 levels | 8.7 | 4.9 |
| 5 levels | 17.7 | 9.6 |
| 8 levels | 19.9 | 16.3 |

Kit against kit at equal skill, with effort. Each cell is how often the row
beats the column.

| | Dagger | Sword | Spear | Sword and shield | Spear and shield |
|---|---|---|---|---|---|
| Dagger | | 46% | 37% | 23% | 25% |
| Sword | 54% | | 22% | 16% | 5% |
| Spear | 63% | 78% | | 56% | 16% |
| Sword and shield | 77% | 84% | 44% | | 15% |
| Spear and shield | 75% | 95% | 84% | 85% | |

- A fresh fighter is almost unaffected, and a fighter who would cut down a
  whole line tires and falls part of the way through.
- The share of stamina left after each use sets how soon that happens.
  With 90% left the five-level fighter kills 5 of the line and a shield is
  worth 76%; with 98% left they kill 16.
- The dagger does better against the spear than the sword does. It attacks
  faster than the spear's parry recovers. It also parries as well as a
  sword here, which a real dagger does not.
- The spear is used in one hand at no cost, with or without a shield.
  Holding rules come in step 9.
- First tried with stamina in the skill list of every roll. Averaging then
  halved every other skill edge: two levels better at the sword won 65%.

**Step 3.** Fighters have the built-in humanoid body. A hit lands on a part
by hit weight, the body loses the damage wherever it landed, and a fighter
with the head or torso disabled passes out. Nothing wakes them yet, so the
other fighter finishes them. 4,000 fights per scenario, without effort
rolls unless it says so.

| Scenario | A wins before | A wins with bodies | Median length | Loser killed helpless |
|---|---|---|---|---|
| Parry and dodge, equal | 49% | 49% | 9 s | 62% |
| All three, equal | 50% | 50% | 20 s | 67% |
| A two better at sword only | 77% | 69% | 8 s | 60% |
| A has a shield, B has none | 87% | 77% | 12 s | 62% |
| A cannot parry, B can | 16% | 27% | 7 s | 56% |
| A spear, B sword | 79% | 73% | 21 s | 58% |
| A five better at everything, line of 20, with effort | 9.6 killed | 10.4 killed | | |

- Fights are a third shorter and less decided by skill. Six fights in ten
  are settled by one blow that knocks the loser out.
- The head has a tenth of the body's health, so
  with 10 health any blow to it of 1 damage or more knocks a person out. A
  blow to the torso needs 3.
- Most killing blows landed on a limb: of 650 logged deaths, 180 were by a
  blow to the torso, 65 to the head, and 400 to an arm, leg, hand or foot.
  A hand with half a point of health took a blow of 7 and the body lost all
  7. The rule was changed: the body loses no more than the part can.

With that change:

| Scenario | A wins | Median length | Loser killed helpless |
|---|---|---|---|
| Parry and dodge, equal | 49% | 21 s | 95% |
| All three, equal | 50% | 31 s | 94% |
| A two better at sword only | 63% | 18 s | 95% |
| A has a shield, B has none | 73% | 23 s | 93% |
| A cannot parry, B can | 32% | 17 s | 93% |
| A spear, B sword | 70% | 35 s | 92% |

- Nobody dies of one blow any more, but a blow did at most 2 to the head
  and still knocked out at 1, so nearly every fight was decided by a
  knockout that was mostly luck.

The humanoid's numbers were then set by what they mean. Hit weight is the
size of the part. Health is how much the part can take before it stops
working.

| Part | Hit weight | Health, as a share of the body's |
|---|---|---|
| Head | 9% | 0.2 |
| Torso | 36% | 0.5 |
| Each arm | 7% | 0.2 |
| Each hand | 2% | 0.1 |
| Each leg | 14% | 0.3 |
| Each foot | 4% | 0.1 |

| Scenario | A wins | Median length | Loser killed helpless |
|---|---|---|---|
| Parry and dodge, equal | 49% | 13 s | 59% |
| All three, equal | 50% | 28 s | 56% |
| A two better at sword only | 70% | 10 s | 59% |
| A has a shield, B has none | 81% | 16 s | 55% |
| A cannot parry, B can | 25% | 9 s | 59% |
| A spear, B sword | 74% | 29 s | 53% |

- Fight lengths are back where they were before bodies, and skill counts
  for more again.
- About six fights in ten include a knockout. Seven in ten knockouts are by
  a blow to the torso and three in ten by a blow to the head.
- A blow to the head needs 2 damage to knock out and can do 4 to the body.
  A blow to the torso needs 5 and can do all 10.
- Protecting a part and aiming at one came in step 13.
- A disabled arm or leg changes nothing yet. Holding rules come in step 9.


**Step 4.** A blow that goes far enough beyond what a part had left cuts
it off, and what is attached below goes with it. A lost head is death. The
thresholds were the old draft's: 1.5 times the part's health for the head, 1
for arms and legs, 0.8 for hands and feet, never for the torso. 4,000 fights
per scenario.

| Scenario | A wins | Median length | Loser beheaded | Parts lost per fight |
|---|---|---|---|---|
| Parry and dodge, equal | 49% | 12 s | 17% | 1.1 |
| All three, equal | 50% | 27 s | 13% | 1.0 |
| A two better at sword only | 71% | 9 s | 19% | 1.2 |
| A has a shield, B has none | 81% | 15 s | 15% | 1.0 |
| A dagger, B dagger | 51% | 12 s | 0% | 0.4 |
| A spear, B sword | 73% | 28 s | 9% | 0.8 |

- Who wins and how long it takes barely changed. A lost limb costs nothing
  yet beyond the blow that took it: holding rules come in step 9 and
  bleeding in step 5.
- Limbs are lost far too often. A sword fight costs one part on average,
  and about half of the sword blows that land on a limb take it off (14
  of 29 in the logs that were read). An arm has 2
  health and comes off when a blow goes 2 beyond that, so any sword blow
  of 4 on an unhurt arm is enough.
- One sword fight in six ends with a head cut off, which is the only way a
  single blow kills now.
- Daggers cut off hands and feet in two fights out of five, and never a
  head. Piercing damage severs half as readily as slashing.

The rule was then made simpler. The sever threshold is gone: a part comes
off when the overkill, times the sever multiplier, is more than the part's
health. The root never comes off. All sever multipliers were halved, so
slashing is 0.5 and piercing 0.25.

| Scenario | A wins | Median length | Loser beheaded | Parts lost per fight |
|---|---|---|---|---|
| Parry and dodge, equal | 49% | 12 s | 14% | 0.7 |
| All three, equal | 51% | 28 s | 9% | 0.6 |
| A two better at sword only | 70% | 9 s | 16% | 0.8 |
| A has a shield, B has none | 81% | 16 s | 12% | 0.7 |
| A dagger, B dagger | 51% | 12 s | 0% | 0.01 |
| A spear, B sword | 73% | 28 s | 5% | 0.4 |

- Daggers no longer take limbs off.
- Swords still take a part in two fights out of three. On an unhurt part a
  sword blow must be 6 for an arm or head, 9 for a leg and 3 for a hand
  or foot. Hands and feet go easily because their health is small.
- Accepted with the rate as it is. Sword damage is to be set once bleeding
  and critical hits are in.

**Step 5.** A hit that lands opens a wound, which drains body health at a
rate that falls to nothing as it closes, and the body heals. The humanoid's
numbers are placeholders: a wound starts at 0.01 health a second per point
of damage, a hit of less than 1 opens none, a wound closes in a minute
after an even healing roll, and a body heals fully in an hour. 4,000 fights
per scenario. After each fight the winner is followed until their wounds
close.

| Scenario | A wins | Median length | Wounds per fight | Fights with a death by blood loss | Winner dies afterwards |
|---|---|---|---|---|---|
| Parry and dodge, equal | 48% | 12 s | 2.7 | 6% | 9% |
| All three, equal | 49% | 26 s | 3.3 | 12% | 7% |
| A two better at sword only | 70% | 9 s | 2.4 | 6% | 8% |
| A five better at everything | 98% | 6 s | 1.4 | 3% | 0.2% |
| A has a shield, B has none | 81% | 15 s | 2.7 | 8% | 6% |
| A dagger, B dagger | 48% | 11 s | 5.3 | 8% | 16% |
| A spear, B sword | 77% | 26 s | 2.6 | 13% | 3% |

- Who wins and how long a fight takes did not change.
- A wound drains 0.05 health a second at the median and 0.12 at most. Over
  the minute it stays open that is 1 to 3 health of 10.
- In an even sword fight, the winner bleeds to death afterwards one time in
  eleven. Of the winners who live, two in five lose more health before
  their wounds close: 0.8 at the median.
- Longer fights have more deaths by blood loss during the fight.
- Dagger fights bleed the most: many small wounds, and piercing bleeds more
  than slashing.
- A lost limb bleeds no worse than any heavy blow, and rarely kills alone.
  The artery is the critical hit of step 6.
- Healing plays no part at this scale: an hour for a full body.
- Accepted. Weapon damage stays at 10 until critical hits are in. A trial
  with sword damage 6 gave 18 s for an even sword fight, a limb lost in
  one fight of three and a beheading in one of thirty.

**Step 6.** A hit that keeps more than the attack's critical share of its
force is critical. The sword and spear have 0.7, the dagger 0.8.

The first version gave a critical hit two effects of its own: it disabled
the part outright, and it bled by a rate set on the body type. With 10
damage that changed nothing but the blood, because a blow that clean had
already disabled the part. It was replaced by critical damage, applied as
an ordinary hit.

Even sword fights with parry and dodge, 4,000 per row. The dagger has half
of both numbers.

| Sword damage | Critical damage | Median length | With shields | Loser beheaded | Parts lost per fight | Two better at sword wins | Shield against none wins |
|---|---|---|---|---|---|---|---|
| 10 | 0 | 12 s | 26 s | 12% | 0.7 | 70% | 81% |
| 8 | 4 | 14 s | 32 s | 9% | 0.6 | 72% | 84% |
| 6 | 0 | 18 s | 43 s | 3% | 0.3 | 74% | 86% |
| 6 | 6 | 17 s | 42 s | 8% | 0.6 | 74% | 86% |
| 6 | 10 | 17 s | 42 s | 9% | 0.6 | 74% | 86% |
| 5 | 10 | 20 s | 50 s | 8% | 0.6 | 75% | 89% |
| 4 | 8 | 24 s | 64 s | 8% | 0.4 | 77% | 91% |
| 4 | 12 | 23 s | 63 s | 8% | 0.5 | 77% | 91% |
| 3 | 12 | 29 s | 86 s | 8% | 0.5 | 79% | 93% |

- Ordinary damage sets how long a fight takes and how much skill and a
  shield count. Critical damage hardly touches either.
- Critical damage sets how often parts come off. Any amount of it brings
  beheadings to about 8%, and more of it adds little: the body loses no
  more than the part can take, so the extra is overkill.
- About one hit in three is critical, at any of these levels. The
  critical share sets that and nothing else: at 6 and 6, a share of 0.7
  gives 1.1 critical hits per fight, 0.9 gives 0.5 and 0.95 gives 0.3.

Accepted with the test weapons at these values: sword and spear 6 damage,
6 critical damage and a critical share of 0.9; dagger 3, 3 and 0.93. With
them, 4,000 fights per scenario:

| Scenario | A wins | Median length | Loser beheaded | Parts lost per fight | Critical hits per fight | Winner dies afterwards |
|---|---|---|---|---|---|---|
| Parry and dodge, equal | 48% | 18 s | 5% | 0.5 | 0.5 | 9% |
| All three, equal | 50% | 43 s | 4% | 0.3 | 0.4 | 5% |
| A two better at sword only | 74% | 14 s | 6% | 0.5 | 0.6 | 8% |
| A ten better at everything | 99.9% | 6 s | 13% | 0.7 | 1.5 | 0% |
| A has a shield, B has none | 86% | 23 s | 5% | 0.4 | 0.5 | 3% |
| A cannot parry, B can | 18% | 12 s | 7% | 0.6 | 0.8 | 7% |
| A dagger, B sword | 42% | 28 s | 3% | 0.3 | 0.5 | 8% |
| A dagger, B dagger | 50% | 19 s | 0% | 0.01 | 0.5 | 17% |
| A spear, B sword | 78% | 42 s | 3% | 0.2 | 0.5 | 3% |

Against a line of 20 with effort rolls, a fighter three, five or eight
levels better now kills 4.0, 7.5 or 13.6, down from 4.9, 9.6 and 16.3
before bodies: wounds add up over a long fight, and about half of these
fighters end by bleeding to death.

For a line of opponents the table's beheaded and blood loss columns count
events per fight and can pass 100%.

**Step 7.** Armour on the part that was hit takes a set amount of force.
The test armours are placeholders and cover the whole body unless it says
shirt. All fighters have every skill at 10 unless it says so.

| Armour | Slashing | Piercing | Bludgeoning | Use challenge | Use penalty |
|---|---|---|---|---|---|
| Leather | 3 | 1 | 3 | light armour against level 0 | 1 |
| Mail | 8 | 5 | 2 | medium armour against level 5 | 3 |
| Plate | 11 | 9 | 6 | heavy armour against level 10 | 5 |

2,000 fights per scenario, swords with parry and dodge unless it says so.

| Scenario | A wins | Median length | Attacks stopped by armour | Attacks that land |
|---|---|---|---|---|
| No armour | 48% | 18 s | | 52% |
| A leather, B none | 70% | 21 s | 5% | 47% |
| A mail shirt, B none | 66% | 20 s | 4% | 48% |
| A mail, B none | 93% | 23 s | 12% | 40% |
| A plate, B none | 97% | 24 s | 15% | 36% |
| A plate, B mail | 75% | 66 s | 28% | 22% |
| Both mail | 49% | 54 s | 24% | 26% |
| Both plate | 49% | 91 s | 32% | 18% |
| Both mail and shield | 51% | 3 min | 17% | 10% |
| Both mail, A two better at sword only | 91% | 25 s | 21% | 40% |
| A none and five better at everything, B mail | 99% | 11 s | 4% | 50% |
| A none and five better at everything, B plate | 99% | 12 s | 6% | 47% |
| A dagger, B sword, both mail | 78% | 81 s | 16% | 16% |
| A spear, B sword, both mail | 95% | 106 s | 9% | 9% |

- Armour is worth wearing: between equals, mail wins nine fights in ten
  against none, and fights between armoured equals take three to five
  times as long, not for ever.
- Armour takes a set amount, so it matters against blows near its own
  level and hardly at all against a much better fighter: five levels
  better beats plate as easily as it beats nothing.
- For the same reason a small edge counts for much more in armour. Two
  levels better at the sword wins 91% in mail against 74% without.
- The damage type decides. Mail is weak against points, so in mail the
  dagger beats the sword and the spear nearly always does.

**Step 8.** Items lose condition and work worse as they do. Armour now
protects in full from an even use roll, and deflects only above that. The
numbers are placeholders: a weapon has 10 condition and takes a twentieth
of the damage it deals, less for a good wear roll; a shield has 40; leather
60 with a deflection share of 0.1, mail 200 with 0.4, plate 300 with 0.8.
Every item costs 10 levels when its condition is gone. 4,000 fights per
scenario, equal skills unless it says so. Wear is the share of condition A's
item loses in one fight.

| Scenario | A wins | Median length | Weapon wear | Shield wear | Armour wear |
|---|---|---|---|---|---|
| Parry and dodge, equal | 50% | 18 s | 1.9% | | |
| All three, equal | 50% | 38 s | 1.9% | 19% | |
| A has a shield, B has none | 81% | 23 s | 2.5% | 12% | |
| A leather, B none | 69% | 21 s | 2.2% | | 4.5% |
| A mail, B none | 94% | 24 s | 2.6% | | 2.9% |
| A plate, B none | 99% | 25 s | 2.7% | | 2.4% |
| A plate, B mail | 88% | 81 s | 2.4% | | 8.0% |
| Both mail | 50% | 64 s | 1.8% | | 7.6% |
| Both plate | 52% | 2.4 min | 1.8% | | 14% |
| Both mail and shield | 50% | 2.1 min | 1.9% | 49% | 9.2% |

- A weapon lasts about 50 fights, a shield 5 to 8 against unarmoured
  opponents and 2 in a long armoured fight, mail 13 to 35 fights and plate 7
  to 40. Leather lasts about 20.
- Wear shortens the longest fights. Mail and shield against the same took
  3 minutes before and takes 2 now, because the shields give out.
- Armour that protects in full from an even roll is stronger for the
  wearers in these tests, whose skill matches their armour: plate beats
  mail 88% of the time, up from 75%, and plate against plate takes 2.4
  minutes, up from 1.5.
- Plate wears fastest when worn by someone only just good enough, in a long
  fight. Its high deflection share pays off only for a wearer well above
  its awkwardness.
- A weapon is a quarter worn after 15 opponents in a row, which costs 2.5
  levels. A fighter five levels better now beats a line of 20 in 29% of
  runs, down from 68%, and kills 14.6 on average, down from 17.1.

Weapon wear was then given the same shape as armour's deflection: an even
wear roll or worse wears the weapon in full, and a better one spares it up
to a sparing share, 0.8 for the test weapons. With the wear share at 0.05 a
sword lost 3.2% a fight, so the share was lowered to 0.03, which gives 1.9%
again. A fighter ten levels better loses 1.4%. Against a line of 20, three,
five and eight levels better kill 5.6, 13.5 and 19.5, and the sword is a
third worn at the end.

Accepted.

**Step 9.** Fighters marked "hands" fight with what their hands hold. A
weapon in fewer hands than it wants loses levels, and a disabled or lost
hand holds nothing. The best parry and the best block among the held things
are used. A fighter attacks with their most damaging weapon only, unless it
says otherwise; one who attacks with more parts rolls multi wielding with
every attack.

The numbers are placeholders. A fist does 2 bludgeoning damage every 1 to 2
seconds from half a metre, and at first could not parry or block. The greatsword does
half again the sword's damage from 1.6 m every 3 to 5 seconds, wants two
hands and loses 5 levels per missing hand. The humanoid's multi-wielding
challenge was at level 10 at this step, and its penalty is 8 levels per extra part. 1,500
fights per scenario, unarmoured, all skills at 10 unless it says so.

| Scenario | A wins | Median length |
|---|---|---|
| Fist against fist | 52% | 15 s |
| Both fists against one fist | 48% | 15 s |
| Both fists, ten better at multi wielding, against one fist | 83% | 11 s |
| Sword against sword | 51% | 18 s |
| Sword and fist against sword | 33% | 20 s |
| Sword and fist, ten better at multi wielding, against sword | 63% | 16 s |
| Fist against sword | 2% | 15 s |
| Fist, five better unarmed, against sword | 27% | 13 s |
| Sword and shield against sword | 82% | 23 s |
| Sword and shield against sword and fist | 93% | 24 s |
| One of two daggers against sword | 43% | 28 s |
| Two daggers against sword | 51% | 26 s |
| Two daggers, ten better at multi wielding, against sword | 80% | 16 s |
| Greatsword against sword | 66% | 24 s |
| Greatsword in one hand against sword | 4% | 24 s |

- A second attacking part is a trade for a person. Untrained, both fists
  are no better than one, and adding a punch to a sword loses fights.
  Trained, it wins them.
- Two daggers together draw level with a sword, where one dagger does not.
- A shield in the off hand is worth much more than a fist there.
- A bare fist hardly ever beats a sword, because it cannot parry. Five
  levels of unarmed skill win one fight in four.
- A greatsword beats a sword two times in three, and is nearly useless in
  one hand.
- An earlier run had every free hand punching by default. Sword against
  sword then took 11 s and a fist fight 8 s.
- The fist was then given a parry, five levels worse than a weapon's, and
  still no block. Fist against sword wins 4%, and with five levels more
  unarmed skill 48%, up from 27%. Fist against fist takes 20 s.
- The simulation lets a fighter want one distance, that of their most
  damaging attack. The design does not say this yet. It belongs with step
  10.

Accepted.

**Step 10.** Several fighters fight at once. Each attack has a target. A
fighter contests the distance with the target of their main attack only,
and anyone else attacking them gets the distance they want. A fighter whose
parts aim at more than one target rolls multi targeting with every attack.

In the simulation the fighters of a team start on different opponents. One
whose target dies or passes out goes on to one still standing, and the
attack is timed afresh. The helpless are killed last.

3,000 fights per scenario, sword, parry and dodge, unarmoured, all skills at
10 unless it says so. The even team fights were run 20,000 times.

| Scenario | A wins | Median length |
|---|---|---|
| One against one | 50% | 18 s |
| One against two | 3% | 11 s |
| One against three | 0.1% | 6 s |
| Three against one | 99.9% | 6 s |
| One, five better at everything, against two | 95% | 18 s |
| One, five better, against three | 75% | 25 s |
| One, ten better, against three | 99% | 17 s |
| One, ten better, against six, three at a time | 98% | 34 s |
| One with a shield against two | 12% | 17 s |
| One in plate against three | 25% | 39 s |
| Two against two | 50% | 22 s |
| Three against three | 50% | 24 s |
| Three against two | 93% | 16 s |
| Two with daggers against one sword | 99% | 10 s |
| Sword against two bare fists | 18% | 16 s |

- Numbers win. Between equals, one against two wins 3 fights in 100, and
  three against two win 93.
- Skill can make up for numbers. Five levels better beats two nearly
  always and three in three fights out of four.
- The lone fighter cannot parry everything. A parry needs time to recover,
  so the share of all attacks that is parried falls from 23% one against
  one to 14% one against three.
- A shield or plate helps the outnumbered, but not enough: plate wins 99%
  against one unarmoured opponent and 25% against three.
- Two daggers against a sword nearly always win, where one dagger wins 41%.
  The swordsman can keep only one of them at a distance.

Multi targeting, with A five levels better at everything, holding two
daggers, against two with swords. The humanoid's multi-targeting challenge
was at level 10 at this step, and its penalty is 8 levels per extra target.

| A fights with | A wins | Median length |
|---|---|---|
| One dagger | 98% | 16 s |
| Both daggers at one opponent | 99% | 10 s |
| A dagger at each opponent | 97% | 15 s |
| A dagger at each, ten better at multi wielding and multi targeting | 99% | 10 s |

- Aiming at two opponents at once is never better than both weapons at one
  of them. Even with the skills to do it for free, it only draws level.
  Killing one opponent first is the better plan. Multi targeting is a way
  to do something else, such as holding one opponent off, not a way to win
  faster.
- Not simulated: a team of different fighters, such as a spear and a
  dagger together. A simulated team has one kind of fighter.

Accepted.

**Step 11.** A fighter can fight in a stance. Two test stances each move
three levels between attack and defence. Aggressive gives +3 to attack and
-3 to parry, dodge and block. Defensive is the reverse. Each stance has its
own skill, rolled against level 10. 4,000 fights per scenario, sword in one hand,
unarmoured, all skills at 10 unless it says so.

| Scenario | A wins | Median length | Attacks that land |
|---|---|---|---|
| No stances | 51% | 19 s | 50% |
| Aggressive against none | 50% | 11 s | 75% |
| Defensive against none | 50% | 46 s | 20% |
| Aggressive against defensive | 50% | 17 s | 49% |
| Both aggressive | 51% | 9 s | 86% |
| Both defensive | 51% | 2.2 min | 7% |
| Aggressive, ten worse at the stance, against none | 20% | 10 s | 73% |
| Aggressive, ten better at the stance, against none | 82% | 10 s | 73% |
| Defensive, ten worse at the stance, against none | 5% | 31 s | 25% |
| Defensive, ten better at the stance, against none | 94% | 31 s | 25% |
| None against two | 3% | 10 s | 56% |
| Aggressive against two | 3% | 7 s | 77% |
| Defensive against two | 3% | 22 s | 26% |

- Between fighters equally good at the stance, a stance does not change
  who wins. It changes how fast the fight is decided: an aggressive fighter
  hits more and is hit more, a defensive one less of both.
- The choice is about time. A defensive fighter against two lasts twice as
  long, which matters if help is coming. An aggressive one ends things
  fast, for better or worse.
- The stance skill decides a lot. Ten levels better at the stance wins 82%
  aggressive and 94% defensive, because a good roll doubles the bonus and
  removes the penalty. The defensive stance gains more from skill because
  it has three bonuses and one penalty.
- Not simulated: the time to take a stance, and changing stance during a
  fight.

Accepted.

**Step 12.** A fighter can back out of a fight. For a person a step back
takes 1 to 2 seconds and gains up to 2 metres, and 5 metres from every
pursuer is far enough. 4,000 fights per scenario, sword, parry and dodge,
unarmoured, all skills at 10 unless it says so. A flees from the start
unless it says otherwise.

| Scenario | Gets away | Dies | Median length |
|---|---|---|---|
| From a sword | 91% | 9% | 21 s |
| From a sword, footwork five better | 100% | 0% | 6 s |
| From a sword, footwork five worse | 2% | 98% | 33 s |
| From a dagger | 88% | 12% | 24 s |
| From a spear | 96% | 4% | 12 s |
| From two swords | 30% | 70% | 37 s |
| From three swords | 3% | 97% | 23 s |
| From three swords, footwork five better | 98% | 2% | 8 s |
| In a defensive stance, from a sword | 98% | 2% | 23 s |

A fighter who fights, and flees once at half health or less:

| Scenario | A wins | A dies | A gets away |
|---|---|---|---|
| Against a sword | 31% | 36% | 33% |
| Against a sword, three worse at everything | 2% | 97% | 2% |
| Against two swords | 1% | 89% | 10% |

- Footwork decides. Five levels better always gets away, five worse almost
  never.
- Numbers hold a fighter. An equal gets away from one pursuer nine times
  in ten, from two three times in ten and from three hardly ever.
- Fleeing when hurt saves about half of those who would have died: without
  fleeing an equal fight is lost half the time, with it 36%.
- A spear is easier to flee from than a sword, not harder as expected. The
  fight starts at spear distance, which is half the way out.
- The first version failed. The one fleeing wanted to be 5 metres away,
  and each won struggle moved them a share of the way there, so they came
  near and never arrived: equals never got away, and five levels better
  took a median of 13 minutes. Wanting one stride more each step fixed it.
- A lost foot or leg does not slow a fighter down. Step 14 added that.

Accepted.

**Step 13.** A fighter can aim at parts and protect parts. Both challenges
are against level 10. An even aim roll costs the attack 0.1 levels per
level of strength, and an even protect roll costs each defence 0.03.
4,000 fights per scenario, sword in one hand, all skills at 10 unless it
says so. Without either, A wins 50% and 6% of fights end with a head off.

| A aims at | A wins | Heads off |
|---|---|---|
| Head, strength 5 | 44% | 9% |
| Head, strength 10 | 30% | 9% |
| Head, strength 5, aim five better | 51% | 15% |
| Head, strength 5, aim ten better | 57% | 22% |
| Head, strength 10, aim ten better | 59% | 36% |
| Head, strength 5, aim ten worse | 35% | 6% |
| Torso, strength 5 | 43% | 4% |
| Both arms, strength 5 | 40% | 5% |
| Both legs, strength 5 | 33% | 4% |
| Sword arm and hand, strength 5 | 42% | 4% |
| Sword arm and hand, strength 5, aim ten better | 55% | 4% |
| Sword arm and hand, strength 10, aim ten better | 48% | 3% |

| A protects | Against | A wins |
|---|---|---|
| Head, strength 5 | No aim | 49% |
| Head, strength 10 | No aim | 44% |
| Head, strength 5, protect ten better | No aim | 53% |
| Nothing | Head, strength 5 | 56% |
| Head, strength 5 | Head, strength 5 | 56% |
| Nothing | Head, strength 10, aim ten better | 42% |
| Head, strength 5 | Head, strength 10, aim ten better | 44% |
| Head, strength 10, protect ten better | Head, strength 10, aim ten better | 55% |

- Aiming is for those trained in it. At even skill it loses a little, and
  more the harder the try. Ten levels better at it wins six fights in ten
  and takes four times as many heads.
- Protecting answers an aimer. Against someone who does not aim it gains
  almost nothing.
- A level of force is dear. With aiming free, an equal aiming at the head
  wins only 54%; at 0.5 levels per level of strength they win 15%. That is
  why the costs are so low.
- Protecting must cost less than aiming, because its cost comes off up to
  three defence rolls. At 0.1 it never paid.
- The sword arm is a second target for a trained aimer: 55% against 57%
  for the head, and a disarmed opponent instead of a dead one. At first it
  lost even when free, because a disabled arm still let its hand hold the
  sword. Now a part works only if every part above it does.
- That rule moved some step 9 results, for fighters who need both arms:
  the greatsword against a sword wins 61%, down from 66%, and sword and
  shield against a sword 79%, down from 82%.
- Aiming at legs loses, even free. A lost leg did not slow a fighter
  until step 14.
- Aiming around a mail shirt, at head and legs, gains nothing at even
  skill (29% against 35%) and nothing at five better (32%).

Accepted.

**Step 14.** Skills can be changed by hurt body parts and by temporary
effects. A person loses up to 3 levels of footwork for each foot, by how
hurt the foot or its leg is. A wounded hand counts as part of a hand. A
weapon in fewer hands than it wants takes extra effort rolls. Moving closer
goes at 80% of the pace of moving away. 2,000 fights per scenario, all
skills at 10, parry and dodge, unarmoured.

| Scenario | A wins | Before this step |
|---|---|---|
| Spear against sword | 88% | 77% |
| Spear against dagger | 79% | 68% |
| Dagger against sword | 33% | 40% |
| Two daggers against sword | 46% | 53% |
| Greatsword against sword | 61% | 62% |
| Spear against sword, both in mail | 98% | 93% |
| Dagger against sword, both in mail | 60% | 73% |

A "hurt" foot below is one that does not work at all.

| Scenario | A wins |
|---|---|
| Sword against sword, A on one foot or none | 51% |
| Spear on one foot against sword | 45% |
| Spear on no feet against sword | 15% |
| Spear against sword on one foot | 98% |
| Dagger on one foot against sword | 10% |
| Dagger against sword on one foot | 64% |
| Sword on one foot, footwork in the attack and dodge skills, against the same whole | 22% |
| The same on no feet | 8% |

| A flees | Gets away | Before this step |
|---|---|---|
| From a sword | 85% | 91% |
| From a sword, on one foot | 13% | |
| From a sword, on one foot, footwork five better | 99% | |
| From a sword, on no feet | 1% | |
| From a sword on one foot | 100% | |
| From two swords | 40% | 30% |
| From three swords | 7% | 3% |

A spearman aiming at legs, strength 5:

| Against | No aim | Aim, even skill | Aim ten better |
|---|---|---|---|
| Sword | 86% | 83% | 90% |
| Dagger | 77% | 72% | 84% |

With an effort roll on every attack and parry, stamina 10 against level 0,
and a sword that wants two hands at no other penalty:

| Scenario | In two hands | In one hand |
|---|---|---|
| Wins a single fight against the same sword in two hands | 48% | 44% |
| 5 better, beaten of a line of 20 | 7.7 | 4.7 |
| 8 better, beaten of a line of 20 | 13.6 | 7.9 |

- Feet matter exactly when distance does. Two swordsmen want the same
  distance, so a lame one loses nothing, unless a wizard puts footwork
  into the sword's skills: then one foot loses four fights in five.
- A lame spearman cannot keep a sword off, a lame swordsman cannot get
  inside a spear, and a lame fighter does not get away.
- Footwork is sensitive. Ten levels per foot left a one-footed spearman
  winning 9% and nobody fleeing; three levels, which halves the roll, is
  already a heavy handicap.
- The first version was a special rule: a fighter moved less by the share
  of feet lost. Skill modifiers replaced it, so that one mechanism covers
  legs, hands on a ladder and a curse, and the wizard sets the numbers.
- The modifiers first applied only once a part stopped working. Aiming at
  legs then never paid, because a leg needs 3 damage before anything
  happens and most fights end sooner. With gradual impairment every leg
  wound slows the fighter, and a trained spearman gains from aiming low.
  An untrained one still loses more to the aim cost than he gains.
- Gradual impairment favours many light blows over few heavy ones. On its
  own it moved the spear against the dagger from 67% to 60%, because the
  dagger's small leg wounds now count.
- Slower closing is what gives the long weapon its edge. At 50% the spear
  won 97% against sword and dagger alike; 80% was kept. A steeper penalty
  for being too far away was tried too and hurt the dagger more for the
  same gain.
- Spear against sword in mail, 98%, is too one-sided.
- Fewer hands first raised the effort challenge, which cost seven points
  in a single fight. Extra rolls cost four, and show in a long fight
  instead: a third fewer opponents beaten.
- Fleeing from several got easier, because the pursuers close slower.
- Orderings like these are now checked by tests next to the simulation
  program (`bin/combatsim/invariants_test.go`).

Effort, multi wielding and multi targeting were then moved to the one
[requirement](#rolls) rule that armour use already had: no cost at an even
roll or better, rising to a written penalty at the worst.

- Effort used to cost the levels the roll was lost by, without limit. With
  a penalty of 10 levels no result moved by more than three points. Against
  a line of 20, a fighter eight levels better beats 14.5 with a two-handed
  sword in two hands and 9.5 with it in one, up from 13.6 and 7.9.
- Multi wielding used to cost half its penalty at an even roll. With no
  cost there, a person at the level of the challenge fought much better
  with two weapons than the steps before showed: sword and fist against
  sword won 62%, up from 35%. The person's multi-wielding and
  multi-targeting levels were raised from 10 to 15 to keep it hard:

| Scenario | A wins | Before |
|---|---|---|
| Both fists against one fist | 49% | 40% |
| Both fists, ten better at multi wielding, against one fist | 89% | 85% |
| Sword and fist against sword | 41% | 35% |
| Sword and fist, ten better at multi wielding, against sword | 68% | 62% |
| Two daggers against sword | 50% | 46% |
| Two daggers, ten better at multi wielding, against sword | 79% | 73% |

- Armour without a use requirement counted as a perfect use roll and
  deflected its whole share. It now counts as an even one.

**Step 15.** An attack has a reach, and from beyond it no blow is struck.
The main attack pays nothing for the parts attacking beside it; the others
pay the multi-wielding cost on their attack roll and their speed roll. The
test weapons reach half a metre beyond their best distance. 2,000 fights
per scenario, all skills at 10, parry and dodge, unarmoured.

| Scenario | A wins | Before this step |
|---|---|---|
| Sword against sword | 52% | 52% |
| Sword and fist against sword | 51% | 41% |
| Sword and fist, ten better at multi wielding, against sword | 51% | 68% |
| One dagger against sword | 32% | 35% |
| Two daggers against sword | 60% | 50% |
| Two daggers, ten better at multi wielding, against sword | 68% | 79% |
| Both fists against one fist | 79% | 49% |
| Both fists, ten better at multi wielding, against one fist | 90% | 89% |
| Spear against sword | 89% | 88% |
| Spear against dagger | 83% | 79% |
| Dagger against sword | 28% | 33% |
| Fist, five better at unarmed, against sword | 27% | 44% |
| Sword and shield against sword and fist | 79% | 87% |

| A flees | Gets away | Before this step |
|---|---|---|
| From a sword | 87% | 85% |
| From two swords | 52% | 40% |
| From three swords | 16% | 7% |

- Before this step a sword and a free fist did worse than the sword
  alone, because every attack paid for the second part. Now the fist
  never gets to punch at sword distance, so it adds nothing and costs
  nothing.
- When the main attack was made free without a reach, sword and fist won
  71%, trained or not. The fist was not hitting: thrown from 0.7 m too
  far, each punch still made the defender parry, and the sword got
  through while the parry recovered. Reach is what stops that.
- A second dagger reaches, and is worth 28 points. Training is worth 8
  more.
- Reach helps the long weapon: a dagger held off by a spear no longer
  wears down the spearman's parry.
- A fist fighter five levels better used to win 44% against a sword, and
  now wins 27%.
- Both fists against one fist is 79%. That looks too high.
- Fleeing from several got easier again: pursuers out of reach strike no
  blows, where their wild ones used to land now and then.

The test dagger was then given a parry 3 levels worse than the sword's.
Until now it parried at the sword's level, which let two daggers beat a
sword 60% of the time. It still recovers four times as fast. A short blade
with a small guard and little leverage stops a blow worse than a sword
does. This is a number on a test weapon, not a rule.

| Scenario | A wins | With the old dagger |
|---|---|---|
| Dagger against sword | 12% | 28% |
| Dagger with 5 better footwork against sword | 61% | 82% |
| Dagger against dagger | 49% | 50% |
| Two daggers against sword | 39% | 60% |
| Two daggers, ten better at multi wielding, against sword | 49% | 68% |
| Spear against dagger | 93% | 83% |
| Dagger against sword, both in mail | 33% | 57% |
| Dagger against sword on one foot | 38% | 61% |
| Two with daggers against one sword | 94% | 98% |

- Two daggers now lose to a sword unless the fighter is trained for it,
  and then it is even.
- A dagger no longer beats a sword when both wear mail.
- One dagger wins 12% against a sword. The only figure found for this
  match-up is a guess of about 30% from fencers on a forum, which the old
  dagger matched and this one does not. Nobody has measured it.
- With a penalty of 2 levels instead of 3, the dagger wins 16% against a
  sword, two daggers 45%, trained 55%, and 41% when both wear mail. Either
  number makes two daggers lose to a sword.
- A dagger fighter's free fist is worth 15 points against a sword: 27%
  with it, 12% without.

**Step 16: effort from the body and all gear.** Effort used to be a
challenge on each attack, parry and block, rolled for each defence a blow
reached. It is now one challenge for the body, raised by the load of
everything wielded and worn, and rolled once per blow defended. The test
loads are placeholders: dagger 0.1, sword 0.25, spear 0.3, shield 0.4,
greatsword 0.5, mail 0.7, plate 1. All rows are with effort.

| Scenario | Before | Now |
|---|---|---|
| Sword against sword | 51% | 53% |
| Spear against sword | 90% | 88% |
| Dagger against sword | 15% | 15% |
| Sword and shield against sword | 78% | 75% |
| Greatsword against sword | 63% | 57% |
| Fresh against one straight from three fights | 80% | 83% |
| 8 better at everything, beaten of a line of 20 | 11.9 | 11.7 |

What armour costs. "Weightless" is the same armour with no load.

| Scenario | Weightless | With load |
|---|---|---|
| Sword in mail against sword | 93% | 90% |
| Sword in plate against sword | 98% | 98% |
| In mail, straight from three fights, against a fresh sword | 52% | 29% |
| In plate, straight from three fights, against a fresh sword | 79% | 48% |
| In mail, 5 better, beaten of a line of 20 | 8.3 | 7.2 |
| In plate, 5 better, beaten of a line of 20 | 9.6 | 8.1 |

- Armour is nearly free in one fight and costs stamina over several. It
  still pays: the same fighter without armour beats 6.3 of the line.
  The invariant tests check the two rows straight from three fights
  against their weightless twins.
- A shield now costs something to carry: all of its drop is load.
- Fighters set up with a weapon in their hands used to pay no effort for
  dodging, and now pay for every blow defended. That is about half of the
  greatsword's drop, and most of the drop for the fighter holding a line
  with a two-handed grip, who beats 12.0 of 20 where it was 15.2. The
  rest is load.

**Step 17: one pace per weapon type.** An attack used to have a shortest
and a longest interval, and a parry or block its own recovery time. A
weapon type now has one pace. The sword, spear and fist already fitted
the rule. The dagger's recovery went from 0.5 to 1 second, and the
greatsword's longest interval from 5 to 6 seconds.

| Scenario | Before | Now |
|---|---|---|
| Dagger against sword | 12% | 12% |
| Two daggers against sword | 36% | 36% |
| Greatsword against sword | 63% | 57% |
| Greatsword against sword, with effort | 58% | 54% |

- No dagger result against one opponent changed. A parry that recovers
  in half a second instead of one only matters when blows come less than
  a second apart, and a sword strikes every 2 to 4 seconds.
- The greatsword lost about five points because its slowest swing got
  slower.
- Two new scenarios have blows coming that fast: a dagger fighter three
  levels better against two with daggers. They win 72% of the time, and
  55% if their parry recovers in the sword's 2 seconds. Since step 20
  the slow twin has the sword's whole pace, so it also strikes half as
  often. The invariant tests check that pair.

**Step 18: one handling level, and wear from the attack roll.** An attack
had a speed challenge, an aim challenge and a wear challenge, each with
its own level, and the wear challenge was a second roll of the weapon
skill for every blow that landed. It now has one handling level for all
three, and wear is read from the force of the blow itself. Every test
weapon had 10 for all three levels and has a handling level of 10. The
column is the share of its condition A's weapon loses in a fight.

| Scenario | Wear before | Wear now |
|---|---|---|
| A 5 better at everything | 2.1% | 2.0% |
| A 10 better at everything | 1.4% | 1.3% |
| Dagger against sword | 0.7% | 0.8% |
| Spear against sword | 2.5% | 2.7% |
| Spear against sword, both in mail | 2.5% | 2.6% |
| A 5 better at everything, against a line of 20 | 29.3% | 31.0% |

- Weapons last as long as they did.
- Win rates in duels moved by a point or less. The fighter holding a line
  of 20 without effort gets through all of them 12% of the time, where it
  was 16%. A worn weapon attacks at a lower level, so its blows now have
  less force and spare it less: wear feeds on itself over a long fight.
  The old wear roll ignored the weapon's condition. Leaving the condition
  out of the force was tried and gave 20%. It is kept in, as one rule
  with no exception.

**Step 19: effort for the struggle over distance.** Both fighters now roll
their effort each time they struggle over the distance, and a step back is
such a struggle. Fights where both want the same distance throughout do
not change, since they never struggle. All rows are with effort.

| Scenario | Before | Now |
|---|---|---|
| Sword against sword | 50% | 50% |
| Dagger against sword | 16% | 19% |
| Dagger against sword and shield | 5% | 11% |
| Dagger against spear and shield | 4% | 10% |
| Sword against spear | 10% | 14% |
| Spear against sword and shield | 77% | 82% |
| Spear against sword with 5 better footwork | 23% | 28% |
| 8 better with a two-handed grip, beaten of a line of 20 | 12.1 | 11.1 |

- Where the two want different distances, fights are a little less
  one-sided: the struggle now tires both, and the side that was losing
  gains a few points in most rows. The line fighter loses one opponent in
  twenty. Their weapons want the same distance, so this was not expected.
  A guess: a fighter who loses the use of a hand punches, from closer.
- Fleeing now depends on stamina. A fresh fighter gets away from a sword
  87% of the time, one straight from three fights 17%. In mail, straight
  from three fights, 45%, and 69% if the mail weighed nothing. The
  invariant tests check both.
- The same step also made three things that change no result here: an
  attack with no aim cost cannot be aimed, the body type has the dodge,
  and the defence penalty, distance penalties and closing pace are
  settings.

**Step 20: the simulator uses what a server uses.** Four changes, 2,000
fights each.

- Every fighter is armed by the kit, from what they hold and wear. Before,
  most had a fixed attack that a hurt hand could not take away.
- The parry and block skills have the engine's own reuse value, 0: a
  parry or block used again at once is worth nothing, since nobody stops
  two blows at the same moment. The simulations used 0.2.
- A weapon in too few hands is slower and harder to aim, by the same
  penalty that lowers its attack. The weapon's condition does not do
  this.
- The test shield can parry, 2 levels worse than a sword, and bash.

| Scenario, A wins | Before | Now |
|---|---|---|
| Sword against sword | 50% | 51% |
| Dagger against sword | 12% | 13% |
| Spear against sword | 88% | 88% |
| Sword and shield against sword | 84% | 79% |
| 5 better at sword only | 88% | 86% |
| Mail shirt against none | 67% | 62% |
| 5 better at everything, against a line of 20 | 11% | 20% |
| One, 5 better, against three | 76% | 65% |
| One with a shield against two | 13% | 10% |
| Two daggers against a sword | 36% | 41% |

- Losing the use of a hand now costs every fighter their weapon or
  shield. This takes a few points from whoever was ahead, since a lucky
  blow to the hand can turn a fight, and it helps the line fighter, whose
  opponents drop out sooner.
- Reuse 0 changes no fight between two. It makes being outnumbered
  worse and helps quick weapons a little against slow ones.
- The shield's parry and bash change nothing measurable: a sword
  parries better, and the bash is not the main attack. They matter to a
  fighter with a dagger and a shield, or one whose sword breaks.

**Step 21: the opening after a parry.** 2,000 fights each, without the
opening and with it at 3 levels.

| Scenario, A wins | Without | With | Time without | Time with |
|---|---|---|---|---|
| Sword against sword | 51% | 49% | 18 s | 15 s |
| Sword, shield and dodge against the same | 49% | 49% | 36 s | 28 s |
| Dagger against sword | 13% | 14% | 20 s | 17 s |
| Spear against sword | 88% | 81% | 34 s | 30 s |
| Sword and shield against sword | 78% | 76% | 23 s | 19 s |
| Two daggers against a sword | 41% | 39% | 16 s | 15 s |

- Fights are shorter, by about a sixth between two swords and a fifth
  with shields, and even fights stay even. Slow weapons and careful
  fighters change most, since the opening lasts until the next attack:
  greatsword against sword takes 18 s where it took 26, and two in a
  defensive stance 57 s where it took 129. The invariant tests check
  that the opening shortens an even fight.
- About 35 of 219 scenarios move by 3 points or more, and no matchup
  changes winner. More than half have a spear in them, and the spear
  loses about 7 points. It strikes while the shorter weapon cannot
  reach, so it is the one parried most, and each parried thrust leaves
  it open. It still wins four fights in five.
- The greatsword gains 4 to 6 points against a sword, and the fighter
  holding a line of 20 gets through 14% of the time where it was 20%.
  Neither has been looked into.
- The shield keeps its worth, since a parried sword does not lower it.

**Step 22: the main attack by expected damage, and aiming checked.**
The main attack is now chosen by expected damage. No scenario has a
fighter better with their lighter weapon, so it changes no result here.
Unit tests cover it.

Aiming was looked at again and left as it was. 3,000 fights each, sword
against sword, aiming at the head at strength 5. Not aiming wins 50%.

| Aim skill | As built | Cheaper and 3 harder | No aim skill | Skill sets the price only |
|---|---|---|---|---|
| 10 worse | 37% | 47% | 53% | 45% |
| Equal | 43% | 47% | 53% | 46% |
| 10 better | 57% | 57% | 53% | 53% |

- As built, aiming takes training: it costs the untrained 13 points and
  gains the trained 7. Against a mail shirt, where not aiming wins 36%,
  an aimer 5 better wins 44% by going for the bare head, one of equal
  skill 35%, and aiming at the mail 21%.
- A cheaper and harder aim only made bad aiming cheaper.
- With no aim skill, where the gain follows how cleanly the blow gets
  through, aiming at the head pays for everyone at every price tried, so
  it stops being a choice.
- Letting the skill set only the price makes training worth 8 points.
- The invariant tests now check six orderings of aiming, with 3,000
  fights each since some of the effects are small.

**Step 23: two spears.** The test spear was as good in one hand as in two,
which the accounts of spear against sword do not describe. There are now
two. The long spear is best at 2.5 m, wants two hands, hits a quarter
harder than a sword and loses 2 levels in one hand. The short spear is
best at 1.8 m, is for one hand and does the sword's damage. 2,000 fights
each, equal skill.

| Scenario | A wins |
|---|---|
| Long spear against sword | 83% |
| Short spear against sword | 82% |
| Long spear in one hand against sword | 45% |
| Long spear against short spear | 83% |
| Long spear against dagger | 85% |
| Short spear and shield against sword and shield | 84% |
| Long spear against short spear and shield | 55% to 59% over two runs |
| Long spear against sword, both in mail | 92% |

- With the same damage and the greatsword's 5 levels lost in one hand,
  the long spear won 76% against a sword, less than the short one, and
  5% in one hand. From either spear's best distance the sword cannot
  reach, so more length buys nothing against a sword. A guess at the
  rest: two hands on the shaft are two hands to be hurt.
- The spear beside a shield is now the short one. It beats sword and
  shield 84% of the time, which is too much: see the issue list.

**Step 24: a band of distances per attack.** The reach and the two
penalties per metre are replaced by the [band](#distance). In 400 logged
fights of long spear against sword the sword could not reach on 73% of
its turns, and 90% of its blows came from the edge of its reach: the
distance settled between the two best distances, outside the sword's
reach, while being too close cost the spear only 4 levels per metre.

No measured win rates were found. One filmed test of 65 bouts, Silver's
ranking and the opinion of people who spar with mixed weapons give these
guesses at equal skill: long spear against sword 70% to 75%, a spear in
one hand against sword 50% to 55%, sword against dagger 75% to 80%, spear
and shield against sword and shield 40% to 45%.

The test weapons all reach 0.5 m beyond their best distance. Their inner
bands are 1.2 m for sword and dagger, 1.4 m for the greatsword, 0.8 m for
the long spear and 0.4 m for the short one. 2,000 fights each, equal
skill.

| Scenario | A won before | A wins |
|---|---|---|
| Long spear against sword | 83% | 69% |
| Short spear against sword | 82% | 53% |
| Short spear and shield against sword and shield | 84% | 47% |
| Dagger against sword | 16% | 15% |
| Long spear against short spear | 83% | 77% |
| Long spear against short spear and shield | 55% | 49% |
| Long spear against dagger | 85% | 71% |
| Long spear in one hand against sword | 45% | 37% |
| Long spear against sword with 5 better footwork | 18% | 6% |
| Long spear on one hurt foot against sword | 39% | 19% |
| Dagger with 5 better footwork against sword | 59% | 49% |
| Long spear against sword, both in mail | 92% | 77% |
| Dagger against sword, both in mail | 34% | 32% |
| Gets away from two swords | 52% | 44% |

- Five settings were tried. The results move a lot with the inner band of
  the spears: 0.6 m for the long spear gives 62% against a sword.
- Footwork counts for more. A spear that loses the distance now loses the
  fight: 6% against a sword with 5 levels more footwork.
- The short spear no longer beats the sword, so that ordering is gone
  from the invariant tests. In its place the spear in two hands must do
  better against a sword than the one in one hand.
- Of the scenarios without a spear or a dagger, three moved by 5 points
  or more besides the flight from two swords: sword against two fists,
  19% to 25%, and getting away after three fights, 46% to 37% in mail
  and 68% to 59% in weightless mail.
- Three of the four guesses are missed by a few points: see the issue
  list.
- Not simulated as a step of its own before it was built: the numbers
  were found in a trial copy first.

**Step 25: missiles.** The test bow does the sword's damage, is best at
15 m, reaches 60 m and still shoots at arm's length, about 6 levels
worse. It wants two hands, cannot parry, and shoots every 3.5 to 7
seconds. It loses 5 levels per metre moved. An arrow takes 15 levels off
a parry and 5 off a dodge or a block. The simulated archer starts with an
arrow on the string and stands still while the target is in reach: that
is the simulator's choice for the fighter, not a rule.

No tally of archers against swordsmen was found. What was measured:
about 5.5 s for an armed man to run 30 m, 3.5 to 7 s between shots of a
war bow, running backwards at about 70% of forwards, and that a shield
covers most of the body, mail fails only to strong bows up close and
plate hardly at all. A guess built from those, for an archer with a
sidearm, is in the last column. 2,000 fights each, equal skill.

| Bow against | A wins | Guess |
|---|---|---|
| Sword, from 30 m | 59% | 60% |
| Sword, from 10 m | 39% | 48% |
| Sword, from 2 m | 27% | 30% |
| Sword and shield, from 30 m | 32% | 32% |
| Sword and shield, from 10 m | 18% | 25% |
| Sword with 5 better footwork, from 30 m | 57% | |
| Long spear, from 30 m | 64% | |
| Dagger, from 30 m | 57% | |
| Bow, from 30 m | 51% | |
| Sword, both in mail, from 30 m | 42% | 40% |
| Sword in plate, from 30 m | 3% | 10% to 15% |
| Sword, from 30 m, the archer backs away | 94% | |

- The arrow's penalties, the time between shots and the penalty for
  moving were set to meet the guess, so the match is not evidence.
- An archer who backs away wins 94%, though most of their shots are
  ruined by moving: the swordsman never arrives. Each struggle the archer
  wins takes them a share of the way back to 15 m, however slowly they
  back. See the issue list.
- With no rule against it the backing archer shot at full strength and
  won every fight from any distance.
- Moving by speed alone, a share of the stride and not of the gap, was
  tried and dropped: spear against sword fell to 43%.
- Fleeing got harder, since a pursuer is not slowed by one who does not
  strike: 70% get away from a sword where it was 85%, 18% from two swords
  where it was 44%.
- Other scenarios moved by 7 points or less. Long spear against sword is
  67%, short spear against sword 49%, long spear against dagger 66%.

Accepted.

### Step 26: running

Step 25 left an archer who could not be caught: backing away from a
swordsman, they won 94%. Footwork moved the winner a share of the gap,
so each struggle the archer won undid the swordsman's run, whatever
their speeds. Now footwork decides only when one of the two is inside
the reach of the other's weapon. Elsewhere both run, and the quicker
gains on the slower. Hurrying rolls effort, a foot that does not work
takes 3 levels off running, and movement has its own skill, `running`:
the test weapons use `speed` for their timing, which a hurt foot should
not slow.

Fleeing follows from the same rule. Inside reach the one fleeing backs
away by footwork, as before. Out of reach they turn and it is a race.
Far enough to get away is now 20 metres, where it was 5: that suited
steps back, and a runner covers it in a few seconds. 2,000 fights each.

| Bow against sword, from 30 m | A wins | Step 25 |
|---|---|---|
| The archer stands | 57% | 59% |
| The archer backs away once the swordsman is nearer than 15 m | 33% | 94% |

| A flees | Gets away | Step 25 |
|---|---|---|
| From a sword | 31% | 70% |
| From a sword, footwork five better | 60% | 100% |
| From a sword, footwork five worse | 10% | 1% |
| From a dagger | 22% | 55% |
| From a spear | 30% | 81% |
| From two swords | 3% | 18% |
| From three swords, footwork five better | 1% | 99% |
| From a sword, in a defensive stance | 57% | 90% |
| From a sword, straight from three fights | 0% | 11% |
| From a sword, on one foot | 0% | 6% |
| From a sword, on one foot, footwork five better | 0% | 98% |
| From a sword that is on one foot | 96% | 99% |

- An archer who backs away now does worse than one who stands. The
  swordsman gains on them, and each metre backed spoils the next shot.
  In step 25 the same archer first walked in to 15 m, which the 94%
  includes.
- Fleeing got much harder. Two equal runners start a step apart, and the
  one fleeing has to open 20 metres, so it takes a clearly better speed
  roll, or a pursuer who is tired, loaded or lame. The 20 metres are a
  guess.
- Footwork still helps one who flees, by getting them out of reach
  sooner, and no longer decides it alone.
- Better footwork no longer gets a fighter away from three, or away on
  one foot: both were near certain and are near impossible. Footwork
  only gets them out of reach, and then they have to outrun everyone.
- A run stops at the edge of a weapon's reach, so nobody gets inside a
  spear by running at it. One who flees from further off than 20 metres
  stays where they are.
- Three rules were tried first. Taking the loser's speed off the winner's
  stride left the archer at 94%, because the won share of a long gap was
  the problem. Letting a fighter run whenever the last blow at them had
  not struck dropped the long spear against a sword to 50%, since the
  swordsman walked in each time the spear was out of reach. Letting one
  who flees run only at the backing pace let 2% get away.
- The simulator did not count an archer's backing as movement when the
  distance still shrank. The engine now tells how far each of the two
  moved.
- Scenarios without fleeing or a bow moved by 4 points or less. Long
  spear against sword is 70%, short spear against sword 51%, dagger against sword 17%.

Accepted.

### Step 27: stretch

The time between attacks used to lie between one and two paces, and
movement between half speed and full. Past twenty levels better than the
challenge, more skill gave almost nothing. Now an even roll gives the
written time or speed, and the score stretches it: times 10^(score/100).

A pace is now the time of an even roll, where it was the time of the best
one, so every pace is written 1.5 times larger for the same attacks: 3 s
for the test sword, 1.5 for the dagger and the built-in fist, 4.5 for the
greatsword, 5.25 for the bow. Parry and block recover in two thirds of
the pace, which is the time they took before. 2,000 fights each.

- One scenario moved A's wins by more than 3 points: one fighter, 5
  better at everything, against three wins 59% where it was 63%.
- 10 levels better at speed alone wins 60%, where it was 62%. 29% get
  away from a sword, where it was 31%.
- Letting parry and block recover in a whole pace was tried first. It
  moved the dagger against a sword from 15% to 22% and the greatsword
  against a sword from 62% to 48%, so the two thirds were kept, as a
  number in the rules.
- With a stretch of 50, tried and not kept, 10 levels better at speed
  alone wins 72%, and 40% get away from a sword.
- A bad roll now costs more. The worst roll in a hundred is about 48%
  slower than even, where the old worst of all was 33%. No roll changes
  a time or a speed by more than ten times.

Accepted.

### Step 28: power

Damage had a top: the written damage, whatever the attacker's skill.
More skill only got a larger share of it through the defences. An attack
can now name power skills, rolled when a blow gets through, that stretch
the damage. The test weapons roll `strength` against their handling
level, and every test fighter has strength at their level. 2,000 fights
each, A's wins.

| A's edge over an equal B | A wins |
|---|---|
| 5 better at strength | 58% |
| 10 better at strength | 63% |
| 20 better at strength | 69% |
| 10 better at strength, B 10 better at speed | 56% |
| 10 better at speed | 58% |
| 2 better at sword | 71% |

- Ten levels of strength are worth a little more than ten of speed, and
  far less than two with the weapon.
- With the 100 levels of the speed stretch, strength was hardly worth
  training. So damage has its own number, 40.
- The first version rolled `strength` and `sword` together, with 20
  levels for ten times. The review found that it rolled `sword` twice in
  one instant, once for the force and once for the power. With a
  recharge time on the skill the second roll failed nearly every time,
  and the two test fights with such skills lasted minutes. It also made
  the average blow 30% stronger, and took 4 points from shields and
  armour. With strength alone and 40 levels, the average blow is 7%
  stronger, and a shield against none wins 75% where it was 77%.
- "Better at everything" now includes strength. One fighter 5 better
  than a line of 20 beats all of them 21% of the time, where it was
  11%, and one against three wins 67% where it was 59%.
- Equal fights take as long as before, within 3 seconds. The built-in
  fist names no power skills, so strength does nothing for a punch.

Accepted.

### Step 29: attacks ignore recharge

Step 28 could not roll the weapon skill for both the force and the power
of a blow: with a recharge time, the second roll in one instant failed.
The pace of the weapon already keeps attacks apart, so the attacker's
attack, power and speed rolls no longer count recharge. The test weapons
roll `strength` and `sword` for power again. 2,000 fights each.

| A's edge over an equal B | A wins | Step 28, strength alone |
|---|---|---|
| 5 better at strength | 54% | 58% |
| 10 better at strength | 57% | 63% |
| 20 better at strength | 63% | 69% |
| 10 better at strength, B 10 better at speed | 49% | 56% |
| 10 better at speed | 58% | 58% |
| 5 better at sword | 85% | 83% |

- Strength beside the weapon skill counts for half, so ten levels of it
  are now worth what ten of speed are, and the two against each other
  are even.
- The two test fights where skills have a recharge time got shorter: 10
  s where it was 16, and 12 s with shields where it was 35. Attacks no
  longer weaken each other there, only the defences tire.
- Nothing else moved A's wins by more than 3 points.

Accepted.

### Step 30: actions

Step 29 let three rolls of the attacker ignore recharge. That was an
exception next to the skill rules, it left out the other rolls of an
attack, and a skill named twice was still trained twice. Step 30 takes
the exception out and makes one attack one
[action](skill-system.md#actions), in which each skill is used once.
2,000 fights each.

| Fight with skills that take 6 s to recharge | Median time | Step 29 | Step 28 |
|---|---|---|---|
| parry and dodge | 18 s | 10 s | 16 s |
| parry, dodge and shield | 40 s | 12 s | 35 s |

- These two are the only fights that changed from step 29. The other
  skill with a recharge time, stamina, was already rolled once per
  blow, and the extra effort rolls still count each time.
- They are back near step 28, as expected: a weapon skill with a
  recharge time weakens quick attacks again.
- Strength and sword are still both rolled for power, with the numbers
  of step 29.
- Accepted.

### Step 31: fixes from the review

The review of the whole rule system found rules that did not do what
their purpose says. These are fixed:

- A parried missile no longer opens the one who shot it.
- Aiming at a part the target does not have, or protecting one, costs
  nothing.
- Two who both want to be nearer just go, also inside a weapon's reach.
  Before, they stopped at the edge of the reach when time was short and
  then had to win a footwork roll to do what both wanted.
- An attempt that was out of reach no longer clears the metres an archer
  has moved.
- The simulator asks the engine how far an attack can be made from.
- A skill whose practical level is above its theoretical one no longer
  grows without limit.

No fight moved by more than 3 points in A's wins or in escapes, at
2,000 fights each. One got longer: the archer who backs away from a
sword now lasts a median 21 s where it was 18, since the swordsman's
parries no longer cost the archer anything. Accepted.

### Step 32: the move is part of the action

Settling the distance and the attack it is settled for are now one
action, and so is a step back from everyone at once. The effort of
moving stays a use of its own.

No fight changed, at 2,000 fights each: one line of the whole table
moved, by a tenth of a point. No simulated fight tests the rule: the
fighters who attack and dodge with their footwork skill meet only each
other, want the same distance and so never struggle, and their footwork
has no recharge time. It shows only in the unit tests: a body that
dodges with its footwork skill has it for the dodge after a struggle
over the distance.

A first version let the move and the blow share one use of stamina. It
moved fights with a shield by 3 to 7 points towards the heavier side and
undid step 19, where the struggle over the distance tires both.
Accepted.

### Step 33: charge

A roll can state a charge: how many uses it is worth in tiring its
skills. Every effort roll states 1, and in an action the charges add
up. So a move and a blow are one use of stamina worth two, and a
missing hand adds to the charge where it was an extra roll. No roll in
an action steps outside it any more. 2,000 fights each.

- 47 lines of the table changed at all. One moved by more than 2
  points: with effort the only difference, a sword in one hand against
  the same sword in two wins 43%, where it was 45%.
- A fresh fighter with stamina that one use spends no longer pays the
  full effort penalty for striking after a move.
- Stamina is trained once by an action, where each extra roll trained
  it before.
- Accepted.

### Step 34: fights start 3 m apart

A fight started at the best distance of the longer weapon. Now it
starts at 3 metres, a number in the combat rules, unless whoever starts
it gives another. 2,000 fights each; 32 moved by more than 3 points.

| Fight | A wins | Step 33 |
|---|---|---|
| spear against sword | 74% | 69% |
| spear against short spear | 80% | 75% |
| short spear against sword | 56% | 52% |
| greatsword against sword | 62% | 59% |
| dagger, 5 better footwork, against sword | 47% | 53% |
| fist, 5 better, against sword | 20% | 25% |

| Fleeing | Gets away | Step 33 |
|---|---|---|
| from a sword | 35% | 28% |
| from a dagger | 30% | 21% |

- The longer weapon gains 4 to 6 points, and how far apart they start
  does not matter: from 2.51, 3, 6 and 10 m a spear beats a sword
  equally often. Before the first blow both walk in to the best
  distance of the longer weapon, and the first blow comes from there.
  When the fight began at that distance, the first settling was a
  struggle over footwork, so the shorter weapon has lost one try at
  getting in.
- Fleeing is easier, since the one who flees starts further off.
- Walking in is work. A fighter 8 better at everything, with stamina,
  beats 12 of a line of 20 where it was 14: every new opponent is a
  walk. Without stamina nothing changed.
- An archer who meets a sword at 3 m wins 29% with an arrow on the
  string, between the 26% from 2 m and the 39% from 10 m, and 12%
  without one.
- Equal fights stay even, and fights that name their own start
  distance, as the bow fights do, did not change.
- Spear against sword is at the top of what the
  [research on reach](combat-targets.md#reach-spear-sword-dagger)
  suggested. The spear's numbers may want a trim.
- Accepted.

### Step 35: footwork gets the time left after a run in

From 3 m both fighters ran in until the one with the longer weapon had
its best distance, and the rest of their time was dropped. So the first
blow of every fight came at the longer weapon's distance, with no
struggle, from any start distance. Now footwork decides what the time
left is good for. 2,000 fights each.

| Fight | A wins | Step 34 | Step 33 |
|---|---|---|---|
| spear against sword | 70% | 74% | 69% |
| spear against short spear | 75% | 80% | 75% |
| short spear against sword | 51% | 56% | 52% |
| greatsword against sword | 62% | 62% | 59% |
| dagger, 5 better footwork, against sword | 51% | 47% | 53% |
| fist, 5 better, against sword | 25% | 20% | 25% |
| spear against sword with 5 better footwork | 7% | 12% | 7% |

- The reach fights are back near step 33, where a fight began at the
  longer weapon's distance with a struggle.
- Fleeing keeps what step 34 gave it: 35% get away from a sword.
- The run in and the struggle after it are two pieces of work. A
  fighter 8 better at everything, with stamina, still beats 12 of a
  line of 20.
- Accepted.

### Step 36: footwork gets the time left after a chase to a reach

One who ran at a weapon whose holder backed away stopped at the edge of
its reach, and the rest of their time was dropped. Now footwork decides
what that time is good for, as in step 35. 2,000 fights each.

- No fight changed: all 245 scenarios came out the same to the last
  digit, and so did four chases added for the trial, with a pursuer
  running up to 10 levels better.
- No simulated fight gets to the rule. One who flees does not threaten
  with their weapon, and a missile has no reach. It takes a fighter who
  backs away while they threaten with a weapon in hand, which no
  simulated tactic does. Unit tests cover it.
- Accepted.

### Step 37: work tires by the time it takes

Every blow, move and struggle was one use of stamina, however long it
took, and anything a fighter did was at least one use. So a hair of
running before a struggle cost as much as several metres, and a dagger
fighter who struck twice as often tired twice as fast. Now work states
its seconds, at 3 seconds to a use: a blow the pace of its attack, a
move the time moved, and a struggle all the time the fighter had for
it. Warding off a blow is still one use. 2,000 fights each, with
stamina.

| Fight | Step 37 | Step 35 |
|---|---|---|
| 8 better at everything against a line of 20: beaten | 14.7 | 12.2 |
| 5 better at everything against a line of 20: beaten | 7.7 | 6.7 |
| spear against sword and shield: A wins | 55% | 59% |
| sword in weightless mail, from three fights, against fresh sword: A wins | 51% | 47% |
| flee from a sword: escaped | 36% | 36% |
| flee in mail from a sword, straight from three fights: escaped | 0.1% | 14% |
| the same in weightless mail: escaped | 1.7% | 26% |

- Of the 245 fights of step 35, 6 moved by more than 2.5 points, all with
  stamina. Without stamina nothing moved.
- The line of 20 lasts longer. A small shuffle to the next opponent
  costs its fraction of a second, where it was a whole use.
- A tired fighter no longer gets away from a fresh one. Before, the
  pursuer paid a whole use for every step and wore down to the level of
  the one fleeing. Now both tire alike by the second, and the one who
  started tired stays behind. A fresh fighter gets away as often as
  before.
- A load still makes it harder to get away. Straight from one fight,
  49% get away in weightless mail and 21% in mail. Fresh, it is 76% and
  59%: more than the 36% without armour, since mail keeps the one
  fleeing alive for longer.
- Accepted.

### Step 38: a blow and warding it off are work for the time the blow took

A blow was work for the pace of its weapon, and warding one off was one
use whatever the blow. So a dagger blow cost half a use to strike and a
whole one to ward off, and a fighter slowed down paid less for every
second. Now both are work for the time the blow took: the time until
the attacker can strike again. 2,000 fights each, with stamina.

| Fight | Step 38 | Step 37 |
|---|---|---|
| 8 better at everything against a line of 20: beaten | 15.6 | 14.7 |
| 8 better at everything against a line of 20: A wins | 12% | 4% |
| the same with effort only, in two hands: A wins | 10% | 4% |
| 5 better at everything against a line of 20: beaten | 8.0 | 7.7 |
| dagger against short spear and shield: A wins | 44% | 49% |
| dagger against sword: A wins | 19% | 20% |
| flee from a sword: escaped | 36% | 36% |

- Three fights moved by more than 2.5 points, all with stamina.
  Without stamina nothing moved.
- The one against the line lasts a little longer. Being better they
  strike again sooner than the pace of their weapon, so each of their
  blows is less work than it was. No trial has set that apart from the
  other effects.
- The dagger does worse against a shield. Warding off each of its
  quick stabs is half a use where it was a whole one. Not set apart by
  a trial either.
- An archer is not in the table: warding off a missile is one use, as
  before.
- Accepted.

### Step 39: each second of work is paid once

Until now each piece of work said how long it took: a move, a struggle,
a blow, each blow warded off. They overlapped, so a fighter in an even
sword fight paid for about 1.8 seconds a second, and each piece needed
its own rule for what its time was. Now work is the time since the
fighter last worked, at most the time of what it was for, and a second
of it is one use. The use time rule is gone: how fast a skill tires is
its own reuse. Stamina in the simulations has a reuse of 0.97, where
it had 0.95 for each use of 3 seconds, to tire about as fast as before.

2,000 fights each, with stamina.

| Fight | Step 39 | Step 38 |
|---|---|---|
| even sword fight: A wins | 49% | 48% |
| 8 better at everything against a line of 20: opponents beaten | 15.0 | 15.6 |
| the same: A wins | 4% | 12% |
| 5 better at everything against a line of 20: opponents beaten | 7.7 | 8.0 |
| spear against sword and shield: A wins | 54% | 56% |
| one hand against two hands, effort only: A wins | 41% | 44% |
| flee from a sword: escaped | 36% | 36% |
| flee in mail from a sword: escaped | 68% | 58% |
| the same in weightless mail: escaped | 82% | 75% |

- Without stamina nothing moved.
- Fleeing in armour is about 10 points easier. One who fled paid for
  running and again for each blow warded off, and so tired faster than
  the pursuer. Now both pay for the same seconds. A load still counts.
- Against the line of 20 the fighter who is 8 better beats about as
  many as before, but beats all twenty less often. The reuse was set
  to match the number beaten. With the reuse left at what a use of 3
  seconds had cost, that fighter beat 18.5.
- A fighter attacked by many pays for the seconds, not for each blow:
  see A53 in [the issues](combat-issues.md).
- Fighters who come "straight from" one fight or three have now worked
  for 15 or 45 seconds: an even sword fight takes 15 at the median.
  That is less tired than before, so those fights are not compared
  here. Straight from three fights a sword in mail now wins 54%
  against a fresh one and flees 4% of the time.
- Warding off a missile is at most a second of work, and a weapon in
  too few hands adds the time of the blow on top of the seconds paid
  anyway. No simulated fight has an archer and stamina: unit tests
  only.
- Accepted.

### Step 40: each stretch of work is paid once

Step 39 let a piece of work pay for the time since the fighter last
worked, at most its own length, and then started the clock again. A
short piece between two long ones wrote the rest off: one who warded
off blows of 4.5 seconds for 18 seconds paid 18 uses, and 13 with an
arrow between each two. Now each piece of work covers a stretch of
time, and a fighter pays for the part not paid for already.

2,000 fights each, with stamina.

| Fight | Step 40 | Step 39 |
|---|---|---|
| even sword fight: A wins | 49% | 49% |
| 8 better at everything against a line of 20: opponents beaten | 14.5 | 15.0 |
| 5 better at everything against a line of 20: opponents beaten | 7.5 | 7.7 |
| spear against sword and shield: A wins | 54% | 54% |
| flee in mail from a sword: escaped | 66% | 68% |
| sword in mail, from three fights, against fresh sword: A wins | 50% | 54% |

- One fight moved by more than 2.5 points, the last in the table.
  Without stamina nothing moved.
- Fighters tire a little faster: seconds that were written off are
  paid.
- No simulated fight has an arrow between two blows with stamina: the
  case that started this is in the unit tests only.
- Accepted.

### Step 41: a move is not rest

A blow is paid for ahead, and nothing comes back until it has ended. A
move is told after it was made, so the roll for it found the skill
rested for the seconds of the move: the same seconds were paid for as
work and counted as rest. Now a roll made for work that led up to now
finds the skill as rested as it was when that work began.

2,000 fights each.

- Only fights where a fighter with stamina flees moved by more than
  0.2 points, and none by more than 1.1. With stamina's 600 seconds of
  recharge, a few seconds of rest are next to nothing.
- It shows with a short recharge time on an effort skill, which no
  simulated fight has.
  Measured apart, with a recharge of 10 seconds and a reuse of 0.97:
  twenty moves of 3 seconds left half of a skill before this step,
  where twenty blows of 3 seconds left 0.16. Now both leave 0.16.
- Training goes by the same time and the same recovery time: a skill
  is trained as rested as it is rolled. Before, a parry hurried by a
  slow weapon rolled weak and trained as if rested.
- One clock for moving for each fighter, in place of one for each pair,
  was tried before this step and dropped. One who fled from two swords
  got their time against the first only and never got away, where 5%
  do. A step should change the distance to everyone, which needs
  positions and not only a distance for each pair.
- Accepted.

### Step 42: fighters stand on a line

The distance and the time to move in were kept for each pair of
fighters, so one with two opponents moved once for each, see step 41.
Now each fighter has a place on a [line](#distance) and one time they
have moved up to. The rules say where each of the two ended when a
distance is settled, and not only how far apart.

2,000 fights each.

| Fight | Before | Now |
|---|---|---|
| Flee from a sword: escaped | 35.4% | 35.4% |
| Flee from two swords: escaped | 5.3% | 5.6% |
| Flee from three swords: escaped | 0.3% | 2.1% |
| Flee from three swords, 5 better footwork: escaped | 1.1% | 3.2% |
| One in plate against three: wins | 17.2% | 15.3% |
| One dagger, 3 better, against two daggers: wins | 70.7% | 69.6% |
| 8 better against a line of 20, with stamina: opponents beaten | 14.5 | 14.4 |

- Duels are as they were: no duel moved by more than 0.9 points. The
  few fights that differ do so because a distance on the line is
  rounded to a thousandth of a millimetre.
- The fights of one against several in the table are all that moved
  by more than 1 point.
- One who flees from several gets away a little more often, and the
  flight is over in half the time, caught or not: 22 seconds from two
  swords, where it was 52.
- A first trial, in the simulator only, showed 13% getting away from
  three swords. It guessed which way a pursuer had moved, and so
  carried the one fleeing along at the pursuer's speed.
- A team stands together in the simulated fights because the scenario
  says so. The line knows opponents, not teams.
- Accepted.

### Step 43: a hair's breadth is no distance

The rules ask whether a fighter is exactly where they want to be. A
distance on the line is the difference of two places and so a rounding
error off. Step 42 hid that by rounding on the line to a thousandth of
a millimetre, which only worked for limits that are such numbers too.
Now the line does not round, and the rules read every limit that is
within a thousandth of a millimetre of a measured distance as that
distance.

2,000 fights each, against step 42.

- No fight moved by more than 0.6 points, and 28 of 250 by anything in
  wins or escapes. The most was a dagger with 10 better footwork
  against a sword, from 63.9% to 63.3%; it was 63.0% before step 42.
- A distance that is no round number, a third of 4 m for one, now
  works as a best distance, a reach, a range and a distance to flee to.
- The review before acceptance found two holes. Limits were compared
  with the distance the fighters started from and not with each other,
  so a dagger with a best distance of 0.41 m and the usual 0.5 m of
  reach closed past an opponent who wanted 0.91 m without a struggle.
  And an opponent with no weapon got a reach from one who stood less than
  a hair's breadth away. Both are fixed, and no fight in the table changed.
- Accepted.

### Step 44: an attack out of reach is no attack

An attack that could not reach still rolled its handicaps and its
speed, which used and trained their skills: multi wielding trained from
a fist that never struck. And every attack settled the distance first,
so a fighter with two weapons got to move twice as often as one with
one. Now an attack out of reach rolls nothing and comes due again after
its pace, and only the main attack moves the fighter.

The table of 2,000 fights each cannot show a change this small: every
fight is rolled anew, so a row moves by about 1.5 points by chance, and
7 of 250 rows moved by 2 points or more. These are 20,000 fights each.

| Fight | Step 43 | Now |
|---|---|---|
| Two daggers, 10 better at it, against sword | 51.0% | 46.6% |
| Two daggers against sword | 39.6% | 37.3% |
| Two daggers, 5 better, spread over two | 94.4% | 93.2% |
| Dagger against sword | 16.1% | 15.9% |
| Sword and fist against sword | 50.0% | 50.1% |
| Spear against sword | 69.1% | 68.2% |
| Bow against dagger, from 30 m | 55.0% | 54.6% |

- Only fights with a weapon in each hand moved. The off hand no longer
  gets the fighter a second move.
- A second dagger still pays: two win 37% against a sword, where one
  wins 16%.
- Chases end as often as before. Flights that reach the time limit, see
  B37 in the [issues](combat-issues.md), went from 3.2% to 3.5% in mail
  at 2,000 fights, which is within chance.
- Accepted.

### Step 45: movement is rolled forwards

Movement was worked out backwards: at each main attack the two were
moved for the time they "had had". Between events nobody moved, an
attack out of reach had to come due again to move its owner closer, and
fleeing had a timer of its own. Now a fighter on the line has a speed
and a time until which they move at it. Working out their movement
rolls how they move from now on, and it is worked out again when its
time is up, when they come to something that matters, or after a step
of 1.5 seconds. A blow begins when the weapon is free and the target in
reach, which rolls its time, and lands when that time is up. If the
target has got out of reach by then, the blow falls short at the
attacker's cost. All work is paid for ahead: a blow when it begins.

2,000 fights each, against step 44. Chance moves a row by about 1.5
points.

| Fight | Step 44 | Now |
|---|---|---|
| Sword against sword | 49.4% | 50.4% |
| Dagger against sword | 14.8% | 14.7% |
| Spear against sword | 68.0% | 66.2% |
| Spear against dagger | 67.8% | 70.2% |
| Short spear against sword | 50.5% | 45.4% |
| Two daggers against sword | 37.5% | 36.3% |
| Sword and fist against sword | 49.0% | 52.1% |
| Bow against sword, from 30 m | 57.0% | 61.0% |
| Bow against spear, from 30 m | 59.0% | 66.1% |
| Bow that backs away against sword, from 30 m | 37.6% | 34.0% |
| Flee from a sword, escapes | 35.5% | 61.6% |
| Flee from a dagger, escapes | 28.4% | 50.3% |
| Flee from a sword, 5 better footwork, escapes | 60.4% | 97.4% |
| Flee from two swords, escapes | 5.3% | 8.8% |
| Flee from three swords, escapes | 2.2% | 3.1% |
| Flee from three swords, 5 better footwork, escapes | 3.0% | 19.9% |
| Flee in mail from a sword, with stamina, escapes | 65.5% | 85.2% |

- Most fights stayed near where they were. Of 250 rows, A's wins moved
  by 3 points or more in 45 and by 5 or more in 8, and escapes by 3 or
  more in 20. Outside fleeing the largest are a short spear against a
  sword, 50.5% to 45.4%, a spear against a sword with legs that can be
  hurt, 70.4% to 63.6%, and a bow against a spear.
- Fleeing from one pursuer is nearly twice as easy. A pursuer who
  catches up begins a blow, and it takes its time to land. A runner who
  wins the next footwork is out of reach by then and the blow falls
  short. Before, catching up and striking were the same instant. A
  plain runner still seldom gets away from several, but one with better
  footwork does far more often. Accepted: one who would win half
  their fights against a pursuer gets away from them six times in ten.
- An archer does better against one who must run 30 m to them. The
  likely reason: the runner's first blow begins on arrival and lands a
  blow's time later, where it used to land on arrival.
- An archer who backs away loses more, and the fight takes twice as
  long. Accepted: it is hard to shoot on the move.
- The time a fighter has had to move in is gone, and with it the first
  group of the issue list. Fleeing is no longer a mechanism of its own:
  one who flees wants to be far away, and moves like anybody else.

### Step 46: the loser of the footwork gives ground

The loser of the footwork stood where they were while the winner moved.
Now the loser gives ground against the winner, less the more clearly
they lost, and the winner goes that far more. The distance changes as
it did before, unless the step is over first. What changes is where on
the line the two end up, which matters when others are in the fight.

A first trial let both move for the whole step, each at a share of
their pace set by the roll. That took the deciding from footwork and
gave it to speed, and was not kept: see B39 in the
[issues](combat-issues.md).

The run also holds two fixes from the review of the whole system when
step 45 was accepted. Since step 45 the opening after a parry had
lasted as long as the parried blow took, so it cost the attacker's own
next blow whenever that was the quicker one. In this run it ended when
that blow landed. Since the review at the acceptance of step 47 it
lowers no blow of the fighter's own at all. And a blow that falls short trained its skill four times
as much as one at an equal, and now trains like one.

2,000 fights each. Chance moves a row by about 1.5 points, so among
250 rows some move by 3 with no cause.

| Fight | Step 44 | Step 45 | Now |
|---|---|---|---|
| Sword against sword | 49.4% | 50.4% | 51.1% |
| Dagger against sword | 14.8% | 14.7% | 15.6% |
| Spear against sword | 68.0% | 66.2% | 69.3% |
| Short spear against sword | 50.5% | 45.4% | 51.9% |
| Greatsword against sword | 61.1% | 59.0% | 56.9% |
| Dagger with 10 better footwork against sword | 62.6% | 63.5% | 59.6% |
| Bow that backs away against sword, from 30 m | 37.6% | 34.0% | 33.2% |
| Flee from a sword, escapes | 35.5% | 61.6% | 61.5% |
| Flee from a spear, escapes | 31.1% | 58.6% | 53.1% |
| Flee from three swords, 5 better footwork, escapes | 3.0% | 19.9% | 16.9% |

- Against step 45, A's wins moved by 3 points or more in 36 rows and
  escapes in 4. Most of the 36 are rows with a spear, which are back
  near where they were at step 44: that is the opening, which a slow
  weapon paid for most. In a run before the two fixes, with the loser
  giving ground at another share, wins moved that much in 2 rows.
- Fleeing from one pursuer is as it was.
- Why fleeing from a spear and from three is somewhat harder is not
  known. Nobody is driven back onto another pursuer: all pursuers are
  on one side of the one fleeing.

### Step 47: footwork holds no longer out of reach

A footwork roll held both fighters for the whole step. One who won
their way out of reach got there and then waited, and the pursuer with
them. Now the movement of the two is worked out again when the winner
is as far as they won, if that is out of the reach of both: one who
flees turns and runs, and the pursuer runs after them.

A first version looked again the moment the two passed the edge of the
reach. A quicker pursuer was then back at the edge a millionth of a
second later, and footwork was rolled up to 20 times in one instant.
It let 51% get away from a sword. It was not kept: see B39 in the
[issues](combat-issues.md).

2,000 fights each, against step 46.

| Fight | Step 46 | Now |
|---|---|---|
| Flee from a sword, escapes | 61.5% | 62.9% |
| Flee from a dagger, escapes | 49.6% | 48.5% |
| Flee from a spear, escapes | 53.1% | 55.9% |
| Flee from a sword, 5 better footwork, escapes | 97.3% | 97.3% |
| Flee from two swords, escapes | 10.5% | 10.5% |
| Flee from three swords, 5 better footwork, escapes | 16.9% | 16.9% |
| Flee in mail from a sword, straight from one fight, escapes | 67.8% | 62.0% |
| Bow that backs away against sword, from 30 m | 33.2% | 32.5% |

- Little moved. Of 250 rows 27 changed at all, none by 3 points or more
  in wins and 2 in escapes, both of a tired runner in mail.
- Six in ten still get away from an equal swordsman.

The review of the whole system at the acceptance of steps 46 and 47
changed two rules. The opening after a parry lowers the fighter's
dodge and the parry and block of the parried weapon for as long as the
parried blow took, and no blow of their own. And a blow that falls
short trains as one at an equal, however clumsy it was. In a run of
2,000 fights each, one row of 250 moved by 3 points or more: both
fists against one fist, 74.8% to 79.2%.

### Step 48: one who flees keeps the pursuer they run from

One who flees moves for the nearest pursuer. With several after them,
who is nearest changed in the middle of a step, the movement was
worked out anew each time, and footwork was rolled again. Now the
simulation lets one who flees keep the pursuer they run from until
their movement was to be worked out next when they picked that
pursuer, while that one is still after them. A fighter who does not
flee moves for the target of their main attack as before: keeping an
old target for them was tried, and left fighters standing over
somebody unconscious for seconds.

The same change fixes a fault in the simulation. A reach a hair from
the distance was taken for a change in what the fighter wanted, and
footwork was rolled again a moment later.

Footwork rolls in 300 fights of fleeing from three swords with 5 better
footwork, counted for each fighter:

| | Step 47 | Now |
|---|---|---|
| Rolls | 22,216 | 8,332 |
| Less than a step after the fighter's last | 77% | 39% |
| Less than 10 ms after it | 1,072 | 9 |

2,000 fights each, against step 47.

| Fight | Step 47 | Now |
|---|---|---|
| Flee from a sword, escapes | 62.9% | 62.0% |
| Flee from two swords, escapes | 10.5% | 6.7% |
| Flee from three swords, escapes | 3.8% | 2.2% |
| Flee from three swords, 5 better footwork, escapes | 16.9% | 8.9% |
| Two against two | 52.6% | 52.6% |

- The keeping cuts the rolls, and the fixed fault cuts the escapes.
  With the keeping alone there were 9,916 rolls, and with the fix alone
  22,634. With the keeping alone the three rows of fleeing from several
  were 10.6%, 3.4% and 14.4%, and with the fix alone 7.5%, 2.5% and
  9.4%. Why the fault helped the one fleeing is not known.
- Nothing else moved by 3 points.
- Footwork is still rolled sooner than a step after the last in four
  cases of ten against three. Some of it is step 47 at work, and some
  is a new pursuer picked when the time for the old one is up: see B42
  in the [issues](combat-issues.md).

### Step 49: a natural weapon is held by the part it is on

A sword in a hurt hand was missing a share of a hand, and a fist on
that hand punched at full strength. A parried sword parried worse for a
moment, and a parried fist did not. Now a natural weapon is held by the
one part it is on, and that part stands in for the item: a hurt hand
makes its fist worse and more work, and a parried fist is open on its
hand. The built-in fist loses 3 levels for a missing hand.

A hurt hand can now move the lead of one who boxes from one hand to the
other. The simulation finishes the blow under way first.

2,000 fights each, against step 48.

| Fight | Step 48 | Now |
|---|---|---|
| Fist against fist | 51.0% | 50.6% |
| Both fists against one fist | 79.2% | 75.1% |
| Both fists, 10 better at it, against one fist | 89.3% | 88.4% |
| Fist against sword | 2.1% | 2.1% |
| Sword against sword | 51.0% | 50.9% |

- One who punches with both hands goes on punching with a hurt one,
  where one who punches with one changes to the whole hand. Nothing
  else moved by 3 points.
- It is the grip that does it. The opening on a fist changes next to
  nothing: one with two free hands parries with the other. It counts
  when the other hand is busy, hurt or gone.
- A natural weapon still takes no wear, see B43 in the
  [issues](combat-issues.md).

### Step 50: a body moves on the parts that carry it

One with no such part that works stands where they are, rolls no
footwork and cannot flee: in the simulation they fight on. 2,000 fights
each.

| Fight | Before | Now |
|---|---|---|
| Sword on no feet against sword, A wins | 48.3% | 48.8% |
| Spear on no feet against sword, A wins | 2.4% | 0.1% |
| Spear against sword on no feet, A wins | 100% | 100% |
| Flee on no feet from a sword, A wins | 0.0% | 49.0% |
| Flee on one foot from a sword, A wins | 0.0% | 6.7% |
| Flee on one foot from a sword, gets away | 0.1% | 0.1% |
| Flee on one foot, 5 better footwork, from a sword, A wins | 0.0% | 6.7% |
| Flee from a sword on no feet, median time to get away | 24 s | 3 s |

- One who would flee and has no feet turned their back and was cut
  down. Now they stand and fight, and win as often as any swordsman
  without feet. One who loses their last foot on the run does the same.
- A spear that cannot move never keeps a sword off: the sword picks the
  distance.
- A pursuer without feet no longer follows, so one who flees them is
  away in 3 seconds.
- Of the other 232 fights none moved by more than 2 points in who
  wins. They change at all because one who loses both feet in a fight
  now stands, and fights back if they were fleeing.
- A swordsman without feet still wins half against an equal. Step 51
  changes that.

### Step 51: hurt legs

The feet of the built-in person no longer list skills. The server lists
movement skills, footwork 6, dodge 6 and running 60, and each test
weapon has a penalty for hurt legs: 1.5 for the swords, spears and the
shield, 2.25 for the daggers and 0.75 for the bow. The built-in fist
has 2.25. 2,000 fights each, A wins.

| Fight | Before | Now |
|---|---|---|
| Sword against sword | 49.1% | 50.6% |
| Spear against sword | 70.2% | 70.1% |
| Dagger against sword | 15.4% | 16.8% |
| Sword on one foot against sword | 49.4% | 26.4% |
| Sword on no feet against sword | 48.8% | 12.4% |
| Sword with no penalty for hurt legs, on no feet, against sword | | 38.3% |
| Spear on one foot against sword | 14.4% | 9.1% |
| Dagger against sword on one foot | 36.5% | 59.0% |
| 5 better at sword only | 83.2% | 84.0% |
| One, 5 better, against three | 66.5% | 58.6% |
| Bow against sword, from 30 m | 59.9% | 71.3% |
| Bow against sword, both in mail, from 30 m | 42.9% | 54.8% |
| Bow against sword in plate, from 30 m | 4.2% | 5.2% |
| Aims at the head, 5 better at aim, against a mail shirt | 40.0% | 40.1% |
| Does not aim, against a mail shirt | 36.3% | 39.5% |

- One useless foot costs a swordsman about half their wins against an
  equal, and two leave one in eight.
- The weapon's penalty is the larger part of that. A sword without it
  still wins 38% on no feet, from the dodge alone. The penalty comes
  off the attack, its speed, power and aim, and the parry, all at once.
- Healthy, equal fights stay where they were, and so does getting away
  from a sword (59%).
- The bow gains 11 to 13 points from 30 m against anyone not in
  plate. An arrow in the foot makes the next ones harder
  to dodge.
- Blows that land anywhere are worth more, since some find a foot. One
  against several loses more, and aiming at the head gains less: with 5
  better aim it no longer beats not aiming against a mail shirt, and
  with 10 better it wins 52%.
- One who would flee and has no feet wins 11% where they won 49%, and
  one dagger, 3 better, against two wins 58% where it won 69%.
- A bow that backs away from a sword now reaches the 30 minute limit in
  18% of fights, up from none: a swordsman with an arrow in the leg no
  longer catches the archer. See the [issues](combat-issues.md).
- 40 of the 236 fights that were there before moved by more than 3
  points in who wins.
- Running was first built at 30 levels, which leaves 71% of the speed
  on one foot, and then set to 60, which halves it. Only fights with a
  bow moved by more than chance: 2 to 5 points to the bow, and the
  fights that reach the limit from 13% to 18%.
- The test sword and body with footwork in the attack and the dodge are
  gone, since every sword and dodge now loses with the legs.

### Step 52: no distance at which a body has got away

The body type's retreat distance and the engine's check for "far enough
away" are gone. One who flees out of reach runs with no distance in
mind, and the simulator lets them go at 20 m of its own. 2,000 fights
each.

- Of 238 rows, 236 print the same figures to the last digit.
- "Flee: from two swords" and "flee: from three swords, 5 better
  footwork" moved by 0.1 points. Up to 19 of their 2,000 fights go
  differently, and two end differently. One who flees used to keep a
  pursuer who was already 20 m off at that distance, going no faster
  than them, and now runs from them at full speed.
- The weapon of one who flees presses nobody. The simulator already
  gave one who flees no reach, so nothing moved. The engine now also
  leaves the weapon of one who has turned to run out of it, whatever
  its caller says.

Afterwards the simulator's way out was set to 20 m beyond the range of
each pursuer's weapon, where it was 20 m from the pursuer: 21.7 m from
a sword and 23 m from a spear. Only fights with one who flees moved,
and escapes fell by 0 to 4 points. Flights from a sword take a little
longer, and in mail about 1% of them reach the 30 minute limit where
0.5% did. No fight has one who flees from a bow: in a trial of 200
such fights 62 got away where all did, since the run is 80 m and not
20.

| Fight | Escapes before | Now |
|---|---|---|
| Flee: from a sword | 58.9% | 56.6% |
| Flee: from a dagger | 44.3% | 43.2% |
| Flee: from a spear | 54.2% | 50.5% |
| Flee: from a sword, 5 better footwork | 96.2% | 95.6% |
| Flee: from two swords | 7.2% | 6.3% |

### Step 53: disengaging

One who flees is free to go when they are a margin, which the caller
asks for, beyond the reach of every hand weapon aimed at them. Out of reach they
run for that distance, where since step 52 they ran with no end. The
engine says when they are clear of an opponent, and the simulator asks
it with a margin of 20 m, where it had a check of its own. The weapon
of one who flees presses nobody, by one mark on what they want of the
distance. 2,000 fights each.

- Of 238 rows, 236 print the same figures to the last digit.
- "Flee: from three swords" moved by 0.1 points, one fight or two in
  2,000, and "flee: from two swords" by 0.01 limbs lost a fight. One
  who is clear of a pursuer no longer runs on from them, as they did
  since step 52, and runs from the nearest they are not clear of.
- A bow holds nobody, so one who flees from an archer no longer has
  to get 80 m off, as since the change after step 52. No simulated
  fight has that.

After the review for accepting the step, two things went from the
simulator: a look of its own at the distance where one who flees is
clear, which the engine's movement already gives, and old targets of
parts that no longer attack, which had counted as aiming at one who
flees. Three flee fights against several swords moved by 0.1 or less
in side columns; wins and escapes did not move.

Last, one who flees is clear of an opponent who aims only missiles at
any distance, where it took the margin from them: between two archers
30 m apart nobody of 200 had got away, turning round at the midpoint
each time. No simulated fight has one who flees from a bow, and no row
moved.

### Step 54: fighters on a plane

Each fighter has a place on a flat floor instead of on a line. Several
who fight one opponent spread out evenly around them, and one who
flees takes the way that keeps them furthest from all who hold them.
Being surrounded costs nothing yet. 2,000 fights each.

- Every fight of one against one in which nobody flees prints the same
  figures to the last digit. Of 238 rows, 186 do.
- One against one, one who flees is less than 1.5 points from before:
  they now keep the pursuer they run from for a whole step.
- With several on a side no row moved by more than 2 points: getting
  round an opponent changes little by itself. One 5 better against two
  wins 90.5% (91.7%), against three 59.5% (58.6%).
- Fleeing from several got easier, though the pursuers surround:

  | Fleeing from | Got away before | Now |
  |---|---|---|
  | two swords | 6.3% | 13.8% |
  | three swords | 1.7% | 8.2% |
  | three swords, with 5 better footwork | 7.7% | 38.0% |

  On the line every step back from one pursuer was a step away from
  all, and they all stood on one side. Now one who gets out of reach
  runs where nobody is, and the pursuers behind are no nearer than the
  first. The numbers are to be judged again with the penalty for being
  surrounded, the next step.
- The fights of several cost about a tenth more time to simulate, and
  fleeing from several twice as much, since those fights last longer.

The review before the step was accepted changed two things. One who
flees from four or five evenly round could head straight at one of
them, and one who backs out of a reach was looked at a hair inside it
and turned to run late. With both put right 231 of 238 rows are the
same to the last digit, and none moved by more than half a point.

### Step 55: a blow from the side or behind

The parry, dodge and block against a blow lose up to the behind
penalty, by how far round from the defender's front it comes. 2,000
fights each, with the penalty at 0, 3 and 6 levels.

- At 0 all 238 rows are as before. At 3 and 6 every fight of one
  against one is the same to the last digit: 206 rows.
- Being outnumbered costs more, and even sides stay even:

  | Fight | 0 | 3 | 6 |
  |---|---|---|---|
  | one, 5 better, against two | 90.5% | 82.0% | 66.3% |
  | one, 5 better, against three | 59.5% | 37.8% | 18.6% |
  | one, 10 better, against three | 97.5% | 94.2% | 87.5% |
  | one in plate against three | 15.7% | 7.5% | 4.3% |
  | one with a shield against two | 10.0% | 5.2% | 4.0% |
  | three against three | 50.9% | 50.8% | 50.4% |

  The penalty is kept at 3. The figures at 6 are from before one who
  has turned to run faced the way they run; that changes no fight in
  which nobody flees.
- Fleeing from several is hardly harder: from two swords 13.5% get
  away (13.8% without the penalty), from three 8.1% (8.3%), and from
  three with 5 better footwork 34.5% (38.4%). One who runs is out of
  reach of most blows, and one who backs away in reach faces the
  pursuer. What catches a runner is still footwork and pace.

### Step 56: getting away by one rule

Nobody wins more than a stride in a footwork struggle, the retreat
setting of a body type is gone, and one who flees has one way to go in
reach and out of it. 2,000 fights each.

- Every fight in which nobody flees prints the same figures to the
  last digit, but for one bow: 233 of 238 rows are the same.
- "A bow that backs away, B sword, from 30 m" wins 39.1% (39.5%), and
  its median fight is 26 s (37 s). An archer with a sword at their
  throat used to win several metres at once and now gets out a stride
  at a time. It costs them next to nothing.
- Fleeing from one pursuer is the same to the last digit. The stride
  was the measure of a runner's win before, and still is.
- Fleeing from several:

  | Fleeing from | Got away before | Now |
  |---|---|---|
  | two swords | 13.5% | 12.3% |
  | three swords | 8.1% | 8.4% |
  | three swords, with 5 better footwork | 34.5% | 37.7% |
  | two swords, at half health | 0.9% | 0.5% |

  Only the third is more than chance moves a row. One who wins their
  footwork no longer backs into another pursuer, which is the likely
  reason; it was not traced.
- Movement worked out twice within ten millionths of a second, as when
  the two rules for the way disagreed at the edge of a reach, is down
  from 144 events to 65 in 500 fights of fleeing from three, and from
  39 to 3 from two.
- A fourth rule was built and taken out: nobody backs away from one who
  is leaving. In "flee: from a spear, from arm's length", made for it,
  45.2% got away with it and 44.1% without. The spear backs off for a
  third of a second, and footwork decides from there either way.
- The review found that with a small margin, which the simulation does
  not use, one who fled could hardly win their way out of a reach: they
  wanted to be just out of it, and a win is only a share of the way.
  They now want a stride of room beyond the reach at the least. With a
  margin of 0 and of 1 the pursuer wins as often as before the step.

The review before the step was accepted found faults in this
document, put right with it, and one rule with no effect. The
simulation kept the way of one who flees for a step, like the pursuer
they run from. With the way picked anew each time, over 6,000 fights
as many got away: from two swords 12.3% both ways, from three 8.5% and
8.6%, from three with 5 better footwork 37.1% and 36.4%. It is taken
out.

### Step 57: no second look at the edge of a reach

One who wins their way out of a reach by footwork is to go on to where
they won, and be looked at there. The simulation also asked at every
event anywhere whether each one fleeing was out of reach yet, and
worked their movement out anew the moment they were: in 500 fights of
each scenario of fleeing from one sword, 2,838 times. It no longer
asks. The engine says when to look, at the edge of a reach whenever
crossing it matters. 2,000 fights each.

- Only fights in which somebody flees changed: 25 rows, of which 22 by
  1.5 points or less. The figures are with the way of one who flees
  picked anew each time, see step 56.
- From one pursuer a point or two more get away: from a sword 56.5%
  (55.5%), from a dagger 45.0% (43.0%), from a spear 51.3% (50.5%),
  from a sword with stamina 55.2% (53.1%). The pursuer used to be set
  after them the moment they passed the edge, and now stands by what
  the footwork gave until they are where they won.
- From several it is inside what chance moves a row: two swords 13.0%
  (12.3%), three 8.7% (8.4%), three with 5 better footwork 36.4%
  (37.7%).
- Movement worked out anew past the edge and before the look, for
  the edge alone: none. It still is when the one fleeing gets another
  pursuer to run from, as it should be.

The review before the step was accepted found no fault in it. It found
two in the engine, put right with it: a critical share of 1 could give
an infinitely critical hit, and a blow that fell short trained its
skills by the wrong amount while anything raised or lowered them.

### Step 58: attacks that hold

The test weapon is a thrown net: best from 3 m and usable 3 m either
way, holding for 10 seconds, with no skills to ward it off. It is
thrown once, and the hand then fights on as a fist. All its numbers
are placeholders. 2,000 fights each.

- All 239 rows without a net are the same to the last digit.
- One who flees from a sword gets away 56.5% of the time, and from a
  sword and a net 39.8%. From two who each have both, 5.0%, where two
  plain swords let 13.0% go.
- Sword and net beat a sword 53.9% of the time, where sword and fist
  win 50.9%.
- Of the 2,000 nets thrown at one who flees from one, 46% took hold,
  41% were dodged and 13% fell short.
- A net that takes hold has a strength of 0.63 in the middle, and
  between 0.15 and 0.92 eight times in ten. A usual one leaves a third
  of the speed. None of the 918 that took hold left no speed at all:
  the strongest had a strength of 0.9995. So a thrown net slows, and
  [cannot move](#distance) never came of one.
- 0.1% of the duels have no result.

### Step 59: a hand that grabs

The built-in fist can grab, and the built-in hold now holds in place
from half strength, see [Holds](#holds). A wrestler here has empty
hands, grabs with the left and punches with the right, and everybody
has the wrestling skill at their level. The numbers of the grab are
placeholders. 2,000 fights each.

- All 239 rows without a hold are the same to the last digit.
- With the hold holding in place from half strength, 63% of the nets
  that take hold do so, where none did. More get away for it, not
  fewer: from a sword and a net 42.7% (39.8%), and from two with both
  5.2% (5.0%). One who is held in place stops fleeing and fights until
  it is over: they win 4.3% of those fights, where they won none.
  Sword and net beat a sword 53.5% of the time (53.9%).
- A grab is worth less than a punch. A wrestler beats one who punches
  with both hands 27.3% of the time. With wrestling 5 levels better
  than everything else it is 62.8%.
- Two wrestlers are even, and a fight between them has 1.2 holds that
  hurt. At a critical share of 0.9 there were 0.4 and at 0.7 1.6,
  measured before holding on was built.
- Against a sword a wrestler wins 9.5% and two fists 12.2%. A sword
  and a grab are as good as a sword and a fist: 51.1% against each
  other. Beside the sword the grab is at the edge of its reach.
- A grab does not keep one who flees. From one wrestler 46.0% get
  away and from two fists 36.6%; from two it is 19.5% and 20.5%, from
  three 15.7% and 15.3%, and from three with a sword and a grab 7.8%
  where three with a sword and a fist let 8.4% go.
- Against an equal who punches with both hands, 43% of the grabs
  take hold, and 56% of those hold in place.

The review of the step ran each of these with one thing changed, to
find the cause. These are the reviewer's runs, not kept in the table.

Getting away, 10,000 fights each with the same seed:

| The built-in hold | From a grab and a fist | From a sword and a net |
|---|---|---|
| As built: holds in place from half strength | 45.9% | 42.6% |
| Holds in place only at full strength | 41.1% | 41.5% |
| Does nothing | 46.2% | 57.2% |
| As built, but one held in place does not strike back | 40.0% | 39.8% |

So a grab as built keeps one who flees no better than a hold that
does nothing. The cause is in the simulation: one who flees and
cannot move fights back, and fighting back serves them better than
creeping away did.

The duel of an equal wrestler against one who punches with both
hands, 2,000 fights each. As built it was 27.8% then; it is 27.3%
since a hand lets go when its holder passes out or dies:

- with the hold taking nothing off the dodge: 19.3%. Without the
  slowing and the footwork as well it is the same, so those give
  nothing at arm's length.
- with a hold that never hurts: 22.2%.
- with a hold of 10 seconds: 31.5%.
- against one with no wrestling at all, the wrestler at level 10:
  50.2%.
- when neither has any wrestling: 15.5%, where one fist against two
  wins about 22%. Grabbing is then worse than leaving the hand idle.

A hold is worth less than the punch it replaces. All it gives in a
duel is up to 6 levels off one of the two defences for a moment, and
seldom a wrench, where the punch did damage every time it landed.
What a hold should give the one who holds is open, see the
[issues](combat-issues.md).

### Step 60: one who is held strikes and defends worse

One who is held strikes worse, and defends worse against everybody but
the holder, and the built-in grab hurts sooner and more: see
[Holds](#holds) for the rule and the numbers. The hold no longer takes
anything off the dodge against the holder. 2,000 fights each; step 59
in brackets.

- All 243 rows without a hold are the same to the last digit.
- An equal wrestler, who grabs with one hand and punches with the
  other, beats one who punches with both 46.1% of the time (27.3%).
  With wrestling 5 levels better it is 86.3% (62.8%). Two wrestlers
  are even, 50.7%.
- Both hands grabbing is better than one. Against one who punches with
  both hands it wins 60.0%, with wrestling 5 levels better 99.5%, and
  against one who grabs and punches 67.8%. No rule says so: two hands
  try twice as often, so the other is held more of the time and
  wrenched more often. Letting the strengths of one holder's two hands
  add up was tried and not built: it added about 5 points to each of
  the three.
- Against a sword the wrestler wins 13.2% (9.5%), where two fists win
  12.2%. A sword and a grab beat a sword and a fist 53.1% (51.1%).
- Sword and net beat a sword 61.0% (53.5%). A net is in nobody's
  hands, so the one who threw it finds the one in it as easy to hit as
  anybody does. With the thrower spared like one who grips it was
  57.2%, 41.5% getting away from a sword and a net, and 74.8% for one
  who is 5 levels better against two with both.
- From a grab and a fist 43.2% get away (46.0%), where two fists let
  36.6% go. From a sword and a net 36.3% (42.7%), and from two with
  both 4.8% (5.2%). One who is held in place and fights back now wins
  0.1% and 0.1% of those fights, where it was 1.1% and 4.3%.
- One who is 3 levels better with both fists beats two who punch with
  both hands 24.1% of the time, and two who each grab and punch
  37.2%. At step 59 the pair that holds lost about half of these
  fights. The review ran that row with other numbers for the levels
  the defences lose: none 48.0%, 6 levels 37.2%, 15 levels 27.6%, 20
  levels 25.0%, 30 levels 22.6%. So the pair that holds is level with
  the pair that strikes only at about 20 levels, which is not a
  reasonable number, and it was left at 6, the same as the other
  numbers of the hold. Each of the two gave up a fist to grab.
- One who is 5 levels better with a sword beats two swords 82.0% of
  the time, and two who each have a sword and a net 72.2%.
- Fleeing from two or three who grab is as before: 19.4%, 15.7%, and
  7.8% from three with a sword and a grab. The levels the defences
  lose cannot change these. The review logged 2,000 fights of one
  fleeing from two with a grab and a fist. Of the 1,611 who were
  caught, 1,583 were attacked by one pursuer within 3 seconds of the
  other taking hold. Of the 389 who got away, 15 were ever attacked in
  reach and 1 was ever held. So who gets away is settled before
  anybody takes hold, and the hold only makes the end quicker: with
  the defences losing none, 6 or 30 levels, 19.4% got away each time,
  and a fight had 0.98, 1.20 and 1.33 critical hits.

Every simulated fight goes on to the death, so nothing here says
whether one who is held would give up.

### Step 61: hurt legs take a share of the speed

The rule is in [hurt legs](#hurt-legs). Before it, useless feet took 60
levels off a skill named `running`, and a rule of its own stopped a
body with no working foot.

Speed left with two feet, before and now:

| Use of the feet lost | Before | Now |
|---|---|---|
| A quarter | 0.71 | 0.75 |
| Half | 0.50 | 0.50 |
| Three quarters | 0.35 | 0.25 |
| All but a hundredth | 0.25 | 0.01 |

The step also mends a fault. A fighter wounded in a leg on the way kept
the speed they set out with until their movement was next worked out,
for up to a step, 1.5 seconds. Now a change of speed counts from that
moment, see [distance](#distance). It is one rule for legs and holds,
and it rolls no footwork.

The first build did roll: it worked the movement out anew at each leg
wound, as was done for a hold. That gave long weapons 2 to 4 points,
and the review traced them to the footwork being rolled again and not
to anybody being slower. Mean of seeds 1 to 3 at 8,000 fights each,
so a figure is good to about 0.3 points either way:

| Fight | Step 60 | Old curve, worked out anew at a wound | New curve, wound not seen | Slowed where they are, nothing worked out anew |
|---|---|---|---|---|
| A bow that backs away against a sword, from 30 m | 39.3% | 48.9% | 39.7% | 48.9% |
| Spear against sword, both in plate | 77.9% | 80.7% | 77.8% | 77.8% |
| Spear against sword, both in mail | 77.7% | 80.3% | 77.6% | 77.7% |
| Spear against dagger | 71.9% | 74.3% | 71.9% | 71.8% |
| Stamina: dagger against short spear and shield | 39.7% | 36.3% | 39.8% | 39.8% |

Working the movement out anew when only an arm was wounded gave the
same gain to reach. So the gain was a broken rule, that a blow that
lands moves nobody, and not the legs.

Slowing alone had a fault of its own, found by the second review. One
who got their speed back, as when a weak hold ended, went on at the
new speed for all of the old time: a swordsman 4 m from an opponent
who could not move, held for 0.2 seconds, ended 1.6 to 3.9 m on the
far side of them. And a pursuer ran on to where a runner would have
been, 3.3 to 4.8 m past one who was held. As built, one who is
quicker again goes for as much less time, and outside a struggle the
movement of the one whose speed changed and of those who move for
them is worked out again, which rolls no footwork. In the same four
fights the swordsman now stops at the 1.2 m he wants, and the pursuer
1.3 to 1.8 m short of the runner.

The table at 2,000 fights, against step 60:

- 36 of 261 fights are the same to the last digit. Legs are wounded in
  ordinary fights, so most fights have some that now go differently.
- Five fights moved by more than 2 points in who wins, all with a
  bow: the bow that backs away from 39.1% to 49.9%, with fights that
  have no result down from 17.4% to 7.2%, the bow that stands at 30 m
  from 71.3% to 73.8%, against mail from 54.8% to 57.0%, against a
  shield from 48.0% to 50.1%, and at 10 m from 48.0% to 50.1%. A
  swordsman on one foot goes at about 2.65 m/s and an archer backing
  away at about 3.7, so he should not catch her.
- Spear against sword is 70.0%, in mail 78.9% and in plate 75.8%, and
  spear against dagger 74.0%: where they were.
- The fights that start with a foot lost barely moved: one useless foot
  of two is half the speed by both rules.
- The fights with a hold moved by chance only, though a hold no longer
  sets footwork rolling: the most was those who get away from a sword
  and a net, 36.3% to 37.5%. Every fight between a
  wrestler and a boxer is the same to the last digit.

Against the [targets](combat-targets.md): spear against sword, 70.0%,
is at the low end of 70 to 75%. Sword against dagger, 83.0%, stays
above 75 to 80%. The bow against a sword from 30 m, 73.8%, is now
above 50 to 70%, and at 10 m, 50.1%, inside 40 to 55%.

Three faults were left in this, and went when [the fight](#the-fight)
was made to act on a change of speed where it happens and no longer
looked at everybody's speed at every event. A healing leg had the
movement worked out anew each time. One slowed and let go in a struggle
lost the way they had won, where they now get there later. And a hold
that held fast, or held one who flees, had footwork rolled again,
where a struggle now stands until its time is up. That last cost one
who flees from several, see
[the issues](combat-issues.md#14-how-the-fight-is-run): from three
swords with 5 better footwork, 36.3% got away and 29.9% do.

The built-in `held` also lost the 6 levels it took off footwork. One
held fast rolls no footwork, and taking the levels away changed 10
fights, all with a hold, and none by more than chance.

### Step 62: holds tuned to the targets

Steps 58 to 60 left a wrestler worse than a boxer, and two who hold
worse against one than two who strike. The
[research](combat-targets.md#wrestling-and-unarmed-fighting) says the
opposite, and a user asked what stops a wrestler from holding on among
several enemies. Four rules changed, see [Holds](#holds) and
[Phases](#phases):

- One who is held is easier to hit for the holder too. A hold is no
  easier to take on one who is already under its effect type.
- One who holds somebody is easier to hit for everybody else.
- A hold ends when its hand no longer reaches.
- What a defender loses to tiredness, an opening, a blow from behind,
  an effect and a lowered skill adds up, and takes no more than the
  skill of the defence gives. Before, each of these had a bound of its
  own or none.

And the numbers: the built-in grab lasts 6 seconds and hurts from a
strength of 0.8, `held` takes 9 levels off the defences, `holding` 6,
and the test net holds for 4 seconds and is 2 levels easier to dodge.

Against the targets, at 2,000 fights, so good to about 2 points either
way. "Fists" is one who punches with both hands, and all are equal in
skill unless it says otherwise:

| What | Target | Step 61 | Now |
|---|---|---|---|
| Grab and fist against fists | 55 to 62% | 46.1% | 60.6% |
| The same, against one who knows no wrestling | 65 to 80% | | 77.6% |
| The same, with wrestling 5 better | 85 to 95% | 86.3% | 91.0% |
| Grab and fist against both hands that grab | above 50% | | 52.6% |
| Both hands grab against fists | none found | 60.0% | 45.1% |
| Sword and net against sword | 45 to 55% | 61.1% | 55.8% |
| Grab and fist against sword | 3 to 10% | 12.7% | 18.4%, missed |
| Fists against sword | 3 to 10% | 12.2% | 12.2%, missed |
| One who flees gets away from a grab and a fist | half as often as from fists | 42.8% | 40.4%, from fists 37.0%, missed |
| One who flees gets away from a sword and a net | | 37.5% | 46.9%, from a sword 56.5% |

What happens blow by blow is not in the table. It was counted in the
2,000 fights of a grab and a fist against fists, and for the net in
those of sword and net against sword. A try is an attack that was in
reach when it landed:

| What | Counted as | Target | Now |
|---|---|---|---|
| A grab takes hold of a trained defender | the share of tries, on one who is not held, that leave a hold of any strength | 35 to 40% | 34% |
| The same, on one who knows no wrestling | the same, in the fights against such a one | 50 to 65% | 44%, missed |
| A grab takes hold of one who is held already | the same share, on one who is held | | 50%, and 61% with no wrestling |
| Harm done by one who is held | the boxer's damage for each try while held, against while free: 0.34 and 0.77 | 60 to 80% less | 56% less, missed |
| A blow lands on one who is held | the share of the grappler's punches that do damage, on the boxer held and free: 89% and 65% | about 1.5 times | 1.36 times |
| A thrown net takes hold | the share of throws that leave a hold | 25 to 45% | 28% |

A grab takes more easily on one who is held though no rule says so:
their blows are worse, more of them are warded off, and each of those
leaves them open.

The misses are in the
[issue list](combat-issues.md#12-tuning-against-the-guesses).

Holding among enemies. One who is 3 levels better, alone against two:

| The one | The two | The one wins |
|---|---|---|
| Fists | Fists | 23.9% |
| Fists | A grab and a fist each | 26.3% |
| Fists | A grab and a fist, and fists | 28.4% |
| Fists | Both hands that grab, and fists | 29.4% |
| A grab and a fist | Fists | 16.9% |
| Both hands that grab | Fists | 19.1% |
| A sword, 5 better | Swords | 82.2% |
| A sword, 5 better | A sword and a net each | 76.7% |
| A sword, 5 better | A sword and a net, and a sword | 78.8% |

- Two who each hold and strike were far worse against one than two
  who strike, 37.2% against 24.1% for the one. They are now about as
  good, and a net beside a sword is better than a second sword alone.
  In a trial where being held took nothing off the defences, the one
  won 47.1% against two who grab.
- Holding one of two enemies is a risk. What it costs the holder was
  picked from runs of 10,000 fights, where the boxer wins 23.0%:

  | `holding` takes | A grab and a fist | Both hands that grab |
  |---|---|---|
  | 3 levels | 23.1% | 24.1% |
  | 4 | 20.7% | 22.1% |
  | 5 | 19.0% | 20.2% |
  | 6, as built | 17.3% | 19.2% |
  | 9 | 13.7% | 16.6% |

  At 3 levels holding costs nothing among enemies, and below that it
  is a shelter. At 9, what being held costs, the holder loses four
  wins in ten. At 6 they lose one in four with one hand and one in six
  with both: a clear risk that a better fighter can still take.
- Letting go beyond reach changes nothing but fleeing: in a trial
  40.4% got away from a grab and a fist with it and 39.5% without.

Which effects count against a hold was tried three ways: none, all but
those of the holder's own hold, and all but the hold's own effect
type, as built. Every fight between two is the same to the last digit
in all three. Both hands that grab against fists stays at 45.1%, so
holds do not feed themselves. Against two who grab the one wins 26.3%
as built and 24.1% the second way.

The one rule for what a defender loses changes most for the lame. Hurt
legs lower the dodge skill, and that is now among what the skill's
worth bounds, so they no longer eat a size or item bonus. The level a
dodge is rolled at for one with no feet, before the defence penalty,
by dodge skill and size bonus:

| Skill / bonus | Free | Lame, step 61 | Lame, now | Lame and struck from behind, step 61 | The same, now |
|---|---|---|---|---|---|
| 0 / 11 | 11 | 5 | 11 | 2 | 11 |
| 3 / 11 | 14 | 8 | 11 | 5 | 11 |
| 10 / 0 | 10 | 4 | 4 | 1 | 1 |

The opening of a parried weapon is bounded the same way: a parry of
skill 2 with a sword that adds 5, just parried, was rolled at 4 before
the defence penalty and is now rolled at 5.

The rest of the table, against step 61: 147 of 261 fights are the same
to the last digit. No fight without a hold moved by more than 0.9
points, which was a tired sword in plate, 77.1% to 78.0%.
