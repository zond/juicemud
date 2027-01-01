package structs

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Point is a place on a Plane, or a way across it, in metres along its
// two axes.
type Point struct {
	X, Y float64
}

func (p Point) plus(q Point) Point    { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) minus(q Point) Point   { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) times(f float64) Point { return Point{p.X * f, p.Y * f} }
func (p Point) dot(q Point) float64   { return p.X*q.X + p.Y*q.Y }
func (p Point) length() float64       { return math.Hypot(p.X, p.Y) }

// turned is the point turned round the origin by angle, in radians
// anticlockwise.
func (p Point) turned(angle float64) Point {
	sin, cos := math.Sincos(angle)
	return Point{p.X*cos - p.Y*sin, p.X*sin + p.Y*cos}
}

// Place is where one fighter is in a fight, and how they are moving.
type Place struct {
	// At is where on the Plane the fighter was at the time Since.
	At Point
	// Velocity is how the fighter moves, in metres per second, from
	// Since until Until. After that they stand. So where a fighter is at
	// any time takes no event to keep up to date, and where they are
	// going is told by the three: a change of speed changes when they
	// get there and not where, see Plane.Slow.
	Velocity     Point
	Since, Until time.Time
	// Left is the share of their speed the fighter had left when
	// Velocity was set, see Object.Slowed and Plane.Slow. Whoever sets a
	// Velocity by hand sets it too: one moving with none is never slowed
	// by degrees, only stopped.
	Left float64
	// Stopped says the fighter cannot move for now and is held where
	// they are, At, on the way they were going: Velocity is how they go
	// on when they can again, for as long as from Since until Until.
	Stopped bool
	// Contest is until when footwork has decided how the fighter moves,
	// see Plane.Contested. No time if it did not.
	Contest time.Time
}

// at is where the fighter is at a time.
func (p Place) at(now time.Time) Point {
	if p.Until.Before(now) {
		now = p.Until
	}
	if p.Stopped || !now.After(p.Since) {
		return p.At
	}
	return p.At.plus(p.Velocity.times(now.Sub(p.Since).Seconds()))
}

// velocity is how the fighter is moving at a time.
func (p Place) velocity(now time.Time) Point {
	if p.Stopped || now.Before(p.Since) || !now.Before(p.Until) {
		return Point{}
	}
	return p.Velocity
}

// underWay says the fighter has not got where they were going.
func (p Place) underWay(now time.Time) bool {
	return p.Stopped || p.velocity(now) != (Point{})
}

// Plane is where those in one fight are, by object ID. A room has no
// shape, so the fight gets a flat floor without walls of its own: the
// least on which distances between many fighters agree with each other,
// and on which one can be surrounded.
//
// A fighter is put on the plane by setting their place, and one who
// leaves is taken out. A Fight does both, see Fight.Enter and
// Fight.Leave. The plane knows no sides: where a newcomer comes in is
// for whoever runs the fight to say.
type Plane map[string]Place

// At is where a fighter on the plane is now.
func (p Plane) At(ctx Context, id string) Point {
	return p[id].at(ctx.Now())
}

// Distance is how far apart two on the plane are now, in metres. It is
// worked out from two places, so two who have settled at 1.2 m are a
// rounding error from it: the rules take a hair's breadth for nothing,
// see Within.
func (p Plane) Distance(ctx Context, a, b string) float64 {
	return p.At(ctx, a).minus(p.At(ctx, b)).length()
}

// Way is the straight way from one on the plane to another now. See
// Flank and Escape for its use.
func (p Plane) Way(ctx Context, from, to string) Point {
	return p.At(ctx, to).minus(p.At(ctx, from))
}

// Going is how the fighter is moving now, in metres a second each way,
// and no way for one who stands.
func (p Plane) Going(ctx Context, id string) Point {
	return p[id].velocity(ctx.Now())
}

