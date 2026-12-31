package structs

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// finite fails the test if a place or a velocity on the plane is not a
// number.
func finite(t *testing.T, plane Plane) {
	t.Helper()
	for id, place := range plane {
		for _, number := range []float64{place.At.X, place.At.Y, place.Velocity.X, place.Velocity.Y} {
			if math.IsNaN(number) || math.IsInf(number, 0) {
				t.Fatalf("%s is at %+v going %+v, want numbers", id, place.At, place.Velocity)
			}
		}
	}
}

// sameWay is whether two bearings point the same way, however many turns
// apart they are written.
func sameWay(a, b float64) bool {
	return near(math.Remainder(a-b, 2*math.Pi), 0)
}

// toward is the way that far along a bearing.
func toward(bearing, far float64) Point {
	return Point{X: far}.turned(bearing)
}

// towards are ways 2 m along bearings.
func towards(bearings ...float64) []Point {
	ways := make([]Point, len(bearings))
	for i, bearing := range bearings {
		ways[i] = toward(bearing, 2)
	}
	return ways
}

func TestFlankIsTheWayToAPlaceEvenRoundWithOneInFront(t *testing.T) {
	third := 2 * math.Pi / 3
	for name, c := range map[string]struct {
		front, own float64
		others     []float64
		want       float64
	}{
		"alone in front":                         {1, 1, nil, 0},
		"alone, the front elsewhere":             {0, 1, nil, -1},
		"in front, one other":                    {0, 0, []float64{1}, 0},
		"in front, others either side":           {0, 0, []float64{1, -1, 3}, 0},
		"the other in front, anticlockwise":      {0, 1, []float64{0}, math.Pi - 1},
		"the other in front, clockwise":          {0, -1, []float64{0}, 1 - math.Pi},
		"opposite the one in front":              {0.5, 0.5 + math.Pi, []float64{0.5}, 0},
		"second of three":                        {0, 0.3, []float64{0, 0.6}, third - 0.3},
		"third of three: the short way round":    {0, 0.6, []float64{0, 0.3}, 2*third - 0.6 - 2*math.Pi},
		"three evenly round":                     {0, third, []float64{0, -third}, 0},
		"a rounding error short of the front":    {0, -1e-9, []float64{2}, 1e-9},
		"the other a rounding error short of it": {0, 2, []float64{-1e-9}, math.Pi - 2},
		"last of three, clockwise of the front":  {0, -0.3, []float64{0, 1}, 0.3 - third},
		"nobody in front: the first takes it":    {0, 0.2, []float64{0.5, 1}, -0.2},
		"nobody in front: the second":            {0, 0.5, []float64{0.2, 1}, third - 0.5},
		"fourth of five":                         {0, 2, []float64{0, 0.1, 1, 4}, 3*2*math.Pi/5 - 2},
		"across the place bearings end":          {3.1, -3.1, []float64{3.1}, math.Pi - (2*math.Pi - 6.2)},
		"the front a turn further round":         {2 * math.Pi, 1, []float64{0}, math.Pi - 1},
		"the others in any order":                {0, 2, []float64{4, 1, 0, 0.1}, 3*2*math.Pi/5 - 2},
		"written a turn further round, the same": {0, 0.3 - 2*math.Pi, []float64{4 - 4*math.Pi, 0.6 + 2*math.Pi}, -0.3},
	} {
		got := Flank(toward(c.front, 2), toward(c.own, 2), towards(c.others...))
		if !near(got, c.want) {
			t.Errorf("%s: the turn is %v, want %v", name, got, c.want)
		}
		if got < -math.Pi-1e-9 || got > math.Pi+1e-9 {
			t.Errorf("%s: the turn is %v, want the short way round", name, got)
		}
		// Where on the plane the axes point makes no difference, nor does
		// how far off anybody is.
		for _, round := range []float64{1, -2.5, 7} {
			others := towards(c.others...)
			for i := range others {
				others[i] = others[i].turned(round).times(float64(i + 2))
			}
			if turned := Flank(toward(c.front+round, 9), toward(c.own+round, 9), others); !near(turned, got) {
				t.Errorf("%s: with every way %v further round the turn is %v, want the same %v", name, round, turned, got)
			}
		}
	}
}

// All who move for one opponent work out the same places from where
// everybody stands: when each has taken their turn once they are evenly
// round, one of them straight in front, and nobody has a turn left.
func TestThoseWhoFlankAreEvenlyRoundAfterOneTurnEach(t *testing.T) {
	for name, c := range map[string]struct {
		front    float64
		bearings []float64
	}{
		"two side by side, one in front":      {0, []float64{0, 0.3}},
		"two, nobody in front":                {1, []float64{-3, 3}},
		"three side by side":                  {0.1, []float64{0.1, 0.4, 0.7}},
		"three, the one in front in between":  {0, []float64{-3.1, 3.1, 0}},
		"five in a bunch and one":             {0.2, []float64{0, 0.1, 0.2, 0.3, 3}},
		"five all round, nobody in front":     {0.5, []float64{0, 1, 2, 4, 5}},
		"three about where they should be":    {2, []float64{2, 4.1, 6.2}},
		"five, across the place bearings end": {3, []float64{3, -3, 2.5, -2.5, 0}},
	} {
		front := toward(c.front, 2)
		after := make([]float64, len(c.bearings))
		for i, own := range c.bearings {
			turn := Flank(front, toward(own, 2), towards(slices.Delete(slices.Clone(c.bearings), i, i+1)...))
			if own == c.front && turn != 0 {
				t.Errorf("%s: the one in front has a turn of %v to take, want none", name, turn)
			}
			after[i] = arc(c.front, own+turn)
		}
		// A place a hair short of a full turn round is the one in front.
		for i := range after {
			if after[i] > 2*math.Pi-1e-9 {
				after[i] = 0
			}
		}
		even := 2 * math.Pi / float64(len(after))
		sorted := slices.Sorted(slices.Values(after))
		for i, at := range sorted {
			if !near(at, even*float64(i)) {
				t.Errorf("%s: after a turn each they are %v round from the front, want each %v from the next and one in front", name, sorted, even)
				break
			}
		}
		for i, at := range after {
			rest := slices.Delete(slices.Clone(after), i, i+1)
			if turn := Flank(toward(0, 2), toward(at, 2), towards(rest...)); !near(turn, 0) {
				t.Errorf("%s: one who stands evenly with the rest, %v round, still has a turn of %v to take", name, at, turn)
			}
		}
	}
}

// heads is the bearing one runs at who takes the turn Escape gives.
func heads(first Point, others []Point) float64 {
	return first.bearing() + math.Pi + Escape(first, others)
}

