package structs

import (
	"maps"
	"slices"
)

// weaponSource is one thing a fighter can fight with right now.
type weaponSource struct {
	// parts are the working parts using it, in sorted order. Its attack
	// goes by the first.
	parts  []string
	weapon WeaponConfig
	gear   Gear
	// penalty is in levels, for holding parts the weapon wants and lacks
	// and for hurt legs, see WeaponConfig.LamePenalty.
	penalty float64
	// missing is how many holding parts the weapon wants and lacks. A
	// wounded part counts as part of one.
	missing float64
	// attacks is whether the fighter attacks with it, not only defends.
	attacks bool
}

// attack is the attack the fighter makes with the source: the one named
// for the first of its parts that has one named, and else the weapon's
// default. A name the weapon does not know is no attack.
func (s weaponSource) attack(uses map[string]string) (Attack, bool) {
	name := s.weapon.Default
	for _, part := range s.parts {
		if named, found := uses[part]; found {
			name = named
			break
		}
	}
	attack, found := s.weapon.Attacks[name]
	return attack, found
}

// usable reports whether a part is on the body and working. A part works
// only if every part between it and the root does: a hand on a disabled arm
// holds nothing.
func (o *Object) usable(cfg BodyConfig, partID string) bool {
	if _, found := cfg.Parts[partID]; !found || o.severed(cfg, partID) {
		return false
	}
	for id := range cfg.upward(partID) {
		part, found := cfg.Parts[id]
		if left, _ := o.partHealth(id, part); !found || left <= 0 {
			return false
		}
	}
	return true
}

// working is how much of its full use a part gives, from 0 to 1: the share
// of health left in the worst hurt part from it up to, but not counting, the
// root. Wounds to the root count through the body's health instead.
func (o *Object) working(cfg BodyConfig, partID string) float64 {
	if _, found := cfg.Parts[partID]; !found || o.severed(cfg, partID) {
		return 0
	}
	share := 1.0
	for id := range cfg.upward(partID) {
		part, found := cfg.Parts[id]
		if found && part.Parent == "" {
			break
		}
		left, full := o.partHealth(id, part)
		if left <= 0 || full <= 0 {
			return 0
		}
		share = min(share, left/full)
	}
	return share
}

// carried is the share of its moving about that the parts carrying the
// body leave it, from 0 to 1: the use they give beyond what the body
// needs to move at all, see BodyConfig.NeedsCarrying, as a share of that
// use in a whole body. moves is whether a whole body of the type moves
// at all: it has such parts, and more of them than it needs.
func (o *Object) carried(cfg BodyConfig) (left float64, moves bool) {
	var uses []float64
	for partID, part := range cfg.Parts {
		if part.Carries {
			uses = append(uses, o.working(cfg, partID))
		}
	}
	needs := max(0, cfg.NeedsCarrying)
	if float64(len(uses)) <= needs {
		return 0, false
	}
	// In sorted order: the last digit of a sum depends on the order, and
	// a caller of Object.Slowed compares what it gets with what it got.
	slices.Sort(uses)
	use := 0.0
	for _, share := range uses {
		use += share
	}
	return max(0, (use-needs)/(float64(len(uses))-needs)), true
}

// lame is the share of its moving about that a body has lost with the
// parts that carry it, from 0 to 1, see carried. A body that never
// moved has lost nothing: it never had the use.
func (o *Object) lame(cfg BodyConfig) float64 {
	left, moves := o.carried(cfg)
	if !moves {
		return 0
	}
	return 1 - left
}

// weaponSources lists what the fighter can fight with: each weapon held in
// at least one working part, and the natural attack of each working part
// that holds nothing. A part holding something that is not a weapon is busy.
func (o *Object) weaponSources(ctx Context, cfg BodyConfig, held map[string]*Object, aims map[string]string) []weaponSource {
	var sources []weaponSource
	on := func(partID string) bool {
		_, aimed := aims[partID]
		return aims == nil || aimed
	}
	lame := o.lame(cfg)
	holders, attacks := map[*Object]float64{}, map[*Object]bool{}
	using := map[*Object][]string{}
	var items []*Object
	for _, partID := range slices.Sorted(maps.Keys(cfg.Parts)) {
		if !o.usable(cfg, partID) {
			continue
		}
		part := cfg.Parts[partID]
		item := held[partID]
		switch {
		case item != nil && part.CanHold:
			attacks[item] = attacks[item] || on(partID)
			if len(using[item]) == 0 {
				items = append(items, item)
			}
			using[item] = append(using[item], partID)
			holders[item] += o.working(cfg, partID)
		case item == nil && part.NaturalAttack != "":
			if weapon, found := ctx.ServerConfig().GetWeaponConfig(part.NaturalAttack); found {
				// A natural weapon is held by the one part it is on.
				missing := 1 - o.working(cfg, partID)
				sources = append(sources, weaponSource{
					parts: []string{partID}, weapon: weapon, gear: Gear{Part: partID},
					penalty: weapon.HandPenalty*missing + weapon.LamePenalty*lame, missing: missing,
					attacks: on(partID),
				})
			}
		}
	}
	for _, item := range items {
		weapon, found := ctx.ServerConfig().GetWeaponConfig(item.Unsafe.WeaponConfigID)
		gear := Gear{Item: item, ConditionPenalty: weapon.ConditionPenalty}
		if !found || gear.Broken() {
			continue
		}
		missing := max(0, float64(max(1, weapon.Hands))-holders[item])
		sources = append(sources, weaponSource{
			parts: using[item], weapon: weapon, gear: gear,
			penalty: weapon.HandPenalty*missing + weapon.LamePenalty*lame, missing: missing,
			attacks: attacks[item],
		})
	}
	return sources
}