// settle makes now the time a fighter's place is told from, and returns
// the place. One who is stopped has as long left to go as they had.
func (p Plane) settle(now time.Time, id string) Place {
	place := p[id]
	if place.Stopped {
		place.Since, place.Until = now, now.Add(place.Until.Sub(place.Since))
	} else {
		place.At, place.Velocity, place.Since = place.at(now), place.velocity(now), now
	}
	p[id] = place
	return place
}

// Stand stops a fighter where they are now, with nowhere to go.
func (p Plane) Stand(ctx Context, id string) {
	p[id] = Place{At: p.At(ctx, id), Since: ctx.Now()}
}

// Contested says footwork has decided how a fighter moves for now, see
// Plane.Move: it was rolled for the step under way, and what it decided
// stands until the time Move returned for it. Until then it is not
// rolled again between the two, whatever either of them wants meanwhile
// and however their speed changes, see Plane.Slow.
func (p Plane) Contested(ctx Context, id string) bool {
	return ctx.Now().Before(p[id].Contest)
}

// release ends what footwork decided for a fighter, whose movement is
// being worked out anew or whose opponent in it is gone.
func (p Plane) release(id string) {
	place := p[id]
	place.Contest = time.Time{}
	p[id] = place
}

// Slow has a fighter on the plane go on to where they were going by the
// share of their speed they have left now, see Object.Slowed. It is for
// a change that happens at once: a wound to a leg, a hold that takes or
// ends, passing out, coming to. A change of speed rolls nothing, and is
// no new struggle.
//
// They go from where they are at the share of the speed they had, also
// when that was less than they could do, to go with a slower opponent,
// and get where they were going as much later or sooner. So no change
// of speed takes anybody further than their movement was to take them,
// past the edge of a reach or the place they were going to, and one who
// is slowed and then let go has lost time and no ground. One who cannot
// move, see Object.Mobile, is stopped on the way and goes on when they
// can again. One who stood, or was where they were going, is not set
// moving: that is for Plane.Move. Nobody else is touched.
//
// Whoever runs the fight then has Plane.Move work out anew the movement
// of the fighter and of those who move for them, but not of any of
// these whose movement is Contested.
// Caller must hold read access to the object.
func (p Plane) Slow(ctx Context, o *Object) {
	now := ctx.Now()
	if place, on := p[o.Unsafe.ID]; !on || !place.underWay(now) {
		return
	}
	place := p.settle(now, o.Unsafe.ID)
	left := o.going(ctx)
	place.Stopped = left <= 0
	if left > 0 && place.Left > 0 {
		factor := left / place.Left
		// One with so little of their speed that no time can hold how
		// long the way would take is stopped.
		if rest := float64(place.Until.Sub(now)) / factor; rest < math.MaxInt64 {
			place.Velocity, place.Left = place.Velocity.times(factor), left
			place.Until = now.Add(time.Duration(rest))
		} else {
			place.Stopped = true
		}
	}
	p[o.Unsafe.ID] = place
}

// bearing is which way a way leads, in radians anticlockwise from the X
// axis.
func (p Point) bearing() float64 {
	return math.Atan2(p.Y, p.X)
}

// arc is the anticlockwise angle from one bearing to another, from 0
// up to a full turn.
func arc(from, to float64) float64 {
	return math.Mod(math.Mod(to-from, 2*math.Pi)+2*math.Pi, 2*math.Pi)
}

// Side is the Defences.Side of a blow: how far round from front, the
// way a fighter faces, the way from them to the attacker is, see
// Plane.Way. A fighter faces the one they move for, and one who has
// turned to run the way they go, see Plane.Going. It is from 0 to half
// a turn, the same to either side, and 0 with no way to tell: for one
// who faces no way, and with the attacker where the fighter stands.
func Side(front, from Point) float64 {
	if front == (Point{}) || from == (Point{}) {
		return 0
	}
	return math.Abs(math.Remainder(from.bearing()-front.bearing(), 2*math.Pi))
}