func TestEscapeHeadsWhereWhoeverIsPassedNearestIsFurthestOff(t *testing.T) {
	type holder struct{ bearing, far float64 }
	for name, c := range map[string]struct {
		first  holder
		others []holder
		turn   float64
	}{
		"one opponent":                      {holder{1, 3}, nil, 0},
		"one opponent, far off":             {holder{-2, 300}, nil, 0},
		"two side by side: away from both":  {holder{0, 3}, []holder{{0.4, 3}}, 0.2},
		"two at a right angle":              {holder{0, 3}, []holder{{-math.Pi / 2, 3}}, -math.Pi / 4},
		"two nearly opposite":               {holder{0, 3}, []holder{{3, 3}}, 1.5},
		"three to one side":                 {holder{0, 3}, []holder{{1, 5}, {2, 4}}, 1},
		"three to one side, in any order":   {holder{0, 3}, []holder{{2, 4}, {1, 5}, {1.5, 9}}, 1},
		"all to one side, the first inside": {holder{0, 3}, []holder{{1, 3}, {-1, 3}}, 0},
		// Between the near one and a far one the near one is passed at
		// 1.8 sin 1.1, about 1.6 m. Between the far two they are left
		// behind, 1.8 m off, and the far two are passed 14 m off.
		"one near and two far: away from the near one": {holder{0, 1.8}, []holder{{2.2, 18}, {4.1, 18}}, 3.15 - math.Pi},
		// The best way leads back past the far one the fighter moves for,
		// and nobody runs towards that one: a quarter turn is the most.
		"the same, a far one first": {holder{2.2, 18}, []holder{{0, 1.8}, {4.1, 18}}, -math.Pi / 2},
		// All round: between the two furthest off, or furthest apart.
		"three all round, one near":       {holder{0, 2}, []holder{{2, 10}, {4, 10}}, 3 - math.Pi},
		"three all round, as near":        {holder{0, 3}, []holder{{1.5, 3}, {4.5, 3}}, 3 - math.Pi},
		"four all round, two of them far": {holder{0, 2}, []holder{{1.5, 2}, {3, 20}, {4.5, 20}}, 3.75 - math.Pi},
		// A wide gap between two who are near is worse than a narrower one
		// between two far off: 2 sin 1.25 is 1.9 m, and 30 sin 0.5 is 14 m,
		// with the near two 2 m behind.
		"the narrower gap, between two far off": {holder{0, 2}, []holder{{2.5, 2}, {3.9, 30}, {4.9, 30}}, 4.4 - math.Pi},
		"across the place bearings end":         {holder{3, 3}, []holder{{-3, 3}}, math.Pi - 3},
		"written a turn further round":          {holder{0, 3}, []holder{{1 - 2*math.Pi, 5}, {2 + 4*math.Pi, 4}}, 1},
	} {
		others := make([]Point, len(c.others))
		for i, other := range c.others {
			others[i] = toward(other.bearing, other.far)
		}
		got := Escape(toward(c.first.bearing, c.first.far), others)
		if !near(got, c.turn) {
			t.Errorf("%s: the turn is %v, want %v", name, got, c.turn)
		}
		// Where on the plane the axes point makes no difference.
		for _, round := range []float64{1, -2.5, 7} {
			turned := make([]Point, len(others))
			for i := range others {
				turned[i] = others[i].turned(round)
			}
			if again := Escape(toward(c.first.bearing+round, c.first.far), turned); !near(again, got) {
				t.Errorf("%s: with every way %v further round the turn is %v, want the same %v", name, round, again, got)
			}
		}
	}
}

// Of two ways as good the wider gap is taken, and of gaps as wide the
// first anticlockwise from the opponent the fighter moves for. Ways that
// are written exactly are used here: which of two is the better is
// otherwise a matter of rounding.
func TestEscapeTakesTheWiderAndThenTheFirstOfWaysAsGood(t *testing.T) {
	// Between two on opposite sides it is a right angle from both.
	if got := Escape(Point{X: 3}, []Point{{X: -3}}); got != -math.Pi/2 {
		t.Errorf("between two on opposite sides the turn is %v, want %v: the gap anticlockwise from the first", got, -math.Pi/2)
	}
	if got := Escape(Point{X: -3}, []Point{{X: 3}}); got != -math.Pi/2 {
		t.Errorf("between the same two, the other first, the turn is %v, want %v", got, -math.Pi/2)
	}
	// One at arm's length is left behind either way between three far
	// off: the same 1 m, so the wider of the two gaps it is.
	far := []Point{toward(1.7, 100), toward(3, 100), toward(4.5, 100)}
	if got, want := Escape(Point{X: 1}, far), 3.75-math.Pi; !near(got, want) {
		t.Errorf("of two ways that leave the nearest as far behind the turn is %v, want %v: the wider gap", got, want)
	}
	slices.Reverse(far)
	if got, want := Escape(Point{X: 1}, far), 3.75-math.Pi; !near(got, want) {
		t.Errorf("with the others the other way round the turn is %v, want %v", got, want)
	}
	// Evenly round in thirds, which no number says exactly: the middle of
	// the gap opposite the first, or as near the middle of one beside the
	// first as leads no nearer to them, whichever.
	third := 2 * math.Pi / 3
	for _, first := range []float64{0, third, 1, 5} {
		got := heads(toward(first, 3), []Point{toward(first+third, 3), toward(first-third, 3)})
		if !sameWay(got, first+math.Pi/2) && !sameWay(got, first+math.Pi) && !sameWay(got, first-math.Pi/2) {
			t.Errorf("among three evenly round, the first %v round, the fighter heads %v round, want a gap, and not towards the first", first, got)
		}
	}
}

