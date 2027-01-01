package structs

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Fighter is what whoever runs a fight says of one fighter in it. They
// give it anew with every call, see Fight: the Fight keeps none of it,
// so what it is given is always what is true now.
type Fighter struct {
	// Object is the fighter. Its ID is their name in the fight and their
	// place on the plane.
	Object *Object
	// Held is the item in each body part and Worn the armour on each,
	// as for Object.Kit. The Fight owns no inventory: whoever runs it
	// takes out what was thrown, see Struck, and what fell with a part
	// that was cut off. Before a part that holds somebody picks
	// something up or puts down what it held, they have it let go, see
	// Gear.LetGo.
	Held map[string]*Object
	Worn map[string][]Armour
	// Uses names the attack a part makes, as for Object.Kit.
	Uses map[string]string
	// Aims is the ID of whom each part that attacks is aimed at. A part
	// that is not in it does not attack, and one aimed at somebody who
	// is not in the fight is aimed at nobody.
	Aims map[string]string
	// Flees says the fighter wants out of the fight. They then attack
	// nobody and get away from all who aim a weapon in the hand at
	// them, while they can move. Margin is how many metres beyond the
	// reach of each they must be before they are clear, see
	// Object.Retreating.
	Flees  bool
	Margin float64
	// Kites makes the fighter keep to the best distance of an attack
	// that is spoilt by moving, and back away from a target who comes
	// nearer, instead of standing while the target is in reach.
	Kites bool
	// Drawn says the fighter came with their attacks ready: a blow they
	// begin in the instant the fight began, the first with its part,
	// lands at once and is no work. It is an arrow already on the
	// string.
	Drawn bool
}

// member is what a Fight remembers of one fighter: what it must have
// stored to go on after a restart, and what it works out anew each time
// it is settled.
type member struct {
	memory
	kit
}

// memory is what must outlast the server: plain data that names other
// fighters by their ID.
type memory struct {
	// Targets is the ID of whom each part that attacks was aimed at when
	// the fight was last settled, empty for one who has left since.
	Targets map[string]string
	// Blows are the blows the fighter has begun, by the part that
	// attacks.
	Blows map[string]Swing
	// Moved is how many metres the fighter has moved since their last
	// attack, up to At, where they were when the fight was last looked
	// at.
	Moved float64
	At    Point
	// Wish is what the fighter's movement was last worked out for, and
	// Look when it is worked out again at the latest: now, for one
	// whose speed has changed, see pass.pace. Turned is whether they
	// had turned to run then, see Footing.Turned. It is no part of the
	// wish: Plane.Move looks again when getting out of a reach or into
	// one changes how a fighter moves, and one who won their way out by
	// footwork goes on to where they won before they turn. Of those who
	// move for each other in a ring, see pass.steer, one may so read
	// what another did before this working out. Keep is until when one
	// who flees keeps the pursuer they run from, see Fight.Partner.
	Wish   wish
	Look   time.Time
	Turned bool
	Keep   time.Time
	// Mobile is whether the fighter could move when the Fight last acted
	// on their speed. Slows is when the first effect that slows them
	// ends, and Stirs when one who cannot move first has the use of a
	// part back, see Object.stirs: no time if there is none, and both
	// as of when the fight was last settled. See pass.thresholds.
	Mobile       bool
	Slows, Stirs time.Time
	// Drew are the parts that have begun a blow, see Fighter.Drawn.
	Drew map[string]bool
	// Clear is whether the fighter was reported to be clear and has
	// been so since, see GotClear.
	Clear bool
}

