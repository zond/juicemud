package structs

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// walked adds how far everybody has moved since they were last seen to
// the metres they have moved since their last attack. Nobody turns
// between two events, so what lies between two places is the way gone.
func (p *pass) walked(ctx Context) {
	for _, x := range p.fighters {
		if _, found := p.Plane[x.id]; found {
			at := p.Plane.At(ctx, x.id)
			x.Moved, x.At = x.Moved+math.Hypot(at.X-x.At.X, at.Y-x.At.Y), at
		}
	}
}

// enter brings a fighter who is not on the plane onto it, to fight
// toward.
func (p *pass) enter(ctx Context, who, toward *combatant) {
	if _, found := p.Plane[who.id]; found {
		return
	}
	if p.Enter != nil {
		p.Enter(ctx, who.id, toward.id)
	}
	if _, found := p.Plane[who.id]; !found {
		if _, found := p.Plane[toward.id]; !found {
			p.Plane[toward.id] = Place{}
		}
		at := p.Plane.At(ctx, toward.id)
		at.X += ctx.ServerConfig().GetCombatRules().Start
		p.Plane[who.id] = Place{At: at}
	}
	who.At = p.Plane.At(ctx, who.id)
}

// arrive brings onto the plane everybody who aims at somebody, and
// everybody somebody aims at, in the order they joined: first each to
// fight toward the one they contest distance with, then those that
// somebody contests distance with, toward that one, and then the rest,
// whom only a second weapon is aimed at. So nobody is placed for
// somebody's off hand who has an opponent of their own. After it,
// whoever the fight measures a distance between is on the plane.
func (p *pass) arrive(ctx Context) {
	for _, x := range p.fighters {
		if target := p.contests(x); target != nil {
			p.enter(ctx, x, target)
		}
	}
	for _, x := range p.fighters {
		if target := p.contests(x); target != nil {
			p.enter(ctx, target, x)
		}
	}
	for _, x := range p.fighters {
		for _, part := range slices.Sorted(maps.Keys(x.Targets)) {
			if target := p.by[x.Targets[part]]; target != nil {
				p.enter(ctx, x, target)
				p.enter(ctx, target, x)
			}
		}
	}
}

// reach is how far the fighter's leading attack reaches, 0 without one.
func (x *combatant) reach(ctx Context) float64 {
	if attack, armed := x.Attacks[x.Lead]; armed {
		return attack.Reach(ctx)
	}
	return 0
}

// contests is the one opponent the fighter contests distance with: the
// target of their leading attack.
func (p *pass) contests(x *combatant) *combatant {
	return p.by[x.Targets[x.Lead]]
}

// holds is how far the fighter's attacks aimed at one who flees are in
// their way, 0 if none is.
func (x *combatant) holds(ctx Context, fleer *combatant) float64 {
	furthest := 0.0
	for part, attack := range x.Attacks {
		if x.Targets[part] == fleer.id {
			furthest = max(furthest, attack.Reach(ctx))
		}
	}
	return furthest
}

// faces is how far the weapon of an opponent is in the fighter's way:
// their leading attack, or for one who flees whatever is aimed at them.
func (x *combatant) faces(ctx Context, opponent *combatant) float64 {
	if x.Fleeing {
		return opponent.holds(ctx, x)
	}
	return opponent.reach(ctx)
}

// footing is what the fighter wants of the distance to an opponent now
// at distance: the best distance of their leading attack, or to get
// further away if they flee. moves is whether they move for the
// opponent at all.
func (x *combatant) footing(ctx Context, opponent *combatant, distance float64) (footing Footing, moves bool) {
	footing.Reach = x.faces(ctx, opponent)
	if x.Fleeing {
		footing, moves = x.Object.Retreating(ctx, distance, footing.Reach, x.Margin), true
	} else if attack, found := x.Attacks[x.Lead]; found {
		reach := footing.Reach
		footing = x.Object.Footing(ctx, attack.Distance)
		footing.Reach = reach
		// One whose attack is spoilt by moving stands still while the
		// target is in reach, and so lets the opponent pick the distance.
		// One who kites stands only until the target is nearer than the
		// attack's best distance, and then backs away.
		moves = attack.MovePenalty <= 0 || !attack.Reaches(ctx, distance) || x.Kites && distance < Within(attack.Distance, distance)
	}
	footing.Effort = x.Defences.Effort
	return footing, moves
}