// Kit works out what a fighter can attack and defend with right now, from
// their body, what their parts hold and what they wear. held maps a body
// part to the item in it; an item held in two hands is under both. worn is
// the layers of armour on each body part, outermost first. aims maps each
// part the fighter attacks with to the ID of its target; nil means every
// part that can attack, at one target. uses maps a part to the name of
// the attack it makes with what it holds, or with its natural weapon:
// a hand that grips instead of punching. A part that is not in it makes
// the default attack of the weapon, and a name the weapon does not have
// is no attack at all: the weapon then only defends.
//
// attacks has one attack of each weapon in use, keyed by the first
// part that holds it. A fighter with more than one attack gets the
// body type's multi-wield handicap on every attack but the main one, with
// its penalty counted once per extra attack, and one attacking more than one
// target its multi-target handicap in the same way, counted once per extra
// target. An attack has one target: that of the first of its parts that is
// aimed. Every attack and the defences carry the fighter's stance, every
// attack the parts they aim at and the defences the parts they protect.
//
// defences has the best parry and the best block among everything held,
// attacking or not, the body type's dodge, and the armour.
//
// Every attack and the defences get the same effort requirement: the body's,
// under the load of every weapon held and every item of armour worn, each
// counted once and whether broken or not. Natural attacks have no load:
// the body's own level is for fighting bare.
//
// A weapon held in fewer parts than it wants works at a penalty, and is
// more work for each part it lacks, see Attack.Overwork. A wounded
// part counts as part of one, by the share of health it has left. A
// disabled or severed part holds and attacks with nothing, so a fighter who
// loses a hand keeps a two-handed sword in the other, at that penalty.
// Hurt legs add to the penalty of each weapon by what it says they cost
// it, see WeaponConfig.LamePenalty.
// What is held in or worn on such a part still counts as load: whoever
// keeps the fighter's things takes away what fell with a part that was
// cut off.
//
// The best parry and block depend on what is open right now, so the
// defences are worked out when a blow lands, not before: a Fight does.
func (o *Object) Kit(ctx Context, held map[string]*Object, worn map[string][]Armour, aims, uses map[string]string) (attacks map[string]Attack, defences Defences) {
	attacks = map[string]Attack{}
	defences.Armour = worn
	cfg, ok := o.bodyConfig(ctx)
	if !ok {
		return attacks, defences
	}
	defences.Dodge = cfg.Dodge
	defences.Effort = cfg.effortUnder(heldLoad(ctx, held) + armourLoad(worn))
	better := func(candidate, best Defence) bool {
		return len(candidate.Skills) > 0 &&
			(len(best.Skills) == 0 || candidate.Bonus-candidate.penalty(ctx, o) > best.Bonus-best.penalty(ctx, o))
	}
	// What is aimed with a part that is gone, disabled or busy is aimed
	// at nobody.
	targets := map[string]bool{}
	for _, source := range o.weaponSources(ctx, cfg, held, aims) {
		if attack, found := source.attack(uses); found && source.attacks {
			attack.Weapon, attack.Penalty, attack.Pace = source.gear, source.penalty, source.weapon.Pace
			attack.Overwork = source.missing
			attacks[source.parts[0]] = attack
			for _, part := range source.parts {
				if target, aimed := aims[part]; aimed {
					targets[target] = true
					break
				}
			}
		}
		parry, block := source.weapon.Parry, source.weapon.Block
		parry.Gear, block.Gear = source.gear, source.gear
		recovery := source.weapon.Pace * SkillDuration(ctx.ServerConfig().GetCombatRules().Recovery)
		parry.Recovery, block.Recovery = recovery, recovery
		parry.Bonus -= source.penalty
		block.Bonus -= source.penalty
		parry.Overwork, block.Overwork = source.missing, source.missing
		if better(parry, defences.Parry) {
			defences.Parry = parry
		}
		if better(block, defences.Block) {
			defences.Block = block
		}
	}
	defences.Protect = cfg.Protect
	defences.Protect.Parts, defences.Protect.Strength = o.Unsafe.ProtectedParts, float64(o.Unsafe.ProtectStrength)
	for part, attack := range attacks {
		attack.Effort = defences.Effort
		attack.Aim.Parts, attack.Aim.Strength = o.Unsafe.AimedParts, float64(o.Unsafe.AimStrength)
		attacks[part] = attack
	}
	if stance, found := ctx.ServerConfig().GetStance(o.Unsafe.StanceConfigID); found {
		defences.Stance = stance
		for part, attack := range attacks {
			attack.Stance = stance
			attacks[part] = attack
		}
	}
	o.handicap(ctx, attacks, cfg.MultiWield, len(attacks)-1)
	o.handicap(ctx, attacks, cfg.MultiTarget, len(targets)-1)
	return attacks, defences
}

