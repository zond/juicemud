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
  - Combat uses the skill doc's rolls. The attacker rolls once per attack.
    Each defence rolls. How the rolls are compared is in A9.
  - Modifiers (stance, status effects, flanking, aim, cover, focus and defend
    penalties) are added to the skill level before the roll. +10 always
    means "ten times better".
  - Defences are tried in order: parry, dodge, block. Each takes its roll
    out of the attack (A9). The one that leaves nothing stops it, and later
    defences are not rolled.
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
    - split attention: once per attack made while aiming at more than one
      target (D2)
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
- **A9. How much damage a hit does (decided).** Found during the
  walk-through. The decisions mention a damage roll but not how the amount
  is worked out, or whether critical hits exist.

  **Decision:** One attack roll, worn down phase by phase.
  - The attacker rolls once, at the skill level for that attack plus
    modifiers. The result is the attack's force.
  - The written damage per type on an attack (C3) is the damage of a
    perfect, unopposed blow, and the most it can do.
  - Phases run in order: parry, dodge, block, armour. Each rolls once and
    compares its roll with the force that is left. At least as large: the
    attack is stopped there, that phase gets the credit, later phases are
    not rolled. Smaller: the roll is taken out of the force and the rest
    goes on.
  - A phase the defender cannot use is skipped. A defender who cannot
    defend gets only the dodge phase at the body's dodge bonus (A1, D10).
  - Damage is the written damage times the share of the original force that
    is left. Then the part's damage multiplier (A3), then the body (A2).
  - Gear wears by what it removed: a shield or armour takes the written
    damage times the share it took out. A parry costs nothing.
  - No separate damage roll, no critical hits, no accuracy separate from
    force. The stance damage modifier (C4) goes away; stances keep attack,
    parry, dodge and block modifiers.
  - Checked with a throwaway simulation of the arithmetic (200,000 attacks
    per case). Equal levels, one defence: 50% get through, with half the
    written damage on average. Three defences equal to the attacker are
    about as good as one defence five levels higher. Level 25 against three
    defences at level 5: 98.5% get through with 94% of the damage.
  - Tuning risk for F1: between equals with all three defences only 4% of
    attacks get through, with a quarter of the written damage. Such fights
    may be too slow.
- **A10. How armour reduces damage (decided).** Found during the
  walk-through. Not decided before: how much a layer absorbs, and armour
  penetration.

  **Decision:**
  - An armour config has a protection level per damage type, a use
    challenge (the wearer's skills against the armour's awkwardness), a use
    penalty in levels, and a deflection share from 0 to 1.
  - If the attack has force left, each layer on the hit part is one phase,
    from the outermost in (C1).
  - The wearer rolls the use challenge once per layer. It gives a quality
    from 0 to 1.
  - Each protection level is lowered by the use penalty times twice
    (1 - quality), by the armour's condition penalty (C5), and by the
    attack's penetration for that type (a number of levels per damage type
    on the attack).
  - The layer removes a set amount of force per damage type: the amount
    that level stands for. The armour itself does not roll. Well-worn
    armour is a wall, and the fight is about wearing it down or hitting
    somewhere else.
  - Each damage type's share of the force is reduced by its amount. The
    attack is stopped only if every type is reduced to nothing.
  - Armour's wear is what it removed, times (1 - deflection share ×
    quality). The share is a ceiling set by the armour, so no wearer can
    make armour that never wears. No share means all of it wears.
  - Armour with no use challenge always gives its written protection and
    takes all the wear.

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
    roll before it is made (A1): attack, dodge, parry, block. No
    multipliers. There is no damage modifier, since there is no damage roll
    (A9).
  - The stance has a challenge (skills and a level). It is rolled once per
    attack for each side: the attacker's roll scales their attack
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
- **D2. Which target each attack goes to (decided).** With several targets
  and several attacking limbs this is not defined.

  **Decision:**
  - Each attacking part has its own target, stored with its next attack
    time (D1). A plain `attack` aims every part at the same target. A
    command or script can aim one part elsewhere.
  - Changing a part's target costs that part's tempo: its next attack is
    timed afresh with a new speed roll.
  - The body config has a split-attention challenge and a split-attention
    penalty. While a fighter's parts are aimed at more than one target,
    every attack they make rolls the challenge. The roll gives a quality
    from 0 to 1, and the attack roll is lowered by penalty × twice
    (1 - quality) × the number of extra targets. Easy and small for an
    octopus, hard and large for a humanoid.
  - A body with no split-attention challenge gets the penalty as written,
    with no roll.
  - The penalty is on attack rolls only, not defences.
  - When a part's target dies, leaves or cannot be reached, that part
    stops, checked when its attack comes due. The fighter gets a
    `targetLost` event naming the parts and the reason.
  - The engine does not pick new targets and does not make anyone hit back.
    An `attacked` event names the attacker and scripts decide.
