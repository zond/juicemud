# Combat design: open issues

A working list for cleaning up `docs/combat-system.md`. We go through the
issues one at a time. Each gets a decision written under it. When all are
decided, the design doc is rewritten to match, and this file is deleted.

Status values: **open**, **decided**, **dropped**.

The goals the design is measured against are in
[combat-system.md](combat-system.md#design-goals) and
[skill-system.md](skill-system.md#design-goals).

## A. Core rules

- **A1. Roll scale (decided).** The attack score is a skill level with no
  randomness; defence scores are rolls on an exponential scale. They cannot
  be compared, and flat modifiers like +10 only make sense on the
  logarithmic scale that `Challenge.Check` returns.
  `skill-system.md` ("Skill vs Skill Comparison") already describes the
  intended way: both sides roll, and the score is `10 * log10(a / b)`.

  **Decision:**
  - Combat uses the skill doc's method. The attacker rolls once per attack.
    Each defence rolls. The score is `10 * log10(attackRoll / defenceRoll)`,
    and the attack gets past a defence when the score is positive.
  - Modifiers (stance, status effects, flanking, aim, cover, focus and defend
    penalties) are added to the skill level before the roll. +10 always
    means "ten times better".
  - Defences are tried in order: parry, dodge, block. The first one the
    attack fails to beat stops it. Later defences are not rolled.
  - The dodge step rolls at level *dodge skill + the body's dodge bonus*.
    The bonus is one number on the body config, for size and shape: negative
    for a horse, positive for a rat. It applies to dodge only.
  - A target that cannot dodge (a crate, someone unconscious or grappled)
    still gets the dodge step, at the body bonus alone, with no skill used
    and nothing learned. The message is then "misses", not "dodges".
  - There is no other "to hit" check.
- **A2. Damage with several types (decided).** An attack carries several
  damage types but `TakeDamage` takes one. How overkill, severing and wounds
  are split is not defined.

  **Decision:** One hit is applied once, with the whole mix.
  - `TakeDamage` takes the amounts per type. Health loss and overkill come
    from the total.
  - Severing compares `overkill × average sever multiplier` with the part's
    threshold. The average is weighted by amount.
  - Bleeding uses the sum of each amount times its bleeding multiplier. One
    hit makes at most one wound.
  - Adding damage of any type never makes severing less likely, because the
    extra damage adds overkill.
- **A3. Part damage and central health (decided).** A hit takes the full
  amount from central health even when the part had less health left. Confirm
  this is wanted, and what hitting a part at 0 health means.

  **Decision:** Keep it.
  - The body always takes the full amount, wherever the hit lands.
  - Each part has a damage multiplier, applied before this step. That is how
    a hand is made a poor target. The code does not have it yet.
  - A part at 0 health stays a target. A hit on it is all overkill, so it is
    easy to sever. A severed part is no longer a target.
  - Death is body health at 0, whatever state the parts are in.
- **A4. Unconscious and dead (decided).** A vital part at 0 means
  unconscious, but no state stores it and nothing describes waking up.

  **Decision:** Store nothing extra; read both states from health.
  - Dead means body health is 0. Severing a vital part sets body health to 0.
  - Unconscious means alive with at least one vital part at 0 health. There
    is no `Active` field.
  - Waking up happens when no vital part is at 0 any more (see A5).
  - While unconscious the engine allows no attacking, no parry or block, no
    dodge beyond the body bonus, and no moving through exits. Anything else
    is for the world's scripts.
  - The engine sends `unconscious`, `woke` and `death` to the fighter, once
    each when the state changes.
  - Attackers do not stop when the target passes out. They stop when it
    dies. A dead object cannot be attacked.
  - Tuning note: with the default body, one ordinary blow to the head knocks
    a person out. That is set by the head's share of health; choose it on
    purpose.
- **A5. Healing parts (decided).** Only central health regenerates. Nothing
  restores part health or reattaches a part.

  **Decision:**
  - Parts heal at the same pace as the body. One regeneration step, with one
    timestamp, restores the body and every part in proportion to its size.
  - Part health can go below zero, down to minus the part's full health. A
    part is disabled at 0 or below. This makes a harder knockout last longer.
  - Overkill is still the part of this hit that went beyond what the part
    had left: the whole hit if the part was already at 0 or below.
  - Severed parts do not heal. Scripts get a function to restore a part.
  - Whether a body heals at all is set on the body config, not per object.
  - Scripts get a function to add health to the body or to one part.
  - Noticing the moment of waking is part of D4.
- **A6. Stamina and focus (decided).** The engine tracks them but nothing
  spends them. Keep, or leave to scripts entirely?

  **Decision:** Drop both from the engine. Tiredness is already modelled by
  skill recharge. A wizard who wants mana or rage keeps a number in script
  state. If an engine rule later needs a spendable resource, it is added
  together with the rule that spends it.
- **A7. Skills that never train (decided).** Speed, regeneration, aim and
  stance read skill levels without rolling, and learning only happens on a
  roll.

  **Decision:** Every skill-based effect is rolled, against either a fixed
  level or an opponent's skills. No combat rule reads a level without
  rolling.
  - Where the design has a set of skills for an effect, it gets a challenge
    instead: skills plus a level (the weight of a weapon, the size of a
    crate). The score is mapped to a bounded range.
  - The roll is made at the moment of the action it affects:
    - speed: once per attack, to time the next one
    - armour use: once per hit the armour takes
    - aiming at or guarding a part: once per attack
    - reload, unjam, switching weapon, moving: once per action
    - aim rate: once, when aiming starts
    - regeneration: once per hit taken
    - weapon wear: once per attack that lands (C5)
    - stance: once per attack made or received, and once when the stance
      is taken (C4)
  - Regeneration: the body config has a healing challenge. A body without
    one does not heal. Each time the fighter takes damage, the engine settles
    healing up to that moment at the old rate, applies the damage, then rolls
    a new rate and stores it on the object. Between hits health is worked out
    lazily as time passed × stored rate. Healing from scripts does not roll.
  - Stance is left to C4.
- **A8. Unknown damage types (decided).** Accepted silently today. The
  examples use `"physical"`, which is not a default type.

  **Decision:** An unknown type is an error.
  - A weapon, armour or body config that names an unknown damage type is
    refused when saved.
  - `TakeDamage` returns an error for an unknown type and applies nothing.
  - Deleting a type that a config still uses is refused.
  - There is no catch-all type and no fallback. The doc's examples are
    corrected in the rewrite.

## B. Bodies and wounds

- **B1. Shape of the body config (decided).** Design: a list of parts with
  IDs and about 20 fields. Code: a map with 8 fields.

  **Decision:**
  - The body config holds its parts in a map keyed by part ID.
  - **General rule for the whole design:** if something must be unique, put
    it in a map keyed by it. A list is only for things where duplicates are
    intended, such as wounds. Order is not a reason for a list: use a sort
    field. Wherever the order of walking a map can change an outcome or what
    a player sees, walk the keys in sorted order.
  - This turns these design lists into maps: status effects on an object,
    fire modes (with an explicit default), status effects a weapon applies,
    terrain effects, room status effects, and armour layers on a part (with
    a layer number).
  - Places that walk a map in random order today and must sort:
    `SelectBodyPart`, `findCentralPartID`. In the design: wielded items,
    combat targets, attacking parts, a room's contents.
  - A field exists only when a built rule uses it. So far: on the body, a
    dodge bonus (A1) and a healing challenge (A7); on a part, share of body
    health, hit weight, damage multiplier (A3), vital (A4) and sever
    threshold. Later issues add their own.
- **B2. Bleeding model (decided).** Design text is split between one
  `BleedingLevel` per object and one record per wound. Per-wound ticking,
  healing and stacking are not specified.

  **Decision:** One record per wound, worked out lazily like healing.
  - A wound is the part, a starting drain rate, the time it opened and the
    time it closes.
  - Wounds add up: total blood loss is the sum of all open wounds' current
    rates.
  - No ticks. Health lost is worked out when needed, in the same step as
    healing.
  - Bleeding drains body health only.
  - The healing roll made for the hit (A7) also sets how long the wound
    stays open.
  - A wound closes gradually: its rate falls in a straight line to zero.
    Its level (light to critical) is read from the current rate.
  - Scripts can close wounds, on one part or all.
  - Events: `bleedingStarted` when a wound opens, `bleeding` each time a
    wound drops a level, with the health lost since the last one, and
    `bleedingStopped` when the last wound closes. The moments are computed in
    advance and scheduled (D4).
- **B3. Bleeding thresholds (decided).** Design: per part, as a fraction of
  the part's health. Code: fixed 2/5/10/20% of the whole body's health, plus a
  `CanBleed` flag.

  **Decision:** No damage thresholds. The size of the hit sets the rate.
  - Starting rate = bleed amount (A2) × the body's bleed factor × the part's
    bleed multiplier.
  - The body config has the bleed factor: drain per point of bleed amount.
    Zero means the body does not bleed.
  - Each part has a bleed multiplier, in place of the `CanBleed` flag. Zero
    means the part does not bleed.
  - The body config has four level rates, light to critical. They only name
    ranges of the current rate, for messages and the `bleeding` events. A hit
    whose starting rate is below the light rate opens no wound.
  - The body config has one wound duration, which the healing roll stretches
    or shortens (B2). A harder hit bleeds faster, not longer.
  - Saving a body with a bleed factor above zero where no part can bleed
    gives a warning.
- **B4. Wound level numbering (dropped).** Levels were 0–3 in code and 1–4 in
  the schema comment and design, so light wounds summed to zero bleeding.
  After B3 a wound stores a rate, not a level, so the numbering is gone.
- **B5. Cascading severing (decided).** Claimed as implemented; it is not,
  and the config cannot say which part is attached to which.

  **Decision:**
  - Each part names its parent part.
  - Exactly one part has no parent: the central part. This replaces the
    `Central` flag. Saving a body config is refused if a parent does not
    exist, if parents form a loop, or if there is not exactly one part
    without a parent.
  - Severing a part severs everything below it. Those parts stop being
    targets (A3). If any of them is vital, the body dies (A4).
  - No extra health loss for the parts that went along.
  - The wound from the severing hit sits on the parent (the stump). Wounds
    on the lost parts are closed.
  - One `severed` event, with the part that was cut and the parts that went
    with it. A limb object on the ground is for scripts. Things held or worn
    on lost parts belong to C1.
- **B6. Severing the torso (decided).** Design allows "cut in half"; the
  default body forbids it.

  **Decision:**
  - The root part is always vital, whether or not the flag is set: the body
    passes out when it is at 0 health and dies when it is severed.
  - The root can be severed like any other part if its sever threshold is
    above 0. A threshold of 0 means "cannot be severed", as for any part.
  - The `severed` event fires for the root too, just before `death`. Scripts
    use it to write "cut in half". There is no stump wound.
  - The `death` event carries the killing hit: the part, the damage per type
    and the overkill. For a death from bleeding it names the wound that bled
    the most.
  - A body that should lose its legs when cut in half gets an abdomen part
    with the legs below it. The default humanoid keeps one torso, with a
    high sever threshold (tuning).
- **B7. Normalising fractions (decided).** A comment says health fractions
  are normalised at run time. They are not.

  **Decision:**
  - No normalising. A part's full health is the body's full health times the
    part's fraction. Fractions may add up to more or less than 1: body health
    and part health are separate pools (A3), and nothing adds the parts up.
  - Fix the comment.
  - A body config where a part's fraction is 0 or below is refused.
- **B8. Changing a body config later (decided).** Objects created earlier
  lack the new parts and fail in `TakeDamage`.

  **Decision:** No data means whole and healthy. An object stores only how
  it differs from an unhurt body of its config.
  - An object stores the damage each part has taken, not the part's health.
  - A part with no record is unhurt. A part added to the config later is
    there, at full health, on every object.
  - A record or wound for a part no longer in the config is ignored, and
    removed the next time the object's parts are written.
  - A record is removed when the part has healed fully.
  - Only the part that was cut is marked severed. A part counts as severed
    if it or any part above it is marked.
  - Stored damage is capped when read, at the part's lowest allowed health
    (A5).
  - The loop that copies parts onto the object, and `BodyPartsInitialized`,
    go away. Body health stays a current and a full value on the object.
- **B9. Default body (decided).** Design: used when none is set. Code:
  copied into the config once, at first startup. Design also contradicts
  itself on whether `BodyConfigID` must be set.

  **Decision:**
  - No implied body. An object can be hurt only if it has a body type and a
    full health above 0.
  - Built-in body types and damage types live in the engine. A lookup uses
    the wizard's saved config if there is one and the built-in otherwise.
    The saved config holds only what the wizard changed. Nothing is copied
    at first startup.
  - A wizard changes a built-in by saving a config with the same name, and
    gets it back by deleting that config.
  - Two built-in bodies: `humanoid`, and `object` (one part, no bleeding, no
    healing, no dodge bonus).
  - An object whose body type no longer exists cannot be hurt: `TakeDamage`
    returns an error and the server logs it. Setting an unknown body type is
    refused.
  - Accepted cost: an engine upgrade can change fights in a running world
    for bodies the wizard has not changed.

## C. Equipment

- **C1. Slot model (decided).** Three models in the doc: `Wielding` keyed by
  body part, `SlotType` plus `SlotsRequired`, and names like
  `rightArm.wield`. Code has `CanWield` and `CanWear` flags.

  **Decision:**
  - Holding: a map from body part to the held object, on the wielder. A part
    holds one thing. A two-handed weapon appears under each part holding it.
    A part can hold things if `CanWield` is set.
  - A weapon says how many holding parts it wants. No slot type, no dotted
    names.
  - A weapon can be held with fewer parts than it wants. The weapon config
    has a penalty per missing hand, taken off the skill level for every roll
    made with it. One holding part is always enough to use it; a weapon that
    should be useless one-handed gets a very large penalty.
  - Wearing: a map from worn object to the order it was put on, on the
    wearer. The parts an item covers come from its armour config. `CanWear`
    goes away.
  - Thickness and looseness stay. An item can be put on if, on every part it
    covers, the thickness already there adds up to less than its looseness.
  - An item can be taken off only if nothing put on later covers any of the
    same parts.
  - A hit goes through a part's layers from the outermost in.
  - A viewer sees an item only if it is outermost on at least one part it
    covers.
  - Held and worn things stay in the owner's contents. The maps point at
    them. A pointer to something no longer there is ignored and cleaned up.
  - When a part is severed (B5): a held item stays wielded if a remaining
    part holds it, with the missing-hand penalty, and falls to the room
    otherwise. A worn item covering only lost parts falls to the room. One
    covering only remaining parts is untouched. One covering both stays
    worn, loses condition by the share of its covered parts that were lost
    (counted, not weighted), and gets the usual `damaged` event.
- **C2. What makes an object a weapon or armour (decided).** No field links
  an object to a weapon or armour config.

  **Decision:**
  - An object has two optional fields: a weapon config ID and an armour
    config ID. Set from script like the body type; an unknown ID is refused.
  - An object can have both, and a body type as well.
  - Configs live with the server, like body types. Built-in ones follow B9.
  - A body part names a weapon config for its natural attack (`fist`,
    `dragonBite`). The `Unarmed*` fields on parts go away. A part that names
    nothing cannot attack bare.
  - Holding something with no weapon config is allowed. That part is busy
    and has no attack. Nothing is a weapon by default.
- **C3. Melee and ranged configs (decided).** Two separate config types with
  overlapping fields. A rifle cannot be used as a club.

  **Decision:**
  - One weapon config type.
  - A weapon config holds a map of attacks, keyed by name. Each attack has
    its own verb, damage amounts, skill challenges and speed. A dagger has
    `stab` and `throw`; a rifle has `shoot` and `butt`.
  - On the weapon as a whole: hands wanted and the missing-hand penalty
    (C1), and how it parries and blocks.
  - One attack is named as the default. Commands or the player can choose
    another by name.
  - Fire modes are attacks (`single`, `burst`, `auto`), not a separate
    structure.
  - An attack is ranged if it has a ranged block (range, ammunition,
    reload). Throwing is a ranged attack whose ammunition is the weapon.
    The contents of the block are decided with E1.
- **C4. Stance maths (decided).** `DamageModifier` is called a multiplier but
  is scaled like a bonus, and the code hardcodes 2.0 instead of the range.

  **Decision:**
  - Every stance modifier is a number of skill levels, added to one kind of
    roll before it is made (A1): attack, dodge, parry, block, damage. No
    multipliers.
  - The stance has a challenge (skills and a level). It is rolled once per
    attack for each side: the attacker's roll scales their attack and damage
    modifiers, the defender's scales their dodge, parry and block modifiers.
    So the stance skill trains by fighting in the stance.
  - The roll gives a quality from 0 to 1 for that attack, 0.5 for an even
    result. Bonuses are multiplied by twice the quality, penalties by twice
    (1 - quality). A penalty never becomes a bonus. No configurable range.
  - Only the stance name is stored on the fighter.
  - Taking a stance takes time. The same challenge is rolled once when the
    stance is taken, and a better roll makes it quicker.
  - No stance is valid: no modifiers, no rolls.
- **C5. Gear condition (decided).** Goal 7 says gear wears out. The design
  stores full condition twice, has gear work perfectly until it breaks, and
  does not say how the damage type matters.

  **Decision:**
  - An item's condition is its body health. An item that can wear out has a
    body type, normally the built-in `object`, and a full health. No
    separate condition number, no `MaxHealth` on weapon or armour configs.
  - An item without a body does not wear out.
  - Condition is lost through `TakeDamage` on the item. A weapon that blocks
    takes the damage it stopped. Armour takes what it absorbed. Parrying
    costs nothing. Natural weapons are body parts, not items, and do not
    wear.
  - A weapon that lands an attack takes the damage it dealt times the
    attack's wear factor (a field on the attack, C3; 0 means no wear).
  - An attack may have a wear challenge, rolled once each time it lands.
    The roll gives a quality from 0 to 1 and the wear is multiplied by twice
    (1 - quality), as for stance penalties (C4). An attack without one
    always wears as written: a sword cut has one, a rifle shot does not.
  - Each weapon and armour config has one condition penalty, in skill
    levels. Every roll made with the item is lowered by the penalty times
    the share of condition lost.
  - At zero the item is broken: it cannot attack, parry, block or protect.
    It stays held or worn and gets the normal `death` event.
  - Items do not mend by themselves. Repair is a script adding health (A5).

## D. Engine fit

- **D1. Where attack loops run (decided).** One goroutine per limb per
  target, changing objects outside the event queue.

  **Decision:**
  - The next attack is an event in the existing queue, addressed to the
    attacker and naming the attacking part. No goroutines, no sleeping.
  - When it comes due, Go code handles it: locks both fighters, resolves the
    attack, rolls the speed for the next one (A7) and queues it.
  - Stopping is a change of state. The attacker stores, per attacking part,
    the time of its next attack. An event that comes due and does not match
    is thrown away.
  - Resolving an attack is one function that does not know about the queue.
    It takes the fighters, the time and a source of randomness, and returns
    what happened and when the next attack is due. The server calls it from
    the queue, the simulation from a plain loop.
  - Each attacking part keeps its own timing.
- **D2. Which target each attack goes to (open).** With several targets and
  several attacking limbs this is not defined.
- **D3. Scripts called during an attack (open).** `before*` and `render*`
  callbacks run script code while both fighters are locked.
- **D4. Timing mechanisms (open).** Regeneration is "lazy" in one place and
  "a ticker" in another; status ticks use the interval queue in one place and
  goroutines in another.
- **D5. Restart (open).** "Combat does not survive a restart" sits next to
  "CombatTargets persists and combat resumes". `LastEventTime` would mark
  every object changed on every event.
- **D6. Death cleanup (open).** Removing the dead from everyone's targets
  needs a reverse lookup or a scan.
- **D7. Config updates from scripts (open).** Design: compare-and-swap
  `update*Config`. Code: only `setSkillConfig`.
- **D8. Script access (open).** `setBodyType` is documented for scripts but
  not registered. Decide the script API for combat as a whole.
- **D9. Messages per observer (open).** Running a script per observer per
  message conflicts with "few scripts per attack".
- **D10. Ambush and hiding (open).** Attacking deletes description
  challenges for good, including the wizard's own.

## E. Scope and document

- **E1. What is in the first version (open).** Ranged, cover, grappling,
  guarding, terrain, stances and status effects are all specified before one
  attack works.
- **E2. Phase plan (open).** Phase 8 depends on status effects "for wounds",
  which are not status effects. Phase 11 depends on an undefined
  `MovementConfig`.
- **E3. Stale details (open).** Wrong signatures for `Roll`, `Check` and
  `ctx.Now()`; a `BaseDamage` field that does not exist; `map[string]any` in
  the message renderer; `float32` against `float64`; interval limits.
- **E4. Form of the doc (open).** It mixes design, plan and status, and
  documents much that is not built. Decide what the rewritten doc contains.

## F. After the design is settled

- **F1. Simulation program (to do).** When the design is implemented, build a
  program that runs many fights between varied fighters without a server,
  and writes logs. Read the logs to check that fights tend to end in
  unsurprising ways, and that the surprises are still believable. The design
  must keep this possible: see the goal "It can be simulated".

## G. Found on the way, outside combat

- **G1. Blame for a failed check is not repeatable (open, code bug).**
  `CheckWithDetails` in `structs/structs.go` picks the skill to blame by
  walking the skills map with a seeded random number. The map order is
  random, so the same failure can blame a different skill each time. Fix:
  walk the skill names in sorted order, with a test.