// heldLoad adds up the load of the weapons held, counting one held in two
// parts once. Like armourLoad it walks the parts in sorted order.
func heldLoad(ctx Context, held map[string]*Object) float64 {
	load := 0.0
	seen := map[*Object]bool{}
	for _, part := range slices.Sorted(maps.Keys(held)) {
		item := held[part]
		if item == nil || seen[item] {
			continue
		}
		seen[item] = true
		if weapon, found := ctx.ServerConfig().GetWeaponConfig(item.Unsafe.WeaponConfigID); found {
			load += weapon.Load
		}
	}
	return load
}

// armourLoad adds up the load of the armour worn, counting an item that
// covers several parts once. It walks the parts in sorted order so that the
// sum does not depend on map order.
func armourLoad(worn map[string][]Armour) float64 {
	load := 0.0
	seen := map[*Object]bool{}
	for _, part := range slices.Sorted(maps.Keys(worn)) {
		for _, layer := range worn[part] {
			if layer.Item == nil || !seen[layer.Item] {
				load += layer.Load
			}
			seen[layer.Item] = true
		}
	}
	return load
}

// MainAttack is the part whose attack the fighter leads with: the one they
// can expect to do the most damage with, and of equals the first in sorted
// order. The fighter picks their distance by it, and it pays no handicap
// for the other parts attacking beside it.
//
// An attack that holds is expected to do none, whatever it does when it
// holds well, see Hold: the lead is the attack the fighter hurts most
// with, and a grip beside a fist is made beside it.
// What to expect is the written damage at the level the fighter knows the
// attack's skills to, less what the grip and hurt legs cost the weapon. Power is left out. A dagger master
// leads with the dagger, though a sword hits harder. Nothing is rolled.
// Whatever comes and goes during a fight is left out, so that the lead
// does not change from blow to blow: tiredness, what hurt parts take off
// a skill, effects, and the weapon's condition. Two equal daggers that
// wear unevenly would otherwise swap the lead every few blows. A hand too
// hurt to grip does count, through the grip, and so do hurt legs between
// weapons that need them differently.
func (o *Object) MainAttack(ctx Context, attacks map[string]Attack) (part string, found bool) {
	most := -1.0
	for _, candidate := range slices.Sorted(maps.Keys(attacks)) {
		attack := attacks[candidate]
		level := o.known(ctx, attack.Skills) - attack.Penalty
		damage := sum(attack.Damage) + sum(attack.CriticalDamage)
		if attack.Hold.Effect != "" {
			damage = 0
		}
		if expected := damage * ceiling(level); expected > most {
			part, most, found = candidate, expected, true
		}
	}
	return part, found
}

// known is the mean level the object knows the skills to right now, with
// what it has forgotten taken off. It is not a roll: it neither trains nor
// tires them and stores nothing, and must not decide an outcome.
func (o *Object) known(ctx Context, skills map[string]bool) float64 {
	if len(skills) == 0 {
		return 0
	}
	total := 0.0
	for _, name := range slices.Sorted(maps.Keys(skills)) {
		skill := o.Unsafe.Skills[name]
		total += skill.practicalPostForget(ctx)
	}
	return total / float64(len(skills))
}

// sum adds up damage amounts. It walks the types in sorted order, because
// the order of adding floats can change the last bit of the result, and
// that would let equal weapons swap places between calls.
func sum(damage map[string]float64) float64 {
	total := 0.0
	for _, damageType := range slices.Sorted(maps.Keys(damage)) {
		total += damage[damageType]
	}
	return total
}

// handicap adds a handicap to every attack but the main one, with its
// penalty counted once for each thing the fighter does beyond the first.
func (o *Object) handicap(ctx Context, attacks map[string]Attack, each Requirement, extra int) {
	if extra <= 0 || !each.Challenge.HasChallenge() {
		return
	}
	each.Penalty *= float64(extra)
	main, _ := o.MainAttack(ctx, attacks)
	for part, attack := range attacks {
		if part == main {
			continue
		}
		attack.Handicaps = append(slices.Clone(attack.Handicaps), each)
		attacks[part] = attack
	}
}