// pursuers are those who aim at a fighter, the nearest first: that is
// the one they run from if they flee.
func (p *pass) pursuers(ctx Context, x *combatant) []*combatant {
	var pursuers []*combatant
	for _, enemy := range p.fighters {
		for part := range enemy.Attacks {
			if enemy.Targets[part] == x.id {
				pursuers = append(pursuers, enemy)
				break
			}
		}
	}
	slices.SortStableFunc(pursuers, func(a, b *combatant) int {
		return cmp.Compare(Within(p.Plane.Distance(ctx, x.id, a.id), p.Plane.Distance(ctx, x.id, b.id)), p.Plane.Distance(ctx, x.id, b.id))
	})
	return pursuers
}

// holding is Holding for one who is in the fight.
func (p *pass) holding(ctx Context, x *combatant) []*combatant {
	return slices.DeleteFunc(p.pursuers(ctx, x), func(enemy *combatant) bool {
		return Clear(p.Plane.Distance(ctx, x.id, enemy.id), enemy.holds(ctx, x), x.Margin)
	})
}

// partner is Partner for one who is in the fight.
func (p *pass) partner(ctx Context, x *combatant) *combatant {
	// While footwork decides, it is the one they struggle with, whatever
	// they want next.
	if p.Plane.Contested(ctx, x.id) {
		return p.by[x.Wish.Partner]
	}
	if !x.Fleeing {
		return p.contests(x)
	}
	pursuers := p.holding(ctx, x)
	if kept := p.by[x.Wish.Partner]; ctx.Now().Before(x.Keep) && x.Wish.Fleeing && slices.Contains(pursuers, kept) {
		return kept
	}
	if len(pursuers) > 0 {
		return pursuers[0]
	}
	return nil
}

// steering is the working out of everybody's movement at one time.
type steering struct {
	wishes   map[*combatant]wish
	partners map[*combatant]*combatant
	footings map[*combatant]Footing
	due      map[*combatant]bool
}

// mutual says a fighter and their partner move for each other.
func (s steering) mutual(x *combatant) bool {
	partner := s.partners[x]
	return partner != nil && s.partners[partner] == x && s.wishes[x].Moves && s.wishes[partner].Moves
}

// wishes works out what everybody wants now, and marks those whose
// movement must be worked out anew: whose time for it has come, who
// want something else than when it was last worked out, or who move
// for one of these.
//
// One whose movement footwork decided wants what they wanted then until
// its time is up, see Plane.Contested: only then is it worked out anew,
// and that is the one place footwork can be rolled again between the
// two. So footwork is rolled when two who move for each other want the
// distance changed different ways, one of them is pressed, and no
// struggle between them stands, see Plane.Move. Everything else that is
// worked out anew rolls a pace at the most.
func (p *pass) wishes(ctx Context) steering {
	s := steering{map[*combatant]wish{}, map[*combatant]*combatant{}, map[*combatant]Footing{}, map[*combatant]bool{}}
	for _, x := range p.fighters {
		partner := p.partner(ctx, x)
		if p.Plane.Contested(ctx, x.id) {
			s.wishes[x], s.partners[x] = x.Wish, partner
			continue
		}
		w := wish{Fleeing: x.Fleeing}
		if partner != nil {
			w.Partner = partner.id
			footing, moves := x.footing(ctx, partner, p.Plane.Distance(ctx, x.id, partner.id))
			// Not the reach of the footing: that is the distance itself
			// when the two are a hair from the edge, see alike.
			s.footings[x], w.Moves, w.Reach = footing, moves, x.faces(ctx, partner)
			if !x.Fleeing {
				w.Distance = x.Attacks[x.Lead].Distance
			}
		}
		s.wishes[x], s.partners[x] = w, partner
		s.due[x] = w != x.Wish || !x.Look.IsZero() && !ctx.Now().Before(x.Look)
	}
	for again := true; again; {
		again = false
		for _, x := range p.fighters {
			if partner := s.partners[x]; !s.due[x] && partner != nil && s.due[partner] {
				s.due[x], again = true, true
			}
		}
	}
	return s
}

// paced acts on the speed of a fighter who could go by the share was of
// it before something happened to them, see Object.Slowed: a blow, or a
// hold that was let go.
func (p *pass) paced(ctx Context, x *combatant, was float64) {
	if x.Object.going(ctx) != was {
		p.pace(ctx, x)
	}
}