// Flank is the Footing.Turn of one of several who move for the same
// opponent, so that they spread out evenly around them. front is the
// way from the opponent to the one the opponent moves for, own the way
// to the fighter, see Plane.Way, and others the ways to the rest. One
// place is straight in front of the opponent, so whoever the opponent
// has to do with need not go anywhere, and the rest are even round from
// it. The fighters take them in the order they stand in round the
// opponent, anticlockwise from the front. Each of them works out the
// same places so, and they get there in one walk. Those at the same
// bearing get the same place: whoever places fighters must not stack
// them. Alone in front the turn is 0.
func Flank(front, own Point, others []Point) float64 {
	// One a rounding error short of the front is in front, and not a
	// whole turn round.
	round := func(way Point) float64 {
		at := arc(front.bearing(), way.bearing())
		if (2*math.Pi-at)*way.length() < hair {
			return 0
		}
		return at
	}
	at := round(own)
	before := 0
	for _, other := range others {
		if round(other) < at {
			before++
		}
	}
	place := 2 * math.Pi * float64(before) / float64(len(others)+1)
	return math.Remainder(place-at, 2*math.Pi)
}

// Escape is the Footing.Turn of one who flees from several opponents
// they are not clear of, see Clear: the way to run that keeps them
// furthest from all of them. first is the way from the fighter to the
// opponent they move for, see Plane.Way, and others are the ways to the
// rest. The fighter heads for the middle of a gap between two of them:
// the one where whoever they pass nearest is furthest off, counting one
// they leave behind as passed where they are now. So with all of them
// to one side the fighter runs away from the lot, and one far off counts
// for less than one at arm's length. Of two gaps as good it is the
// wider, and then the first anticlockwise from the opponent they move
// for. They never go towards that opponent, though, whose reach they
// are getting out of or just got out of: a gap whose middle is
// more than a quarter turn from straight away is not taken, and the
// way a quarter turn off is, if it is the best there is. From one
// opponent the way is straight away from them, and the turn is 0.
func Escape(first Point, others []Point) float64 {
	type holder struct{ arc, far float64 }
	holders := []holder{{far: first.length()}}
	for _, other := range others {
		holders = append(holders, holder{arc(first.bearing(), other.bearing()), other.length()})
	}
	slices.SortFunc(holders, func(a, b holder) int { return cmp.Compare(a.arc, b.arc) })
	// The two ways a quarter turn from straight away are tried as they
	// are, and lose to a gap as good.
	tries := []struct{ heading, gap float64 }{{heading: math.Pi / 2}, {heading: 3 * math.Pi / 2}}
	for i, h := range holders {
		gap := 2*math.Pi - h.arc
		if i+1 < len(holders) {
			gap = holders[i+1].arc - h.arc
		}
		if middle := h.arc + gap/2; math.Abs(middle-math.Pi) <= math.Pi/2 {
			tries = append(tries, struct{ heading, gap float64 }{middle, gap})
		}
	}
	heading, room, width := 0.0, -1.0, -1.0
	for _, try := range tries {
		passed := math.Inf(1)
		for _, other := range holders {
			// One a quarter turn or more off the way is left behind.
			off := min(arc(other.arc, try.heading), arc(try.heading, other.arc), math.Pi/2)
			passed = min(passed, other.far*math.Sin(off))
		}
		if passed > room || passed == room && try.gap > width {
			heading, room, width = try.heading, passed, try.gap
		}
	}
	return heading - math.Pi
}

// mover is one of two fighters whose movement is being worked out.
type mover struct {
	who, other *Object
	Footing
	// away is the way along the axis between the two that leads from
	// the other to this one.
	away float64
	// turned is Footing.Turned at the distance the two have. runs says
	// they go Footing.Turn round from straight away: one who flees and
	// is short of the distance they want, in reach or out of it. One
	// who is clear of the other only keeps away from them, straight,
	// and one who loses a struggle gives ground straight back.
	turned, runs bool
	// round is the straight way to the place Footing.Turn round the
	// other at the distance the mover wants, for one who does not flee
	// and has that far to go. Otherwise it is no way.
	round Point
	// speed is how fast the mover goes, along the axis unless they run
	// or go round, and paced the pace last rolled for them, 0 if none
	// was.
	speed, paced float64
	// beside is how the mover goes across the axis to stay with the
	// other.
	beside Point
}

