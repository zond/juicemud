package structs

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Place is where one fighter is in a fight, and how they are moving.
type Place struct {
	// At is the place, in metres along the Line, that the fighter was at
	// at the time Since.
	At float64
	// Far says the fighter came in from the far side of the line, see
	// Line.Join.
	Far bool
	// Speed is how fast the fighter moves along the line, in metres per
	// second, from Since until Until. After that they stand. So where a
	// fighter is at any time takes no event to keep up to date.
	Speed        float64
	Since, Until time.Time
}

// at is where the fighter is at a time.
func (p Place) at(now time.Time) float64 {
	if p.Until.Before(now) {
		now = p.Until
	}
	if !now.After(p.Since) {
		return p.At
	}
	return p.At + p.Speed*now.Sub(p.Since).Seconds()
}

// speed is how fast the fighter is moving at a time.
func (p Place) speed(now time.Time) float64 {
	if now.Before(p.Since) || !now.Before(p.Until) {
		return 0
	}
	return p.Speed
}

// Line is where those in one fight are, by object ID. A room has no
// shape, so each fighter has one number, a place along a line, and the
// distance between two is the difference. It is the least that lets one
// step change the distance to everybody, where a distance kept for each
// pair made a fighter with two opponents move once for each.
//
// Whoever runs the fight can put a fighter anywhere by setting their
// place, and takes out one who leaves.
type Line map[string]Place

// At is where a fighter on the line is now, in metres along it.
func (l Line) At(ctx Context, id string) float64 {
	return l[id].at(ctx.Now())
}

// Distance is how far apart two on the line are now, in metres. It is
// the difference of two places, so two who have settled at 1.2 m are a
// rounding error from it: the rules take a hair's breadth for nothing,
// see Within.
func (l Line) Distance(ctx Context, a, b string) float64 {
	return math.Abs(l.At(ctx, a) - l.At(ctx, b))
}

// Join puts a newcomer on the line at distance from other, whom they
// attack or are attacked by, and who must be someone else. They come in
// from the side that other did not: opponents face each other, so those
// who fight the same fighter are together and two sides form. If other
// is not on the line either, the two are a fight of their own, beyond
// the far end of the line with the newcomer furthest out. One already on
// the line stays where they are.
func (l Line) Join(ctx Context, id, other string, distance float64) {
	if _, found := l[id]; found {
		return
	}
	at, found := l[other]
	if !found {
		if len(l) > 0 {
			at.At = -math.MaxFloat64
			for _, place := range l {
				at.At = max(at.At, place.at(ctx.Now()))
			}
			at.At += distance
		}
		l[other] = at
	}
	place := Place{At: at.at(ctx.Now()) - distance, Far: !at.Far}
	if place.Far {
		place.At += 2 * distance
	}
	l[id] = place
}

// settle makes now the time a fighter's place is told from, and returns
// the place.
func (l Line) settle(now time.Time, id string) Place {
	place := l[id]
	place.At, place.Speed, place.Since = place.at(now), place.speed(now), now
	l[id] = place
	return place
}

// Stand stops a fighter where they are now.
func (l Line) Stand(ctx Context, id string) {
	place := l.settle(ctx.Now(), id)
	place.Speed, place.Until = 0, time.Time{}
	l[id] = place
}

// mover is one of two fighters whose movement is being worked out.
type mover struct {
	who, other *Object
	Footing
	// away is the way along the line from the other to this one.
	away float64
	// turned is Footing.Turned at the distance the two have.
	turned bool
}

// pace rolls how fast the mover goes, towards the other or away. Moving
// away is slower, unless they have turned to run.
func (m mover) pace(act *Action, backing bool, rng *rand.Rand) float64 {
	speed := m.who.Speed(act, m.other.Unsafe.ID, m.Effort, rng)
	if backing && !m.turned {
		speed *= act.ServerConfig().GetCombatRules().BackingPace
	}
	return speed
}

// velocity rolls how fast the mover goes along the line to get the other
// from distance to the distance goal.
func (m mover) velocity(act *Action, distance, goal float64, rng *rand.Rand) float64 {
	return m.away * m.pace(act, goal > distance, rng) * math.Copysign(1, goal-distance)
}

