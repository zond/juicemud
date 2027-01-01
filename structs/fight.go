package structs

import (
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

// Died is a fighter who died, of a blow or, if Bled, of their wounds:
// the Fight has itself looked at when their wounds have killed them,
// see Next. The Fight has taken them out. Helpless is whether one who died of a
// blow had passed out before it.
type Died struct {
	Fighter        string
	Bled, Helpless bool
}

// PassedOut is a fighter who passed out from a blow. Nothing else puts a
// fighter out: wounds drain the health of the body, which kills, and
// one is out for a vital part that is of no use, which only a blow
// makes it.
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
// fight has nothing done. Caller must hold write access to the fighter,
// to those they aimed at and to those who aimed at them.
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
// must be. One who is not in the fight has nothing done.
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
// No time means nothing in the Fight happens by itself: no blow is
// under way, and it has none of the other reasons to be looked at,
// which pass.horizon lists. Next is asked again after Join, Leave or
// Changed.
//
// Bodies go on all the same: wounds bleed and heal by the clock, and
// the Fight brings bodies up to date only in Advance. So it asks for
// attention when somebody's wounds will have killed them, see Died, and
// when one who is out will have come to.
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

// Blows are the blows a fighter has begun and that have not landed, by
// the part that attacks: none for one who is not in the fight. A blow
// that is given up when the fight is next settled is still among them.
func (f *Fight) Blows(id string) map[string]Swing {
	if remembered := f.members[id]; remembered != nil {
		return maps.Clone(remembered.Blows)
	}
	return nil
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

// plan is Fight.Settle for a fight that is not settled.
func (p *pass) plan(ctx Context, rng *rand.Rand) []FightEvent {
	if dead := p.bury(ctx, false); len(dead) > 0 {
		return dead
	}
	p.thresholds(ctx)
	p.loosen(ctx)
	p.readied(ctx)
	p.arrive(ctx)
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

// Strike lands the blow of one part of a fighter now, on the one it is
// aimed at, and returns what came of it. It is for a blow that
// something else than its time sets off: it lands as the one under way
// would have, or with no handicap and no tiredness rolled if none is.
// Nothing happens, and nothing is returned, unless the attacker is in
// the fight and the part attacked somebody when the fight was last
// settled: nobody strikes one who has left, and in a fight that was
// loaded and has not been settled since nobody strikes at all. The
// fight is then to be settled again, see Settle. Caller must hold write
// access to both fighters, and to what they hold and wear. rng must not
// be nil.
func (f *Fight) Strike(ctx Context, fighters map[string]*Fighter, attacker, part string, rng *rand.Rand) []FightEvent {
	p := f.pass(fighters)
	if p.by[attacker] == nil {
		return nil
	}
	return p.strike(ctx, p.by[attacker], part, rng)
}
