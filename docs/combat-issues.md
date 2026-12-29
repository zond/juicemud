# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first.

Few of them are decided: an entry says so when it is.

The whole rule system was last reviewed on 2026-12-30, before step 49
was accepted. What the reviews found and was not fixed at once is
below, marked (review).

## What to fix together

Many of the issues below are one problem seen from several sides. Each
group here could be settled by one decision. The issues keep their own
text further down.

1. **Breaking contact.** B20, B26, B35, B37, B39, B41, B42. What a struggle
   wins, how far one must get to be away, and what a caught runner can
   still do are one question: how does a fighter get out of reach?
2. **One fighter, several opponents.** A31, A33, A58, and the last
   lines of A32. Since step 42 fighters stand on a line and move once,
   but reach and who contests a distance still go by one opponent.
3. **What trains a skill.** A50, A35, the "first roll
   trains" entry in C, and the entries in F on rolling a skill over and
   over and on looking.
4. **When a weapon is ready again.** A15, A16, and the entry in C on
   two defences that share a skill. Recovery is kept by skill and the
   opening by item or part.
5. **Picking the best attack or defence.** A21, A22, A23, B13. One
   rule for what a blow or a parry can be expected to do.
6. **What lowers which roll.** A17, A49, B40, B43, and the entries in C on power.
   Condition, too few hands, load and tiredness each lower a
   different set of rolls, with no written reason.
7. **Settings that surprise or hang.** A18, A27, A34, and in C the
   entries on no pace and no step, an outer band of 0, a reuse below 0 and unset
   numbers. One pass that gives each a default or refuses it.
8. **Server wiring.** A12, A25, A28, B44, the rest of A32, and the entries
    in F on what a server stores. To do when the server is wired,
    which comes last.
9. **Tuning against the guesses.** B2, B4, B7, B10, B14, B16, B17,
    B19, B38, and the numbers in C. Worth one pass when the rules above
    have stopped moving, not before.

On their own: A3, A19, A20, A24, A26, A44, A46, A52, A53, A54, A55,
A56, A57, B24, the entries in C that are not numbers, the two entries in F
on challenges, and sections D and E.

## A. How a roll becomes an effect

