package structs

import (
	"maps"
	"math/rand/v2"
	"slices"
	"time"
)

// due is a blow about to land.
type due struct {
	fighter *combatant
	part    string
}

// landing returns the blows that land first, one of each fighter at
// the most, and when.
func (p *pass) landing() (tied []due, at time.Time) {
	for _, x := range p.fighters {
		part, lands, found := x.nextBlow()
		switch {
		case !found:
		case len(tied) == 0 || lands.Before(at):
			tied, at = []due{{x, part}}, lands
		case lands.Equal(at):
			tied = append(tied, due{x, part})
		}
	}
	return tied, at
}

// nextBlow returns the part and landing time of the fighter's earliest
// blow.
func (x *combatant) nextBlow() (part string, at time.Time, found bool) {
	for _, candidate := range slices.Sorted(maps.Keys(x.Blows)) {
		if !found || x.Blows[candidate].Lands.Before(at) {
			part, at, found = candidate, x.Blows[candidate].Lands, true
		}
	}
	return part, at, found
}

// bleed brings every body up to date, and takes out and returns those
// who bled to death.
func (p *pass) bleed(ctx Context) []FightEvent {
	for _, x := range p.fighters {
		x.Object.SettleBody(ctx)
	}
	return p.bury(ctx, true)
}

// bury takes out and returns those who are dead, as having bled to
// death or not.
func (p *pass) bury(ctx Context, bled bool) []FightEvent {
	var events []FightEvent
	for _, x := range slices.Clone(p.fighters) {
		if x.Object.Dead() {
			p.leave(ctx, x)
			events = append(events, Died{Fighter: x.id, Bled: bled})
		}
	}
	return events
}

// letGo ends the hold a part has on its target, see Gear.LetGo.
func (p *pass) letGo(ctx Context, x *combatant, part string) {
	old := p.by[x.Targets[part]]
	if old == nil {
		return
	}
	holder, held := x.Object.going(ctx), old.Object.going(ctx)
	x.gear(part).LetGo(x.Object, old.Object)
	p.paced(ctx, x, holder)
	p.paced(ctx, old, held)
}

// gear is what a part holds somebody with, see Gear.LetGo: the item in
// it, or the bare part.
func (x *combatant) gear(part string) Gear {
	if item := x.Held[part]; item != nil {
		return Gear{Item: item}
	}
	return Gear{Part: part}
}

// ready works out what the fighter attacks with right now, and whom. A
// blow with a part that no longer attacks or attacks with something
// else is given up.
func (p *pass) ready(ctx Context, x *combatant) {
	x.Fleeing = x.flees(ctx)
	aims := p.aims(x)
	x.arm(ctx, aims)
	p.retarget(ctx, x, aims)
	x.Lead, _ = x.Object.MainAttack(ctx, x.Attacks)
	maps.DeleteFunc(x.Blows, func(part string, begun Swing) bool {
		attack, found := x.Attacks[part]
		return !found || !begun.Of(attack)
	})
}

// aims is whom each part of a fighter is aimed at, of those in the
// fight.
func (p *pass) aims(x *combatant) map[string]string {
	aims := map[string]string{}
	for part, target := range x.Aims {
		if p.by[target] != nil {
			aims[part] = target
		}
	}
	return aims
}

// arm works out what the fighter attacks and defends with, for what
// their parts are aimed at. One who has passed out does neither, and
// one who flees only defends.
func (x *combatant) arm(ctx Context, aims map[string]string) {
	x.Attacks = map[string]Attack{}
	if !x.Object.Unconscious(ctx) {
		attacks, defences := x.Object.Kit(ctx, x.Held, x.Worn, aims, x.Uses)
		x.Defences = defences
		if !x.Fleeing {
			x.Attacks = attacks
		}
	}
}

// retarget has the parts that attack aimed at whom aims says. A part
// that no longer attacks, or has turned to somebody else, lets go of
// whom it held: its fighter has passed out or turned to run, or it is
// lost. A blow at somebody else than the part is aimed at now is given
// up.
func (p *pass) retarget(ctx Context, x *combatant, aims map[string]string) {
	for part, old := range x.Targets {
		if _, attacks := x.Attacks[part]; !attacks || aims[part] != old {
			p.letGo(ctx, x, part)
		}
		// A new target costs the attack its tempo.
		if aims[part] != old {
			delete(x.Blows, part)
		}
	}
	x.Targets = map[string]string{}
	for part := range x.Attacks {
		x.Targets[part] = aims[part]
	}
}

// flees is whether the fighter is getting out of the fight now. One who
// cannot move cannot flee, and fights on where they are until they can
// again.
func (x *combatant) flees(ctx Context) bool {
	return x.Flees && x.Object.Mobile(ctx)
}

