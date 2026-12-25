package structs

import (
	"maps"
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
}

// usable reports whether a part is on the body and working.
func (o *Object) usable(cfg BodyConfig, partID string) bool {
	part, found := cfg.Parts[partID]
	if !found || o.severed(cfg, partID) {
		return false
	}
	left, _ := o.partHealth(partID, part)
	return left > 0
}

// weaponSources lists what the fighter can fight with: each weapon held in
// at least one working part, and the natural attack of each working part
// that holds nothing. A part holding something that is not a weapon is busy.
func (o *Object) weaponSources(ctx Context, cfg BodyConfig, held map[string]*Object) []weaponSource {
	var sources []weaponSource
	holders := map[*Object]int{}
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
			if holders[item]++; holders[item] == 1 {
				first[item] = partID
				items = append(items, item)
			}
		case item == nil && part.NaturalAttack != "":
			if weapon, found := ctx.ServerConfig().GetWeaponConfig(part.NaturalAttack); found {
				sources = append(sources, weaponSource{part: partID, weapon: weapon})
			}
		}
	}
	for _, item := range items {
		weapon, found := ctx.ServerConfig().GetWeaponConfig(item.Unsafe.WeaponConfigID)
		gear := Gear{Item: item, ConditionPenalty: weapon.ConditionPenalty}
		if !found || gear.Broken() {
			continue
		}
		missing := max(1, weapon.Hands) - holders[item]
		sources = append(sources, weaponSource{
			part: first[item], weapon: weapon, gear: gear,
			penalty: weapon.HandPenalty * float64(max(0, missing)),
		})
	}
	return sources
}

// Kit works out what a fighter can attack and defend with right now, from
// their body and what their parts hold. held maps a body part to the item in
// it; an item held in two hands is under both.
//
// attacks has the default attack of each weapon, keyed by the first part
// that uses it. defences has the best parry and the best block on offer;
// dodge and armour are for the caller to add.
//
// A weapon held in fewer parts than it wants works at a penalty. A disabled
// or severed part holds and attacks with nothing, so a fighter who loses a
// hand keeps a two-handed sword in the other, at that penalty.
func (o *Object) Kit(ctx Context, held map[string]*Object) (attacks map[string]Attack, defences Defences) {
	attacks = map[string]Attack{}
	cfg, ok := o.bodyConfig(ctx)
	if !ok {
		return attacks, defences
	}
	better := func(candidate, best Defence) bool {
		return len(candidate.Skills) > 0 &&
			(len(best.Skills) == 0 || candidate.Bonus-candidate.penalty() > best.Bonus-best.penalty())
	}
	for _, source := range o.weaponSources(ctx, cfg, held) {
		if attack, found := source.weapon.Attacks[source.weapon.Default]; found {
			attack.Weapon, attack.Penalty = source.gear, source.penalty
			attacks[source.part] = attack
		}
		parry, block := source.weapon.Parry, source.weapon.Block
		parry.Gear, block.Gear = source.gear, source.gear
		parry.Bonus -= source.penalty
		block.Bonus -= source.penalty
		if better(parry, defences.Parry) {
			defences.Parry = parry
		}
		if better(block, defences.Block) {
			defences.Block = block
		}
	}
	return attacks, defences
}
