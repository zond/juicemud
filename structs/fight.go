package structs

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Fighter is one fighter in a Fight. Whoever runs the fight makes it,
// keeps its first fields up to date, and calls Fight.Changed when they
// change one between two events. The Fight fills in the rest and reads
// them back: callers may read them and must not set them.
type Fighter struct {
	// Object is the fighter. Its ID is their place on the plane. The
	// Fight keeps no other copy, so one who loads objects anew sets it
	// before each call. That holds for what is Held too: a blow under
	// way knows the item it is made with by its ID.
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
	// Aims is whom each part that attacks is aimed at. A part that is
	// not in it does not attack, and one aimed at somebody who is not
	// in the fight is aimed at nobody.
	Aims map[string]*Fighter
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

	// Attacks is what the fighter attacks with right now, by the part
	// that attacks, Targets whom each of them is aimed at, and Lead the
	// part they lead with, if any: the target of that one is whom they
	// contest distance with.
	Attacks map[string]Attack
	Targets map[string]*Fighter
	Lead    string
	// Defences is what the fighter defended with when a blow last
	// landed on them, or when the fight was last worked out.
	Defences Defences
	// Fleeing is whether the fighter is getting out of the fight now:
	// one who wants to and cannot move does not.
	Fleeing bool
	// Blows are the blows the fighter has begun, by the part that
	// attacks.
	Blows map[string]Swing
	// Moved is how many metres the fighter has moved since their last
	// attack, up to At, where they were when the fight was last looked
	// at.
	Moved float64
	At    Point
	// Wish is what the fighter's movement was last worked out for, and
	// Look when it is worked out again at the latest. Turned is whether
	// they had turned to run then, see Footing.Turned. It is no part of
	// the wish: Plane.Move looks again when getting out of a reach or
	// into one changes how a fighter moves, and one who won their way
	// out by footwork goes on to where they won before they turn. Of
	// those who move for each other in a ring, see Fight.steer, one may
	// so read what another did before this working out. Keep is until
	// when one who flees keeps the pursuer they run from, see
	// Fight.Partner.
	Wish   Wish
	Look   time.Time
	Turned bool
	Keep   time.Time

	// drew are the parts that have begun a blow, see Drawn. landed
	// holds the action of each blow that landed in this instant, for
	// the next blow with that weapon to begin in, see Attack.Begin.
	drew   map[string]bool
	landed map[string]*Action
	// clear is whether the fighter was reported to be clear and has
	// been so since, see GotClear.
	clear bool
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

// Wish is what decides how a fighter moves: whom they move for, and
// how. A fighter's movement is worked out anew when it changes.
type Wish struct {
	Partner *Fighter
	// Moves is whether the fighter moves for the partner. Mobile is
	// whether they can: it is in the wish so that one who can move
	// again is set moving at once, and not when their time for it
	// comes.
	Fleeing, Moves, Mobile bool
	// Distance is the best distance of the leading attack of one who
	// does not flee, and Reach how far the partner's weapon reaches.
	Distance, Reach float64
}

// FightEvent is something that happened in a fight, see Fight.Advance:
// a Struck, a Died, a PassedOut or a GotClear.
type FightEvent interface {
	fightEvent()
}

// Struck is a blow that landed, or fell short: Result says which.
type Struck struct {
	Attacker, Defender *Fighter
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
	Fighter        *Fighter
	Bled, Helpless bool
}

// PassedOut is a fighter who passed out from a blow. One who passes out
// from their wounds between two blows is not reported: what they attack
// with is only worked out anew at the next event, see Fight.Next.
type PassedOut struct {
	Fighter *Fighter
}

// GotClear is a fighter who flees and has everybody who held them far
// enough away, see Clear: they are free to go. It is for whoever runs
// the fight to say that they have gone, with Fight.Leave. One who stays
// is reported again only after somebody has held them anew.
type GotClear struct {
	Fighter *Fighter
}

func (Struck) fightEvent()    {}
func (Died) fightEvent()      {}
func (PassedOut) fightEvent() {}
func (GotClear) fightEvent()  {}

// Fight runs one fight: it moves the fighters on a plane, begins their
// blows and lands them. Whoever runs the fight says who is in it and
// what each of them wants, see Fighter, and then only asks when it
// next needs attention and has it go on:
//
//	for {
//		at := fight.Next(ctx)
//		if at.IsZero() {
//			break
//		}
//		// wait until at, then with ctx at that time:
//		for _, event := range fight.Advance(ctx, rng) {
//			// tell of it, and change what the fighters want
//		}
//	}
//
// It decides no tactics: whom to attack, when to flee and when one who
// is clear has left are for the caller. It keeps no clock and no
// objects but through the fighters, so it can be driven from any queue
// of events: the time Next gives is one entry in it. Join, Leave,
// Changed and Strike can make that time earlier, so one who has called
// any of them asks Next again and drops the entry they had.
//
// A Fight is not safe for concurrent use. Next reads the fighters and
// what they hold and wear, and the calls that change the fight write to
// them: each says to which.
type Fight struct {
	// Plane is where the fighters are. A fighter comes onto it when
	// they first take a target or are first measured against another.
	Plane Plane
	// Enter, if set, puts a fighter who is not on the plane onto it, to
	// fight toward: it must set who's place in Plane. Without it they
	// come on CombatRules.Start from toward, and toward stands where the
	// plane begins if they are not on it either.
	Enter func(ctx Context, who, toward *Fighter)

	// fighters are those in the fight, in the order they joined:
	// everything is worked out in that order.
	fighters []*Fighter
	began    time.Time
	// stale is whether something has happened since the fight was last
	// worked out.
	stale bool
}

// NewFight returns a fight that begins now, with nobody in it.
func NewFight(ctx Context) *Fight {
	return &Fight{Plane: Plane{}, began: ctx.Now(), stale: true}
}

// Join adds a fighter to the fight, as one who has done nothing in it
// yet: whatever a Fight set on them before is gone. One who is dead
// already is taken out again, and reported as Died, when the fight is
// next worked out.
func (f *Fight) Join(x *Fighter) {
	*x = Fighter{
		Object: x.Object, Held: x.Held, Worn: x.Worn, Uses: x.Uses, Aims: x.Aims,
		Flees: x.Flees, Margin: x.Margin, Kites: x.Kites, Drawn: x.Drawn,
		Blows: map[string]Swing{}, Targets: map[string]*Fighter{}, Attacks: map[string]Attack{},
		drew: map[string]bool{}, landed: map[string]*Action{},
	}
	f.fighters = append(f.fighters, x)
	f.stale = true
}

// Leave takes a fighter out of the fight and off the plane. Their hands
// let go of whom they held, and every hand aimed at them lets go of
// them and has no target until the fight is worked out: it is all done
// here, so that nothing is written to one who has left afterwards.
// Caller must hold write access to them, to those they aimed at and to
// those who aimed at them.
func (f *Fight) Leave(x *Fighter) {
	for part := range x.Targets {
		x.letGo(part)
	}
	for _, other := range f.fighters {
		for part, target := range other.Targets {
			if target == x {
				other.letGo(part)
				other.Targets[part] = nil
			}
		}
	}
	delete(f.Plane, x.id())
	f.fighters = slices.DeleteFunc(f.fighters, func(other *Fighter) bool { return other == x })
	f.stale = true
}

// Changed says that something the Fight was not told of has changed:
// what a fighter wants, holds or wears, or their body. The fight is
// then worked out anew at once, see Next.
func (f *Fight) Changed() {
	f.stale = true
}

func (x *Fighter) id() string {
	return x.Object.Unsafe.ID
}

// Next is when the fight next needs attention, see Advance: now while
// something has happened since it was last worked out, and else when
// the next blow lands or somebody's movement must be looked at.
//
// No time means the Fight has nothing to do: nobody moves and no blow
// is under way. Advance must not be called then; Next is asked again
// after Join, Leave or Changed. Bodies go on all the same: wounds
// bleed and heal by the clock, and the Fight brings bodies up to date
// only at an event. So one who bleeds to death or passes out from
// their wounds while nothing else happens is not reported, and whoever
// runs the fight looks after them, see Object.SettleBody.
//
// Caller must hold read access to every fighter, and to what they hold
// and wear.
func (f *Fight) Next(ctx Context) time.Time {
	if f.stale {
		return ctx.Now()
	}
	_, at := f.landing()
	if look := f.horizon(ctx); !look.IsZero() && (at.IsZero() || look.Before(at)) {
		return look
	}
	return at
}

// Advance has the fight go on at the time of ctx, which is the time
// Next gave, and returns what happened. It is not called when Next
// gave no time.
//
// It does one of two things. When something has happened since the
// fight was last worked out, it works it out anew: whoever joined dead
// is taken out, hands let go of those out of their reach, everybody's
// attacks are made ready for what they want now, and then their
// movement is set and the blows begun whose weapon is free and whose
// target is in reach. If somebody was taken out, or one who flees has
// got clear, it stops before the movement and returns that alone, so
// that the caller can act on it first; the next call goes on.
//
// Otherwise it is the time of an event. Everybody's body is brought up
// to date, and if nobody bled to death the blow that is due lands. If
// several are due at once the rng picks one, so that no side is
// favoured by the order the fighters joined in. Whoever died is out of
// the fight, see Leave. The next call then works the fight out anew,
// so a caller changes what the fighters want, and who is in the fight,
// between the two.
//
// Caller must hold write access to every fighter, and to what they hold
// and wear. Nothing is written to one who has left. rng must not be
// nil.
func (f *Fight) Advance(ctx Context, rng *rand.Rand) []FightEvent {
	if f.stale {
		return f.plan(ctx, rng)
	}
	f.stale = true
	var attacker *Fighter
	var part string
	if due, at := f.landing(); len(due) > 0 && !at.After(ctx.Now()) {
		// Drawn also when nobody strikes after all, so that who bleeds to
		// death does not change what the rng gives next.
		pick := due[0]
		if len(due) > 1 {
			pick = due[rng.IntN(len(due))]
		}
		attacker, part = pick.fighter, pick.part
	}
	f.walked(ctx)
	events := f.bleed(ctx)
	if len(events) == 0 && attacker != nil {
		events = f.Strike(ctx, attacker, part, rng)
	}
	return events
}

// due is a blow about to land.
type due struct {
	fighter *Fighter
	part    string
}

// landing returns the blows that land first, one of each fighter at
// the most, and when.
func (f *Fight) landing() (tied []due, at time.Time) {
	for _, x := range f.fighters {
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
func (x *Fighter) nextBlow() (part string, at time.Time, found bool) {
	for _, candidate := range slices.Sorted(maps.Keys(x.Blows)) {
		if !found || x.Blows[candidate].Lands.Before(at) {
			part, at, found = candidate, x.Blows[candidate].Lands, true
		}
	}
	return part, at, found
}

// bleed brings every body up to date, and takes out and returns those
// who bled to death.
func (f *Fight) bleed(ctx Context) []FightEvent {
	for _, x := range f.fighters {
		x.Object.SettleBody(ctx)
	}
	return f.bury(true)
}

// bury takes out and returns those who are dead, as having bled to
// death or not.
func (f *Fight) bury(bled bool) []FightEvent {
	var events []FightEvent
	for _, x := range slices.Clone(f.fighters) {
		if x.Object.Dead() {
			f.Leave(x)
			events = append(events, Died{Fighter: x, Bled: bled})
		}
	}
	return events
}

// walked adds how far everybody has moved since they were last seen to
// the metres they have moved since their last attack. Nobody turns
// between two events, so what lies between two places is the way gone.
func (f *Fight) walked(ctx Context) {
	for _, x := range f.fighters {
		if _, found := f.Plane[x.id()]; found {
			at := f.Plane.At(ctx, x.id())
			x.Moved, x.At = x.Moved+math.Hypot(at.X-x.At.X, at.Y-x.At.Y), at
		}
	}
}

// enter brings a fighter who is not on the plane onto it, to fight
// toward.
func (f *Fight) enter(ctx Context, who, toward *Fighter) {
	if _, found := f.Plane[who.id()]; found {
		return
	}
	if f.Enter != nil {
		f.Enter(ctx, who, toward)
	} else {
		if _, found := f.Plane[toward.id()]; !found {
			f.Plane[toward.id()] = Place{}
		}
		at := f.Plane.At(ctx, toward.id())
		at.X += ctx.ServerConfig().GetCombatRules().Start
		f.Plane[who.id()] = Place{At: at}
	}
	who.At = f.Plane.At(ctx, who.id())
}

// Distance is how far apart two fighters are. One of the fight who is
// not yet on the plane comes onto it. To one who is not in the fight it
// is without end, and nobody is put on the plane for it.
func (f *Fight) Distance(ctx Context, x, y *Fighter) float64 {
	if !slices.Contains(f.fighters, x) || !slices.Contains(f.fighters, y) {
		return math.Inf(1)
	}
	return f.distance(ctx, x, y)
}

// distance is Distance for two who are in the fight.
func (f *Fight) distance(ctx Context, x, y *Fighter) float64 {
	f.enter(ctx, x, y)
	f.enter(ctx, y, x)
	return f.Plane.Distance(ctx, x.id(), y.id())
}

// letGo ends the hold a part has on its target, see Gear.LetGo.
func (x *Fighter) letGo(part string) {
	old := x.Targets[part]
	if old == nil {
		return
	}
	gear := Gear{Item: x.Held[part]}
	if gear.Item == nil {
		gear.Part = part
	}
	gear.LetGo(x.Object, old.Object)
}

// reach is how far the fighter's leading attack reaches, 0 without one.
func (x *Fighter) reach(ctx Context) float64 {
	if attack, armed := x.Attacks[x.Lead]; armed {
		return attack.Reach(ctx)
	}
	return 0
}

// contests is the one opponent the fighter contests distance with: the
// target of their leading attack.
func (x *Fighter) contests() *Fighter {
	return x.Targets[x.Lead]
}

// holds is how far the fighter's attacks aimed at one who flees are in
// their way, 0 if none is.
func (x *Fighter) holds(ctx Context, fleer *Fighter) float64 {
	furthest := 0.0
	for part, attack := range x.Attacks {
		if x.Targets[part] == fleer {
			furthest = max(furthest, attack.Reach(ctx))
		}
	}
	return furthest
}

// faces is how far the weapon of an opponent is in the fighter's way:
// their leading attack, or for one who flees whatever is aimed at them.
func (x *Fighter) faces(ctx Context, opponent *Fighter) float64 {
	if x.Fleeing {
		return opponent.holds(ctx, x)
	}
	return opponent.reach(ctx)
}

// Footing is what the fighter wants of the distance to an opponent now
// at distance: the best distance of their leading attack, or to get
// further away if they flee. moves is whether they move for the
// opponent at all.
func (x *Fighter) Footing(ctx Context, opponent *Fighter, distance float64) (footing Footing, moves bool) {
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
func (f *Fight) ready(ctx Context, x *Fighter) {
	// One who cannot move cannot flee, and fights on where they are
	// until they can again.
	x.Fleeing = x.Flees && x.Object.Mobile(ctx)
	aims, targets := map[string]string{}, map[string]*Fighter{}
	for part, target := range x.Aims {
		if slices.Contains(f.fighters, target) {
			aims[part], targets[part] = target.id(), target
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
		if _, attacks := x.Attacks[part]; !attacks || targets[part] != old {
			x.letGo(part)
		}
		// A new target costs the attack its tempo.
		if targets[part] != old {
			delete(x.Blows, part)
		}
	}
	x.Targets = map[string]*Fighter{}
	for part := range x.Attacks {
		x.Targets[part] = targets[part]
	}
	x.Lead, _ = x.Object.MainAttack(ctx, x.Attacks)
	maps.DeleteFunc(x.Blows, func(part string, begun Swing) bool {
		attack, found := x.Attacks[part]
		return !found || !begun.Of(attack)
	})
}

// Pursuers are those who aim at a fighter, the nearest first: that is
// the one they run from if they flee.
func (f *Fight) Pursuers(ctx Context, x *Fighter) []*Fighter {
	var pursuers []*Fighter
	for _, enemy := range f.fighters {
		for part := range enemy.Attacks {
			if enemy.Targets[part] == x {
				pursuers = append(pursuers, enemy)
				break
			}
		}
	}
	slices.SortStableFunc(pursuers, func(a, b *Fighter) int {
		return cmp.Compare(Within(f.distance(ctx, x, a), f.distance(ctx, x, b)), f.distance(ctx, x, b))
	})
	return pursuers
}

// Holding lists those who aim at a fighter who flees and whom they are
// not yet clear of, see Clear, the nearest first.
func (f *Fight) Holding(ctx Context, x *Fighter) []*Fighter {
	return slices.DeleteFunc(f.Pursuers(ctx, x), func(enemy *Fighter) bool {
		return Clear(f.distance(ctx, x, enemy), enemy.holds(ctx, x), x.Margin)
	})
}

// Partner is the one opponent a fighter moves for, and faces: the
// target of their leading attack, or for one who flees the nearest of
// those Holding them. One who flees keeps the pursuer they run from
// until Fighter.Keep, while that one still holds them: between two
// pursuers who is nearest changes with every step back from either,
// and their movement would be worked out over and over in one instant.
func (f *Fight) Partner(ctx Context, x *Fighter) *Fighter {
	if !x.Fleeing {
		return x.contests()
	}
	pursuers := f.Holding(ctx, x)
	if ctx.Now().Before(x.Keep) && x.Wish.Fleeing && slices.Contains(pursuers, x.Wish.Partner) {
		return x.Wish.Partner
	}
	if len(pursuers) > 0 {
		return pursuers[0]
	}
	return nil
}

// loosen has every hand let go of one it holds who is further off than
// its hold reaches, see Gear.LetGo: nobody walks off with a grip on
// somebody who stays. What was thrown is in no hand. It is done when
// the fight is worked out, so a hold ends at the first event after the
// two are out of reach and not as they get there.
func (f *Fight) loosen(ctx Context) {
	for _, x := range f.fighters {
		for part, attack := range x.Attacks {
			target := x.Targets[part]
			if attack.Hold.Effect == "" || attack.Missile || attack.Thrown || !slices.Contains(f.fighters, target) {
				continue
			}
			if !attack.Reaches(ctx, f.distance(ctx, x, target)) {
				x.letGo(part)
			}
		}
	}
}

// plan brings the fight up to date after an event: who fights whom, how
// everybody moves, and which blows begin. It stops short and says so
// when somebody is dead, as one who joined so, or when one who flees
// has got clear.
func (f *Fight) plan(ctx Context, rng *rand.Rand) []FightEvent {
	if dead := f.bury(false); len(dead) > 0 {
		return dead
	}
	f.loosen(ctx)
	for _, x := range f.fighters {
		f.ready(ctx, x)
		if target := x.contests(); target != nil {
			f.enter(ctx, x, target)
		}
	}
	for _, x := range f.fighters {
		was := x.clear
		x.clear = x.Fleeing && len(f.Holding(ctx, x)) == 0
		if x.clear && !was {
			return []FightEvent{GotClear{Fighter: x}}
		}
	}
	f.steer(ctx, rng)
	f.begin(ctx, rng)
	f.stale = false
	return nil
}

// steering is the working out of everybody's movement at one time.
type steering struct {
	wishes   map[*Fighter]Wish
	footings map[*Fighter]Footing
	due      map[*Fighter]bool
}

// mutual says a fighter and their partner move for each other.
func (s steering) mutual(x *Fighter) bool {
	partner := s.wishes[x].Partner
	return partner != nil && s.wishes[partner].Partner == x && s.wishes[x].Moves && s.wishes[partner].Moves
}

// wishes works out what everybody wants now, and marks those whose
// movement must be worked out anew: whose time for it has come, who
// want something else than when it was last worked out, whose speed
// has changed, or who move for one of these.
func (f *Fight) wishes(ctx Context) steering {
	s := steering{map[*Fighter]Wish{}, map[*Fighter]Footing{}, map[*Fighter]bool{}}
	var changed []*Fighter
	for _, x := range f.fighters {
		if f.Plane.Slow(ctx, x.Object) {
			changed = append(changed, x)
		}
		w := Wish{Partner: f.Partner(ctx, x), Fleeing: x.Fleeing, Mobile: x.Object.Mobile(ctx)}
		x.Wish.Mobile = x.Wish.Mobile && w.Mobile
		if w.Partner != nil {
			footing, moves := x.Footing(ctx, w.Partner, f.distance(ctx, x, w.Partner))
			// Not the reach of the footing: that is the distance itself
			// when the two are a hair from the edge, see alike.
			s.footings[x], w.Moves, w.Reach = footing, moves, x.faces(ctx, w.Partner)
			if !x.Fleeing {
				w.Distance = x.Attacks[x.Lead].Distance
			}
		}
		s.wishes[x] = w
		s.due[x] = w != x.Wish || !x.Look.IsZero() && !ctx.Now().Before(x.Look)
	}
	// One whose speed has changed, and those who move for them, are
	// worked out anew, unless footwork decided how they move: a blow
	// that lands sets no footwork rolling.
	for _, x := range changed {
		for _, y := range f.fighters {
			if (y == x || s.wishes[y].Partner == x) && !f.Plane.Contested(ctx, y.id()) {
				s.due[y] = true
			}
		}
	}
	for again := true; again; {
		again = false
		for _, x := range f.fighters {
			if partner := s.wishes[x].Partner; !s.due[x] && partner != nil && s.due[partner] {
				s.due[x], again = true, true
			}
		}
	}
	return s
}

// steer works out anew the movement of everybody for whom it must be,
// see wishes. Two who move for each other are worked out together.
func (f *Fight) steer(ctx Context, rng *rand.Rand) {
	s := f.wishes(ctx)
	// Pairs first, and then each after the one they move for, so that
	// everybody finds their partner moving as they will. Those who move
	// for each other in a ring have no such order, and are taken as
	// they come. One who stands waits for nobody.
	for _, paired := range []bool{true, false} {
		for waited := false; ; {
			progress, waiting := false, false
			for _, x := range f.fighters {
				if !s.due[x] || s.mutual(x) != paired {
					continue
				}
				if !paired && !waited && s.wishes[x].Moves && s.due[s.wishes[x].Partner] {
					waiting = true
					continue
				}
				progress = true
				f.move(ctx, x, s, paired, rng)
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
func (f *Fight) move(ctx Context, x *Fighter, s steering, paired bool, rng *rand.Rand) {
	w := s.wishes[x]
	moved := []*Fighter{x}
	var theirs *Footing
	if paired {
		footing := s.footings[w.Partner]
		moved, theirs = append(moved, w.Partner), &footing
	}
	for _, m := range moved {
		m.Turned = s.wishes[m].Partner != nil && s.footings[m].Turned(f.distance(ctx, m, s.wishes[m].Partner))
	}
	look := time.Time{}
	if w.Moves {
		mine := s.footings[x]
		mine.Turn = f.turn(ctx, x, s.wishes)
		if paired {
			theirs.Turn = f.turn(ctx, w.Partner, s.wishes)
		}
		look = f.Plane.Move(Act(ctx), x.Object, w.Partner.Object, mine, theirs, rng)
	} else {
		f.Plane.Stand(ctx, x.id())
	}
	for _, m := range moved {
		if s.wishes[m].Partner != m.Wish.Partner || s.wishes[m].Fleeing != m.Wish.Fleeing || !ctx.Now().Before(m.Keep) {
			m.Keep = ctx.Now().Add(ctx.ServerConfig().GetCombatRules().Step.Duration())
		}
		s.due[m], m.Wish, m.Look = false, s.wishes[m], look
	}
}

// Turn is how far round the one they move for a fighter wants to get
// now, see Footing.Turn, and 0 for one who moves for nobody.
func (f *Fight) Turn(ctx Context, x *Fighter) float64 {
	if x.Wish.Partner == nil {
		return 0
	}
	wishes := map[*Fighter]Wish{}
	for _, other := range f.fighters {
		wishes[other] = other.Wish
	}
	return f.turn(ctx, x, wishes)
}

// turn is the Footing.Turn of a fighter who moves for a partner. One
// who flees goes the way that keeps them furthest from all who hold
// them. Any other spreads out around the partner with the others who
// move for the same one and do not flee, unless the partner has turned
// to run: there is no getting round a runner, only after them. In front
// is the one the partner moves for, whoever that is, or else the first
// of the others. It is no part of the wish: who stands where changes
// all the time, and the movement of everybody would be worked out anew
// at every event.
func (f *Fight) turn(ctx Context, x *Fighter, wishes map[*Fighter]Wish) float64 {
	partner := wishes[x].Partner
	ways := func(from *Fighter, to []*Fighter) []Point {
		result := []Point{}
		for _, other := range to {
			result = append(result, f.Plane.Way(ctx, from.id(), other.id()))
		}
		return result
	}
	if x.Fleeing {
		rest := slices.DeleteFunc(f.Holding(ctx, x), func(holder *Fighter) bool { return holder == partner })
		return Escape(ways(x, []*Fighter{partner})[0], ways(x, rest))
	}
	if partner.Turned {
		return 0
	}
	var round []*Fighter
	if faced := wishes[partner].Partner; faced != nil {
		round = append(round, faced)
	}
	for _, mate := range f.fighters {
		if !mate.Fleeing && wishes[mate].Partner == partner && !slices.Contains(round, mate) {
			round = append(round, mate)
		}
	}
	own := slices.Index(round, x)
	around := ways(partner, round)
	return Flank(around[0], around[own], slices.Delete(slices.Clone(around), own, own+1))
}

// begin starts every blow whose weapon is free and whose target is in
// reach.
func (f *Fight) begin(ctx Context, rng *rand.Rand) {
	for _, x := range f.fighters {
		for _, part := range slices.Sorted(maps.Keys(x.Attacks)) {
			attack, target := x.Attacks[part], x.Targets[part]
			if _, busy := x.Blows[part]; busy || !attack.Reaches(ctx, f.distance(ctx, x, target)) {
				continue
			}
			act := x.landed[part]
			if act == nil {
				act = Act(ctx)
			}
			// What was ready before the fight takes no time and no work.
			var begun Blow
			if !x.Drawn || !ctx.Now().Equal(f.began) || x.drew[part] {
				begun = attack.Begin(act, x.Object, target.id(), rng)
			}
			x.Blows[part], x.drew[part] = Swing{Blow: begun, Lands: ctx.Now().Add(begun.Took), With: itemID(attack.Weapon.Item)}, true
		}
		clear(x.landed)
	}
}

// horizon is when movement next needs looking at: when somebody's time
// for it comes, or when two who are moving come to a distance at which
// something changes. No time means never.
func (f *Fight) horizon(ctx Context) time.Time {
	var at time.Time
	sooner := func(t time.Time) {
		if at.IsZero() || t.Before(at) {
			at = t
		}
	}
	when := func(x, other *Fighter, distance float64) {
		if t, found := f.Plane.When(ctx, x.id(), other.id(), distance); found {
			sooner(t)
		}
	}
	for _, x := range f.fighters {
		if !x.Look.IsZero() {
			sooner(x.Look)
		}
		// One who flees picks whom to run from anew when the time they
		// keep a pursuer for is up.
		if x.Fleeing && ctx.Now().Before(x.Keep) {
			sooner(x.Keep)
		}
		if _, until := x.Object.Slowed(ctx); !until.IsZero() {
			sooner(until)
		}
		// One who is clear and has stayed is held anew when a pursuer
		// comes nearer than they had to get away to. At that distance
		// itself they are still clear, see Clear, so it is the first
		// distance that is not taken for it, see Within.
		if x.clear {
			for _, pursuer := range f.Pursuers(ctx, x) {
				if holds := pursuer.holds(ctx, x); holds > 0 {
					when(x, pursuer, holds+x.Margin-2*hair)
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
func (f *Fight) facing(ctx Context, x *Fighter) Point {
	if x.Turned {
		return f.Plane.Going(ctx, x.id())
	}
	if faced := f.Partner(ctx, x); faced != nil {
		return f.Plane.Way(ctx, x.id(), faced.id())
	}
	return Point{}
}

// Strike lands the blow of one part of a fighter now, on the one it is
// aimed at, and returns what came of it. Advance does it when the
// blow's time has come. A caller does it for a blow that something
// else sets off: it lands as the one under way would have, or with no
// handicap and no tiredness rolled if none is. Nothing happens, and
// nothing is returned, unless the attacker is in the fight and the part
// attacks somebody, see Fighter.Attacks: nobody strikes one who has
// left. The fight is then worked out anew, see Next. Caller must hold
// write access to both fighters, and to what they hold and wear. rng
// must not be nil.
func (f *Fight) Strike(ctx Context, attacker *Fighter, part string, rng *rand.Rand) []FightEvent {
	defender := attacker.Targets[part]
	if defender == nil || !slices.Contains(f.fighters, attacker) {
		return nil
	}
	f.stale = true
	wasOut := defender.Object.Unconscious(ctx)
	act := Act(ctx)
	distance := f.distance(ctx, attacker, defender)
	attack := attacker.Attacks[part]
	attack.Moved = attacker.Moved
	// What a fighter parries with depends on which of their weapons is
	// open at this moment, so it is worked out as the blow lands.
	_, defender.Defences = defender.Object.Kit(ctx, defender.Held, defender.Worn, nil, nil)
	defender.Defences.Side = Side(f.facing(ctx, defender), f.Plane.Way(ctx, defender.id(), attacker.id()))
	result := attack.Resolve(act, attacker.Object, defender.Object, defender.Defences, attacker.Blows[part].Blow, distance, rng)
	delete(attacker.Blows, part)
	attacker.landed[part] = act
	attacker.Moved = 0
	events := []FightEvent{Struck{Attacker: attacker, Defender: defender, Part: part, Attack: attack, Distance: distance, Result: result}}
	if result.Severed {
		defender.shed(ctx, result.Part)
	}
	switch {
	case defender.Object.Dead():
		f.Leave(defender)
		events = append(events, Died{Fighter: defender, Helpless: wasOut})
	case !wasOut && defender.Object.Unconscious(ctx):
		events = append(events, PassedOut{Fighter: defender})
	}
	return events
}

// shed has the fighter let go of whom they held with a part that was
// cut off, and with the parts below it, while what was in them is
// still known.
func (x *Fighter) shed(ctx Context, cut string) {
	cfg, _ := x.Object.bodyConfig(ctx)
	for part := range x.Targets {
		if cfg.Under(part, cut) {
			x.letGo(part)
		}
	}
}
