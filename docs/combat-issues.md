# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first.

None of them is decided.

The whole rule system was last reviewed on 2026-12-26, before steps 14 to
18 were accepted. What it found and was not fixed at once is below, marked
(review).

## A. How a roll becomes an effect

[Rolls](combat-system.md#rolls) lists the six ways a roll becomes an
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

**A17. Bad condition lowers attack, parry and block but not speed or
aim (review).** Too few hands lowers all five. Decided so, with no reason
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

## B. Results that look wrong

**B2. Spear against sword, both in mail, is 93%.** Too one-sided.

**B3. Aiming at legs pays only for a trained aimer**, and only by a few
points. An untrained one loses to the aim cost.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B5. Fleeing from several keeps getting easier.** 52% get away from two
swords, where it was 30% before closing was slowed and 40% before reach.
Pursuers out of reach strike no blows.

**B7. Aiming at what armour leaves bare does not pay.** Against a mail
shirt a swordsman wins less when aiming at head and legs than when not
aiming; the numbers are under step 13 of
[what the simulations showed](combat-system.md#what-the-simulations-showed).
In the mass graves of Visby (1361) and Towton (1461) the wounds are on
heads and limbs where the torso was armoured, so it should pay.

**B8. The spear costs nothing in one hand.** The accounts of spear against
sword describe a spear in two hands. Ours is as good in one, which favours
spear and shield most.
Decided: the test gear gets two spears, a short one for one hand and a
long one that wants two, instead of one spear that is both. Not built.

**B9. It is easier to flee from a spear (93%) than from a dagger (79%).**
Probably because the fight starts further apart. It looks backwards for a
weapon with reach. No evidence was found either way.

**B10. Arms and hands are hit in 18% of blows that land.** Defence wounds,
mostly on hands and forearms, are found on 38% to 61% of people killed
with blades, in forensic studies from Quebec and Istanbul. The two numbers do not measure the same thing, but ours may
be low. Part of the real number comes from warding off blows with the
arms, which we do not model.

**B11. Both fists beat one fist 79% of the time.** The second fist pays
the multi-wielding cost, but against one fist to parry with that is not
enough.

**B12. A second weapon that reaches still adds its attacks in full.** Each
part has its own timer, as if it were a second fighter, slowed only by
the multi-wielding cost. One body has one rhythm: a second weapon should
add some attacks, not twice as many. The results this produces are
accepted as reasonable for now: with a dagger that parries worse than a
sword, two daggers win 39% against a sword and one wins 14%. A dagger
fighter's free fist is still worth 15 points: 27% with it.

**B13. How the main attack is chosen.** It is the one whose perfect blow
does the most damage. A fighter cannot choose to lead with another. With
two equal weapons the left hand leads, because its name sorts first. And
should aiming at a second target cost the leading attack too?

## C. Numbers to look at again

- The built-in person's multi-wielding and multi-targeting: level 15,
  penalty 8. Set to stay near earlier results, not from any source.
- The test dagger's parry, 3 levels worse than the sword's. One dagger
  then wins 12% against a sword, where the old dagger's 28% matched the
  one guess found, about 30%. At 2 levels it wins 16%.
- Reach: half a metre beyond the best distance for the test weapons and
  the built-in fist. No source.
- The effort penalty, 10 levels in the simulations, and every load. The
  built-in person has no effort challenge, so nobody tires unless a
  wizard sets one. Should they?
- Load is relative to the body: the same sword is as much work for a
  giant as for a person.
- How well plate protects.
- A worn weapon wears faster, because its blows have less force. Over a
  line of 20 that costs the fighter four points. Accepted as one rule
  with no exception; say if the weapon's condition should be left out.
- The pace rule, one to two paces between attacks. Two attacks of one
  weapon cannot be paced differently.
- A weapon type with no pace attacks again at once. Give it a default,
  or refuse it, before the server is wired.
- Damage, critical damage and critical share of weapons were set for
  unarmoured fighters.
- Unset numbers a wizard may trip on (review): no handling level makes
  speed and aim easy and spares the weapon; no reach is unlimited; no load
  is free; an effort challenge whose skill has no recharge time costs
  levels but never tires anyone.

## D. Not simulated

- Mixed teams: a spear and a dagger against one fighter.
- The time it takes to get into a stance.
- A part's use and its skill modifiers are read from stored damage without
  first working out the healing since the last hit.

## E. Tests

- B7 is an ordering that fails today. It rests on grave finds, and
  becomes a test when it is fixed.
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