// kit is what is worked out anew from the fighter each time the fight
// is settled, and kept until the next: it need not outlast the server,
// for a fight that is loaded is settled before anything happens in it.
type kit struct {
	// Attacks is what the fighter attacks with right now, by the part
	// that attacks, and Lead the part they lead with, if any: the target
	// of that one is whom they contest distance with.
	Attacks map[string]Attack
	Lead    string
	// Defences is what the fighter defended with when a blow last
	// landed on them, or when the fight was last settled. It is a
	// record: of what an earlier call left in it the Fight uses only
	// Effort, which names no object.
	Defences Defences
	// Fleeing is whether the fighter is getting out of the fight now:
	// one who wants to and cannot move does not.
	Fleeing bool
	// landed holds the action of each blow that has landed since the
	// fight was last settled, for the next blow with that weapon to
	// begin in if it begins in the same instant, see Attack.Begin. It
	// holds the Context of that call to Advance or Strike until the
	// fight is next settled.
	landed map[string]landing
}

// landing is the action a blow landed in, and when: the time is kept
// apart because a caller may move the clock of the Context it gave.
type landing struct {
	act *Action
	at  time.Time
}

// Swing is a blow on its way, see Attack.Begin.
type Swing struct {
	Blow
	// Lands is when the blow lands.
	Lands time.Time
	// With is the ID of the item the blow is made with, empty for a bare
	// part.
	With string
}

// Of says the blow is made with the weapon of an attack. It goes by the
// ID of the item, so it holds for an item that was loaded anew.
func (s Swing) Of(attack Attack) bool {
	return s.With == itemID(attack.Weapon.Item)
}

// itemID is the ID of an item, empty for none.
func itemID(item *Object) string {
	if item == nil {
		return ""
	}
	return item.Unsafe.ID
}

// wish is what decides how a fighter moves: whom they move for, and
// how. A fighter's movement is worked out anew when it changes.
type wish struct {
	// Partner is the ID of the one the fighter moves for, empty for
	// nobody.
	Partner string
	// Moves is whether the fighter moves for the partner.
	Fleeing, Moves bool
	// Distance is the best distance of the leading attack of one who
	// does not flee, and Reach how far the partner's weapon reaches.
	Distance, Reach float64
}

// FightEvent is something that happened in a fight, see Fight.Settle
// and Fight.Advance: a Struck, a Died, a PassedOut or a GotClear. It
// names fighters by their ID.
type FightEvent interface {
	fightEvent()
}

// Struck is a blow that landed, or fell short: Result says which.
type Struck struct {
	Attacker, Defender string
	// Part is the part that attacked, and Attack what it attacked with.
	// A weapon that is Thrown has left the hand, also when it fell
	// short.
	Part   string
	Attack Attack
	// Distance is how far apart the two were as the blow landed.
	Distance float64
	Result   AttackResult
}

// Died is a fighter who died, of a blow or, if Bled, of their wounds.
// The Fight has taken them out. Helpless is whether one who died of a
// blow had passed out before it.
type Died struct {
	Fighter        string
	Bled, Helpless bool
}

// PassedOut is a fighter who passed out from a blow. One who passes out
// from their wounds between two blows is not reported: what they attack
// with is only worked out anew when the fight is next settled.
type PassedOut struct {
	Fighter string
}

// GotClear is a fighter who flees and has everybody who held them far
// enough away, see Clear: they are free to go. It is for whoever runs
// the fight to say that they have gone, with Fight.Leave. One who stays
// is reported again only after somebody has held them anew.
type GotClear struct {
	Fighter string
}

func (Struck) fightEvent()    {}
func (Died) fightEvent()      {}
func (PassedOut) fightEvent() {}
func (GotClear) fightEvent()  {}