// A fight along any way across the plane goes as one along the X axis:
// the same times to look again, and the same distances.
func TestAFightGoesTheSameWhicheverWayAcrossThePlaneItLies(t *testing.T) {
	type outcome struct {
		look             time.Duration
		early, late      float64
		aSpeed, dSpeed   float64
		aAcross, dAcross float64
	}
	fight := func(angle float64, from float64, mine, theirs Footing, rolls ...float64) outcome {
		f := face(t, from)
		axis := Point{X: 1}.turned(angle)
		f.plane["d"] = Place{At: Point{-7, 3}}
		f.plane["a"] = Place{At: Point{-7, 3}.plus(axis.times(from))}
		look := f.move(0, mine, theirs, rolls...)
		finite(t, f.plane)
		a, d := f.plane["a"].Velocity, f.plane["d"].Velocity
		across := axis.turned(math.Pi / 2)
		return outcome{look.Sub(then), f.distance(100 * ms), f.distance(time.Minute), a.dot(axis), d.dot(axis), a.dot(across), d.dot(across)}
	}
	for name, c := range map[string]struct {
		from         float64
		mine, theirs Footing
		rolls        []float64
	}{
		"a run at each other":         {10, wanting(1), wanting(2), nil},
		"a run to a reach":            {8, wanting(0.5), Footing{Skills: testFootwork, Distance: 0.5, Reach: 3}, nil},
		"one backs from a closer":     {10, wanting(1), wanting(10), nil},
		"a struggle won":              {1.5, pressedWanting(0.5), pressedWanting(2.5), []float64{0.6, 0.2}},
		"a struggle lost":             {1.5, pressedWanting(0.5), pressedWanting(2.5), []float64{0.2, 0.6}},
		"a struggle out of reach":     {1.5, Footing{Skills: testFootwork, Distance: 5, Reach: 2}, wanting(0.5), []float64{0.6, 0.2}},
		"a walk up to one who stands": {10, wanting(1), Footing{}, nil},
	} {
		want := fight(0, c.from, c.mine, c.theirs, c.rolls...)
		if want.look == 0 || !near(want.aAcross, 0) || !near(want.dAcross, 0) {
			t.Fatalf("%s: along the X axis the two are looked at after %v and go %v and %v across it", name, want.look, want.aAcross, want.dAcross)
		}
		for _, angle := range []float64{math.Pi / 2, math.Pi, 1, -2.2, 4} {
			got := fight(angle, c.from, c.mine, c.theirs, c.rolls...)
			if (got.look - want.look).Abs() > 2*time.Nanosecond {
				t.Errorf("%s, %v round: looked at again after %v, want %v", name, angle, got.look, want.look)
			}
			if !near(got.early, want.early) || !near(got.late, want.late) {
				t.Errorf("%s, %v round: %v m apart after 100 ms and %v in the end, want %v and %v", name, angle, got.early, got.late, want.early, want.late)
			}
			if !near(got.aSpeed, want.aSpeed) || !near(got.dSpeed, want.dSpeed) || !near(got.aAcross, 0) || !near(got.dAcross, 0) {
				t.Errorf("%s, %v round: they go at %v and %v along the way between them and %v and %v across it, want %v and %v along and nothing across", name, angle, got.aSpeed, got.dSpeed, got.aAcross, got.dAcross, want.aSpeed, want.dSpeed)
			}
		}
	}
}

func TestWhenIsExactForTwoWhoPassEachOther(t *testing.T) {
	ctx := newTestContext(testConfig(), then)
	long := then.Add(time.Minute)
	going := func(at, velocity Point) Place {
		return Place{At: at, Velocity: velocity, Since: then, Until: long}
	}
	for name, c := range map[string]struct {
		a, b     Place
		distance float64
		want     time.Duration
		never    bool
	}{
		"passing 3 m to the side":               {a: going(Point{-10, 3}, Point{X: 2}), distance: 5, want: 3 * time.Second},
		"passing on the other side":             {a: going(Point{-10, -3}, Point{X: 2}), distance: 5, want: 3 * time.Second},
		"passing too far to the side":           {a: going(Point{-10, 6}, Point{X: 2}), distance: 5, never: true},
		"across both axes, both moving":         {a: going(Point{-6, -8}, Point{4, 5}), b: going(Point{0, 5}, Point{1, 1}), distance: 5, want: 2 * time.Second},
		"the other moves, the first stands":     {a: Place{At: Point{0, 5}}, b: going(Point{-6, -8}, Point{3, 4}), distance: 5, want: 2 * time.Second},
		"going past and away already":           {a: going(Point{1, 3}, Point{X: 2}), distance: 2, never: true},
		"from outside: where they come in":      {a: going(Point{X: -10}, Point{X: 2}), distance: 5, want: 2500 * ms},
		"from outside, a short distance":        {a: going(Point{X: -10}, Point{X: 2}), distance: 2, want: 4 * time.Second},
		"from inside: where they go out":        {a: going(Point{X: -1}, Point{X: 2}), distance: 5, want: 3 * time.Second},
		"from inside, through the other":        {a: going(Point{-1, 0}, Point{X: 2}), distance: 3, want: 2 * time.Second},
		"from inside and to the side":           {a: going(Point{-1, 3}, Point{X: 2}), distance: 5, want: 2500 * ms},
		"standing on it, going in: the way out": {a: going(Point{X: -5}, Point{X: 2}), distance: 5, want: 5 * time.Second},
		"standing on it, going away":            {a: going(Point{X: -5}, Point{X: -2}), distance: 5, never: true},
		"standing on it, going along it":        {a: going(Point{X: -5}, Point{Y: 2}), distance: 5, never: true},
		"stopping before they are there":        {a: Place{At: Point{-10, 3}, Velocity: Point{X: 2}, Since: then, Until: then.Add(2 * time.Second)}, distance: 5, never: true},
	} {
		plane := Plane{"a": c.a, "b": c.b}
		at, found := plane.When(ctx, "a", "b", c.distance)
		if found == c.never || found && (at.Sub(then) < c.want || at.Sub(then) > c.want+2*time.Nanosecond) {
			t.Errorf("%s: %v m apart after %v, found %v; want after %v, never %v", name, c.distance, at.Sub(then), found, c.want, c.never)
			continue
		}
		if !found {
			continue
		}
		// It is so at that time, and whichever of the two is asked for.
		if got := plane.Distance(newTestContext(testConfig(), at), "a", "b"); !near(got, c.distance) {
			t.Errorf("%s: at the time given the two are %v m apart, want %v", name, got, c.distance)
		}
		if back, _ := plane.When(ctx, "b", "a", c.distance); !back.Equal(at) {
			t.Errorf("%s: asked the other way round the time is %v, want the same %v", name, back.Sub(then), at.Sub(then))
		}
	}
}

// One who stands at a distance from another and cuts across less than a
// hair's breadth inside it has not left it: the far end of so short a
// cut is not a time they come to it.
func TestWhenTakesACutOfAHairsBreadthForNone(t *testing.T) {
	ctx := newTestContext(testConfig(), then)
	// cut is one 5 m up the X axis from another, going at 1 m/s across
	// the way between them, that much turned towards the other.
	cut := func(inwards float64) Plane {
		return Plane{"a": {At: Point{X: 5}, Velocity: Point{Y: 1}.turned(inwards), Since: then, Until: then.Add(time.Minute)}, "b": {}}
	}
	// The cut dips 5(1-cos) m inside: a quarter of a hair, and 2.5 cm.
	if at, found := cut(3e-4).When(ctx, "a", "b", 5); found {
		t.Errorf("one who cuts a quarter of a hair inside the 5 m they stand at is said to come to it after %v", at.Sub(then))
	}
	at, found := cut(0.1).When(ctx, "a", "b", 5)
	if want := 10 * math.Sin(0.1); !found || !near(at.Sub(then).Seconds(), want) {
		t.Errorf("one who cuts 2.5 cm inside the 5 m they stand at comes to it after %v, found %v; want after %v s", at.Sub(then), found, want)
	}
}