- **D3. Scripts called during an attack (decided).** `before*` and `render*`
  callbacks run script code while both fighters are locked.

  **Decision:**
  - No script runs while an attack is being worked out. It is Go code from
    start to finish.
  - Whatever should change the outcome of an attack is data, set on objects
    beforehand: damage multipliers, modifiers in skill levels.
  - Whatever reacts to an attack is an event, sent afterwards. The attack
    produces one record of what happened. When the locks are released, the
    events go out through the normal queue.
  - The four `before` callbacks go away. Thorns: a script on the `hit` event
    deals a new hit. A ward against death: a script on the `death` event
    adds health. Refusing to attack: the script does not start the fight.
  - Messages are made from the record, after the attack (D9).
- **D4. Timing mechanisms (decided).** Regeneration is "lazy" in one place
  and "a ticker" in another; status ticks use the interval queue in one
  place and goroutines in another.

  **Decision:**
  - **General rule:** a value that is a known function of time is lazy:
    stored as a few numbers and worked out when read. If something must
    happen when such a value crosses a threshold, the moment is computed in
    advance and queued, and its condition is checked again when it fires.
    Everything else is simply an event. All events are in the queue.
  - No tickers, no sleeping goroutines, no use of script intervals by the
    engine.
  - Lazy: health, part damage, wound rates.
  - One pending "body moment" per object, not one per wound. Whenever a body
    changes, the engine works out the next time something noticeable
    happens (waking, a wound dropping a level, the last wound closing, death
    from blood loss), queues one event and stores the time on the object.
  - When it fires, the engine settles the lazy numbers, sends the events
    that apply, and queues the next moment. An event that does not match
    the stored time is thrown away.
  - The next moment is worked out exactly: healing is a steady rate and each
    wound's rate falls in a straight line.
  - Actions that take time (taking a stance, reloading, switching weapon)
    are one queued event for when they are done.
  - Settling a body is one function that does not know about the queue. It
    takes the object and a time and returns the events and the next moment.
  - Status effects, when built (E1), use the same rule.
- **D5. Restart (decided).** "Combat does not survive a restart" sits next
  to "CombatTargets persists and combat resumes". `LastEventTime` would mark
  every object changed on every event.

  **Decision:**
  - Every time stored by combat is game time, the engine's clock that stops
    while the server is down. Nobody heals, bleeds out or wakes while the
    server is off.
  - A fight carries on after a restart with no special code: targets and
    attack times are saved on the fighters, the queue is saved, the clock
    resumes.
  - No `LastEventTime`, no scan at startup, no resume hook.
  - Accepted: after a crash a queued attack can find that the saved fighter
    does not know about it, and is thrown away. That part stops attacking
    until the fighter attacks again. Nothing is corrupted.
- **D6. Death cleanup (decided).** Removing the dead from everyone's targets
  needs a reverse lookup or a scan.

  **Decision:** No lookup and no scan. Settled by D2: each attacker finds
  out at its next attack, stops, and gets `targetLost`. The dead fighter's
  own targets and attack times are cleared at death. Everyone who perceives
  the death sees it at once through the `combat` event (D9).