// Fight runs one fight: it moves the fighters on a plane, begins their
// blows and lands them. Whoever runs the fight says who is in it, with
// Join and Leave, and then has it go on in two kinds of steps:
//
//	for {
//		// Say what the fighters want, then settle the fight for it.
//		for events := fight.Settle(ctx, fighters, rng); len(events) > 0; events = fight.Settle(ctx, fighters, rng) {
//			// tell of them, say who has left, and what the rest want now
//		}
//		at := fight.Next(ctx, fighters)
//		if at.IsZero() {
//			break
//		}
//		// wait until at, then with ctx at that time:
//		for _, event := range fight.Advance(ctx, fighters, rng) {
//			// tell of it
//		}
//	}
//
// It decides no tactics: whom to attack, when to flee and when one who
// is clear has left are for the caller. It keeps no clock, so it can be
// driven from any queue of events: the time Next gives is one entry in
// it. Join, Leave, Changed and Strike leave the fight to be settled
// again, and that can make the time earlier, so one who has called any
// of them settles the fight, asks Next again and drops the entry they
// had.
//
// The Fight keeps no objects either. Every call that needs the fighters
// is given all who are in the fight, by the ID of their object, see
// Fighter: nothing of them is kept from one call to the next, so
// objects may be loaded anew for each. A call that is not given one of
// the fight panics, but for Leave of one who cannot be given. Others
// may be in what is given, and are no part of the fight.
//
// What the Fight remembers is plain data that names fighters by ID, so
// that it can be stored. A Fight is not safe for concurrent use. Next
// reads the fighters and what they hold and wear, and the calls that
// change the fight write to them: each says to which.
type Fight struct {
	// Plane is where the fighters are. A fighter comes onto it when the
	// fight is settled with them aiming at somebody, or somebody at
	// them, unless whoever runs the fight put them on it before, see
	// Put.
	Plane Plane
	// Enter, if set, puts a fighter who is not on the plane onto it, to
	// fight toward, by setting who's place in Plane. Without it, or if
	// it sets none, they come on CombatRules.Start from toward, and
	// toward stands where the plane begins if they are not on it
	// either. It is no part of what is stored.
	Enter func(ctx Context, who, toward string)

	// order is the IDs of those in the fight, in the order they joined:
	// everything is worked out in that order.
	order   []string
	members map[string]*member
	began   time.Time
	// settled is whether nothing has happened since the fight was last
	// settled, and told whether Changed was called since.
	settled, told bool
}

// NewFight returns a fight that begins now, with nobody in it.
func NewFight(ctx Context) *Fight {
	return &Fight{Plane: Plane{}, members: map[string]*member{}, began: ctx.Now()}
}

// Join adds the fighter with an ID to the fight, as one who has done
// nothing in it yet. One who is in it already stays as they are. One
// who is dead is taken out again, and reported as Died, when the fight
// is next settled.
func (f *Fight) Join(id string) {
	if _, found := f.members[id]; found {
		return
	}
	f.members[id] = &member{
		memory: memory{Targets: map[string]string{}, Blows: map[string]Swing{}, Drew: map[string]bool{}},
		kit:    kit{Attacks: map[string]Attack{}, landed: map[string]landing{}},
	}
	f.order = append(f.order, id)
	f.settled = false
}

// Leave takes a fighter out of the fight and off the plane, and forgets
// them. Their hands let go of whom they held, and every hand aimed at
// them lets go of them and has no target until the fight is settled.
// One they held goes on by the speed that gives back, and what footwork
// decided between them and anybody is over. One who is not in the
// fight has nothing done. Caller must hold write
// access to the fighter, to those they aimed at and to those who aimed
// at them.
//
// The one who leaves need not be given, or may be given without an
// object: they may be deleted, or impossible to load, and the fight
// must go on without them. Then nothing is known of what they held, so
// only their bare parts let go. A hold they had with an item stays on
// the one held until its time is up, see Hold.Time, or until whoever
// runs the fight takes the effect off. Everybody else in the fight is
// given as for any call.
func (f *Fight) Leave(ctx Context, fighters map[string]*Fighter, id string) {
	if f.members[id] == nil {
		return
	}
	if given := fighters[id]; given == nil || given.Object == nil {
		// One with nothing on them and nothing in their hands stands in,
		// so that those who held them let go as of anybody.
		fighters = maps.Clone(fighters)
		fighters[id] = &Fighter{Object: &Object{Unsafe: &ObjectDO{ID: id}}}
	}
	p := f.pass(fighters)
	p.leave(ctx, p.by[id])
}