// crossing gives a time from now up to look for any movement, and never
// something that is no time.
func TestACrossingIsAlwaysATimeFromNowToTheLook(t *testing.T) {
	look := then.Add(1500 * ms)
	rng := rand.New(rand.NewPCG(1, 2))
	spread := func() float64 { return math.Pow(10, 6*rng.Float64()-4) * math.Copysign(1, rng.Float64()-0.5) }
	for range 20000 {
		gap, velocity, limit := Point{spread(), spread()}, Point{spread(), spread()}, math.Abs(spread())
		switch rng.IntN(6) {
		case 0:
			limit = gap.length()
		case 1:
			gap = Point{}
		case 2:
			velocity.Y = 0
		case 3:
			// Straight across the way between them.
			velocity = gap.turned(math.Pi / 2)
			limit = gap.length()
		}
		at := crossing(look, then, gap, velocity, limit)
		if at.Before(then) || at.After(look) {
			t.Fatalf("a gap of %+v changing by %+v is %v across %v from now, want from now up to the look", gap, velocity, limit, at.Sub(then))
		}
		if after := at.Sub(then).Seconds(); at.Before(look) {
			if got := gap.plus(velocity.times(after)).length(); math.Abs(got-limit) > 1e-6*max(1, limit, velocity.length()) {
				t.Fatalf("a gap of %+v changing by %+v is said to be %v across after %v, when it is %v", gap, velocity, limit, at.Sub(then), got)
			}
		}
	}
}

// round is the footing of one who wants the opponent at distance and to
// be that turn round them, with no weapon in the way.
func round(distance, turn float64) Footing {
	footing := wanting(distance)
	footing.Turn = turn
	return footing
}

func TestOneAtTheirDistanceGoesStraightForTheirPlaceRoundOneWhoStands(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	// A quarter of the way round from 2 m up the X axis is 2 m up the Y
	// axis. The fighter goes straight there at their pace, and is looked
	// at when they are there.
	f := face(t, 2)
	look := f.move(0, round(2, math.Pi/2), Footing{})
	finite(t, f.plane)
	arrival := 2 * math.Sqrt2 / 8
	if !near(look.Sub(then).Seconds(), arrival) || !f.plane["a"].Until.Equal(look) {
		t.Errorf("one who walks a quarter round at 2 m is looked at again after %v and moves for %v, want both the %v s the way takes", look.Sub(then), f.plane["a"].Until.Sub(then), arrival)
	}
	if got, want := f.plane["a"].Velocity, (Point{-8, 8}).times(math.Sqrt2/2); !same(got, want) {
		t.Errorf("one who walks a quarter round at 2 m goes at %+v, want %+v", got, want)
	}
	if got := f.plane.At(f.ctx(time.Minute), "a"); !same(got, Point{0, 2}) || !near(f.distance(time.Minute), 2) {
		t.Errorf("one who walked a quarter round from 2 m up the X axis ended at %+v, want 2 m up the Y axis", got)
	}
	// The straight way cuts inside the distance.
	if got := f.distance(look.Sub(then) / 2); math.Abs(got-math.Sqrt2) > 1e-6 {
		t.Errorf("half way round the two are %v m apart, want %v", got, math.Sqrt2)
	}
	if got := f.plane["d"]; got.At != (Point{}) || got.Velocity != (Point{}) {
		t.Errorf("the one walked round was moved: %+v", got)
	}
	// There they have all they want, and stand.
	if again := f.move(look.Sub(then), round(2, 0), Footing{}); !again.IsZero() || f.plane["a"].Velocity != (Point{}) {
		t.Errorf("one who has got round sets out again at %+v, looked at %v", f.plane["a"].Velocity, again)
	}

	// The other way round is the other way.
	f = face(t, 2)
	f.move(0, round(2, -math.Pi/2), Footing{})
	if got := f.plane.At(f.ctx(time.Minute), "a"); !same(got, Point{0, -2}) {
		t.Errorf("one who walked a quarter back round from 2 m up the X axis ended at %+v, want 2 m down the Y axis", got)
	}

	// Too far to get in a step: as fast as they go, and not there yet.
	f = face(t, 10)
	look = f.move(0, round(10, math.Pi/2), Footing{})
	if got, want := f.plane["a"].Velocity, (Point{-8, 8}).times(math.Sqrt2/2); !same(got, want) || !look.Equal(then.Add(step)) {
		t.Errorf("one who walks a quarter round at 10 m goes at %+v and is looked at after %v, want %+v and the step", got, look.Sub(then), want)
	}
	on := Point{X: 10}.plus(Point{-8, 8}.times(math.Sqrt2 / 2 * step.Seconds()))
	if got := f.plane.At(f.ctx(time.Minute), "a"); !same(got, on) {
		t.Errorf("after a step of it they are at %+v, want %+v", got, on)
	}
	// They are inside their distance there. Going on from it, with what
	// is left of the turn, they end at their place all the same. That
	// place is further from the other than they are, so they go there at
	// the pace of one who backs off.
	if got := f.distance(step); got > 9 {
		t.Fatalf("after a step of the straight way the two are %v m apart: the test shows nothing", got)
	}
	look = f.move(step, round(10, math.Pi/2-on.bearing()), Footing{})
	if got, want := look.Sub(then.Add(step)).Seconds(), (Point{Y: 10}).minus(on).length()/(8*DefaultCombatRules().BackingPace); !near(got, want) || got < 0.1 {
		t.Errorf("going on from there they are looked at again after %v s, want the %v s the rest of the way takes", got, want)
	}
	if got := f.plane.At(f.ctx(time.Minute), "a"); !same(got, Point{0, 10}) || math.Abs(f.distance(time.Minute)-10) > 1e-6 {
		t.Errorf("one who went on round ended at %+v, want 10 m up the Y axis", got)
	}
	finite(t, f.plane)
}

// Nobody steps a hair's breadth: a turn that is no further at the
// distance the fighter wants is none.
func TestATurnOfLessThanAHairIsNoStepToTake(t *testing.T) {
	for turn, goes := range map[float64]bool{0.4e-6: false, -0.4e-6: false, 0.6e-6: true, -0.6e-6: true} {
		f := face(t, 2)
		look := f.move(0, round(2, turn), Footing{})
		if got := !look.IsZero() && f.plane["a"].Velocity != (Point{}); got != goes {
			t.Errorf("one who wants %v round at 2 m, which is %v m: sets out %v, want %v", turn, 2*turn, got, goes)
		}
	}
	// The same turn is further at a greater distance.
	f := face(t, 20)
	if look := f.move(0, round(20, 0.4e-7), Footing{}); !look.IsZero() {
		t.Errorf("one who wants a turn worth less than a hair at 20 m sets out")
	}
	if look := f.move(0, round(20, 0.6e-7), Footing{}); look.IsZero() {
		t.Errorf("one who wants a turn worth more than a hair at 20 m stands")
	}
	// There is no way round one the fighter wants to be on top of.
	f = face(t, 0)
	if look := f.move(0, round(0, math.Pi/2), Footing{}); !look.IsZero() || f.plane["a"].Velocity != (Point{}) {
		t.Errorf("one who wants round one at the same place sets out at %+v", f.plane["a"].Velocity)
	}
	finite(t, f.plane)
}

