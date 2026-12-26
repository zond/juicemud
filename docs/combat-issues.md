# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first.

Each issue has a recommendation. None of them is decided.

## A. How a roll becomes an effect

[Rolls](combat-system.md#rolls) lists the six ways a roll becomes an
effect. These are the places that do not yet fit, or raise a question.

**A3. Each caller handles a missing challenge itself**, in several places.

Recommendation: one function that gives the quality of a challenge, 0.5
when there is none.

**A4. Two kinds of modifier, not stated as a principle.** A skill modifier
(a hurt foot, a temporary effect) changes one skill, and counts for less
when that skill is rolled together with others. A roll modifier (distance,
hand penalty, gear condition, stance) counts in full. A hurt leg uses the
first kind and a hurt hand the second.

Recommendation: write the split down as "the fighter's state changes
skills, the situation changes the roll", and decide whether a hurt hand
belongs with the hurt leg.

**A5. Defending costs more stamina than attacking.** The attacker rolls
effort once per attack. The defender rolls it once per defence the blow
reaches, up to three times.

Recommendation: decide whether that is meant. It may be right: defending
against a blow is more work than giving one.

**A6. Two ways to say "how soon again".** An attack rolls its speed for
the time to the next one. A defence has a recovery time on its skills.

Recommendation: keep both unless one can do the other's job. Removing the
recovery time was tried: the dagger against the sword fell from 40% to 22%.

**A7. The wear roll trains the weapon skill a second time per blow.**

Recommendation: decide whether a side roll should train the skill at all.

## B. Results that look wrong

**B1. The spear does better against the sword than against the dagger**
(88% and 79%). A longer reach difference should give a larger edge: that
is common sense and what fencers say, not something measured. Possible
cause, not tested: the dagger's parry recovers four times as fast as the
sword's, at the same level, and a real dagger parries a spear badly.

**B2. Spear against sword, both in mail, is 98%.** Too one-sided.

**B3. Aiming at legs pays only for a trained aimer**, and only by a few
points. An untrained one loses to the aim cost.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B5. Fleeing from several got easier** when closing was slowed: 40% get
away from two swords, up from 30%.

**B6. A dagger beats a sword 60% of the time when both wear mail.** An
earlier item, still open. Mail does stop cuts better than thrusts, so the
direction is right. The size is the question.

**B7. Aiming at what armour leaves bare does not pay.** Against a mail
shirt a swordsman wins less when aiming at head and legs than when not
aiming; the numbers are under step 13 of
[what the simulations showed](combat-system.md#what-the-simulations-showed).
In the mass graves of Visby (1361) and Towton (1461) the wounds are on
heads and limbs where the torso was armoured, so it should pay.

**B8. The spear costs nothing in one hand.** The accounts of spear against
sword describe a spear in two hands. Ours is as good in one, which favours
spear and shield most.

**B9. It is easier to flee from a spear (93%) than from a dagger (77%).**
Probably because the fight starts further apart. It looks backwards for a
weapon with reach. No evidence was found either way.

**B10. Arms and hands are hit in 18% of blows that land.** Defence wounds,
mostly on hands and forearms, are found on 38% to 61% of people killed
with blades, in forensic studies from Quebec and Istanbul. The two numbers do not measure the same thing, but ours may
be low. Part of the real number comes from warding off blows with the
arms, which we do not model.

## C. Numbers to look at again

- The built-in person's multi-wielding and multi-targeting: level 15,
  penalty 8. Set to stay near earlier results, not from any source.
- The effort penalty, 10 levels in the simulations. No weapon type has one
  built in.
- How well plate protects.
- The default recovery time of a defence.
- Damage, critical damage and critical share of weapons were set for
  unarmoured fighters.

## D. Not simulated

- Mixed teams: a spear and a dagger against one fighter.
- The time it takes to get into a stance.
- A part's use and its skill modifiers are read from stored damage without
  first working out the healing since the last hit.

## E. Tests

- B1 and B7 are orderings that fail today: B1 rests on common sense, B7
  on grave finds. They become tests when they are fixed.
- "More attackers help less after three or four" has evidence behind it
  but cannot be tested: nothing limits how many can reach one fighter.
- There is no scenario for a fighter who starts wounded in the body.
