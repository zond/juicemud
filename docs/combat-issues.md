# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first.

None of them is decided.

The whole rule system was last reviewed on 2026-12-27, before steps 30 to
32 were accepted. What the reviews found and was not fixed at once is
below, marked (review).

## A. How a roll becomes an effect

[Rolls](combat-system.md#rolls) lists the seven ways a roll becomes an
effect. These are the places that do not yet fit, or raise a question.

**A3. Each caller handles a missing challenge itself**, in several places.

Recommendation: one function that gives the quality of a challenge, 0.5
when there is none.

**A7. A handicap rolled for an attack that is out of reach trains its
skill.** Multi wielding trains from a fist that never strikes.

Recommendation: decide whether a side roll should train the skill at all.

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
but not footwork. A parried fist keeps its full parry, where a parried
weapon does not. A fighter who changes target has their next attack timed
afresh, so it can come while they are still open, and then it loses the
levels too. The marks on items are never removed, only overwritten.

**A17. Bad condition lowers attack, parry and block but not speed,
power or aim (review).** Too few hands lowers all six. Decided so, with no reason
written down.

**A18. A weapon type that names no default attack cannot attack
(review).** It still fills the hand, so the fighter cannot punch either.
Recommendation: use the only attack when there is one, or refuse the
config.

**A19. A body without footwork still struggles when it attacks
(review).** The docs say it does not contest the distance. As an attacker
it rolls at level 0.

**A20. Settings nothing uses (review).** The built-in way of backing out
has no speed skills, and no scenario or test sets any. No body type sets
a recovery time for its dodge.

**A21. The main attack is not picked by what a blow can be expected to
do (review).** It adds all the critical damage whatever the critical
share, so a pen knife with 1 damage and 8 critical leads over a sword
with 6, even with a share that never lets it be critical. Pace is left
out, and so are the power skills: a strong fighter may lead with the
wrong attack.

**A22. A hurt hand can move the lead (review).** The main attack leaves
out wear and tiredness so that the lead holds still, but a hurt hand
raises the penalty for too few hands, which is counted. The code comment
says hurt parts are left out.

**A23. Two ways to pick the best (review).** The main attack is picked by
learnt skill and ignores condition and the opening. The weapon to parry
or block with is picked by bonus, condition and opening, and ignores
skill: a fighter with 30 in the sword's parry skill and none in the
stick's parried with the stick.

**A24. A part that cannot attack still counts as aiming (review).** A
severed hand that still had a target of its own made another arm pay the
multi-targeting handicap. A bug.

**A25. A two-handed weapon's attack is stored under another part than
the one aimed (review).** Aim it with the right hand and the attack comes
back under the left; if the left hand is disabled the key changes. A
server that stores attack times per part would lose the timer.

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
other hand's attack, and with two opponents they are counted once per
opponent.

**A32. What the caller of the engine must do is not written in one
place (review).** Not stated anywhere: `Resolve` settles only the
defender; which weapon sets `Footing.Reach` when the opponent holds
several, or flees, or has a missile in front; what happens to a
distance when someone changes weapon or target; `Retreating` says
whether the body can retreat and the simulator ignores it. The
simulator also decides things the engine or the design should own: an
archer standing still, who counts as a pursuer, when a fighter has got
away, and that an off hand aimed at a second target contests the
distance there too. Old targets that no longer aim at a fleer still
hold them in the fight.

**A33. Reach counts against one opponent only (review).** When the
defender's target is someone else, the attacker walks to their distance
and the defender's spear does not slow them.

**A34. Hurt feet slow running by skill name (review).** The body lists
`running`. If a wizard names other skills in the speed setting, lame
fighters run at full speed. A stored speed setting with only a pace
also drops the built-in skill, so everyone runs alike.

**A35. An attack that cannot reach is not free (review).** The two
settle the distance before it, which can roll footwork and effort for
both, and nothing makes a hopeless attack wait: a fist beside a sword
tries every time it comes due.

**A36. A move before a blow spends the stamina the blow needs
(review).** The effort of moving is a use of its own, made at the same
instant as the blow's. With the default reuse of 0 the blow's effort
roll then finds stamina spent and costs the full penalty every time.
The simulator hides it: its stamina has a reuse of 0.95. "Each use
wears stamina down a little" holds only with a high reuse, and nothing
says so. Options: say that effort skills need a high reuse, give the
built-in stamina one, or let the move wear stamina without failing the
next roll.

**A37. A struggle with no time to move still rolls (review).** When two
pressed fighters settle the distance twice in one instant, nobody can
move the second time, but both roll footwork and effort, tire and
train. Rolling nothing when neither has had time would fix it.

**A38. An attack with only critical damage does nothing (review).** A
blow whose written damage adds up to 0 ends before its severity is
worked out, so its critical damage never lands. The main attack is
picked counting critical damage, so such an attack can lead. Refuse the
config, or work out the critical hit anyway.

**A39. Aim that changes nothing is free only for parts that are gone
(review).** Naming every part, or the only part of a one-part body,
also changes nothing, but is rolled and paid for in full.

## B. Results that look wrong

**B2. Footwork decides a fight between weapons of different length.** A
long spear beats a sword 69% of the time, and 6% when the sword has 5
levels more footwork. A dagger goes from 15% to 49% against a sword with
5 levels more footwork. Three levels are a doubling, so some of this is
right, but no source says how much.

**B14. Sword against dagger is 85%, above the guess of 75% to 80%.** The
test dagger's parry is 3 levels worse than the sword's; at 2 it was near
the guess, and with the bands it gives 19%.

**B15. Step 24 misses three of its four guesses by a little.** Long spear
against sword is 69% for a guess of 70% to 75%, sword against dagger 85%
for 75% to 80%, short spear and shield against sword and shield 47% for
40% to 45%. The guesses are opinion, so this may not matter.

**B16. The invariant on the two spears does not single out the band.**
The long spear also hits harder and is longer. With the same damage it
still does better against a sword, 64% to 53%.

**B17. The short spear is not the better choice beside a shield
(review).** Step 23 asked for that. Sword and shield beats short spear
and shield 53% to 47%, and a lone dagger wins 48% against short spear and
shield but 13% against sword and shield.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B19. Plate stops nearly every arrow.** The archer wins 3% against
plate, for a guess of 10% to 15%, which counted on a sidearm.

**B20. Inside reach, a won struggle still moves a share of the whole
gap.** An archer at 1.2 m who wants 15 m and wins the footwork can jump
several metres while the loser stands, where one who flees gets a stride
of 2 m. Two rules for breaking contact. Could both want to be just out
of reach, and run from there?

**B22. Fleeing is hard: 31% get away from an equal swordsman.** It was
70%. The one fleeing must open 20 m on a pursuer who starts a step
behind, so only a clearly better speed roll does it. The 20 m are a
guess, and a shorter distance lets more away.

**B23. Running up to the edge of a weapon's reach is free.** Nothing is
rolled until the next settling, and the time left over when a runner
stops at the edge is lost.

**B24. A simulated archer has two tactics only.** They stand, or they
stand until the runner is nearer than 15 m and then back away. Others
are not simulated.

**B26. One who has turned to run still parries, dodges and blocks at
full strength.**

**B27. A fighter with two opponents moves once for each (review).**
Distances are kept per pair, so the same seconds are run, and paid for
in effort, once per opponent. Effort for moving is also rolled per
settling, not per second or metre.

**B25. In a chase both count as moving for all the time they have had.**
A pursuer who has caught up, and one who backs to a distance they then
hold, are counted as moving after that too. It only matters for attacks
that are worse on the move.

**B21. A fighter who stands still to shoot still rolls the struggle, at
level 0.** It is the same oddity as A19.

**B7. Aiming at what armour leaves bare pays only for a trained aimer.**
Against a mail shirt, where not aiming wins 36%, aiming at the head wins
44% for an aimer 5 better and 35% for one of equal skill. Aiming at head
and legs together loses. In the mass graves of Visby (1361) and Towton
(1461) the wounds are on heads and limbs where the torso was armoured.
Looked at in step 22 and left: it is a trade that takes training.

**B10. Arms and hands are hit in 18% of blows that land.** Defence wounds,
mostly on hands and forearms, are found on 38% to 61% of people killed
with blades, in forensic studies from Quebec and Istanbul. The two numbers do not measure the same thing, but ours may
be low. Part of the real number comes from warding off blows with the
arms, which we do not model.

**B28. Nobody can be held by an archer (review).** Getting away means
20 m, the bow reaches 60, and an archer who stands to shoot does not
follow. Fleeing from a bow at equal skill works 98% of the time from
2 m. From a sword it is 28%. No scenario covers it.

**B30. A defensive stance is free for one who flees (review).** Its
price is on the attack, which they do not make. Getting away rises from
28% to 55%.

**B32. Closing is faster than backing when time is short (review).**
The closing pace scales the won share of the gap, before the limit of
speed and time. The backing pace scales the metres. With 0.1 s to move,
closing covered 0.85 m and backing 0.59 m. It matters only for moves
of a fraction of a second.

**B33. Where a fight starts predates missiles (review).** "The longer
of the two best distances" puts an archer 15 m from someone in the same
room. From there the bow, with no arrow drawn, wins 14% against a
sword.

**B13. A fighter cannot choose their main attack.** It is the one they
can expect the most damage from. With two equal weapons the left hand
leads, because its name sorts first. And should aiming at a second target
cost the leading attack too?

## C. Numbers to look at again

- The built-in person's multi-wielding and multi-targeting: level 15,
  penalty 8. Set to stay near earlier results, not from any source.
- No simulated fight has a skill with a recharge time named for both
  moving and fighting, so step 32 is tested by unit tests only (review).
  A nimble sword against a spear would do it.
- The test dagger's parry, 3 levels worse than the sword's: see B14.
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
- Only the grip lowers power. Tiredness, handicaps, a worn weapon and
  the opening after a parry do not, though boxers hit less hard when
  tired (review).
- Power makes the blow that gets through stronger, and wears the
  attacker's weapon more. It does not help against armour or wear a
  shield that blocks (review).
- The built-in fist names no power skills.
- Nothing tells a script or the fight text how much power a blow had.
- "It is harder to flee when tired" asked for 30 points and now asks for
  20. Since step 26 about 31% of the fresh got away, against 0% of the
  tired, which held with no room. Step 27 made it 29% to 30%.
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
- A weapon type with no pace attacks again at once, and a body with
  retreat skills but no retreat pace steps back at once. Out of reach
  either one hangs the fight: no time passes, so nobody moves (review,
  seen with the retreat). Give them a default, or refuse them, before
  the server is wired.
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

- Nothing tests the simulator's own bookkeeping for steps 25 and 26:
  who is pressed, and the time since a pair last settled their distance.
  Breaking each left every test passing (review).
- "More attackers help less after three or four" has evidence behind it
  but cannot be tested: nothing limits how many can reach one fighter.
- There is no scenario for a fighter who starts wounded in the body.
- Claims in the results of steps 19 to 21 that no test checks: reuse 0
  makes being outnumbered worse, losing a hand costs the weapon, and a
  parried fist opens only the body (review).
- No fight-level test yet for protecting, multi targeting, a shield's
  load, or gear lasting a sensible number of fights (review).
- Several scenarios are the same fight under two or three names, and the
  `-protectcost` and `-foot` flags overwrite the built-in body with its own
  values (review).

## F. Outside combat, found by the review

- The skill doc says challenges are only for the environment and not for
  combat. Effort, speed, aim, stance, armour use and healing are all
  challenges.
- The skill doc says rolling a skill over and over does not train it, and
  a code comment claims a six-minute floor. With the default recharge of 0
  neither holds: 100 rolls in one instant raised a skill from 10 to 10.83.
- The server stores body and damage types but no weapon types, so bare
  hands have no attack there, and it copies the built-in types into
  storage once, so later improvements never reach an existing server.
  Both belong to server wiring.
- `docs/architecture.md` still calls the combat design an early draft.
- A server stores the built-in person on first start, so an existing
  server's person has no dodge and no effort. Part of the same server
  wiring problem.