// One who wants both another distance and to get round goes straight for
// the place that is both, at the pace they would go for the distance:
// never faster.
func TestOneGoesStraightForTheirPlaceAtTheirPace(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	// From 10 m up the X axis to 2 m up the Y axis.
	f := face(t, 10)
	look := f.move(0, round(2, math.Pi/2), Footing{})
	finite(t, f.plane)
	way := Point{-10, 2}
	if got, want := f.plane["a"].Velocity, way.times(8/way.length()); !same(got, want) || !near(got.length(), 8) {
		t.Errorf("one who closes and wants round goes at %+v, %v m/s, want %+v: straight for their place at 8 m/s", got, got.length(), want)
	}
	// The straight way comes to 2 m from the other a little before its
	// end, 12/13 of the way along: there they are looked at.
	if got, want := look.Sub(then).Seconds(), 12.0/13*way.length()/8; !near(got, want) {
		t.Errorf("one who closes and wants round is looked at after %v s, want %v: when they have their distance", got, want)
	}
	on := f.plane.At(f.ctx(look.Sub(then)), "a")
	if got := f.distance(look.Sub(then)); math.Abs(got-2) > 1e-6 {
		t.Fatalf("when they are looked at the two are %v m apart, want 2", got)
	}
	// With what is left of the turn they get to their place from there.
	f.move(look.Sub(then), round(2, math.Pi/2-on.bearing()), Footing{})
	if got := f.plane.At(f.ctx(time.Minute), "a"); !same(got, Point{0, 2}) {
		t.Errorf("one who closed and went on round ended at %+v, want 2 m up the Y axis", got)
	}

	// Backing off is slower, round or not.
	f = face(t, 10)
	f.move(0, round(20, math.Pi/2), Footing{})
	way = Point{-10, 20}
	if got, want := f.plane["a"].Velocity, way.times(backing/way.length()); !same(got, want) || !near(got.length(), backing) {
		t.Errorf("one who backs off and wants round goes at %+v, %v m/s, want %+v: straight for their place at %v m/s", got, got.length(), want, backing)
	}

	// It is so for both of two who move for each other: a turn is
	// anticlockwise for either, so they go opposite ways.
	f = face(t, 10)
	f.pair(0, round(10, math.Pi/2), round(20, math.Pi/2))
	finite(t, f.plane)
	if got, want := f.plane["a"].Velocity, (Point{-8, 8}).times(math.Sqrt2/2); !same(got, want) {
		t.Errorf("of two who both want round, the one at their distance goes at %+v, want %+v", got, want)
	}
	// The other is 10 m down the X axis from the first, and wants to be
	// 20 m down the Y axis from them.
	way = Point{10, -20}
	if got, want := f.plane["d"].Velocity, way.times(backing/way.length()); !same(got, want) {
		t.Errorf("of two who both want round, the one who backs off goes at %+v, want %+v", got, want)
	}
	f = face(t, 2)
	look = f.pair(0, round(2, math.Pi/2), round(2, math.Pi/2))
	if a, d := f.plane["a"].Velocity, f.plane["d"].Velocity; !same(a, Point{-8, 8}.times(math.Sqrt2/2)) || !same(d, Point{8, -8}.times(math.Sqrt2/2)) {
		t.Errorf("two who both want a quarter round at 2 m go at %+v and %+v, want straight for their places at 8 m/s", a, d)
	}
	// Both go, so the one is a quarter round the other in half the time
	// the way would take one of them: then they are 2 m apart again, and
	// looked at.
	if got, want := look.Sub(then).Seconds(), math.Sqrt2/8; !near(got, want) || math.Abs(f.distance(look.Sub(then))-2) > 1e-6 {
		t.Errorf("two who both go a quarter round are looked at after %v s, %v m apart, want after %v s and 2 m apart", got, f.distance(look.Sub(then)), want)
	}
}

// One who has their place beside an opponent who does not move for them
// goes with that opponent, across the way between them too, as far as
// their pace lets them.
func TestOneWhoHasTheirPlaceStaysBesideOneWhoMovesAcross(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	for name, c := range map[string]struct{ other, want Point }{
		"across":                      {Point{Y: 3}, Point{Y: 3}},
		"across the other way":        {Point{Y: -3}, Point{Y: -3}},
		"across and away":             {Point{-2, 3}, Point{-2, 3}},
		"across and at the fighter":   {Point{2, 3}, Point{2, 3}},
		"across faster than they go":  {Point{Y: 20}, Point{Y: 8}},
		"away at pace and across":     {Point{-8, 3}, Point{X: -8}},
		"faster both ways":            {Point{-6, 20}, Point{-6, math.Sqrt(64 - 36)}},
		"at them, faster both ways":   {Point{4, 20}, Point{4, math.Sqrt(backing*backing - 16)}},
		"across by less than a hair":  {Point{-2, 1e-7}, Point{X: -2}},
		"only across, less than that": {Point{Y: 1e-7}, Point{}},
	} {
		f := face(t, 10)
		f.plane["d"] = Place{Velocity: c.other, Since: then, Until: then.Add(time.Minute)}
		f.move(0, wanting(10), Footing{})
		finite(t, f.plane)
		got := f.plane["a"].Velocity
		if !same(got, c.want) || got.length() > 8+1e-9 {
			t.Errorf("%s: beside one who goes at %+v the fighter goes at %+v, want %+v", name, c.other, got, c.want)
		}
	}
	// One who is not at their place goes for it, and not with the other.
	f := face(t, 10)
	f.plane["d"] = Place{Velocity: Point{Y: 3}, Since: then, Until: then.Add(time.Minute)}
	f.move(0, wanting(2), Footing{})
	if got := f.plane["a"].Velocity; got != (Point{X: -8}) {
		t.Errorf("one who closes on one who goes across goes at %+v, want straight in at 8 m/s", got)
	}
	// One who flees keeps away, and goes with nobody.
	for other, want := range map[Point]Point{{Y: 3}: {}, {3, 3}: {X: 3}, {-3, 3}: {}} {
		f = face(t, 10)
		f.plane["d"] = Place{Velocity: other, Since: then, Until: then.Add(time.Minute)}
		f.move(0, Footing{Skills: testFootwork, Distance: 10, Reach: 1, Flees: true}, Footing{})
		if got := f.plane["a"].Velocity; !same(got, want) {
			t.Errorf("one who is clear of one who goes at %+v goes at %+v, want %+v", other, got, want)
		}
	}
	// Two who move for each other and have their distance do not go with
	// each other at all: if they did, neither would ever get round, and
	// one would back off from the other who cuts inside on their way.
	f = face(t, 10)
	f.pair(0, round(10, math.Pi/2), wanting(10))
	if got, want := f.plane["a"].Velocity, (Point{-8, 8}).times(math.Sqrt2/2); !same(got, want) {
		t.Errorf("one of a pair who wants round goes at %+v, want %+v", got, want)
	}
	if got := f.plane["d"].Velocity; got != (Point{}) {
		t.Errorf("the other of the pair goes at %+v, want them to stand", got)
	}
	// Nor is footwork rolled between two who agree on the distance,
	// though a weapon is in the way and one of them wants round.
	f = face(t, 1.2)
	turning := pressedWanting(1.2)
	turning.Turn = 1
	f.pair(0, turning, pressedWanting(1.2), 0.5)
	if got := f.plane["a"].Velocity; got == (Point{}) || f.plane["d"].Velocity != (Point{}) {
		t.Errorf("of two in reach who have their distance, the one who wants round goes at %+v and the other at %+v, want only the first to move", got, f.plane["d"].Velocity)
	}
}