// seat is a mover for a footing, of two who are distance apart along
// axis.
func seat(who, other *Object, footing Footing, away float64, axis Point, distance float64) *mover {
	m := &mover{who: who, other: other, Footing: footing, away: away, turned: footing.Turned(distance)}
	m.runs = footing.Flees && footing.Distance > distance
	// Nobody steps a hair's breadth, see Within.
	if !footing.Flees && 2*footing.Distance*math.Abs(math.Sin(footing.Turn/2)) >= hair {
		m.round = axis.times(away * footing.Distance).turned(footing.Turn).minus(axis.times(away * distance))
	}
	return m
}

// placed says the mover is where they want to be from the other, now at
// distance.
func (m *mover) placed(distance float64) bool {
	return m.Distance == distance && m.round == (Point{})
}

// pace rolls how fast the mover goes, towards the other or away. Moving
// away is slower, unless they have turned to run.
func (m *mover) pace(act *Action, backing bool, rng *rand.Rand) float64 {
	m.paced = m.who.Speed(act, m.other.Unsafe.ID, m.Effort, rng)
	if backing && !m.turned {
		m.paced *= act.ServerConfig().GetCombatRules().BackingPace
	}
	return m.paced
}

// velocity rolls how fast the mover goes to get the other from distance
// to the distance goal.
func (m *mover) velocity(act *Action, distance, goal float64, rng *rand.Rand) float64 {
	return m.away * m.pace(act, goal > distance, rng) * math.Copysign(1, goal-distance)
}

// follow rolls how fast the mover goes when nothing is in their way and
// the other moves along the axis at speed: for the place they want, or
// if they have it, with the other as far as they are quick enough. One
// who flees keeps away from one who comes at them so, and does not go
// after one who leaves.
func (m *mover) follow(act *Action, distance, speed float64, rng *rand.Rand) float64 {
	if !m.placed(distance) {
		return m.velocity(act, distance, m.Distance, rng)
	}
	// The other comes towards the mover if they go the mover's way.
	coming := speed*m.away > 0
	if speed == 0 || m.Flees && !coming {
		return 0
	}
	limit := m.pace(act, coming, rng)
	return max(-limit, min(limit, speed))
}

// stay has a mover who does not flee go with an other who moves across
// the axis at drift, with what their speed along the axis leaves of
// their pace: nothing for one who is on their way to their place. A
// pace is rolled if none was. The other must not be doing the same for
// the mover: two who went with each other so would never get round one
// another.
func (m *mover) stay(act *Action, drift Point, rng *rand.Rand) {
	if m.Flees || drift.length() < hair {
		return
	}
	if m.paced == 0 {
		m.pace(act, false, rng)
	}
	if spare := m.paced*m.paced - m.speed*m.speed; spare > 0 {
		m.beside = drift.times(min(1, math.Sqrt(spare)/drift.length()))
	}
}

// course is how the mover goes at their speed: along axis and beside
// the other, for one who runs Footing.Turn round from the axis, and for
// one who goes round straight for their place.
func (m *mover) course(axis Point) Point {
	switch {
	case m.runs:
		return axis.times(m.speed).turned(m.Turn)
	case m.round != (Point{}):
		return m.round.times(math.Abs(m.speed) / m.round.length())
	}
	return axis.times(m.speed).plus(m.beside)
}

// across is the part of a velocity that does not lie along axis.
func across(velocity, axis Point) Point {
	return velocity.minus(axis.times(velocity.dot(axis)))
}

