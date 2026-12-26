package structs

import (
	"maps"
	"math"
	"slices"
)

// weaponSource is one thing a fighter can fight with right now.
type weaponSource struct {
	// part is the first part using it, in sorted order.
	part   string
	weapon WeaponConfig
	gear   Gear
	// penalty is in levels, for holding parts the weapon wants and lacks.
	penalty float64
	// heavier is how many levels harder every effort roll with it is, for
	// the same reason: the work of all the hands falls on those left.
	heavier float32
	// attacks is whether the fighter attacks with it, not only defends.
	attacks bool
}

// usable reports whether a part is on the body and working. A part works
// only if every part between it and the root does: a hand on a disabled arm
// holds nothing.
func (o *Object) usable(cfg BodyConfig, partID string) bool {
	part, found := cfg.Parts[partID]
	if !found || o.severed(cfg, partID) {
		return false
	}
	if left, _ := o.partHealth(partID, part); left <= 0 {
		return false
	}
	return part.Parent == "" || o.usable(cfg, part.Parent)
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
	holders, attacks := map[*Object]int{}, map[*Object]bool{}
	first := map[*Object]string{}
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
			if holders[item]++; holders[item] == 1 {
				first[item] = partID
				items = append(items, item)
			}
		case item == nil && part.NaturalAttack != "":
			if weapon, found := ctx.ServerConfig().GetWeaponConfig(part.NaturalAttack); found {
				sources = append(sources, weaponSource{part: partID, weapon: weapon, attacks: on(partID)})
			}
		}
	}
	for _, item := range items {
		weapon, found := ctx.ServerConfig().GetWeaponConfig(item.Unsafe.WeaponConfigID)
		gear := Gear{Item: item, ConditionPenalty: weapon.ConditionPenalty}
		if !found || gear.Broken() {
			continue
		}
		wanted := max(1, weapon.Hands)
		missing := max(0, wanted-holders[item])
		sources = append(sources, weaponSource{
			part: first[item], weapon: weapon, gear: gear,
			penalty: weapon.HandPenalty * float64(missing),
			heavier: float32(10 * math.Log10(float64(wanted)/float64(wanted-missing))),
			attacks: attacks[item],
		})
	}
	return sources
}

// Kit works out what a fighter can attack and defend with right now, from
// their body and what their parts hold. held maps a body part to the item in
// it; an item held in two hands is under both. aims maps each part the
// fighter attacks with to the ID of its target; nil means every part that
// can attack, at one target.
//
// attacks has the default attack of each weapon in use, keyed by the first
// part that holds it. A fighter attacking with more than one part gets the
// body type's multi-wield handicap on each attack, once per extra part, and
// one aiming at more than one target its multi-target handicap, once per
// extra target. Every attack and the defences carry the fighter's stance,
// every attack the parts they aim at and the defences the parts they
// protect.
// defences has the best
// parry and the best block among everything held, attacking or not; dodge
// and armour are for the caller to add.
//
// A weapon held in fewer parts than it wants works at a penalty, and its
// effort challenges are harder in proportion: one hand doing the work of two
// faces twice the challenge. A disabled
// or severed part holds and attacks with nothing, so a fighter who loses a
// hand keeps a two-handed sword in the other, at that penalty.
func (o *Object) Kit(ctx Context, held map[string]*Object, aims map[string]string) (attacks map[string]Attack, defences Defences) {
	attacks = map[string]Attack{}
	cfg, ok := o.bodyConfig(ctx)
	if !ok {
		return attacks, defences
	}
	better := func(candidate, best Defence) bool {
		return len(candidate.Skills) > 0 &&
			(len(best.Skills) == 0 || candidate.Bonus-candidate.penalty() > best.Bonus-best.penalty())
	}
	for _, source := range o.weaponSources(ctx, cfg, held, aims) {
		if attack, found := source.weapon.Attacks[source.weapon.Default]; found && source.attacks {
			attack.Weapon, attack.Penalty = source.gear, source.penalty
			attack.Effort.Level += source.heavier
			attacks[source.part] = attack
		}
		parry, block := source.weapon.Parry, source.weapon.Block
		parry.Gear, block.Gear = source.gear, source.gear
		parry.Bonus -= source.penalty
		block.Bonus -= source.penalty
		parry.Effort.Level += source.heavier
		block.Effort.Level += source.heavier
		if better(parry, defences.Parry) {
			defences.Parry = parry
		}
		if better(block, defences.Block) {
			defences.Block = block
		}
	}
	targets := map[string]bool{}
	for _, target := range aims {
		targets[target] = true
	}
	defences.Protect = cfg.Protect
	defences.Protect.Parts, defences.Protect.Strength = o.Unsafe.ProtectedParts, float64(o.Unsafe.ProtectStrength)
	for part, attack := range attacks {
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
	handicap(attacks, cfg.MultiWield, cfg.MultiWieldPenalty, len(attacks)-1)
	handicap(attacks, cfg.MultiTarget, cfg.MultiTargetPenalty, len(targets)-1)
	return attacks, defences
}

// handicap adds a handicap to every attack, once for each thing the fighter
// does beyond the first.
func handicap(attacks map[string]Attack, challenge Challenge, penalty float64, extra int) {
	if extra <= 0 || !challenge.HasChallenge() {
		return
	}
	for part, attack := range attacks {
		attack.Handicaps = append(slices.Clone(attack.Handicaps), Handicap{Challenge: challenge, Penalty: penalty * float64(extra)})
		attacks[part] = attack
	}
}