// pace has a fighter whose speed has changed at once go on by the speed
// they have now, see Plane.Slow, and has their movement and that of
// those who move for them worked out anew when the fight is next
// settled: but not of any of these whose movement footwork decided.
// That stands, and nothing is rolled for it: one who is held fast in a
// struggle is only stopped. One who has passed out struggles no more,
// and the one they struggled with is worked out anew too.
//
// One who stands and can move as before has nothing to be worked out:
// they are where they want to be, or cannot get there for something
// else.
func (p *pass) pace(ctx Context, x *combatant) {
	could := x.Mobile
	x.Mobile = x.Object.Mobile(ctx)
	place, found := p.Plane[x.id]
	if !found || !place.underWay(ctx.Now()) && x.Mobile == could {
		return
	}
	if x.Object.Unconscious(ctx) {
		p.part(x.id, ctx.Now())
	}
	p.Plane.Slow(ctx, x.Object)
	for _, y := range p.fighters {
		if (y == x || y.Wish.Partner == x.id) && !p.Plane.Contested(ctx, y.id) {
			y.Look = ctx.Now()
		}
	}
}

// thresholds acts on the speed of those for whom it has changed at once
// without the Fight doing it. One who can move and could not, or cannot
// and could, is acted on whenever the fight is settled. One who is on
// their way by another share of their speed than they have is acted on
// when there is a reason to look: an effect that slowed them was to
// run out now, or the caller said that something has changed. Speed
// that changes by degrees with time, as a leg heals, is no reason: it
// is read when a movement is worked out for another.
func (p *pass) thresholds(ctx Context) {
	for _, x := range p.fighters {
		place := p.Plane[x.id]
		look := p.told || !x.Slows.IsZero() && !ctx.Now().Before(x.Slows)
		other := look && place.velocity(ctx.Now()) != (Point{}) && place.Left > 0 && place.Left != x.Object.going(ctx)
		if other || x.Object.Mobile(ctx) != x.Mobile {
			p.pace(ctx, x)
		}
	}
	p.told = false
}

// wakes notes when the speed of each fighter next changes at once with
// nothing else happening, for the fight to be looked at then, see
// horizon and thresholds. It is done last when the fight is settled:
// settling lets go of holds.
func (p *pass) wakes(ctx Context) {
	for _, x := range p.fighters {
		_, x.Slows = x.Object.Slowed(ctx)
		x.Stirs = time.Time{}
		if !x.Object.Mobile(ctx) {
			x.Stirs = x.Object.stirs(ctx)
		}
	}
}

// steer works out anew the movement of everybody for whom it must be,
// see wishes. Two who move for each other are worked out together.
func (p *pass) steer(ctx Context, rng *rand.Rand) {
	s := p.wishes(ctx)
	// Pairs first, and then each after the one they move for, so that
	// everybody finds their partner moving as they will. Those who move
	// for each other in a ring have no such order, and are taken as
	// they come. One who stands waits for nobody.
	for _, paired := range []bool{true, false} {
		for waited := false; ; {
			progress, waiting := false, false
			for _, x := range p.fighters {
				if !s.due[x] || s.mutual(x) != paired {
					continue
				}
				if !paired && !waited && s.wishes[x].Moves && s.due[s.partners[x]] {
					waiting = true
					continue
				}
				progress = true
				p.move(ctx, x, s, paired, rng)
			}
			if !waiting {
				break
			}
			waited = !progress
		}
	}
}

// move works out anew the movement of one fighter, and of their partner
// with them if the two are a pair.
func (p *pass) move(ctx Context, x *combatant, s steering, paired bool, rng *rand.Rand) {
	w, partner := s.wishes[x], s.partners[x]
	moved := []*combatant{x}
	var theirs *Footing
	if paired {
		footing := s.footings[partner]
		moved, theirs = append(moved, partner), &footing
	}
	for _, m := range moved {
		// What footwork decided for two ends for both at once, see
		// Fight.part. Were it to end for one, the other would be worked
		// out here as wanting nothing.
		if p.Plane.Contested(ctx, m.id) {
			panic("structs: the movement of " + m.id + " is worked out anew while footwork decides it")
		}
		m.Turned = s.partners[m] != nil && s.footings[m].Turned(p.Plane.Distance(ctx, m.id, s.partners[m].id))
	}
	look := time.Time{}
	if w.Moves {
		mine := s.footings[x]
		mine.Turn = p.turn(ctx, x, s.partners)
		if paired {
			theirs.Turn = p.turn(ctx, partner, s.partners)
		}
		look = p.Plane.Move(Act(ctx), x.Object, partner.Object, mine, theirs, rng)
	} else {
		p.Plane.Stand(ctx, x.id)
	}
	for _, m := range moved {
		if s.wishes[m].Partner != m.Wish.Partner || s.wishes[m].Fleeing != m.Wish.Fleeing || !ctx.Now().Before(m.Keep) {
			m.Keep = ctx.Now().Add(ctx.ServerConfig().GetCombatRules().Step.Duration())
		}
		s.due[m], m.Wish, m.Look = false, s.wishes[m], look
	}
}