// crossing is when two who are now apart by gap, and move against each
// other at velocity, are next limit apart, if that is before look.
// Otherwise it is look.
func crossing(look, now time.Time, gap, velocity Point, limit float64) time.Time {
	speed := velocity.length()
	if speed == 0 {
		return look
	}
	// The gap is taken apart into how far along the way they move it
	// lies and how far off it, and only the first changes: they are
	// limit apart where it is edge, before or behind.
	way := Point{velocity.X / speed, velocity.Y / speed}
	along, off := gap.dot(way), gap.X*way.Y-gap.Y*way.X
	if math.Abs(off) > limit {
		return look
	}
	edge := math.Sqrt(limit*limit - off*off)
	if limit == gap.length() {
		// Two who are limit apart now are next so when along has changed
		// sign. Said so, since the square root is a rounding error off
		// and would have them cross the limit they stand on at once. If
		// they get no more than a hair's breadth nearer on the way, they
		// have not left it, see Within.
		if limit-math.Abs(off) < hair {
			return look
		}
		edge = math.Abs(along)
	}
	seconds := math.Inf(1)
	for _, at := range []float64{-edge, edge} {
		if after := (at - along) / speed; after > 0 {
			seconds = min(seconds, after)
		}
	}
	if seconds >= look.Sub(now).Seconds() {
		return look
	}
	// Rounded up, so that the limit is reached and not nearly reached:
	// the nanosecond too many is far less than a hair's breadth.
	return now.Add(time.Duration(math.Ceil(seconds * 1e9)))
}

// Move works out how a fighter moves from now on to get another at the
// distance they want, and sets them moving on the plane. It returns the
// time their movement must be worked out again, or no time if nobody
// moves.
//
// other is the other's footing if each is the one the other moves for.
// Then both are set moving here, and the time returned holds for both.
// Otherwise it is nil, and the other keeps moving as they were, see
// pairing.trail.
//
// One who cannot move, see Object.Mobile, stands and rolls nothing, and
// the other of a pair then moves as if alone.
//
// The distance is settled along the axis, the straight way between the
// two, as if nobody else were there.
//
// When both are where they want to be, nothing is rolled and nobody
// moves. If the two do not want to go the same way and either is
// pressed, see Footing.Reach, footwork decides, see pairing.contend.
// The weapon of one who flees, see Footing.Flees, presses nobody.
// Otherwise nothing is in anybody's way, see pairing.approach. Nothing
// stops two from walking through each other.
//
// One who flees and is short of the distance they want has one way to
// go, in reach and out of it: Footing.Turn round from straight away.
// When they win a struggle they go as far and as fast that way as
// they would have gone straight away, so the further round the way is
// the less they gain on the other, who goes beside them as far as they
// are quick enough. If they lose the struggle they give ground
// straight back, and the other, who spends their pace on closing, does
// not go beside them.
//
// Moving and struggling are work for as long as they last: each fighter
// who does either rolls their effort, and what it costs comes off their
// roll.
//
// A Fight calls this for a fighter when the time it returned has come,
// when what the fighter wants has changed, when the reach of
// a weapon they are up against has, when the one they move for was set
// moving anew by someone else, and after Plane.Slow: but while footwork
// decides how they move, see Plane.Contested, only when the time has
// come. So footwork is rolled between two no more often than it says
// here, whoever runs the fight. A new Footing.Turn alone is no reason
// to call it: it is read when the movement is worked out anyway.
// Both must be on the plane. Caller must hold write access to both
// objects. rng must not be nil.
func (p Plane) Move(act *Action, a, b *Object, mine Footing, other *Footing, rng *rand.Rand) time.Time {
	p.release(a.Unsafe.ID)
	if other != nil {
		p.release(b.Unsafe.ID)
	}
	if other != nil && !b.Mobile(act) {
		p.Stand(act, b.Unsafe.ID)
		other = nil
	}
	if !a.Mobile(act) {
		p.Stand(act, a.Unsafe.ID)
		if other == nil {
			return time.Time{}
		}
		return p.Move(act, b, a, *other, nil, rng)
	}
	s := p.pair(act, a, b, mine, other, rng)
	limits := []float64{s.mine.Distance, s.theirs.Distance, s.mine.edge(s.distance), s.theirs.edge(s.distance)}
	switch {
	case !s.paired:
		limits = s.trail()
	case s.ma.placed(s.distance) && s.mb.placed(s.distance):
	case s.mine.Distance == s.distance && s.theirs.Distance == s.distance:
		s.ma.speed, s.mb.speed = s.ma.follow(act, s.distance, 0, rng), s.mb.follow(act, s.distance, 0, rng)
	// By sign and not by product: one who flees from a reach without end
	// wants a distance without end.
	case cmp.Compare(s.mine.Distance, s.distance)*cmp.Compare(s.theirs.Distance, s.distance) <= 0 && (s.mine.pressed(s.distance) || s.theirs.pressed(s.distance)):
		return s.contend()
	default:
		s.approach()
	}
	return s.set(limits)
}