// Changed says that something the Fight was not told of has changed:
// what a fighter wants, holds or wears, or their body. The fight is
// then to be settled again, see Next. It is how the Fight learns of a
// change of speed it did not make, see Object.Slowed: one who is on
// their way then goes on by the speed they have. Without it such a
// change counts when the fighter's movement is next worked out, or if
// it is whether they can move at all, the next time the fight is
// settled for any reason.
func (f *Fight) Changed() {
	f.settled, f.told = false, true
}

// Put has a fighter of the fight stand at a place on the plane, as one
// who was set down there: the way from where they were is not counted
// as moved, see Attack.MovePenalty. A place written to Plane directly
// is one they have walked to. What footwork decided between them and
// anybody is over, and their movement and that of those who move for
// them is worked out anew when the fight is next settled, as it then
// must be.
// One who is not in the fight has nothing done.
func (f *Fight) Put(id string, at Point) {
	remembered := f.members[id]
	if remembered == nil {
		return
	}
	f.Plane[id], remembered.At = Place{At: at}, at
	// The fight began no later than now, whenever that is.
	f.part(id, f.began)
	f.settled = false
}

// part ends what footwork decided between a fighter and anybody, and
// has the fighter and those who move for them worked out anew from the
// time at on. A struggle is between two who can both move for each
// other where they are: it is over when one of them is set down
// elsewhere, leaves, or passes out.
func (f *Fight) part(id string, at time.Time) {
	for other, remembered := range f.members {
		if _, on := f.Plane[other]; on && (other == id || remembered.Wish.Partner == id) {
			f.Plane.release(other)
			remembered.Look = at
		}
	}
}

// combatant is one of the fight during one call: what the caller says of
// them, and what the Fight remembers.
type combatant struct {
	*Fighter
	*member
	id string
}

// pass is a Fight at work during one call, with the fighters it was
// given for it.
type pass struct {
	*Fight
	// fighters are those in the fight, in the order they joined, and by
	// finds them by ID.
	fighters []*combatant
	by       map[string]*combatant
}

// pass pairs what the Fight remembers of each fighter with what the
// caller says of them.
func (f *Fight) pass(fighters map[string]*Fighter) *pass {
	p := &pass{Fight: f, by: map[string]*combatant{}}
	for _, id := range f.order {
		given := fighters[id]
		if given == nil || given.Object == nil || given.Object.Unsafe.ID != id {
			panic("structs: the fight was not given " + id + ", who is in it")
		}
		x := &combatant{Fighter: given, member: f.members[id], id: id}
		x.rebind()
		p.fighters, p.by[id] = append(p.fighters, x), x
	}
	return p
}

// rebind has every attack made with an item use the item as the caller
// gives it for this call: the one the attack was worked out with may
// have been loaded anew since. An attack whose item is no longer in
// its part is gone until the fight is settled.
func (x *combatant) rebind() {
	for part, attack := range x.Attacks {
		if attack.Weapon.Item == nil {
			continue
		}
		if held := x.Held[part]; itemID(held) == itemID(attack.Weapon.Item) {
			attack.Weapon.Item = held
			x.Attacks[part] = attack
		} else {
			delete(x.Attacks, part)
		}
	}
}

// leave is Fight.Leave for one who is in the fight.
func (p *pass) leave(ctx Context, x *combatant) {
	for part := range x.Targets {
		p.letGo(ctx, x, part)
	}
	for _, other := range p.fighters {
		for part, target := range other.Targets {
			if target == x.id {
				p.letGo(ctx, other, part)
				other.Targets[part] = ""
			}
		}
	}
	p.part(x.id, ctx.Now())
	delete(p.Plane, x.id)
	delete(p.members, x.id)
	delete(p.by, x.id)
	p.order = slices.DeleteFunc(p.order, func(id string) bool { return id == x.id })
	p.fighters = slices.DeleteFunc(p.fighters, func(other *combatant) bool { return other == x })
	p.settled = false
}

