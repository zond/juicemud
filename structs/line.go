package structs

import (
	"math"
	"math/rand/v2"
	"time"
)

// Place is where one fighter stands in a fight.
type Place struct {
	// At is the place, in metres along the Line.
	At float64
	// Far says the fighter came in from the far side of the line, see
	// Line.Join.
	Far bool
	// Joined is when the fighter came onto the line, and Moved the time
	// they have moved up to, see Line.Had.
	Joined, Moved time.Time
}

// Line is where those in one fight stand, by object ID. A room has no
// shape, so each fighter has one number, a place along a line, and the
// distance between two is the difference. It is the least that lets one
// step change the distance to everybody, where a distance kept for each
// pair made a fighter with two opponents move once for each.
//
// Whoever runs the fight can put a fighter anywhere by setting their
// place, and takes out one who leaves.
type Line map[string]Place

// micro rounds metres to a thousandth of a millimetre, which is how fine
// the line measures. A distance is the difference of two places, so two
// who have settled at 1.2 m would else stand a rounding error from it,
// and set out again to mend it.
func micro(metres float64) float64 {
	return math.Round(metres*1e6) / 1e6
}

// Distance is how far apart two on the line are, in metres, to the
// nearest thousandth of a millimetre.
func (l Line) Distance(a, b string) float64 {
	return micro(math.Abs(l[a].At - l[b].At))
}

// Had is how long the fighter has had to move in against other, for
// Footing.Time: the time since they last moved, but none from before
// other came onto the line. Both must be on it. It counts time the
// fighter stood and did not fight: whoever runs the fight moves
// Place.Moved up for one who has rested.
func (l Line) Had(ctx Context, id, other string) time.Duration {
	since := l[id].Moved
	if joined := l[other].Joined; joined.After(since) {
		since = joined
	}
	return ctx.Now().Sub(since)
}

// Join puts a newcomer on the line at distance from other, whom they
// attack or are attacked by, and who must be someone else. They come in
// from the side that other did not: opponents face each other, so those
// who fight the same fighter stand together and two sides form. If other
// is not on the line either, the two are a fight of their own, and stand
// beyond the far end of the line with the newcomer furthest out. One
// already on the line stays where they are.
func (l Line) Join(ctx Context, id, other string, distance float64) {
	if _, found := l[id]; found {
		return
	}
	at, found := l[other]
	if !found {
		if len(l) > 0 {
			at.At = -math.MaxFloat64
			for _, place := range l {
				at.At = max(at.At, place.At)
			}
			at.At += distance
		}
		at.Joined, at.Moved = ctx.Now(), ctx.Now()
		l[other] = at
	}
	place := Place{At: at.At - distance, Far: !at.Far, Joined: ctx.Now(), Moved: ctx.Now()}
	if place.Far {
		place.At = at.At + distance
	}
	l[id] = place
}

// Approach is the package's Approach between two on the line, from the
// distance they are at, and moves both to where it left them. The
// attacker has then used the time they had, whether they moved or not.
// The defender has used theirs if they contested and their footing was
// given any: time a defender did not have here is left for their own
// move. Both must be on the line.
// Caller must hold write access to both objects. rng must not be nil.
func (l Line) Approach(act *Action, attacker, defender *Object, mine, theirs Footing, rng *rand.Rand) Settled {
	a, d := l[attacker.Unsafe.ID], l[defender.Unsafe.ID]
	// Approach asks whether a fighter is exactly where they want to be,
	// or at the edge of a reach, so those are measured as the line is.
	mine.Distance, mine.Reach = micro(mine.Distance), micro(mine.Reach)
	theirs.Distance, theirs.Reach = micro(theirs.Distance), micro(theirs.Reach)
	settled := Approach(act, attacker, defender, mine, theirs, l.Distance(attacker.Unsafe.ID, defender.Unsafe.ID), rng)
	// away is the way from the attacker to the defender. Two at one
	// place have none, and any will do.
	away := 1.0
	if d.At < a.At {
		away = -1
	}
	d.At += away * settled.Shift
	a.At, a.Moved = d.At-away*settled.Distance, act.Now()
	if theirs.Time > 0 && len(theirs.Skills) > 0 {
		d.Moved = act.Now()
	}
	l[attacker.Unsafe.ID], l[defender.Unsafe.ID] = a, d
	return settled
}