// pairing is the working out of how two on a plane move, see
// Plane.Move: a for b, and b for a if they are paired.
type pairing struct {
	plane Plane
	act   *Action
	rng   *rand.Rand
	a, b  *Object
	// pa and pb are the places of the two as of now, and ma and mb how
	// they are to move, with the footings mine and theirs.
	pa, pb       Place
	ma, mb       *mover
	mine, theirs Footing
	paired       bool
	// going is how b goes: as they were going, and once a pair is set
	// moving, as they were set.
	going Point
	// gap is the way from b to a, distance its length and axis its
	// direction.
	gap, axis Point
	distance  float64
	// look is when the movement is to be worked out again at the latest.
	now, look time.Time
}

// pair is the pairing of two who can both be moved, as they are now.
func (p Plane) pair(act *Action, a, b *Object, mine Footing, other *Footing, rng *rand.Rand) *pairing {
	now := act.Now()
	s := &pairing{plane: p, act: act, rng: rng, a: a, b: b, mine: mine, paired: other != nil, now: now}
	s.pa, s.pb = p.settle(now, a.Unsafe.ID), p.settle(now, b.Unsafe.ID)
	// One who is stopped on their way stands, see Place.Stopped.
	s.going = s.pb.Velocity
	if s.pb.Stopped {
		s.going = Point{}
	}
	s.pa.Stopped = false
	if s.paired {
		s.pb.Stopped = false
		s.theirs = *other
	}
	s.gap = s.pa.At.minus(s.pb.At)
	s.distance = s.gap.length()
	// Two at one place have no way from one to the other, and any will do.
	s.axis = Point{X: 1}
	if s.distance > 0 {
		s.axis = Point{s.gap.X / s.distance, s.gap.Y / s.distance}
	}
	alike(s.distance, &s.mine, &s.theirs)
	// A weapon is in the way of those its holder keeps off, and one who
	// flees keeps nobody off.
	if s.mine.Flees {
		s.theirs.Reach = 0
	}
	if s.theirs.Flees {
		s.mine.Reach = 0
	}
	s.ma, s.mb = seat(a, b, s.mine, 1, s.axis, s.distance), seat(b, a, s.theirs, -1, s.axis, s.distance)
	s.look = now.Add(act.ServerConfig().GetCombatRules().Step.Duration())
	return s
}

// trail sets how a goes when b does not move for them: b keeps moving
// as they were, a follows them at their own speed, footwork is not
// rolled, and Footing.Reach only says whether one who flees has turned,
// see Footing.Turned. One who is where they want to be stays with the
// other all the way, as far as they are quick enough. It returns the
// distances at which the movement is to be looked at again.
func (s *pairing) trail() []float64 {
	if s.going != (Point{}) && s.pb.Until.Before(s.look) {
		s.look = s.pb.Until
	}
	s.ma.speed = s.ma.follow(s.act, s.distance, s.going.dot(s.axis), s.rng)
	s.ma.stay(s.act, across(s.going, s.axis), s.rng)
	limits := []float64{s.mine.Distance}
	if s.mine.Flees {
		limits = append(limits, s.mine.edge(s.distance))
	}
	return limits
}