// Next is when the fight next needs attention: now while it is to be
// settled, see Settle, and else when Advance is due, which is when the
// next blow lands or somebody's movement must be looked at.
//
// No time means the Fight has nothing to do: nobody moves and no blow
// is under way. Next is asked again after Join, Leave or Changed.
// Bodies go on all the same: wounds bleed and heal by the clock, and
// the Fight brings bodies up to date only in Advance. So one who bleeds
// to death or passes out from their wounds while nothing else happens
// is not reported, and whoever runs the fight looks after them, see
// Object.SettleBody.
//
// Caller must hold read access to every fighter, and to what they hold
// and wear.
func (f *Fight) Next(ctx Context, fighters map[string]*Fighter) time.Time {
	if !f.settled {
		return ctx.Now()
	}
	p := f.pass(fighters)
	_, at := p.landing()
	if look := p.horizon(ctx); !look.IsZero() && (at.IsZero() || look.Before(at)) {
		return look
	}
	return at
}

// Settle works the fight out for what is true now, and returns what
// came of it. It is called after anything has changed, and before Next
// and Advance: after Join, Leave, Changed, Strike and Advance, once the
// caller has set what the fighters want. On a fight that is settled it
// does nothing.
//
// Whoever joined dead is taken out, hands let go of those out of their
// reach, everybody's attacks are made ready for what they want now, and
// then their movement is set and the blows begun whose weapon is free
// and whose target is in reach. If somebody was taken out, or one who
// flees has got clear, it stops before the movement and returns that
// alone, so that the caller can act on it first: the fight is then not
// settled, and Settle is called again. It is settled when nothing is
// returned.
//
// Caller must hold write access to every fighter, and to what they hold
// and wear. rng must not be nil.
func (f *Fight) Settle(ctx Context, fighters map[string]*Fighter, rng *rand.Rand) []FightEvent {
	if f.settled {
		return nil
	}
	return f.pass(fighters).plan(ctx, rng)
}

// Advance has the next thing happen in a fight that is settled, at the
// time of ctx, which is the time Next gave, and returns what happened.
// Everybody's body is brought up to date, and if nobody bled to death
// the blow that is due lands. If several are due at once the rng picks
// one, so that no side is favoured by the order the fighters joined in.
// Whoever died is out of the fight, see Leave. The fight is then to be
// settled again, see Settle. On a fight that is not settled it does
// nothing.
//
// Caller must hold write access to every fighter, and to what they hold
// and wear. rng must not be nil.
func (f *Fight) Advance(ctx Context, fighters map[string]*Fighter, rng *rand.Rand) []FightEvent {
	if !f.settled {
		return nil
	}
	f.settled = false
	p := f.pass(fighters)
	var attacker *combatant
	var part string
	if due, at := p.landing(); len(due) > 0 && !at.After(ctx.Now()) {
		// Drawn also when nobody strikes after all, so that who bleeds to
		// death does not change what the rng gives next.
		pick := due[0]
		if len(due) > 1 {
			pick = due[rng.IntN(len(due))]
		}
		attacker, part = pick.fighter, pick.part
	}
	p.walked(ctx)
	events := p.bleed(ctx)
	if len(events) == 0 && attacker != nil {
		events = p.strike(ctx, attacker, part, rng)
	}
	return events
}

// due is a blow about to land.
type due struct {
	fighter *combatant
	part    string
}