[Rolls](combat-system.md#rolls) lists the seven ways a roll becomes an
effect. These are the places that do not yet fit, or raise a question.

**A3. Each caller handles a missing challenge itself**, in several places.

Recommendation: one function that gives the quality of a challenge, 0.5
when there is none.

**A12. Set values and filled-in values share one struct (review).** An
attack holds what a wizard writes next to what the kit overwrites for the
fighter, and the comments that say which is which are incomplete. A stance
or a handicap written on an attack survives the kit, unlike the rest.

**A15. Recovery belongs to the skill, the opening to the item (review).**
Both say whether a weapon is ready. Recovery reads when the parry skill
was last used, so parrying with a sword also slows the dagger in the other
hand. The opening after a parry marks the sword alone. The test shield
bashes with the block skill, so a bash weakens the next block.
Recommendation: decide whether recovery should be counted per item.

**A16. Uneven edges of the opening (review).** Being open costs dodge
but not footwork. The marks on items are never removed, only
overwritten. A mark does not follow the hand: a sword drawn into a
parried fist's hand parries unopened.

**A17. Bad condition lowers attack, parry and block but not speed,
power or aim (review).** Too few hands lowers all six. Decided so, with no reason
written down.

**A18. A weapon type that names no default attack cannot attack
(review).** It still fills the hand, so the fighter cannot punch either.
Recommendation: use the only attack when there is one, or refuse the
config.

**A19. A body without footwork cannot walk in the simulator
(review).** The docs say it does not contest the distance. The engine
lets it move, and struggle at level 0, when it is the one moved. The
simulator makes it stand: two such bodies start 3 m apart and never
fight. No footwork should mean cannot struggle, not cannot walk, and
the engine and the simulator should agree.

**A20. Settings nothing uses (review).** No body type sets a recovery
time for its dodge, and nothing but tests reads the time a stance
takes. No weapon, built in or simulated, has penetration, and no body
has a damage multiplier: both are tested and never simulated.

**A21. The main attack is not picked by what a blow can be expected to
do (review).** It adds all the critical damage whatever the critical
share, so a pen knife with 1 damage and 8 critical leads over a sword
with 6, even with a share that never lets it be critical. Pace is left
out, and so are the power skills: a strong fighter may lead with the
wrong attack.

**A22. A hurt hand can move the lead (review).** The main attack leaves
out wear and tiredness so that the lead holds still, but a hurt hand
raises the penalty for too few hands, which is counted. Since step 49
this holds for fists too: a scratch on the leading hand moves the lead
to the other. The simulation finishes the blow under way first.

**A23. Two ways to pick the best (review).** The main attack is picked by
learnt skill and ignores condition and the opening. The weapon to parry
or block with is picked by bonus, condition and opening, and ignores
skill: a fighter with 30 in the sword's parry skill and none in the
stick's parried with the stick. Of two equally good the first found
parries, and natural weapons come first: a free fist parries before a
greatsword held in one hand when the two come to the same total.

**A24. A part that cannot attack still counts as aiming (review).** A
severed hand that still had a target of its own made another arm pay the
multi-targeting handicap. A bug.

**A25. A two-handed weapon's attack is stored under another part than
the one aimed (review).** Aim it with the right hand and the attack comes
back under the left; if the left hand is disabled the key changes. A
server that stores the blow under way per part would lose it, and the
simulator does: one who loses the first hand on a greatsword gives up
the blow under way.

**A26. A body's damage multiplier does not change the bleeding
(review).** A thick hide bleeds like bare skin from the same blow. The
bleed multiplier may be meant for that; the design doc does not say.

**A27. Defaults that surprise (review).** A stored skill config with
only a recharge time never fades, while partly stored combat rules keep
their defaults. An attack with no best distance is best at 0 m and
reaches 0.5 m, out of reach of anyone holding a sword. A weapon that
wants two hands costs nothing in one unless a hand penalty is written or
the body has an effort challenge.

**A28. Scripts are not planned to reach stances, effect types or the
combat rules (review).** The list of configs in the design doc leaves
them out, though the doc says a wizard can set the rules. The function
table also has nothing for fleeing, distance, aiming, protecting, a
second target or adding effects, the event table nothing for distance
or getting away, and the config list no speed setting. The speed roll
that scripts are planned to get for travel has no function named.

**A31. The move penalty knows nothing of standing still (review).** It
is per metre since the last attack. An archer who ran 10 m and then
stood for 4 s pays for all 10 m. The metres are also cleared by the
other hand's attack. They are summed by the caller from the places on
the line: a caller who forgets has no move penalty.

**A32. What the caller of the engine must do is not written in one
place (review).** Not stated anywhere: `Resolve` settles only the
defender; which weapon sets `Footing.Reach` when the opponent holds
several, or flees, or has a missile in front; `Retreating` says
whether the body can retreat and the simulator ignores it. The
simulator also decides things the engine or the design should own: an
archer standing still, who counts as a pursuer, when a fighter has got
away, whom a fighter moves for and for how long one who flees keeps
the pursuer they run from, and when their movement is worked out
again. Old targets that no longer aim at a fleer still
hold them in the fight. More the simulator does and a server must:
work out the defender's kit as a blow lands, take away what fell with a
severed part (the simulator leaves out the condition a worn item loses
when it covers both sides of the cut), keep the action of a landing for the blow begun in the
same instant, give up the blow of a part or weapon that can no longer
attack, and finish the blow under way before the lead changes hands.

**A33. Reach counts against one opponent only (review).** When the
defender's target is someone else, the attacker walks to their distance
and the defender's spear does not slow them.

**A58. A line has no way round (step 42).** Nobody is in an ally's
way. One who backs away from two opponents on the same side gets away
from both at once, and three pursuers catch no better than their best
runner and the extra blows on the way. One with opponents on both sides
can only run at one of them, and nothing stops a fighter from passing
another: a step back is away from the nearest and may go through one
further off. The sides are those the fighters came in from, and are not
kept up as they move. Two fights that start apart in one room stand end
to end, so that one pair is 3 m from the other and the far ones 9 m.

**A34. Hurt feet slow running by skill name (review).** The body lists
`running`. If a wizard names other skills in the speed setting, lame
fighters run at full speed. A stored speed setting with only a pace
also drops the built-in skill, so everyone runs alike.

**A35. Should a side roll train its skill? (review)** The handicaps
of an attack are rolled each time a blow begins, which trains their
skills: multi wielding trains from each blow of the off hand. And a
part that is out of reach still counts as attacking when the handicaps
of the others are worked out, since the kit knows no distance.

**A44. Any use restarts the rest of a skill (review).** How much of a
skill has come back grows with the square of the time since its last
use. So a use of a hundredth, halfway through a rest, leaves less at
the end of the rest than no use would: 0.72 where it would have been
1, from 0.5. A roll for work that took no time does the same. Work
that tires by its seconds makes small uses common.

**A46. A skill named for the effort and for the attack can tire less
(review).** A sword skill with its own recharge time is one use a
blow. Named in the effort too, it tires by the seconds not paid for
already: a second blow in the same instant is free.

**A56. A skill's last use can be in the future (review).** Since step
40 it is the end of the work the skill has paid for. The wizard's
`/skills` table shows it as "last used", scripts that read a skill
see it, and a skill named for effort, with or without a recharge time
of its own,
and for a defence is busy for the defence until then.

**A54. Work is paid for by one time (review).** A skill keeps one time
that it has paid up to, so all time before it counts as paid. Moving is
paid for ahead, for as long as the movement worked out is to last. One
who is set moving anew before that has paid for work they did not do,
and their next work is free for as long. So has one whose blow is
given up for a new target. Warding off is paid for from when the blow
lands, though the work was before it.

**A57. Work is not rest for effort skills only (review).** Only the
effort skills are told how long work took. A running or footwork skill
with a recharge time of its own comes back during the seconds it is
used: with 3 s of recharge, runs of 3 s back to back find it rested
every time, where stamina set alike sinks to nothing. No reason is
written for the difference.

**A55. Warding off a missile is a second of work (review).** A blow
warded off is work for the time the blow took, but an arrow's time is
the shooter's own, for reloading. So it is at most the last second, a
number of its own.

**A49. Two ways to be more work (review).** A load of 1 makes the
effort roll 3 levels harder and tires the skill no faster. A missing
hand adds the time of the blow in uses and makes the roll no harder.
Both are called more work.

**A52. A roll that says nothing of its time is a second of work
(review).** Combat says how long its work took. Every other roll of a
skill is one use, which since step 39 is what a second of work costs:
a script that rolls stamina for an hour's march tires it as a second
of fighting does, also in time that work has paid for ahead. Scripts
cannot say how long their work took: that comes with the server
wiring.

**A53. Many at once tire a fighter no faster than one (review).**
Since step 39 a fighter pays for the seconds they work, not for each
blow they ward off. Three attackers at once kill sooner through their
blows, and a line wears a fighter down by leaving no pause, but
warding off three blows in a second is one second of work. Decided
with step 39; here in case it plays wrong.

**A50. Training does not go by the second (review).** A skill is
trained once in an action, however long the work. A dagger blow of a
second and a half trains stamina as much as a greatsword blow of four
and a half, and a fighter with no time in a struggle trains it for no
work.

## B. Results that look wrong

**B2. Footwork decides a fight between weapons of different length.** A
long spear beats a sword 69% of the time, and 4% when the sword has 5
levels more footwork. A dagger goes from 15% to 49% against a sword with
5 levels more footwork. Three levels are a doubling, so some of this is
right, but no source says how much.

**B14. Sword against dagger is 83%, above the guess of 75% to 80%.** The
test dagger's parry is 3 levels worse than the sword's; at 2 it was near
the guess. The guess is opinion, so this may not matter.

**B16. The invariant on the two spears does not single out the band.**
The long spear also hits harder and is longer. With the same damage it
still does better against a sword, 64% to 53%.

**B17. The short spear is not clearly the better choice beside a shield
(review).** Step 23 asked for that. Short spear and shield against sword
and shield is 48%, above the guess of 40% to 45% for the spear, and
51% with stamina. The guess is opinion, so this
may not matter. With stamina a lone dagger wins 40% against short spear
and shield but 8% against sword and shield.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B19. Plate stops nearly every arrow.** The archer wins 3% against
plate, for a guess of 10% to 15%, which counted on a sidearm.

**B20. Inside reach, a won struggle still moves a share of the whole
gap.** An archer at 1.2 m who wants 15 m and wins the footwork gets
several metres in a step, where one who flees gets a stride
of 2 m. Two rules for breaking contact. Could both want to be just out
of reach, and run from there?

**B37. A flight can go on without end (review).** In "flee: in mail
from a sword" with stamina, about 2% of fights reach the 30 minute
limit. The distance swings: the pursuer catches up to 1.2 m and gets a
few blows in, and the runner breaks away again, as far as 7 to 19 m,
but never the 20 m it takes to be gone. Why is not known. In the table
these fights are the "no result" column less the "escaped" column.

**B40. Tiredness slows running but not striking (review).** The cost
of effort comes off the speed roll of one who moves. For a blow it
comes off the attack roll only, though it is now rolled when the blow
begins, beside its time, and what the handicaps cost lowers both.

**B41. The closing pace is not a pace (review).** It scales how far a
won struggle gets, where the backing pace beside it scales a speed. Two
rules for "moving this way is harder", and a name left from before.

**B42. With several pursuers footwork is still rolled more often than
once a step (review).** Since step 48 one who flees keeps the pursuer
they run from until their movement is next due. Against three swords,
with 5 better footwork, 39% of the footwork rolls still come less than
a step after the fighter's last, where 16% do against one sword. Six
in ten of those are against another opponent than the last roll: when
the time for one pursuer is up the next one can be another. The rest
are between the same two, after one won their way out of reach, as
step 47 has it.

**B39. The footwork holds both for a whole step.** The winner gets to
where they won, the loser gives ground until then, and both then wait
until the 1.5 seconds are up, also when it took a tenth of a second,
unless the winner won their way out of reach. Two things were tried
and not kept. Both move for the step, each at a share of their pace
set by the roll, half each when it is even: footwork then decides
little and speed much, a spear won 41% against a sword where it wins
69%. And looking again the moment the two pass the edge of the reach:
a quicker pursuer is back at the edge a millionth of a second later,
and footwork was rolled up to 20 times in one instant. That version
let 51% get away from a sword where 62% do.

**B35. A pursuer who wins a struggle can move away (review).** One who
flees from 0.3 m wants 2.3, and the spear after them wants 2.5. If the
spear wins the footwork, it takes the distance towards its own 2.5,
which helps the one fleeing.

**B24. A simulated archer has two tactics only.** They stand, or they
stand until the runner is nearer than 15 m and then back away. Others
are not simulated.

**B26. One who has turned to run still parries, dodges and blocks at
full strength.**

**B7. Aiming at what armour leaves bare pays only for a trained aimer.**
Against a mail shirt, where not aiming wins 36%, aiming at the head wins
43% for an aimer 5 better and 34% for one of equal skill. Aiming at head
and legs together loses. In the mass graves of Visby (1361) and Towton
(1461) the wounds are on heads and limbs where the torso was armoured.
Looked at in step 22 and left: it is a trade that takes training.

**B10. Arms and hands are hit in 18% of blows that land.** The table
does not show this number; it is counted from the fight logs. Defence wounds,
mostly on hands and forearms, are found on 38% to 61% of people killed
with blades, in forensic studies from Quebec and Istanbul. The two numbers do not measure the same thing, but ours may
be low. Part of the real number comes from warding off blows with the
arms, which we do not model.

**B38. Two daggers win 44% against a sword at 10 better multi
wielding.** It was 51% until step 44, when the off hand stopped moving
the fighter. Whether 10 levels of using both hands should make up for
the sword's reach is a guess either way.

**B13. A fighter cannot choose their main attack.** It is the one they
can expect the most damage from. With two equal weapons the left hand
leads, because its name sorts first. And should aiming at a second target
cost the leading attack too?

**B43. A natural weapon takes no wear (review).** Since step 49 a
natural weapon is held by the part it is on, for grip and for the
opening after a parry. Wear is still left out: a punch that lands wears
nothing, where a sword that lands is worn, and a natural weapon that
blocks would take no harm. By the same rule the wear would be damage to
the part. The built-in fist has no block and no wear setting, so
nothing shows today.

**B44. Repair by adding health does not work (review).** The design
says repair is a script adding health. A blow to an item is also
written on its one part, and nothing takes that off: a shield mended
after each blow stops taking wear after a few. Adding health to a
person leaves the hurt parts hurt in the same way. Scripts need one
call that mends the body and its parts together, and settles the body
first, or one brought back pays for the time they were dead. To settle
before the script functions are built.

## C. Numbers to look at again

- Stamina's reuse in the simulations, 0.97 for a second of work, was
  set so that fighters tire as fast as before step 39. Small changes
  count: at 0.98 a fighter lasts half as long again.
- The built-in person's multi-wielding and multi-targeting: level 15,
  penalty 8. Set to stay near earlier results, not from any source.
- The wizard's `/skills` table shows a skill's "Base" as what its last
  use left of it. With no reuse set that is 0 after any use, which says
  little (review).
- A reuse below 0 is not refused when a skill is configured, and with
  work that is not a whole number of seconds it stores a skill that is
  not a number (review).
- No simulated fight has a skill with a recharge time, other than for
  effort, named for both moving and fighting, so step 32 is tested by unit tests only (review).
  A nimble sword against a spear would do it.
- The bands: half a metre of reach beyond the best distance for every
  test weapon and the built-in fist, the inner band of each weapon, and
  the edge penalty of 6 levels. Set to meet guesses, not from any
  measurement. The results are sensitive to the inner band of a spear.
- An attack that names no band gets the sword's, so a wizard who makes
  a bow has to write a long reach.
- Stored settings with the old reach and penalties per metre are
  ignored when read. No server has any yet.
- Speed: 5.3 m/s for an even roll, to match a measured sprint.
- The stretch, 100 levels for ten times the speed, was picked to change
  nothing much. Should speed count for more?
- Parry and block recover in two thirds of a pace, because that is what
  they did before the pace changed meaning. No source.
- Healing and the time to take a stance still use the rate rule, between
  two ends. Should they stretch too, so that there is one rule for "how
  fast"?
- The power stretch, 40 levels for ten times the damage, was picked so
  that ten levels of strength are worth about ten of speed. It makes
  blows vary more, and the average blow 7% stronger.
- In an action the first roll that names a skill trains it, against
  what that roll is up against (review). A hard handicap that names
  the weapon skill is rolled before the attack, and then a blow trains
  the weapon skill 30 times less. The move comes first too: a skill
  named for both footwork and a defence or an attack is trained by the
  struggle over the distance and not by the blow. Should the attack
  roll train its skills whatever came first?
- Two defences that share a skill and have different recovery times
  store the tiredness of the first only (review). It matters only with
  a reuse above 0.
- Only the grip lowers power. Handicaps do not; for a worn weapon see
  A17 and for tiredness B40 (review).
- Power makes the blow that gets through stronger, and wears the
  attacker's weapon more. It does not help against armour or wear a
  shield that blocks (review).
- The built-in fist names no power skills.
- Nothing tells a script or the fight text how much power a blow had.
- Movement speed has no top below ten times the pace: 90 levels better
  than the challenge runs at 42 m/s.
- The test bow: every number, and the arrow's penalties above all, were
  set to meet a guess.
- The effort penalty, 10 levels in the simulations, and every load. The
  built-in person has no effort challenge, so nobody tires unless a
  wizard sets one. Should they?
- Load is relative to the body: the same sword is as much work for a
  giant as for a person.
- How well plate protects.
- A worn weapon wears faster, because its blows have less force. Over a
  line of 20 that costs the fighter four points. Accepted as one rule
  with no exception; say if the weapon's condition should be left out.
- Two attacks of one weapon cannot be paced differently.
- A weapon type with no pace lands its blows as they begin, without
  end if the target is in reach, and a step of 0 or less in the combat
  rules has movement worked out without end: no time passes (review,
  seen with a step of 0). A blow with no pace is also no work, even in
  too few hands, and neither is warding it off. A pace below 0 lands a
  blow before it began. A closing pace of 0 lets nobody win their way
  closer and a backing pace of 0 lets nobody back away. A body with a
  healing challenge and no heal time never heals, and with no wound
  duration no wound opens (review, read from the code). Give them a
  default, or refuse them, before the server is wired.
- Damage, critical damage and critical share of weapons were set for
  unarmoured fighters.
- A default outer band of 0 is documented as turning that side off. It
  gives every attack endless reach, so everyone is always pressed and
  nobody outruns anybody: no one got away in 1,000 fights (review).
- Unset numbers a wizard may trip on (review): no handling level makes
  speed and aim easy and spares the weapon; no load is free; an effort challenge whose skill has no recharge time costs
  levels but never tires anyone.

## D. Not simulated

- Mixed teams: a spear and a dagger against one fighter.
- The time it takes to get into a stance.
- A part's use and its skill modifiers are read from stored damage without
  first working out the healing since the last hit.

## E. Tests

- An archer who starts with an arrow on the string pays the effort of
  the draw in the simulator, though the first shot takes no time.
- Nothing tests the simulator's choice of whose weapon presses a
  fighter (review).
- "More attackers help less after three or four" has evidence behind it
  but cannot be tested: nothing limits how many can reach one fighter.
- There is no scenario for a fighter who starts wounded in the body.
- Claims in the results of steps 19 to 21 that no test checks: reuse 0
  makes being outnumbered worse, and losing a hand costs the weapon
  (review).
- No fight-level test yet for protecting, multi targeting, a shield's
  load, or gear lasting a sensible number of fights (review).
- Several scenarios are the same fight under two or three names, and the
  `-protectcost` and `-foot` flags overwrite the built-in body with its own
  values (review).

## F. Outside combat, found by the review

- The skill doc says challenges are only for the environment and not for
  combat. Effort, speed, aim, stance, armour use and healing are all
  challenges.
- The skill doc says rolling a skill over and over does not train it.
  With the default recharge of 0 it does: 100 rolls in one instant raised
  a skill from 10 to 10.83.
- Looking is many uses of a skill, not one action (review). Each hidden
  description is its own check. With a recharge on perception the first
  one checked gets the rested roll and the rest get nothing, and which
  is first is random. One look also trains once for each hidden thing.
  It should be one action, as a blow is.
- Challenge durations do not do what the skill doc says (review). Only
  the random number is held and the level is read anew, so with a
  recharge a thing seen is not seen a second later. An answer holds for
  two to three times the duration set, and the next for what is left
  of a third. Two descriptions of one object with the same skills
  share their random numbers. Nothing but a test can set a duration.
- The server stores body and damage types but no weapon types, so bare
  hands have no attack there, and it copies the built-in types into
  storage once, so later improvements never reach an existing server:
  its person has no dodge and no effort. Both belong to server wiring.