// Staying beside one who only moves across takes a pace like any other
// movement: it is rolled, and it is work.
func TestStayingBesideOneWhoMovesAcrossRollsAPace(t *testing.T) {
	f := face(t, 10)
	f.config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8})
	f.a.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 10, Theoretical: 10}
	f.a.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
	for across, rolls := range map[float64]int{0: 0, 1e-7: 0, 0.5: 4} {
		f.plane = apart(10)
		f.plane["d"] = Place{Velocity: Point{Y: across}, Since: then, Until: then.Add(time.Minute)}
		footing := wanting(10)
		footing.Effort = testEffort
		source := &countingSource{}
		f.plane.Move(Act(f.ctx(0)), f.a, f.d, footing, nil, rand.New(source))
		if source.rolls != rolls {
			t.Errorf("beside one who goes %v m/s across %v numbers were rolled, want %v", across, source.rolls, rolls)
		}
		if got := f.plane["a"].Velocity; !same(got, Point{Y: across}) && rolls > 0 {
			t.Errorf("beside one who goes %v m/s across the fighter goes at %+v", across, got)
		}
	}
	if f.a.Unsafe.Skills["stamina"].LastUsedAt == 0 {
		t.Errorf("staying beside one who moves across was no work")
	}
}

// Footwork holds both: while it decides nobody gets round, and the same
// is rolled as with no turn.
func TestNobodyGetsRoundInAStruggle(t *testing.T) {
	for name, rolls := range map[string][]float64{"won": {0.6, 0.2}, "lost": {0.2, 0.6}, "even": {0.4, 0.4}} {
		straight := face(t, 1.5)
		want := straight.move(0, pressedWanting(0.5), pressedWanting(2.5), rolls...)
		f := face(t, 1.5)
		mine, theirs := pressedWanting(0.5), pressedWanting(2.5)
		mine.Turn, theirs.Turn = 1, -2
		got := f.move(0, mine, theirs, rolls...)
		if !got.Equal(want) {
			t.Errorf("%s: with a turn the struggle is looked at again after %v, want %v as without", name, got.Sub(then), want.Sub(then))
		}
		for _, id := range []string{"a", "d"} {
			if got, want := f.plane[id], straight.plane[id]; got != want {
				t.Errorf("%s: with a turn %s moves as %+v, want %+v as without", name, id, got, want)
			}
			along(t, f.plane[id].Velocity)
		}
	}
}

// One who has turned to run goes their turn round from straight away, at
// their full pace. One who backs off in reach has not turned.
func TestOneWhoHasTurnedRunsTheirTurnRoundFromStraightAway(t *testing.T) {
	const reach, margin = 1.5, 20.0
	for name, c := range map[string]struct {
		turn float64
		want Point
	}{
		"no turn":                {0, Point{X: 8}},
		"a quarter round":        {math.Pi / 2, Point{Y: 8}},
		"a quarter back round":   {-math.Pi / 2, Point{Y: -8}},
		"an eighth round":        {math.Pi / 4, Point{8, 8}.times(math.Sqrt2 / 2)},
		"nearly back at the foe": {3, Point{X: 8}.turned(3)},
	} {
		for _, paired := range []bool{false, true} {
			ctx, runner, chaser, plane := flight(t)
			away := runner.Retreating(ctx, 3, reach, margin)
			away.Turn = c.turn
			var after *Footing
			if paired {
				footing := chaser.Footing(ctx, 1)
				after = &footing
			}
			look := plane.Move(Act(ctx), runner, chaser, away, after, fixedRng(t))
			sound(t, ctx, plane, look, time.Second)
			if got := plane["h"].Velocity; !same(got, c.want) || !near(got.length(), 8) {
				t.Errorf("%s, paired %v: one who has turned runs at %+v, want %+v", name, paired, got, c.want)
			}
		}
	}
	// In reach they back off along the way between the two, whatever turn
	// they would take: they have not turned.
	ctx, runner, chaser, plane := flight(t)
	plane["h"] = Place{At: Point{X: 1}}
	away := runner.Retreating(ctx, 1, reach, margin)
	away.Turn = math.Pi / 2
	plane.Move(Act(ctx), runner, chaser, away, nil, fixedRng(t))
	if got, want := plane["h"].Velocity, (Point{X: 8 * DefaultCombatRules().BackingPace}); !same(got, want) {
		t.Errorf("one who backs off in reach with a turn to take goes at %+v, want %+v", got, want)
	}
	// One who is clear has nowhere to go, and does not walk round the
	// opponent as one who fights would: nothing is rolled, and they stand.
	for _, paired := range []bool{false, true} {
		ctx, runner, chaser, plane = flight(t)
		ctx.ServerConfig().SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8})
		plane["h"] = Place{At: Point{X: 30}}
		away = runner.Retreating(ctx, 30, reach, margin)
		away.Turn = math.Pi / 2
		var content *Footing
		if paired {
			footing := chaser.Footing(ctx, 30)
			content = &footing
		}
		if look := plane.Move(Act(ctx), runner, chaser, away, content, fixedRng(t)); !look.IsZero() || plane["h"].Velocity != (Point{}) {
			t.Errorf("paired %v: one who is clear and has a turn to take goes at %+v, looked at again: %v; want to stand", paired, plane["h"].Velocity, !look.IsZero())
		}
	}
}

// One who runs to the side of a pursuer is further off than the way they
// have run: the time they are clear is that of the plane, not of the
// axis.
func TestOneWhoRunsToTheSideIsLookedAtWhenTheyAreFarEnough(t *testing.T) {
	const reach, margin = 1.5, 4.5
	ctx, runner, chaser, plane := flight(t)
	away := runner.Retreating(ctx, 3, reach, margin)
	away.Turn = math.Pi / 2
	look := plane.Move(Act(ctx), runner, chaser, away, nil, fixedRng(t))
	// From 3 m up the X axis straight up the Y axis at 8 m/s, 6 m off is
	// after the square root of 27 metres.
	if got, want := look.Sub(ctx.Now()).Seconds(), math.Sqrt(27)/8; !near(got, want) {
		t.Errorf("one who runs to the side for 6 m is looked at again after %v s, want %v", got, want)
	}
	if got := sound(t, ctx, plane, look, time.Minute); !near(got, reach+margin) {
		t.Errorf("left alone they end %v m off, want the %v they ran for", got, reach+margin)
	}
}