// Blows are the blows a fighter has begun and that have not landed, by
// the part that attacks: none for one who is not in the fight. A blow
// that is given up when the fight is next settled is still among them.
func (f *Fight) Blows(id string) map[string]Swing {
	if remembered := f.members[id]; remembered != nil {
		return maps.Clone(remembered.Blows)
	}
	return nil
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

// Distance is how far apart two fighters are. It is without end to one
// who is not in the fight, or not yet on the plane. It is for whoever
// runs the fight to tell of, and to pick targets by: who is nearest, and
// who is in reach.
func (f *Fight) Distance(ctx Context, x, y string) float64 {
	for _, id := range []string{x, y} {
		if _, found := f.Plane[id]; !found || f.members[id] == nil {
			return math.Inf(1)
		}
	}
	return f.Plane.Distance(ctx, x, y)
}

// distance is how far apart two of the fight are. One who is not yet on
// the plane comes onto it.
func (p *pass) distance(ctx Context, x, y *combatant) float64 {
	p.enter(ctx, x, y)
	p.enter(ctx, y, x)
	return p.Plane.Distance(ctx, x.id, y.id)
}

// letGo ends the hold a part has on its target, see Gear.LetGo.
func (p *pass) letGo(ctx Context, x *combatant, part string) {
	old := p.by[x.Targets[part]]
	if old == nil {
		return
	}
	gear := Gear{Item: x.Held[part]}
	if gear.Item == nil {
		gear.Part = part
	}
	holder, held := x.Object.going(ctx), old.Object.going(ctx)
	gear.LetGo(x.Object, old.Object)
	p.paced(ctx, x, holder)
	p.paced(ctx, old, held)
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

// ready works out what the fighter attacks with right now, and whom. A
// part that no longer attacks, or has turned to somebody else, lets go
// of whom it held: its fighter has passed out or turned to run, or it
// is lost. A blow with a part that no longer attacks, attacks somebody
// else or attacks with something else is given up.
func (p *pass) ready(ctx Context, x *combatant) {
	x.Fleeing = x.flees(ctx)
	aims := map[string]string{}
	for part, target := range x.Aims {
		if p.by[target] != nil {
			aims[part] = target
		}
	}
	x.Attacks = map[string]Attack{}
	if !x.Object.Unconscious(ctx) {
		attacks, defences := x.Object.Kit(ctx, x.Held, x.Worn, aims, x.Uses)
		x.Defences = defences
		if !x.Fleeing {
			x.Attacks = attacks
		}
	}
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
	x.Lead, _ = x.Object.MainAttack(ctx, x.Attacks)
	maps.DeleteFunc(x.Blows, func(part string, begun Swing) bool {
		attack, found := x.Attacks[part]
		return !found || !begun.Of(attack)
	})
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
	for _, x := range p.fighters {
		if target := p.contests(x); target != nil {
			p.enter(ctx, x, target)
		}
	}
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
		return cmp.Compare(Within(p.distance(ctx, x, a), p.distance(ctx, x, b)), p.distance(ctx, x, b))
	})
	return pursuers
}

// Holding lists the IDs of those who aim at a fighter who flees and
// whom they are not yet clear of, see Clear, the nearest first. It goes
// by what everybody attacked with when the fight was last settled, so
// in a fight that was loaded it is nobody until the fight is settled.
// Nobody holds one who is not in the fight. It is for whoever runs the
// fight to say who keeps one who flees from leaving. Caller must hold
// read access to every fighter.
func (f *Fight) Holding(ctx Context, fighters map[string]*Fighter, id string) []string {
	p := f.pass(fighters)
	if p.by[id] == nil {
		return nil
	}
	return named(p.holding(ctx, p.by[id]))
}

// named are the IDs of some fighters.
func named(fighters []*combatant) []string {
	var result []string
	for _, x := range fighters {
		result = append(result, x.id)
	}
	return result
}

// holding is Holding for one who is in the fight.
func (p *pass) holding(ctx Context, x *combatant) []*combatant {
	return slices.DeleteFunc(p.pursuers(ctx, x), func(enemy *combatant) bool {
		return Clear(p.distance(ctx, x, enemy), enemy.holds(ctx, x), x.Margin)
	})
}

