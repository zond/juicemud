# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first.

Each issue has a recommendation. None of them is decided.

## A. How a roll becomes an effect

The same idea is done in several ways. See
[Rolls](combat-system.md#rolls) for the rule the design states.

**A1. Skills that are needed but do not make the action better.** Three
rules do this, each differently.

| Rule | An even roll costs | The worst roll costs |
|---|---|---|
| Armour use | Nothing | The written penalty |
| Multi wielding, multi targeting | Half the written penalty | The written penalty |
| Effort | Nothing | No limit: the levels the roll was lost by |

The design text says a fourth thing: an even roll costs the penalty as
written, the worst costs double.

Recommendation: one rule, the armour one. No cost at an even roll or
better, rising to a written penalty at the worst. Effort would need a
written penalty per weapon. Both changes need new simulation runs.

**A2. A missing challenge means different things.** The design says a
challenge that is not written counts as an even roll. Armour without a use
challenge counts as a perfect roll, so it deflects its whole share and
hardly wears.

Recommendation: an even roll everywhere.

**A3. Each caller handles a missing challenge itself**, in six places.

Recommendation: one function that gives the quality of a challenge, 0.5
when there is none. It removes A2 as well.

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

Recommendation: decide after A1, which may change how side rolls train.

## B. Results that look wrong

**B1. The spear does better against the sword than against the dagger**
(88% and 79%). A longer reach difference should give a larger edge. Not
explained yet.

**B2. Spear against sword, both in mail, is 98%.** Too one-sided.

**B3. Aiming at legs pays only for a trained aimer**, and only by a few
points. An untrained one loses to the aim cost.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B5. Fleeing from several got easier** when closing was slowed: 40% get
away from two swords, up from 30%.

**B6. A dagger beats a sword 60% of the time when both wear mail.** An
earlier item, still open.

## C. Numbers to look at again

- The multi-wield penalty of the built-in person, 8 levels, is steep.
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

- The orderings in `bin/combatsim/invariants_test.go` are my own list. They
  are to be replaced by ones with a stated source, after research into what
  is known about real fights.
- There is no scenario for a fighter who starts wounded in the body.