// readied makes everybody ready, and again each whom that has changed
// things for: a hand that lets go frees the one it held to flee,
// whoever joined first, and one who flees lets go in turn. Letting go
// takes nobody's freedom to move, so it comes to an end.
func (p *pass) readied(ctx Context) {
	for first := true; ; first = false {
		again := false
		for _, x := range p.fighters {
			if first || x.flees(ctx) != x.Fleeing {
				p.ready(ctx, x)
				again = true
			}
		}
		if !again {
			break
		}
	}
}

// loosen has every hand let go of one it holds who is further off than
// the hand's attack reaches, whatever that attack is now, see
// Gear.LetGo: nobody walks off with a grip on somebody who stays. What
// was thrown is in no hand. It is done when the fight is settled, and
// horizon has the fight looked at as the two get that far apart.
func (p *pass) loosen(ctx Context) {
	for _, x := range p.fighters {
		for part, attack := range x.Attacks {
			if target := p.gripped(x, part); target != nil && !attack.Reaches(ctx, p.Plane.Distance(ctx, x.id, target.id)) {
				p.letGo(ctx, x, part)
			}
		}
	}
}

// gripped is the one a part of a fighter attacks and has a hold on with
// what is in it, and nobody if it has none, or its attack flies.
func (p *pass) gripped(x *combatant, part string) *combatant {
	attack, target := x.Attacks[part], p.by[x.Targets[part]]
	if target == nil || attack.missile() || !x.gear(part).holds(x.Object, target.Object) {
		return nil
	}
	return target
}

// begin starts every blow whose weapon is free and whose target is in
// reach.
func (p *pass) begin(ctx Context, rng *rand.Rand) {
	for _, x := range p.fighters {
		for _, part := range slices.Sorted(maps.Keys(x.Attacks)) {
			attack, target := x.Attacks[part], p.by[x.Targets[part]]
			if _, busy := x.Blows[part]; busy || !attack.Reaches(ctx, p.Plane.Distance(ctx, x.id, target.id)) {
				continue
			}
			// A blow that begins later than the last one landed is an
			// action of its own.
			act := Act(ctx)
			if last, found := x.landed[part]; found && last.at.Equal(ctx.Now()) {
				act = last.act
			}
			// What was ready before the fight takes no time and no work.
			var begun Blow
			if !x.Drawn || !ctx.Now().Equal(p.began) || x.Drew[part] {
				begun = attack.Begin(act, x.Object, target.id, rng)
			}
			x.Blows[part], x.Drew[part] = Swing{Blow: begun, Lands: ctx.Now().Add(begun.Took), With: itemID(attack.Weapon.Item)}, true
		}
		clear(x.landed)
	}
}

// strike is Strike for an attacker who is in the fight.
func (p *pass) strike(ctx Context, attacker *combatant, part string, rng *rand.Rand) []FightEvent {
	defender := p.by[attacker.Targets[part]]
	attack, armed := attacker.Attacks[part]
	if defender == nil || !armed {
		return nil
	}
	p.settled = false
	wasOut := defender.Object.Unconscious(ctx)
	act := Act(ctx)
	distance := p.Plane.Distance(ctx, attacker.id, defender.id)
	attack.Moved = attacker.Moved
	// What a fighter parries with depends on which of their weapons is
	// open at this moment, so it is worked out as the blow lands.
	_, defender.Defences = defender.Object.Kit(ctx, defender.Held, defender.Worn, nil, nil)
	defender.Defences.Side = Side(p.facing(ctx, defender), p.Plane.Way(ctx, defender.id, attacker.id))
	// Up to date first, so that what healing has given back since is not
	// taken for what the blow did.
	attacker.Object.SettleBody(ctx)
	defender.Object.SettleBody(ctx)
	struck, took := attacker.Object.going(ctx), defender.Object.going(ctx)
	result := attack.Resolve(act, attacker.Object, defender.Object, defender.Defences, attacker.Blows[part].Blow, distance, rng)
	p.paced(ctx, attacker, struck)
	p.paced(ctx, defender, took)
	delete(attacker.Blows, part)
	attacker.landed[part] = landing{act, ctx.Now()}
	attacker.Moved = 0
	events := []FightEvent{Struck{Attacker: attacker.id, Defender: defender.id, Part: part, Attack: attack, Distance: distance, Result: result}}
	if result.Severed {
		p.shed(ctx, defender, result.Part)
	}
	switch {
	case defender.Object.Dead():
		p.leave(ctx, defender)
		events = append(events, Died{Fighter: defender.id, Helpless: wasOut})
	case !wasOut && defender.Object.Unconscious(ctx):
		events = append(events, PassedOut{Fighter: defender.id})
	}
	return events
}

// shed has a fighter let go of whom they held with a part that was cut
// off, and with the parts below it, while what was in them is still
// known.
func (p *pass) shed(ctx Context, x *combatant, cut string) {
	cfg, _ := x.Object.bodyConfig(ctx)
	for part := range x.Targets {
		if cfg.Under(part, cut) {
			p.letGo(ctx, x, part)
		}
	}
}
