# Skill and Challenge System

## Overview

The skill system models character competence in a way that creates meaningful gameplay while preventing exploitation. Skills improve through use, decay without practice, and require time to recover between uses.

## Design goals

- **A skill is any uncertain outcome, not only something learned.** The
  skill system is the engine's one way to describe an outcome that depends
  on chance and on how good someone or something is. Sword fighting is a
  skill, and so are healing speed, toughness and noticing things. Training,
  forgetting and tiring are features a skill may use, set per skill.
- **Skills are the only measure of ability.** There are no separate stats.
  Every system that needs to know how well something goes asks the skill
  system. Combat is one such system; see
  [combat-system.md](combat-system.md).
- **You get better by doing.** Skills grow through use, fade without
  practice, and tire when used again too soon.
- **All results are on one scale.** A roll can be compared with any other
  roll, so one attack can be tested against several defences.
- **Levels have no upper limit.** A system that turns a skill result into an
  effect, such as a speed or a bonus, must map it to a bounded range itself.
- **Nothing runs on a timer.** Forgetting and recharge are worked out when a
  skill is used, from the time since it was last used.
- **It can be simulated.** Every skill function takes the current time and
  the source of randomness from its caller, so a test or a tool can run
  thousands of checks with a fake clock and see how the results spread.

[Design Rationale](#design-rationale) explains the choices behind the
formulas.

## Core Concepts

### Game Time Context

All skill operations use `structs.Context` which provides game time that pauses when the server is down:

```go
type Context interface {
    context.Context
    Now() time.Time           // Game time (may differ from wall clock)
    ServerConfig() *ServerConfig
}
```

Game time pauses when server is down, so skills don't decay/recharge during maintenance. The queue persists "current game time" periodically (to `<storage>/gametime`) for recovery on restart.

### Skills

A skill represents a character's ability in a specific area. Each skill has:

- **Practical**: Current usable level (float32). This is what you can actually do right now.
- **Theoretical**: Maximum level achieved (float32). Your "muscle memory" ceiling - what you've proven capable of.
- **LastUsedAt**: Timestamp of last use, or the end of the [work](#actions) it has paid for if that is later. Used for recharge and forgetting calculations.
- **LastBase**: The share of the skill that was left right after its last use: the recharge coefficient that use found, times `Reuse` for each use it was worth. Enables cumulative fatigue tracking across rapid uses.

### Challenges

A challenge is a skill check against a fixed difficulty level (not another character's skills):

- **Skills**: Map of skill names to check (`map[string]bool`). Effective = mean of all skills.
- **Level**: Difficulty (float32). Higher = harder.
- **Message**: Failure message shown to the user if the check fails.

**Important**: A challenge is for a check against a fixed level: noticing a hidden door, picking a lock, and in combat rolls such as effort, speed, aim and healing. For skill vs skill contests (an attack against a parry, footwork against footwork), use `EffectiveSkills` + `Roll` directly and compare rolls.

## Two Fundamental Methods

### `EffectiveSkills(ctx Context, skills map[string]bool) float64`

Computes the mean effective level for a set of skills. **Must be called immediately before Roll** since this method persists forgetting decay to Practical.

For each skill:
1. **Forget**: Apply forgetting formula and **persist the lowered value to Practical**
2. **Recharge**: Fold recharge penalty into effective: `effective = Practical + 10 * log10(rechargeCoeff)`
3. **Modifiers**: Add the skill's [modifiers](#skill-modifiers)

Returns the arithmetic mean of all effective values (equivalent to geometric mean in power-space, ensuring skills 10+30 ≡ skills 20+20).

### `Roll(ctx Context, skills map[string]bool, target string, precomputedEffective, opposingEffective float64, rng *rnd.Rand) float64`

Generates a uniform roll and handles side effects. Returns a value for comparison against other rolls.

1. **RNG**: Use provided RNG or seed deterministically on user, target, time, and comma-sorted skill names
2. **Result**: Generate from `Uniform(0, 10^(precomputedEffective / 10))`, floored to `MinValue` (1e-9)
3. **Learn**: Apply recovery, and if `object.Learning` is enabled also growth (see Learning section)
4. **Update state**: Set `LastBase = rechargeCoeff * Reuse`, or `Reuse` to the power of the uses when [work](#actions) is said, and `LastUsedAt = now`, or the end of the [work](#actions) the skill has paid for if that is later

**Important**: `EffectiveSkills` and `Roll` must be called in tight sequence because:
- `EffectiveSkills` persists forgetting to Practical
- `Roll` updates `LastUsedAt` which affects future forgetting/recharge calculations

Both write to the object, so the caller must hold its lock. `Challenge.Check` and `CheckWithDetails` take the lock themselves for the roll, and the object is saved when they let go: call them only for an object you do not hold, or they never return.

## Actions

Something done in one go can take several rolls. A blow in a fight rolls
for its force, for its damage and for the time the next one takes, and
the same skill may be named in all three. Rolled one after the other,
the first roll would use the skill, and with a recharge time the second
would find it spent.

`Act(ctx)` returns an `*Action`, which is a context for one action.
Every roll made with it belongs to the action, and in it the rolls
that name a skill share one use of it:

- Every roll sees the skill as rested as it was when the action began.
- Forgetting is applied once.
- The first roll that names the skill updates `LastUsedAt` and
  `LastBase` and applies learning, against what that roll is up
  against. Later rolls in the action leave the skill alone. Saying
  which time the work covers, see below, changes both.
- Rolls in an action must be given an rng. Without one, two rolls of
  the same skills against the same target are seeded alike.

An action can say how long the work it is rolled for lasts, from now.
A skill then tires as by
one use for each second of the stretch that it has not paid for
already: three seconds leave `Reuse` three times over, half a second
its square root. Work can also be said to be overwork: that share of
the whole stretch is added on top. It trains the skill once.

- The skill's `LastUsedAt` becomes the end of the work it has paid for,
  which can be after now. Until then it does not recharge, and more
  work in that time is paid for already.
- It is said apart from the rolls, before or after them, so that it can
  wait for how the work turns out.
- Work is said when it begins, never afterwards. A skill remembers only
  the end of what it has paid for, so work said afterwards would be
  written off by any work said while it went on.
- Several pieces of work in one action each pay for what the ones
  before left unpaid. The overwork of each is added.
- A stretch of no time takes nothing of the skill, though a roll still
  counts as a use of it.
- An action in which nothing is said for a skill is one use of it.
- A skill without a recharge time of its own is used once whatever is
  said, but its `LastUsedAt` moves like any other's. Without a reuse,
  any work that takes time spends the skill.

Combat says it for [effort](combat-system.md#effort); scripts cannot
say it yet.

Calling `Act` on a context that is already an action returns the same
action. An action is for one thing done in one go, at one instant, and its
context must not be shared between goroutines. Combat makes each blow
that lands one action, see [combat-system.md](combat-system.md#timing).
The engine's calls for beginning a blow, working out a blow that lands
and working out movement take the `*Action` itself.

## The Check Computation

### Step 1: Compute Effective Skill Level

The effective skill level accounts for both forgetting AND fatigue:

**Forgetting (decay when unused):**

If the skill has a `Forget` duration configured:

```
nanosSinceLastUse = max(0, now - skill.LastUsedAt)
forgetFraction = nanosSinceLastUse / skillConfig.Forget
forgetCoeff = min(1, 1 + (-1 / (1 + e^(8 - 8*forgetFraction))) + (1 / e^8))

permanentSkill = 0.5 * skill.Theoretical
forgettableSkill = max(0, skill.Practical - permanentSkill)
forgottenPractical = forgettableSkill * forgetCoeff + min(skill.Practical, permanentSkill)
```

**Formula analysis - forgetCoeff:**
- **Range**: Approximately [0, 1]
- **Shape**: Sigmoid (S-curve) centered at `forgetFraction = 1` (when elapsed time equals Forget duration)
- **At forgetFraction = 0** (just used): `forgetCoeff ≈ 1` (no decay)
- **At forgetFraction = 1** (one Forget period elapsed): `forgetCoeff ≈ 0.5`
- **At forgetFraction >> 1** (long unused): `forgetCoeff → 0`
- **Why sigmoid?** Forgetting isn't linear - you retain skills well initially, then decay accelerates, then plateaus as only "muscle memory" remains.

**Formula analysis - forgottenPractical:**
- **Range**: [`0.5 * skill.Theoretical`, `skill.Practical`]. A skill set below half its Theoretical stays where it is.
- **Why this range?** You never forget everything - half your peak knowledge is permanently retained as "muscle memory."

**Forgetting persists to Practical**: When `EffectiveSkills` is called, the decayed value is written back to `skill.Practical`. This ensures decay is remembered until recovered via learning.

If no `Forget` is configured, `forgottenPractical = skill.Practical`.

### Step 2: Compute Recharge Coefficient

Skills need recovery time between uses. The recharge coefficient penalizes rapid reuse:

A single use may bring its own recovery time, for what the skill is used
with: a parry with a heavy sword recovers slower than one with a dagger. The
longer of that time and the skill's configured `Recharge` is used. Only
combat defences do this so far, see
[combat-system.md](combat-system.md#phases).

If there is a recharge time:

```
nanosSinceLastUse = max(0, now - skill.LastUsedAt)
rechargeFraction = nanosSinceLastUse / max(skillConfig.Recharge, recovery of this use)
baseRecharge = min(1, rechargeFraction^2)

rechargeCoeff = skill.LastBase + (1 - skill.LastBase) * baseRecharge
```

Learning uses this same coefficient, with the same recovery time.

`LastBase` is what the last use left of the skill, so the skill comes
back from there to all of it.

**Formula analysis - baseRecharge (square curve):**
- **Range**: [0, 1]
- **Shape**: Quadratic curve that rises slowly then accelerates
- **At rechargeFraction = 0** (just used): `baseRecharge = 0` (completely exhausted)
- **At rechargeFraction = 0.5** (half recharged): `baseRecharge = 0.25`
- **At rechargeFraction = 0.75** (3/4 recharged): `baseRecharge ≈ 0.56`
- **At rechargeFraction = 1** (fully recharged): `baseRecharge = 1`
- **Why square curve?** Encourages waiting for fuller recovery. Using a skill at 50% recharge gives only 25% effectiveness.

**Formula analysis - LastBase:**
- **Range**: [0, `skillConfig.Reuse`] after one use, where Reuse is typically 0-1
- **Purpose**: Prevents "timer reset" exploits from brief rests between uses.
- **Example**: With `Reuse = 0.5` and `Recharge = 1min`:
  - First swing: `rechargeCoeff = 1.0`, `LastBase = 0.5`
  - Wait 30s, swing again: `baseRecharge = 0.25`, so `rechargeCoeff ≈ 0.625` and `LastBase ≈ 0.3125`
  - Wait 30s, swing again: `rechargeCoeff ≈ 0.48`
  - Each brief rest doesn't reset the timer - fatigue accumulates

If no `Recharge` is configured, `rechargeCoeff = 1.0`.

**Folding into effective:**
```
const MinValue = 1e-9  // Floor to prevent -Inf and division by zero

rechargeCoeff = max(rechargeCoeff, MinValue)
effectiveSkill = forgottenPractical + 10 * log10(rechargeCoeff)
```
- rechargeCoeff = 1.0: no penalty
- rechargeCoeff = 0.5: effective skill reduced by ~3
- rechargeCoeff = 0.1: effective skill reduced by 10
- rechargeCoeff = MinValue: effective skill reduced by 90

### Step 3: Roll Generation

For static challenges (fixed difficulty), the `Challenge.Check` method:
```go
func (c *Challenge) Check(ctx Context, challenger *Object, targetID string, rng *rnd.Rand) float64
```

```
effectiveMean = challenger.EffectiveSkills(ctx, c.Skills)
yourRoll = max(MinValue, rng.Float64() * 10^(effectiveMean / 10))
challengeRoll = max(MinValue, rng.Float64() * 10^(c.Level / 10))
score = 10 * log10(yourRoll / challengeRoll)
```

If the challenge has no skills (`!c.HasChallenge()`), returns 1 (automatic success).

### Step 4: Generate Deterministic Random Value

The RNG is seeded deterministically based on:
- `user`: Who is attempting (object ID)
- Sorted skill names: Comma-separated list via `SkillsKey()` (e.g., "agility,stealth")
- `target`: Against what/whom (object ID)
- Time step: Based on challenge duration (see Duration section)

**Why deterministic?** Some skill checks logically remain valid for a period of time. If you're hiding in a room and someone looks around, the hide check shouldn't be re-rolled every time they type "look".

### Step 5: Compute Score

```
score = 10 * log10(yourRoll / theirRoll)
```

**Score interpretation** (same scale as skill levels):
- **+10 = you rolled 10× better** (dominated)
- **-10 = they rolled 10× better** (you were dominated)
- **0 = evenly matched**

Success if `score > 0`.

### Step 6: Update Skill State

After the check (handled by `Roll`):

```go
skill.LastBase = rechargeCoeff * Reuse // What this use left of the skill; Reuse^uses when work is said
skill.LastUsedAt = now              // Or the end of work paid for ahead, see Actions
```

If learning is enabled, recovery and growth are also applied (see Learning section).

## Skill modifiers

A skill modifier is a number of levels, plus or minus, for one named skill.
It is added to the skill's effective level every time that level is read,
so every roll and every challenge sees it. It changes what the roll is made
at, not the stored skill: training and forgetting go on as if it were not
there. The pick of a fighter's main attack does not see it either, see
the [combat system](combat-system.md#distance).

Modifiers come from three places, and they add up:

- **Hurt body parts.** A part in a body type can name skills and levels
  (`Impairs`). The levels apply in full while the part is disabled,
  severed, or attached below a part that is, and in part while it is
  wounded: see [holding](combat-system.md#holding) for how much use a hurt
  part gives. Nothing is stored for this; it follows from the state of the
  body. On the root part it does nothing.
- **Hurt legs.** The server lists the skills that need moving about, and
  each loses levels by how much use the parts that carry the body have
  lost, see [hurt legs](combat-system.md#hurt-legs).
- **Temporary effects.** An object stores effects in a map, keyed by an ID
  the caller picks. Each names an *effect type* from the server config and
  the game time it runs out; 0 is never. It also has a strength from 0
  to 1, and more is read as 1, and it can name one object that it
  spares, see [holds](combat-system.md#holds). The effect type lists skills and
  levels, and the effect changes each skill by its levels times its
  strength, so one of a type stored with a strength of 0 does
  nothing. Effects of one type do not add up: the
  strongest that has not run out counts. Effects of different types
  do. An effect type can also slow, and make attacks and defences worse
  without naming their skills, see
  [holds](combat-system.md#holds), which is how an attack puts an
  effect on somebody. An effect that has run out is ignored, and removed
  the next time the object's skills are read or a hold is put on it. An effect whose type is
  neither in the config nor built in does nothing. The ID `opened` is
  taken, and so are IDs that start with `opened/`: the engine uses
  them, without a type, to mark a fighter whose blow was
  [parried](combat-system.md#phases). IDs that start with the name of
  an effect type and a slash are taken too: a hold is stored under its
  effect type, the ID of the holder and the ID of the item or the name
  of the body part that holds, with slashes between. IDs that start
  with `holding/` are taken for what holding does to the holder. Scripts cannot add or remove effects yet; that is planned.

## Skill vs Skill Comparison

For combat and opposed checks, **do NOT use Challenge**. Instead use `EffectiveSkills` + `Roll` directly:

```
yourRoll = max(MinValue, Uniform(0, 10^(yourEffective / 10)))
theirRoll = max(MinValue, Uniform(0, 10^(theirEffective / 10)))
score = 10 * log10(yourRoll / theirRoll)
```

**Score meaning:**
- **+10 = you rolled 10× better** (dominated)
- **-10 = they rolled 10× better** (you were dominated)
- **0 = evenly matched**

### One roll against several

A roll is a plain number, so one roll can be set against several others.
Combat does this: one attack roll is worn down by the defender's parry,
dodge and block rolls in turn. See
[An attack](combat-system.md#an-attack).

`EffectiveSkills` applies forgetting every time it is called, and `Roll`
resets the clock. So each call to `EffectiveSkills` must be followed by a
`Roll` of the same skills. Do not work out a level for a roll that may not
happen.

## Multi-Skill Challenges

A challenge can require multiple skills. The effective level is the **arithmetic mean** of all skills:

```go
effectiveMean = sum(effective_i) / count
```

This is equivalent to geometric mean in power-space, ensuring skills 10+30 ≡ skills 20+20.

**Example: Noticing a hidden door (static challenge)**
- Challenge skills: {perception, investigation}
- Challenge level: 15 (fixed difficulty)
- Your effective mean: (perception 18 + investigation 12) / 2 = 15
- Evenly matched → ~50% success

## Challenge Methods

### `HasChallenge() bool`

Returns true if the challenge has any skills defined. Used to detect "no challenge" cases.

### `Check(ctx Context, challenger *Object, targetID string, rng *rnd.Rand) float64`

Tests the challenger's skills against the challenge difficulty. Returns score (positive = success).

If `rng` is nil, generates one internally. If provided, uses it.

### `CheckWithDetails(ctx Context, challenger *Object, targetID string) (float64, string)`

Like `Check` but also returns the name of a "blamed" skill on failure. Blame is probabilistic, weighted by inverse effective level (weaker skills are blamed more often).

Used by `renderExitFailed` callbacks to provide informative failure messages like "Your weak sorcery prevents you from passing!"

### `Merge(other Challenge) Challenge`

Combines two challenges by:
- Unioning their Skills maps
- Adding their Levels (stacked challenges are harder)
- Keeping first non-empty Message

Used when exit challenges or description challenges stack.

## Duration (Deterministic Windows)

Some checks should be consistent within a time window. If you're examining a lock, checking it twice in the same second shouldn't give different answers.

Challenge durations are stored in `ServerConfig.challengeDurations` keyed by `SkillsKey()` (comma-sorted skill names). When a duration is configured:

```
step = (now.UnixNano() + offset) / duration.Nanoseconds() / 3
```

The offset is randomized per-check to prevent predictable boundaries. The division by 3 creates overlapping windows.

**What this provides:**
- Logical consistency: A hidden character stays hidden (or detected) for a reasonable duration
- No "look" spam exploits: Typing "look" repeatedly doesn't re-roll detection checks
- Immersion: The world behaves consistently rather than flickering between states

**Default**: If no duration is configured, each check generates a fresh random seed.

## Skill Improvement (Learning)

Learning is split into two parts with different requirements:

### Recovery (Practical catching up to Theoretical)

```go
gap = Theoretical - Practical
if gap > 0 {
    recoveryGain = 0.05 * rechargeCoeff * gap
}
skill.Practical += recoveryGain
```

- **Always applies** when Practical < Theoretical (even if `object.Learning` is false)
- **5% of gap** per fully-recharged use
- **Doesn't depend on challenge difficulty** - you recover muscle memory regardless
- **Scales with recharge** - spamming doesn't help recovery
- **Compensates for forgetting** - NPCs with Learning disabled won't permanently decay

### Growth (Theoretical increases)

Only applies when `object.Learning` is enabled:

```go
upToSpeedCoeff = 1 / (1 + gap)           // Must be at your peak to grow
challengeCoeff = 1 / (1 + challengeGap)   // Must face appropriate difficulty
skillCoeff = 0.0355 * 0.9^Theoretical     // Diminishing returns at high levels

growthGain = rechargeCoeff * skillCoeff * upToSpeedCoeff * challengeCoeff
skill.Practical += growthGain
skill.Theoretical += growthGain
```

**Formula analysis - upToSpeedCoeff:**
- **Range**: (0, 1]
- **At gap = 0** (Practical = Theoretical): `upToSpeedCoeff = 1` (full learning)
- **At gap = 1**: `upToSpeedCoeff = 0.5`
- **At gap = 9**: `upToSpeedCoeff = 0.1`
- **Why?** You must be "warmed up" to your full capability to truly grow. Rusty skills need recovery first.

**Formula analysis - challengeCoeff:**
- **Range**: (0, 1]
- **At Theoretical = opposingEffective**: `challengeCoeff = 1` (optimal learning)
- **At |difference| = 1**: `challengeCoeff = 0.5`
- **At |difference| = 9**: `challengeCoeff = 0.1`
- **Why?** You learn best from appropriate challenges. Too easy or too hard doesn't teach.

**Formula analysis - skillCoeff:**
- **Range**: Decreasing exponential
- **At Theoretical = 0**: `skillCoeff ≈ 0.0355`
- **At Theoretical = 10**: `skillCoeff ≈ 0.0124`
- **At Theoretical = 20**: `skillCoeff ≈ 0.0043`
- **Why?** Diminishing returns - the better you are, the harder it is to improve.

**Combined effect:**
- Can't grind easy challenges (low `challengeCoeff`)
- Can't spam attempts (low `rechargeCoeff`)
- Diminishing returns at high levels (low `skillCoeff`)
- Must recover before growing (low `upToSpeedCoeff` when rusty)

## Configuration

### SkillConfig (per-skill)

```go
type SkillConfig struct {
    Recharge SkillDuration  // Time to fully recover between uses (0 = no cooldown)
    Reuse    float64        // Effectiveness retained on immediate reuse (0-1)
    Forget   SkillDuration  // Time to lose half of what can be forgotten, see Forgetting (0 = no decay)
}
```

Accessed via `ServerConfig.GetSkillConfig(skillName)`. Unconfigured skills get defaults:
- Recharge: 0 (no cooldown)
- Forget: 2 months (skills decay without practice)
- Reuse: 0 (no carryover of depleted state)

### ChallengeDuration (per-skill-combination)

Stored in `ServerConfig.challengeDurations` keyed by `SkillsKey()`:

```go
// Get duration for a skill combination (returns 0 if not configured)
duration := cfg.GetChallengeDuration(skillsKey)

// Set duration for a skill combination
cfg.SetChallengeDuration(SkillsKey(map[string]bool{"perception": true, "stealth": true}), Duration(time.Minute))
```

When a duration is configured, checks using that skill combination produce deterministic results within overlapping time windows (see Duration section). When 0, each check generates a fresh random seed.

## Application: Descriptions and Detection

Objects have multiple descriptions with associated challenges. When viewing an object:

1. Each description has `Challenge` requirements (static environmental checks)
2. Viewer's effective skills are computed and rolled against the challenge
3. If score > 0, that description is visible
4. All matching descriptions are included (not just first)

This enables:
- Hidden objects (require Perception checks to notice)
- Disguises (require Insight to see through)
- Graduated detail (basic description vs. expert analysis)
- Multi-skill requirements (noticing something requires both Perception AND Knowledge)

## Edge Cases

**Empty skills map**: `EffectiveSkills` returns 0 (mean of empty set). `Challenge.Check` with no skills (`!HasChallenge()`) returns 1 (automatic success).

**Never-used skill** (`LastUsedAt = 0`): No forgetting or recharge penalties apply. Skill starts fresh.

**`Theoretical < Practical`**: Can happen briefly during learning, or when a wizard sets the levels so. The gap then counts as 0: no recovery, and growth as for a skill that is fully up to speed.

**Skill level 0**: Produces rolls in `Uniform(0, 10^0) = Uniform(0, 1)`. Still functional, just very weak.

**Very high levels**: A roll is made at level `MaxLevel` (2900) at most, whatever the formulas here say. Above about 3080 `10^(level/10)` overflows, and two such rolls against each other would give no number; from 2990 the highest roll over `MinValue` overflows too.

**Negative effective** (due to extreme recharge penalty or a [modifier](#skill-modifiers)): Possible if `rechargeCoeff` is very low or a modifier takes off more levels than the skill has. For example, `Practical = 10` and `rechargeCoeff = 0.001` gives `effective = 10 + 10*log10(0.001) = 10 - 30 = -20`. This produces rolls in `Uniform(0, 10^(-2)) = Uniform(0, 0.01)`. Very weak but still functional due to `MinValue` floor.

## Design Rationale

1. **Logical consistency**: Deterministic RNG within time windows means skill checks (like hiding or perception) remain valid for a duration rather than flickering with each command.

2. **Meaningful choices**: Recharge times make skill use a resource to manage, not spam.

3. **Natural learning curve**: Diminishing returns and appropriate-challenge bonuses encourage organic progression.

4. **Forgetting persists**: Decay is remembered until recovered via learning, not instantly restored on next use.

5. **Recovery before growth**: Must be "warmed up" to peak capability before you can improve further.

6. **Balanced multi-skill handling**: Using mean (not sum) ensures a 3-skill check doesn't require abnormally high total skill.

7. **Flexible comparisons**: One roll can be compared against multiple opponents (one attack roll vs parry, dodge, block).

8. **Quality over binary**: Knowing *how well* you succeeded enables richer game mechanics than simple pass/fail.