// Partner is the ID of the one opponent a fighter moves for, and faces:
// the target of their leading attack, or for one who flees the nearest
// of those Holding them. It is empty for one who moves for nobody, or
// is not in the fight. One who flees keeps the pursuer they run from
// for a step of the combat rules, while that one still holds them:
// between two pursuers who is nearest changes with every step back
// from either, and their movement would be worked out over and over in
// one instant. Like Holding it goes by the fight as it was last
// settled, and is nobody in one that was loaded and not settled since.
// It is for whoever runs the fight to tell of whom a fighter faces.
// Caller must hold read access to every fighter.
func (f *Fight) Partner(ctx Context, fighters map[string]*Fighter, id string) string {
	p := f.pass(fighters)
	if p.by[id] == nil {
		return ""
	}
	if partner := p.partner(ctx, p.by[id]); partner != nil {
		return partner.id
	}
	return ""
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

// loosen has every hand let go of one it holds who is further off than
// its hold reaches, see Gear.LetGo: nobody walks off with a grip on
// somebody who stays. What was thrown is in no hand. It is done when
// the fight is settled, so a hold ends at the first event after the
// two are out of reach and not as they get there.
func (p *pass) loosen(ctx Context) {
	for _, x := range p.fighters {
		for part, attack := range x.Attacks {
			target := p.by[x.Targets[part]]
			if attack.Hold.Effect == "" || attack.Missile || attack.Thrown || target == nil {
				continue
			}
			if !attack.Reaches(ctx, p.distance(ctx, x, target)) {
				p.letGo(ctx, x, part)
			}
		}
	}
}

// plan is Fight.Settle for a fight that is not settled.
func (p *pass) plan(ctx Context, rng *rand.Rand) []FightEvent {
	if dead := p.bury(ctx, false); len(dead) > 0 {
		return dead
	}
	p.thresholds(ctx)
	p.loosen(ctx)
	p.readied(ctx)
	for _, x := range p.fighters {
		was := x.Clear
		x.Clear = x.Fleeing && len(p.holding(ctx, x)) == 0
		if x.Clear && !was {
			return []FightEvent{GotClear{Fighter: x.id}}
		}
	}
	p.steer(ctx, rng)
	p.begin(ctx, rng)
	p.wakes(ctx)
	p.settled = true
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
			footing, moves := x.footing(ctx, partner, p.distance(ctx, x, partner))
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
		m.Turned = s.partners[m] != nil && s.footings[m].Turned(p.distance(ctx, m, s.partners[m]))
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

// begin starts every blow whose weapon is free and whose target is in
// reach.
func (p *pass) begin(ctx Context, rng *rand.Rand) {
	for _, x := range p.fighters {
		for _, part := range slices.Sorted(maps.Keys(x.Attacks)) {
			attack, target := x.Attacks[part], p.by[x.Targets[part]]
			if _, busy := x.Blows[part]; busy || !attack.Reaches(ctx, p.distance(ctx, x, target)) {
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

// horizon is when movement next needs looking at: when somebody's time
// for it comes, or when two who are moving come to a distance at which
// something changes. No time means never.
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
		for _, wake := range []time.Time{x.Slows, x.Stirs} {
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

// Strike lands the blow of one part of a fighter now, on the one it is
// aimed at, and returns what came of it. It is for a blow that
// something else than its time sets off: it lands as the one under way
// would have, or with no handicap and no tiredness rolled if none is.
// Nothing happens, and nothing is returned, unless the attacker is in
// the fight and the part attacked somebody when the fight was last
// settled: nobody strikes one who has left, and in a fight that was
// loaded and has not been settled since nobody strikes at all. The
// fight is then to be settled again, see Settle. Caller must hold write access to both
// fighters, and to what they hold and wear. rng must not be nil.
func (f *Fight) Strike(ctx Context, fighters map[string]*Fighter, attacker, part string, rng *rand.Rand) []FightEvent {
	p := f.pass(fighters)
	if p.by[attacker] == nil {
		return nil
	}
	return p.strike(ctx, p.by[attacker], part, rng)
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
	distance := p.distance(ctx, attacker, defender)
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