// countingSource is a source of even rolls that counts them.
type countingSource struct{ rolls int }

func (s *countingSource) Uint64() uint64 {
	s.rolls++
	return 1 << 52
}

// With no turn to take nothing more is rolled than the distance takes:
// two who are content roll nothing. One who stands and wants round rolls
// the pace they go at, and it is work.
func TestOnlyATurnToTakeRollsAPaceForOneWhoStands(t *testing.T) {
	rolled := func(footing Footing, mine, theirs float64, paired bool) (int, *facing) {
		f := face(t, 1.2)
		f.config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8})
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 10, Theoretical: 10}
			o.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
		}
		a, d := footing, footing
		a.Turn, d.Turn = mine, theirs
		a.Effort, d.Effort = testEffort, testEffort
		source := &countingSource{}
		other := &d
		if !paired {
			other = nil
		}
		f.plane.Move(Act(f.ctx(0)), f.a, f.d, a, other, rand.New(source))
		finite(t, f.plane)
		return source.rolls, f
	}
	used := func(o *Object, skill string) bool { return o.Unsafe.Skills[skill].LastUsedAt != 0 }
	for _, footing := range []Footing{wanting(1.2), pressedWanting(1.2)} {
		for _, paired := range []bool{false, true} {
			rolls, f := rolled(footing, 0, 0, paired)
			if rolls != 0 || used(f.a, "running") || used(f.a, "stamina") || used(f.d, "stamina") || f.plane["a"].Velocity != (Point{}) {
				t.Errorf("paired %v, reach %v: two who are content with no turn to take rolled %v numbers", paired, footing.Reach, rolls)
			}
		}
	}
	// A pace is the speed roll and the effort it takes: two numbers each.
	for _, footing := range []Footing{wanting(1.2), pressedWanting(1.2)} {
		rolls, f := rolled(footing, 1, 0, false)
		if rolls != 4 || !used(f.a, "running") || !used(f.a, "stamina") || used(f.d, "running") || used(f.d, "stamina") {
			t.Errorf("reach %v: one who stands and wants round rolled %v numbers, want the 4 of their pace and its effort and none for the other", footing.Reach, rolls)
		}
		if got := f.plane["a"].Velocity.length(); got < 1 {
			t.Errorf("reach %v: one who stands and wants round goes at %v m/s", footing.Reach, got)
		}
	}
	rolls, f := rolled(wanting(1.2), 1, 1, true)
	if rolls != 8 || !used(f.a, "stamina") || !used(f.d, "stamina") || !used(f.d, "running") {
		t.Errorf("two who stand and both want round rolled %v numbers, want 4 each", rolls)
	}
}

// One who runs their turn round from an opponent who does not move for
// them can run into the opponent's reach. They are looked at when they
// get there: in it they have not turned.
func TestOneWhoRunsIntoAReachIsLookedAtAtItsEdge(t *testing.T) {
	const reach, margin = 1.5, 20.0
	for _, paired := range []bool{false, true} {
		ctx, runner, chaser, plane := flight(t)
		away := runner.Retreating(ctx, 3, reach, margin)
		away.Turn = 3
		var after *Footing
		if paired {
			footing := chaser.Footing(ctx, 3)
			after = &footing
		}
		look := plane.Move(Act(ctx), runner, chaser, away, after, fixedRng(t))
		// A chaser who moves for them backs off as they come, so it takes longer.
		if got := look.Sub(ctx.Now()); !paired && (got < 100*ms || got > 300*ms) {
			t.Errorf("paired %v: one who runs nearly straight at a reach 1.5 m off at 8 m/s is looked at after %v, want when they get to it", paired, got)
		}
		if got := sound(t, ctx, plane, look, look.Sub(ctx.Now())); math.Abs(got-reach) > 1e-6 {
			t.Errorf("paired %v: when they are looked at the two are %v m apart, want at the edge of the reach of %v", paired, got, reach)
		}
	}
}

// One who stands at their distance from another who goes past is not
// looked at again and again in no time for it.
func TestOneWhoIsPassedAtTheirDistanceIsNotLookedAtAtOnce(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	for angle := 0.0; angle < 2*math.Pi; angle += 0.05 {
		for _, inwards := range []float64{0, 1e-4, -1e-4} {
			f := face(t, 0)
			way := Point{X: 1.2}.turned(angle)
			f.plane["d"] = Place{At: Point{0.3, -7.7}, Velocity: way.turned(math.Pi/2 + inwards).times(3), Since: then, Until: then.Add(time.Minute)}
			f.plane["a"] = Place{At: Point{0.3, -7.7}.plus(way)}
			look := f.move(0, pressedWanting(f.distance(0)), Footing{})
			finite(t, f.plane)
			if look.Sub(then) < step/2 {
				t.Fatalf("%v round, the other going %v inwards: one who has their distance is looked at again after %v, want no sooner than they have moved", angle, inwards, look.Sub(then))
			}
		}
	}
}

// One who is clear of an opponent runs nowhere: they only keep away from
// one who comes at them, and that is straight away whatever their turn.
func TestOneWhoIsClearKeepsStraightAwayFromOneWhoComes(t *testing.T) {
	f := face(t, 10)
	f.plane["d"] = Place{Velocity: Point{X: 3}, Since: then, Until: then.Add(time.Minute)}
	clear := Footing{Skills: testFootwork, Distance: 10, Reach: 1, Flees: true, Turn: math.Pi / 2}
	f.move(0, clear, Footing{})
	if got := f.plane["a"].Velocity; !same(got, Point{X: 3}) {
		t.Errorf("one who is clear of one who comes at 3 m/s goes at %+v, want straight away at 3 m/s", got)
	}
}

// One who has their distance from an opponent who moves for them goes
// with as much of the opponent's movement as lies along the way between
// them, whichever way the opponent is said to be going: one who backs
// off to a place on the far side comes nearer first.
func TestOneWhoHasTheirDistanceGoesWithWhatLiesAlongTheWayBetween(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	// The place 20 m off and a quarter round is 10 m back along the way
	// between the two and 20 m across it.
	nearer := backing * 10 / math.Hypot(10, 20)
	f := face(t, 10)
	f.pair(0, round(20, math.Pi/2), wanting(10))
	if got := f.plane["d"].Velocity; !same(got, Point{X: -nearer}) {
		t.Errorf("one whose opponent comes %v m/s nearer on the way to their place goes at %+v, want back at that speed", nearer, got)
	}
	f = face(t, 10)
	f.pair(0, wanting(10), round(20, math.Pi/2))
	if got := f.plane["a"].Velocity; !same(got, Point{X: nearer}) {
		t.Errorf("worked out from the other side they go at %+v, want back at %v m/s", got, nearer)
	}
}