// contend has footwork decide between the two, sets them moving by it
// and returns when it is to be worked out again.
//
// Both roll, and the winner goes towards the distance they want: not at
// all on an even result, all the way on a far better one. Nobody wins
// more than their stride so, see Footing.Stride, however far they want
// to go: out of a reach is got a stride at a time. Moving closer inside
// the reach of a weapon gets less far, by CombatRules.ClosingPace. The
// loser gives ground against the winner until the distance is what the
// winner won, or the time is up. That holds for CombatRules.Step, so
// footwork between the two is rolled no more often than that, unless
// the winner gets out of the reach of both before: when they are as far
// as they won, footwork decides no longer, and that is the time to look
// again. Nobody gets round the other meanwhile.
func (s *pairing) contend() time.Time {
	s.ma.round, s.mb.round = Point{}, Point{}
	until, again := struggle(s.act, s.ma, s.mb, s.axis, s.distance, s.now, s.look, s.rng)
	s.act.work(s.a, s.mine.Effort.Challenge.Skills, again.Sub(s.now), 0)
	s.act.work(s.b, s.theirs.Effort.Challenge.Skills, again.Sub(s.now), 0)
	s.pa.Velocity, s.pb.Velocity, s.pa.Until, s.pb.Until = s.ma.course(s.axis), s.mb.course(s.axis), until, until
	s.pa.Left, _ = s.a.Slowed(s.act)
	s.pb.Left, _ = s.b.Slowed(s.act)
	s.pa.Contest, s.pb.Contest = again, again
	s.plane[s.a.Unsafe.ID], s.plane[s.b.Unsafe.ID] = s.pa, s.pb
	return again
}

// approach sets how two move for each other with nothing in anybody's
// way: each at their speed, see Object.Speed, straight for the place
// they want, at their distance from the other and Footing.Turn round
// them. One who is where they want to be stays there as far as they
// are quick enough, along the axis only.
func (s *pairing) approach() {
	placed := s.ma.placed(s.distance)
	if !placed {
		s.ma.speed = s.ma.velocity(s.act, s.distance, s.mine.Distance, s.rng)
	}
	s.mb.speed = s.mb.follow(s.act, s.distance, s.ma.course(s.axis).dot(s.axis), s.rng)
	if placed {
		s.ma.speed = s.ma.follow(s.act, s.distance, s.mb.course(s.axis).dot(s.axis), s.rng)
	}
}

// set has the two move as was worked out with no footwork, and returns
// when to look again: they move until the first of them is at one of
// limits from the other, which is when one gets what they want or comes
// to the edge of a reach, and no longer than CombatRules.Step.
func (s *pairing) set(limits []float64) time.Time {
	s.pa.Velocity = s.ma.course(s.axis)
	if s.paired {
		s.pb.Velocity = s.mb.course(s.axis)
		s.going = s.pb.Velocity
	}
	look := s.look
	for _, limit := range limits {
		look = crossing(look, s.now, s.gap, s.pa.Velocity.minus(s.going), limit)
	}
	if s.pa.Velocity == (Point{}) && s.going == (Point{}) {
		look = time.Time{}
	}
	s.pa.Until = look
	s.pa.Left, _ = s.a.Slowed(s.act)
	if s.pa.Velocity != (Point{}) {
		s.act.work(s.a, s.mine.Effort.Challenge.Skills, look.Sub(s.now), 0)
	}
	if s.paired {
		s.pb.Until = look
		s.pb.Left, _ = s.b.Slowed(s.act)
		if s.pb.Velocity != (Point{}) {
			s.act.work(s.b, s.theirs.Effort.Challenge.Skills, look.Sub(s.now), 0)
		}
	}
	s.plane[s.a.Unsafe.ID], s.plane[s.b.Unsafe.ID] = s.pa, s.pb
	return look
}