- **D7. Config updates from scripts (decided).** Design: compare-and-swap
  `update*Config`. Code: only `setSkillConfig`.

  **Decision:**
  - Follow the existing skill config pattern: a `get` and a `set` for each
    config type (body, damage type, weapon, armour).
  - `set` with `null` removes the wizard's version, bringing back the
    built-in one if there is one (B9).
  - `set` checks the config and throws if it is wrong, saving nothing. This
    enforces A8, B5 and B7.
  - `get` returns what is in effect.
  - No compare-and-swap. The last write wins.
  - A list function per type returns the names in effect, sorted.
  - To check at implementation: who may call `setSkillConfig` today. Combat
    configs must be at least as restricted.
- **D8. Script access (decided).** `setBodyType` is documented for scripts
  but not registered. Decide the script API for combat as a whole.

  **Decision:**
  - Everything the engine does in a fight can be started from a script.
  - Four groups of functions. What an object is: body type and full health,
    weapon config, armour config. Gear: hold, let go, put on, take off.
    Fighting: attack (optional part and attack name), stop, take a stance.
    Bodies: deal damage, add health, close wounds, restore a severed part,
    read a body's state.
  - The first three groups act on the calling object only.
  - The body functions take a target ID, like `moveObject`.
  - Reading a body gives settled numbers as of now (D4).
  - No built-in typed commands for combat. The repository ships `attack`,
    `wield` and `wear` as an example script file.
  - Function names are chosen at implementation, to match the existing
    ones.
- **D9. Messages per observer (decided).** Running a script per observer per
  message conflicts with "few scripts per attack".

  **Decision:** Fights and movement are shown the same way.
  - One event per attack (`combat`) or move (`movement`), sent to everyone
    who perceives it, by the rule movement uses today.
  - For connected players Go writes the standard text from data: the verb,
    the names, and for a fight the record from D3.
  - One object can replace the text: the mover, or whatever made the attack
    (the weapon object, or the attacker for a natural attack). Having a
    `renderMovement` or `renderCombat` handler is the switch. No flag.
  - The handler is called once per event. It gets the record and a map of
    all watching players keyed by ID, each with what that watcher can see.
    It returns a map from watcher ID to text. A watcher left out gets the
    standard text, as does everyone if the handler fails or returns nothing.
  - Each watcher's event carries their text and their connection prints it.
    Connections no longer call scripts. A watcher who has since moved out of
    view is still shown nothing, checked at printing time.
  - Other objects get the event only if they handle it.
  - The fifteen separate `render` callbacks go away. Only the attacking side
    can replace the text; a defender sends its own messages from `hit`.
  - The movement half is G2.
- **D10. Ambush and hiding (decided).** Attacking deletes description
  challenges for good, including the wizard's own.

  **Decision:** One engine rule; the rest is script.
  - A defender who detects none of the attacker's descriptions cannot parry
    or block, and dodges at the body bonus alone (A1). The check is the
    existing description check, made at each attack. No ambush bonuses.
  - A watcher's fight text names the attacker by what they detect, or
    "something". A defender who detects nothing gets no attacker ID in
    `attacked`.
  - The engine never changes descriptions when someone attacks.
  - Hiding is script: the hide skill is rolled once and the result becomes
    the level of the challenge on the object's descriptions. Sneaking is
    the same when moving.
  - Giving yourself away is script: the hider removes its challenge when it
    gets the event for its own attack. For darkness and invisibility the
    script adds an easier "something unseen" description at that moment.
  - The one addition: a script function that rolls a set of skills for an
    object, by default the caller, and returns the number, with learning
    and recharge as for any roll.
  - The example script file (D8) includes `hide` done properly.

## E. Scope and document

