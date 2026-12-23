# Combat design: open issues

A working list for cleaning up `docs/combat-system.md`. We go through the
issues one at a time. Each gets a decision written under it. When all are
decided, the design doc is rewritten to match, and this file is deleted.

Status values: **open**, **decided**, **dropped**.

The goals the design is measured against are in
[combat-system.md](combat-system.md#design-goals) and
[skill-system.md](skill-system.md#design-goals).

## A. Core rules

- **A1. Roll scale (open).** The attack score is a skill level with no
  randomness; defence scores are rolls on an exponential scale. They cannot
  be compared, and flat modifiers like +10 only make sense on the
  logarithmic scale that `Challenge.Check` returns.
  `skill-system.md` ("Skill vs Skill Comparison") already describes the
  intended way: both sides roll, and the score is `10 * log10(a / b)`.
- **A2. Damage with several types (open).** An attack carries several damage
  types but `TakeDamage` takes one. How overkill, severing and wounds are
  split is not defined.
- **A3. Part damage and central health (open).** A hit takes the full amount
  from central health even when the part had less health left. Confirm this
  is wanted, and what hitting a part at 0 health means.
- **A4. Unconscious and dead (open).** A vital part at 0 means unconscious,
  but no state stores it and nothing describes waking up.
- **A5. Healing parts (open).** Only central health regenerates. Nothing
  restores part health or reattaches a part.
- **A6. Stamina and focus (open).** The engine tracks them but nothing spends
  them. Keep, or leave to scripts entirely?
- **A7. Skills that never train (open).** Speed, regeneration, aim and stance
  read skill levels without rolling, and learning only happens on a roll.
- **A8. Unknown damage types (open).** Accepted silently today. The examples
  use `"physical"`, which is not a default type.

## B. Bodies and wounds

- **B1. Shape of the body config (open).** Design: a list of parts with IDs
  and about 20 fields. Code: a map with 8 fields.
- **B2. Bleeding model (open).** Design text is split between one
  `BleedingLevel` per object and one record per wound. Per-wound ticking,
  healing and stacking are not specified.
- **B3. Bleeding thresholds (open).** Design: per part, as a fraction of the
  part's health. Code: fixed 2/5/10/20% of the whole body's health, plus a
  `CanBleed` flag.
- **B4. Wound level numbering (open, code bug).** Levels are 0–3 in code and
  1–4 in the schema comment and design. Light wounds sum to zero bleeding.
- **B5. Cascading severing (open).** Claimed as implemented; it is not, and
  the config cannot say which part is attached to which.
- **B6. Severing the torso (open).** Design allows "cut in half"; the default
  body forbids it.
- **B7. Normalising fractions (open).** A comment says health fractions are
  normalised at run time. They are not.
- **B8. Changing a body config later (open).** Objects created earlier lack
  the new parts and fail in `TakeDamage`.
- **B9. Default body (open).** Design: used when none is set. Code: copied
  into the config once, at first startup. Design also contradicts itself on
  whether `BodyConfigID` must be set.

## C. Equipment

- **C1. Slot model (open).** Three models in the doc: `Wielding` keyed by
  body part, `SlotType` plus `SlotsRequired`, and names like
  `rightArm.wield`. Code has `CanWield` and `CanWear` flags.
- **C2. What makes an object a weapon or armour (open).** No field links an
  object to a weapon or armour config.
- **C3. Melee and ranged configs (open).** Two separate config types with
  overlapping fields. A rifle cannot be used as a club.
- **C4. Stance maths (open).** `DamageModifier` is called a multiplier but is
  scaled like a bonus, and the code hardcodes 2.0 instead of the range.

## D. Engine fit

- **D1. Where attack loops run (open).** One goroutine per limb per target,
  changing objects outside the event queue.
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