// struggle rolls footwork between two for the time until look, and sets
// their speeds along axis. The winner changes the distance towards what
// they want, by as much of the way as they won by, and of a stride if
// the way is longer, see Footing.Stride. The loser gives ground against
// that, less the more clearly they lost: as far as the distance changes
// if they nearly held, and not at all if they lost outright. So both
// move, more the less even the rolls, and with even rolls nobody does.
// If the time is up first, the distance has not changed as far.
//
// How fast and how long the two move is worked out along the axis. A
// winner who runs, see mover.runs, then goes that fast and that long
// their own way. The loser follows what that makes straight away, and
// goes beside them as far as they are quick enough. So what the
// footwork won is how far the winner goes, and the further round their
// way is the less of it they gain on the loser: none of it a quarter
// turn round. A loser gives ground along the axis.
//
// It returns until when the two move, and when to look again: look, or
// when the two stop if they are then out of the reach of both, since
// footwork then decides no longer. Not sooner: one
// looked at as they pass the edge of the reach is caught there again in
// no time by a quicker pursuer, and footwork is rolled over and over in
// one instant. The caller pays both for struggling until then.
func struggle(act *Action, a, b *mover, axis Point, distance float64, now, look time.Time, rng *rand.Rand) (time.Time, time.Time) {
	aLevel := a.who.EffectiveSkills(act, a.Skills) - a.Effort.cost(act, a.who, b.who.Unsafe.ID, rng)
	bLevel := b.who.EffectiveSkills(act, b.Skills) - b.Effort.cost(act, b.who, a.who.Unsafe.ID, rng)
	aRoll := a.who.Roll(act, a.Skills, b.who.Unsafe.ID, aLevel, bLevel, rng)
	bRoll := b.who.Roll(act, b.Skills, a.who.Unsafe.ID, bLevel, aLevel, rng)
	margin := (aRoll - bRoll) / (aRoll + bRoll)
	a.Effort, b.Effort = Requirement{}, Requirement{}
	winner, loser := a, b
	if margin < 0 {
		winner, loser, margin = b, a, -margin
	}
	share := margin
	if winner.pressed(distance) && winner.Distance < distance {
		share *= act.ServerConfig().GetCombatRules().ClosingPace
	}
	stride := winner.stride()
	goal := Within(distance+max(-stride, min(stride, winner.Distance-distance))*share, distance)
	if goal == distance {
		return look, look
	}
	winner.speed = winner.velocity(act, distance, goal, rng)
	// The loser goes against the winner, away if the winner closes, and
	// 1-margin as far as the distance changes. The winner goes that far
	// more, so the loser's speed is this share of the winner's.
	speed := min(math.Abs(winner.speed)*(1-margin)/(2-margin), loser.pace(act, goal < distance, rng))
	loser.speed = -math.Copysign(1, goal-distance) * loser.away * speed
	until := crossing(look, now, axis.times(distance), axis.times(a.speed-b.speed), goal)
	loser.runs = false
	if winner.runs {
		// The loser follows what the winner makes straight away, and
		// goes beside them with the rest.
		loser.speed *= math.Cos(winner.Turn)
		loser.stay(act, across(winner.course(axis), axis), rng)
	}
	// One whose way led round the other is not as far from them as
	// they won.
	moved := a.course(axis).minus(b.course(axis)).times(until.Sub(now).Seconds())
	if axis.times(distance).plus(moved).length() >= beyond(max(a.Reach, b.Reach)) {
		return until, until
	}
	return until, look
}

// When is the next time after now that two on the plane are at distance
// from each other, as they are moving now, and whether there is one.
// A Fight uses it to look again when a target comes into reach, without
// looking in between. The answer holds until either is set moving anew.
func (p Plane) When(ctx Context, a, b string, distance float64) (time.Time, bool) {
	now := ctx.Now()
	pa, pb := p[a], p[b]
	ends := []time.Time{pa.Until, pb.Until}
	slices.SortFunc(ends, time.Time.Compare)
	for _, end := range ends {
		if !end.After(now) {
			continue
		}
		gap := pa.at(now).minus(pb.at(now))
		at := crossing(end.Add(1), now, gap, pa.velocity(now).minus(pb.velocity(now)), Within(distance, gap.length()))
		if !at.After(end) {
			return at, true
		}
		now = end
	}
	return time.Time{}, false
}