- **E1. What is in the first version (decided).** Ranged, cover, grappling,
  guarding, terrain, stances and status effects are all specified before one
  attack works.

  **Decision:** Build in small steps and simulate each one before the next.
  The build list below is the plan and the record.
  - Steps 1 to 9 are the core rules, in simulation only.
  - Step 10 wires the core into the server, so fights can be played.
  - After that each feature is one step with two halves: simulate it, and
    when it is accepted, wire it in. Nothing is wired that has not been
    simulated and accepted.
  - Not designed yet, each to get its own short design round at its turn:
    fleeing and moving during a fight, ranged attacks, aiming at a part,
    status effects, cover, flanking, grappling, guarding, terrain.
  - The rewritten design doc describes what is decided and lists the
    undesigned features by name only. The old text for them is removed.
- **E2. Phase plan (decided).** Phase 8 depends on status effects "for
  wounds", which are not status effects. Phase 11 depends on an undefined
  `MovementConfig`.

  **Decision:** The old fourteen phases are replaced by this build list.
  Status is one of: not started, built, simulated, accepted. Each step gets
  a line on what the simulation showed and what changed because of it.

  | Step | Adds | The simulation answers | Status |
  |---|---|---|---|
  | 1 | The duel: two fighters with only body health, one attack each, dodge, attack timing on a fake clock, death at zero, and the simulation program | Does skill difference decide fights the way it should? How long do fights last? | not started |
  | 2 | Parry and block | Are equal fights with all three defences too slow? (A9) | not started |
  | 3 | Body parts: where a hit lands, part damage, passing out | Do fights end in believable ways? | not started |
  | 4 | Severing and the part tree | How often are limbs lost? | not started |
  | 5 | Bleeding and healing | Do the wounded die, recover or linger for sensible times? | not started |
  | 6 | Armour | Is armour worth wearing without making fights endless? | not started |
  | 7 | Gear condition and wear | Does gear last a sensible number of fights? | not started |
  | 8 | Holding rules, natural weapons, several attacking parts | Is two fists against one sword a fair picture? | not started |
  | 9 | Several fighters, split attention | Do three against one and one against three come out right? | not started |
  | 10 | Server wiring: queue, configs, script functions, events, fight text, the hiding rule (D10), movement rendering (G2) | Not simulated; tested through the game | not started |
  | 11 | Stances (C4) | Do stances give real choices? | not started |
  | 12 | Fleeing and moving during a fight (to be designed) | | not started |
  | later | Ranged attacks, aiming at a part, status effects, cover, flanking, grappling, guarding, terrain (to be designed, one step each) | | not started |
- **E3. Stale details (decided).** Wrong signatures for `Roll`, `Check` and
  `ctx.Now()`; a `BaseDamage` field that does not exist; `map[string]any` in
  the message renderer; `float32` against `float64`; interval limits.

  **Decision:** Settled by the rewrite. Nearly all of it is in sections
  that are removed. What remains is checked against the source.
- **E4. Form of the doc (decided).** It mixes design, plan and status, and
  documents much that is not built.

  **Decision:**
  - One document in three parts: design goals (with the timing rule from
    D4 and the map rule from B1), the design, and the build list from E2.
  - The design part says once, at the top, that it is a plan. Sections are
    marked as built when their step is accepted and wired in.
  - Rules in words and small tables, not Go structs. Field names appear
    only once the fields exist.
  - No per-phase integration analysis, edge case list or numbered list of
    key decisions.
  - Undesigned features are one short list by name.
  - This issue file is deleted when the rewrite is done.
  - Wizard-facing documentation comes with step 10.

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
- **G2. Movement rendering changes to match D9 (to do).** `renderMovement`
  is called once per move with a map of watchers and returns a map of texts,
  instead of once per watcher from each connection. `Movement.Active` is
  removed: it is only read to choose between the standard line and the
  handler, which having a handler already says. Needs the scripting docs,
  tests and the HellJuice scripts updated.