// follow rolls how fast the mover goes along the line when nothing is in
// their way and the other moves at speed: towards the distance they
// want, or if they have it, with the other as far as they are quick
// enough. One who flees keeps away from one who comes at them so, and
// does not go after one who leaves.
func (m mover) follow(act *Action, distance, speed float64, rng *rand.Rand) float64 {
	if m.Distance != distance {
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

// crossing is when a distance that changes at rate, in metres per
// second, comes to limit, if that is before look. Otherwise it is look.
func crossing(look, now time.Time, distance, rate, limit float64) time.Time {
	if limit == distance || rate == 0 {
		return look
	}
	seconds := (limit - distance) / rate
	if seconds <= 0 || seconds >= look.Sub(now).Seconds() {
		return look
	}
	// Rounded up, so that the limit is reached and not nearly reached:
	// the nanosecond too many is far less than a hair's breadth.
	return now.Add(time.Duration(math.Ceil(seconds * 1e9)))
}

// Move works out how a fighter moves from now on to get another at the
// distance they want, and sets them moving on the line. It returns the
// time their movement must be worked out again, or no time if nobody
// moves.
//
// other is the other's footing if each is the one the other moves for.
// Then both are set moving here, and the time returned holds for both.
// Otherwise it is nil, and the other keeps moving as they were: the
// fighter follows them at their own speed, footwork is not rolled, and
// Footing.Reach only says whether one who flees has turned, see
// Footing.Turned.
//
// One who cannot move, see Object.Mobile, stands and rolls nothing, and
// the other of a pair then moves as if alone.
//
// When both have the distance they want, nothing is rolled and nobody
// moves.
//
// If the two do not want to go the same way and either is pressed, see
// Footing.Reach, footwork decides. The weapon of one who flees, see
// Footing.Flees, presses nobody. Both roll, and the winner goes towards
// the distance they want: not at all on an even result, all the way on a
// far better one. Moving closer inside the reach of a weapon gets less
// far, by CombatRules.ClosingPace. The loser gives ground against the
// winner until the distance is what the winner won, or the time is up.
// That holds for CombatRules.Step, so footwork between the two is
// rolled no more often than that, unless the winner gets out of the
// reach of both before: when they are as far as they won, footwork
// decides no longer, and that is the time to look again.
//
// Otherwise nothing is in anybody's way and each moves at their speed,
// see Object.Speed, towards the distance they want. One who has it keeps
// it as far as they are quick enough. They move until the first of them
// gets what they want or one of them comes to the edge of a reach, and
// no longer than CombatRules.Step.
//
// Moving and struggling are work for as long as they last: each fighter
// who does either rolls their effort, and what it costs comes off their
// roll.
//
// Whoever runs the fight calls this for a fighter when the time it
// returned has come, when what the fighter wants has changed, when the
// fighter can no longer move or can again, and when the one they move
// for was set moving anew by someone else. They
// should not let a fighter switch opponents in the middle of a step
// without need: each call can roll footwork.
// Both must be on the line. Caller must hold write access to both
// objects. rng must not be nil.
func (l Line) Move(act *Action, a, b *Object, mine Footing, other *Footing, rng *rand.Rand) time.Time {
	if other != nil && !b.Mobile(act) {
		l.Stand(act, b.Unsafe.ID)
		other = nil
	}
	if !a.Mobile(act) {
		l.Stand(act, a.Unsafe.ID)
		if other == nil {
			return time.Time{}
		}
		return l.Move(act, b, a, *other, nil, rng)
	}
	now := act.Now()
	pa, pb := l.settle(now, a.Unsafe.ID), l.settle(now, b.Unsafe.ID)
	distance := math.Abs(pa.At - pb.At)
	paired := other != nil
	var theirs Footing
	if paired {
		theirs = *other
	}
	alike(distance, &mine, &theirs)
	// A weapon is in the way of those its holder keeps off, and one who
	// flees keeps nobody off.
	if mine.Flees {
		theirs.Reach = 0
	}
	if theirs.Flees {
		mine.Reach = 0
	}
	// Two at one place have no way from one to the other, and any will do.
	away := 1.0
	if pa.At < pb.At || pa.At == pb.At && !pa.Far {
		away = -1
	}
	ma := mover{who: a, other: b, Footing: mine, away: away, turned: mine.Turned(distance)}
	mb := mover{who: b, other: a, Footing: theirs, away: -away, turned: theirs.Turned(distance)}
	step := act.ServerConfig().GetCombatRules().Step.Duration()
	look := now.Add(step)

	switch {
	case !paired:
		if pb.Speed != 0 && pb.Until.Before(look) {
			look = pb.Until
		}
		pa.Speed = ma.follow(act, distance, pb.Speed, rng)
		look = crossing(look, now, distance, (pa.Speed-pb.Speed)*away, mine.Distance)
	case mine.Distance == distance && theirs.Distance == distance:
		pa.Speed, pb.Speed = 0, 0
	case (mine.Distance-distance)*(theirs.Distance-distance) <= 0 && (mine.pressed(distance) || theirs.pressed(distance)):
		pa.Speed, pb.Speed, pa.Until, pb.Until = 0, 0, look, look
		look = struggle(act, &ma, &mb, &pa, &pb, distance, now, look, rng)
		act.work(a, mine.Effort.Challenge.Skills, look.Sub(now), 0)
		act.work(b, theirs.Effort.Challenge.Skills, look.Sub(now), 0)
		l[a.Unsafe.ID], l[b.Unsafe.ID] = pa, pb
		return look
	default:
		pa.Speed = 0
		if mine.Distance != distance {
			pa.Speed = ma.velocity(act, distance, mine.Distance, rng)
		}
		pb.Speed = mb.follow(act, distance, pa.Speed, rng)
		if mine.Distance == distance {
			pa.Speed = ma.follow(act, distance, pb.Speed, rng)
		}
		rate := (pa.Speed - pb.Speed) * away
		for _, limit := range []float64{mine.Distance, theirs.Distance, mine.Reach, theirs.Reach} {
			look = crossing(look, now, distance, rate, limit)
		}
	}
	if pa.Speed == 0 && pb.Speed == 0 {
		look = time.Time{}
	}
	pa.Until = look
	if pa.Speed != 0 {
		act.work(a, mine.Effort.Challenge.Skills, look.Sub(now), 0)
	}
	if paired {
		pb.Until = look
		if pb.Speed != 0 {
			act.work(b, theirs.Effort.Challenge.Skills, look.Sub(now), 0)
		}
	}
	l[a.Unsafe.ID], l[b.Unsafe.ID] = pa, pb
	return look
}

// struggle rolls footwork between two for the time until look, and sets
// them moving. The winner changes the distance towards what they want,
// by as much of the way as they won by. The loser gives ground against
// that, less the more clearly they lost: as far as the distance changes
// if they nearly held, and not at all if they lost outright. So both
// move, more the less even the rolls, and with even rolls nobody does.
// If the time is up first, the distance has not changed as far.
//
// It returns when to look again: look, or when the winner has got as
// far as they won if that is out of the reach of both, since footwork
// then decides no longer. Not sooner: one looked at as they pass the
// edge of the reach is caught there again in no time by a quicker
// pursuer, and footwork is rolled over and over in one instant.
// The caller pays both for struggling until then.
func struggle(act *Action, a, b *mover, pa, pb *Place, distance float64, now, look time.Time, rng *rand.Rand) time.Time {
	aLevel := a.who.EffectiveSkills(act, a.Skills) - a.Effort.cost(act, a.who, b.who.Unsafe.ID, rng)
	bLevel := b.who.EffectiveSkills(act, b.Skills) - b.Effort.cost(act, b.who, a.who.Unsafe.ID, rng)
	aRoll := a.who.Roll(act, a.Skills, b.who.Unsafe.ID, aLevel, bLevel, rng)
	bRoll := b.who.Roll(act, b.Skills, a.who.Unsafe.ID, bLevel, aLevel, rng)
	margin := (aRoll - bRoll) / (aRoll + bRoll)
	a.Effort, b.Effort = Requirement{}, Requirement{}
	winner, won, loser, lost := a, pa, b, pb
	if margin < 0 {
		winner, won, loser, lost, margin = b, pb, a, pa, -margin
	}
	share := margin
	if winner.pressed(distance) && winner.Distance < distance {
		share *= act.ServerConfig().GetCombatRules().ClosingPace
	}
	goal := Within(distance+(winner.Distance-distance)*share, distance)
	if goal == distance {
		return look
	}
	won.Speed = winner.velocity(act, distance, goal, rng)
	// The loser goes against the winner, away if the winner closes, and
	// 1-margin as far as the distance changes. The winner goes that far
	// more, so the loser's speed is this share of the winner's.
	speed := min(math.Abs(won.Speed)*(1-margin)/(2-margin), loser.pace(act, goal < distance, rng))
	lost.Speed = -math.Copysign(1, goal-distance) * loser.away * speed
	until := crossing(look, now, distance, won.Speed*winner.away+lost.Speed*loser.away, goal)
	won.Until, lost.Until = until, until
	// At the edge of a reach one is still in it: out is the first
	// distance that is not taken for the edge.
	if out := max(a.Reach, b.Reach) + 2*hair; goal >= out {
		return until
	}
	return look
}

// When is the next time after now that two on the line are at distance
// from each other, as they are moving now, and whether there is one.
// Whoever runs the fight uses it to look again when a target comes into
// reach, without looking in between. The answer holds until either is
// set moving anew.
func (l Line) When(ctx Context, a, b string, distance float64) (time.Time, bool) {
	now := ctx.Now()
	pa, pb := l[a], l[b]
	ends := []time.Time{pa.Until, pb.Until}
	slices.SortFunc(ends, time.Time.Compare)
	for _, end := range ends {
		if !end.After(now) {
			continue
		}
		gap := pa.at(now) - pb.at(now)
		limit := Within(distance, math.Abs(gap))
		at := end.Add(1)
		for _, signed := range []float64{limit, -limit} {
			at = crossing(at, now, gap, pa.speed(now)-pb.speed(now), signed)
		}
		if !at.After(end) {
			return at, true
		}
		now = end
	}
	return time.Time{}, false
}