// turn is the Footing.Turn of a fighter who moves for a partner, with
// partners saying whom everybody moves for. One who flees goes the way
// that keeps them furthest from all who hold them. Any other spreads
// out around the partner with the others who move for the same one and
// do not flee, unless the partner has turned to run: there is no
// getting round a runner, only after them. In front is the one the
// partner moves for, whoever that is, or else the first of the others.
// It is no part of the wish: who stands where changes all the time, and
// the movement of everybody would be worked out anew at every event.
func (p *pass) turn(ctx Context, x *combatant, partners map[*combatant]*combatant) float64 {
	partner := partners[x]
	ways := func(from *combatant, to []*combatant) []Point {
		result := []Point{}
		for _, other := range to {
			result = append(result, p.Plane.Way(ctx, from.id, other.id))
		}
		return result
	}
	if x.Fleeing {
		rest := slices.DeleteFunc(p.holding(ctx, x), func(holder *combatant) bool { return holder == partner })
		return Escape(ways(x, []*combatant{partner})[0], ways(x, rest))
	}
	if partner.Turned {
		return 0
	}
	var ring []*combatant
	if faced := partners[partner]; faced != nil {
		ring = append(ring, faced)
	}
	for _, mate := range p.fighters {
		if !mate.Fleeing && partners[mate] == partner && !slices.Contains(ring, mate) {
			ring = append(ring, mate)
		}
	}
	own := slices.Index(ring, x)
	around := ways(partner, ring)
	return Flank(around[0], around[own], slices.Delete(slices.Clone(around), own, own+1))
}

// horizon is when the fight next needs looking at for something else
// than a blow that lands. It is the earliest of these, and no time if
// there is none:
//
//   - the time somebody's movement is to be worked out again,
//   - the end of the time one who flees keeps a pursuer for,
//   - a change of somebody's speed at a time known ahead, and the time
//     one who cannot move, or has passed out, first has the use of a
//     part again by healing,
//   - the time somebody's wounds will have killed them,
//   - two who move coming to a distance at which something changes: a
//     pursuer comes near enough to hold anew one who was clear, a target
//     comes into reach of a free weapon or to the distance one who kites
//     keeps, or one who is held gets out of reach of the hand that holds
//     them.
func (p *pass) horizon(ctx Context) time.Time {
	var at time.Time
	sooner := func(t time.Time) {
		if at.IsZero() || t.Before(at) {
			at = t
		}
	}
	when := func(x *combatant, other string, distance float64) {
		if t, found := p.Plane.When(ctx, x.id, other, distance); found {
			sooner(t)
		}
	}
	for _, x := range p.fighters {
		if !x.Look.IsZero() {
			sooner(x.Look)
		}
		// One who flees picks whom to run from anew when the time they
		// keep a pursuer for is up.
		if x.Fleeing && ctx.Now().Before(x.Keep) {
			sooner(x.Keep)
		}
		for _, wake := range []time.Time{x.Slows, x.Stirs, x.Object.bleedsOut(ctx)} {
			if !wake.IsZero() {
				sooner(wake)
			}
		}
		// One who is clear and has stayed is held anew when a pursuer
		// comes nearer than they had to get away to. At that distance
		// itself they are still clear, see Clear, so it is the first
		// distance that is not taken for it, see Within.
		if x.Clear {
			for _, pursuer := range p.pursuers(ctx, x) {
				if holds := pursuer.holds(ctx, x); holds > 0 {
					when(x, pursuer.id, holds+x.Margin-2*hair)
				}
			}
		}
		for part, attack := range x.Attacks {
			// A free weapon begins a blow when its target comes into
			// reach. One who stands to shoot does so from there, and one
			// who kites backs away from their best distance.
			if _, busy := x.Blows[part]; !busy || attack.MovePenalty > 0 {
				when(x, x.Targets[part], attack.Range(ctx))
			}
			if x.Kites && attack.MovePenalty > 0 {
				when(x, x.Targets[part], attack.Distance)
			}
			// A hand lets go as the one it holds gets out of its reach,
			// see loosen: at the first distance that is.
			if target := p.gripped(x, part); target != nil {
				when(x, target.id, beyond(attack.Range(ctx)))
			}
		}
	}
	return at
}

// facing is the way a fighter faces: the way they go if they have
// turned to run, and else towards the one they move for. It is no way
// for one who moves for nobody.
func (p *pass) facing(ctx Context, x *combatant) Point {
	if x.Turned {
		return p.Plane.Going(ctx, x.id)
	}
	if faced := p.partner(ctx, x); faced != nil {
		return p.Plane.Way(ctx, x.id, faced.id)
	}
	return Point{}
}