// The edge of a reach means nothing to one who walks up to an opponent
// who does not move for them: no footwork is rolled there, so they are
// not looked at before they have their distance.
func TestOneWhoWalksUpToAnOpponentWhoDoesNotMoveForThemIsNotLookedAtAtTheEdgeOfTheReach(t *testing.T) {
	f := face(t, 3)
	closing := wanting(1.2)
	closing.Reach = 1.7
	look := f.move(0, closing, Footing{})
	if got, want := look.Sub(then).Seconds(), (3-1.2)/8; !near(got, want) {
		t.Errorf("one who walks up from 3 m to 1.2 m at 8 m/s is looked at after %v s, want %v", got, want)
	}
}

// nearest is how near one who runs at a bearing passes any of those at
// the ways, counting one they leave behind as passed where they are.
func nearest(bearing float64, ways []Point) float64 {
	passed := math.Inf(1)
	for _, way := range ways {
		off := math.Abs(math.Remainder(way.bearing()-bearing, 2*math.Pi))
		passed = min(passed, way.length()*math.Sin(min(off, math.Pi/2)))
	}
	return passed
}

// The way that is taken is one of those that may be: with opponents
// evenly round, the gap beside the one the fighter moves for leads back
// towards that one, and the nearest way that does not leads straight at
// the next. The gap beyond that one is open.
func TestEscapeTakesNoWayItHasNotLookedDown(t *testing.T) {
	for _, first := range []float64{2, 2.1, 2.5} {
		for _, round := range []float64{0, 1, -2.5} {
			from := toward(round, first)
			others := []Point{toward(round+math.Pi/2, 2), toward(round+math.Pi, 2), toward(round-math.Pi/2, 2)}
			got := Escape(from, others)
			if !near(math.Abs(got), math.Pi/4) {
				t.Errorf("four evenly round, the first %v m off: the turn is %v, want an eighth either way, between two", first, got)
			}
			if passed := nearest(heads(from, others), append(others, from)); passed < math.Sqrt2-1e-9 {
				t.Errorf("four evenly round, the first %v m off: the fighter passes one at %v m, want no nearer than %v", first, passed, math.Sqrt2)
			}
		}
	}
	fifth := 2 * math.Pi / 5
	others := []Point{toward(fifth, 2), toward(2*fifth, 2), toward(3*fifth, 2), toward(4*fifth, 2)}
	if passed, want := nearest(heads(Point{X: 2}, others), append(others, Point{X: 2})), 2*math.Sin(fifth/2); passed < want-1e-9 {
		t.Errorf("five evenly round: the fighter passes one at %v m, want no nearer than %v", passed, want)
	}
}

// However the opponents stand, the turn is no more than a quarter either
// way, and no middle of a gap that far round or less, nor either way a
// quarter round, passes them further off.
func TestEscapeIsTheBestOfTheWaysThatDoNotLeadBack(t *testing.T) {
	rng := rand.New(rand.NewPCG(54, 1))
	for range 5000 {
		first := toward(rng.Float64()*2*math.Pi, 0.5+rng.Float64()*20)
		others := make([]Point, rng.IntN(6))
		for i := range others {
			others[i] = toward(rng.Float64()*2*math.Pi, 0.5+rng.Float64()*20)
		}
		all := append([]Point{first}, others...)
		got := Escape(first, others)
		if math.Abs(got) > math.Pi/2+1e-12 {
			t.Fatalf("from %+v and %+v the turn is %v, want no more than a quarter either way", first, others, got)
		}
		away := first.bearing() + math.Pi
		tries := []float64{away - math.Pi/2, away + math.Pi/2}
		bearings := make([]float64, len(all))
		for i, way := range all {
			bearings[i] = arc(first.bearing(), way.bearing())
		}
		slices.Sort(bearings)
		for i, at := range bearings {
			next := 2 * math.Pi
			if i+1 < len(bearings) {
				next = bearings[i+1]
			}
			if middle := (at + next) / 2; math.Abs(middle-math.Pi) <= math.Pi/2 {
				tries = append(tries, first.bearing()+middle)
			}
		}
		passed := nearest(away+got, all)
		for _, try := range tries {
			if better := nearest(try, all); better > passed+1e-9 {
				t.Fatalf("from %+v and %+v the fighter turns %v and passes one at %v m, though %v round from the first passes none nearer than %v m", first, others, got, passed, try-first.bearing(), better)
			}
		}
	}
}

// One who backs out of a reach is looked at again when they are out of
// it, and can turn to run: at the edge itself they are still in it, and
// would set off backing again.
func TestOneWhoBacksOutOfAReachIsLookedAtWhenTheyAreOutOfIt(t *testing.T) {
	const reach, margin = 1.7, 20.0
	for _, paired := range []bool{false, true} {
		ctx, runner, chaser, plane := flight(t)
		plane["h"] = Place{At: Point{X: 1.2}}
		away := runner.Retreating(ctx, 1.2, reach, margin)
		var backing *Footing
		if paired {
			// A pursuer who wants more room too: nobody struggles.
			backing = &Footing{Skills: testFootwork, Distance: 5}
		}
		look := plane.Move(Act(ctx), runner, chaser, away, backing, fixedRng(t))
		if got, want := along(t, plane["h"].Velocity), 8*DefaultCombatRules().BackingPace; !near(got, want) {
			t.Fatalf("paired %v: one who backs off in reach goes at %v m/s, want %v", paired, got, want)
		}
		later := newTestContext(ctx.ServerConfig(), look)
		distance := plane.Distance(later, "h", "chaser")
		if distance > reach+1e-5 {
			t.Errorf("paired %v: one who backs out of a reach of %v is looked at again %v m off, want as they get out of it", paired, reach, distance)
		}
		away = runner.Retreating(later, distance, reach, margin)
		if !away.Turned(distance) {
			t.Fatalf("paired %v: looked at again %v m off, one who backs out of a reach of %v has not turned to run", paired, distance, reach)
		}
		if paired {
			backing = &Footing{Skills: testFootwork, Distance: 5}
		}
		plane.Move(Act(later), runner, chaser, away, backing, fixedRng(t))
		if got := along(t, plane["h"].Velocity); !near(got, 8) {
			t.Errorf("paired %v: out of the reach the one who flees goes at %v m/s, want the full 8", paired, got)
		}
	}
}

// One who stands a rounding error short of the front is in front. It is
// the way there that is nothing, not the angle: the same angle far off
// is a step to take, and that one is the last round.
func TestFlankTakesAHairsBreadthShortOfTheFrontForTheFront(t *testing.T) {
	for far, want := range map[float64]float64{2: 0, 100: -2 * math.Pi / 3} {
		others := []Point{toward(0, far), toward(math.Pi, far)}
		if got := Flank(Point{X: far}, toward(-1e-7, far), others); math.Abs(got-want) > 1e-6 {
			t.Errorf("%v m off and 1e-7 short of the front, %v m from it: the turn is %v, want %v", far, far*1e-7, got, want)
		}
	}
}
