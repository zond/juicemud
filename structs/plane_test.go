package structs

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// then is when the movement in these tests begins.
var then = time.Unix(1000, 0)

// along is how far up the X axis a place or a velocity is, for a fight
// that is all along it: off the axis it fails the test.
func along(t *testing.T, p Point) float64 {
	t.Helper()
	if p.Y != 0 {
		t.Errorf("%+v is off the X axis, in a fight along it", p)
	}
	return p.X
}

// facing is two fighters with footwork of 10 on the X axis of a plane: a
// that many metres up it from d, who is at the origin. With the test
// speed of 8 m/s, which rolls nothing, closing is at 8 and backing at 5.6.
type facing struct {
	t      *testing.T
	config *ServerConfig
	plane  Plane
	a, d   *Object
}

// apart is a plane with a that many metres up the X axis from d.
func apart(distance float64) Plane {
	return Plane{"a": {At: Point{X: distance}}, "d": {}}
}

func face(t *testing.T, distance float64) *facing {
	skills := map[string]float32{"footwork": 10}
	return &facing{
		t: t, config: testConfig(),
		plane: apart(distance),
		a:     fighter("a", 100, skills), d: fighter("d", 100, skills),
	}
}

// ctx is the time that long after then.
func (f *facing) ctx(after time.Duration) *testContext {
	return newTestContext(f.config, then.Add(after))
}

// move works out a's movement that long after then, with the rolls given
// and no more. The two are a pair if theirs has footwork skills:
// otherwise d is not moved.
func (f *facing) move(after time.Duration, mine, theirs Footing, rolls ...float64) time.Time {
	f.t.Helper()
	if len(theirs.Skills) == 0 {
		return f.plane.Move(Act(f.ctx(after)), f.a, f.d, mine, nil, fixedRng(f.t, rolls...))
	}
	return f.pair(after, mine, theirs, rolls...)
}

// pair works out the movement of both, who move for each other, that
// long after then, with the rolls given and no more.
func (f *facing) pair(after time.Duration, mine, theirs Footing, rolls ...float64) time.Time {
	f.t.Helper()
	return f.plane.Move(Act(f.ctx(after)), f.a, f.d, mine, &theirs, fixedRng(f.t, rolls...))
}

// distance is how far apart the two are that long after then.
func (f *facing) distance(after time.Duration) float64 {
	return f.plane.Distance(f.ctx(after), "a", "d")
}

// wanting is the footing of one who wants the opponent at distance, with
// no weapon in the way.
func wanting(distance float64) Footing {
	return Footing{Skills: testFootwork, Distance: distance}
}

// pressedWanting is wanting inside the reach of a weapon that reaches anywhere.
func pressedWanting(distance float64) Footing {
	return Footing{Skills: testFootwork, Distance: distance, Reach: inReach}
}

const ms = time.Millisecond

func TestAPlaceMovesAtItsSpeedUntilItsTimeIsUpAndThenStands(t *testing.T) {
	plane := Plane{"a": {At: Point{X: 1}, Velocity: Point{X: 2}, Since: then, Until: then.Add(3 * time.Second)}, "b": {At: Point{X: 10}}}
	for after, want := range map[time.Duration]float64{-time.Second: 1, 0: 1, time.Second: 3, 3 * time.Second: 7, time.Minute: 7} {
		ctx := newTestContext(testConfig(), then.Add(after))
		if got := along(t, plane.At(ctx, "a")); !near(got, want) {
			t.Errorf("%v after it set out the fighter is at %v, want %v", after, got, want)
		}
		if got := plane.Distance(ctx, "a", "b"); !near(got, 10-want) {
			t.Errorf("%v after one set out the two are %v m apart, want %v", after, got, 10-want)
		}
	}
}

// same is whether two points are the same but for rounding.
func same(a, b Point) bool {
	return near(a.X, b.X) && near(a.Y, b.Y)
}

func TestAPlaceMovesBothWaysAcrossThePlane(t *testing.T) {
	plane := Plane{
		"a": {At: Point{1, -2}, Velocity: Point{3, 4}, Since: then, Until: then.Add(2 * time.Second)},
		"b": {At: Point{1, 10}},
	}
	for after, want := range map[time.Duration]Point{-time.Second: {1, -2}, 0: {1, -2}, time.Second: {4, 2}, 2 * time.Second: {7, 6}, time.Minute: {7, 6}} {
		ctx := newTestContext(testConfig(), then.Add(after))
		if got := plane.At(ctx, "a"); !same(got, want) {
			t.Errorf("%v after it set out the fighter is at %+v, want %+v", after, got, want)
		}
		far := math.Hypot(want.X-1, want.Y-10)
		if got, back := plane.Distance(ctx, "a", "b"), plane.Distance(ctx, "b", "a"); !near(got, far) || got != back {
			t.Errorf("%v after one set out the two are %v m apart, and %v the other way; want %v", after, got, back, far)
		}
	}
}

func TestWayIsTheStraightWayFromOneToAnotherNow(t *testing.T) {
	ctx := newTestContext(testConfig(), then.Add(time.Second))
	for name, c := range map[string]struct {
		to      Place
		want    Point
		bearing float64
	}{
		"up the X axis":       {Place{At: Point{5, 1}}, Point{X: 4}, 0},
		"up the Y axis":       {Place{At: Point{1, 5}}, Point{Y: 4}, math.Pi / 2},
		"down the Y axis":     {Place{At: Point{1, -5}}, Point{Y: -6}, -math.Pi / 2},
		"between the axes":    {Place{At: Point{3, 3}}, Point{2, 2}, math.Pi / 4},
		"behind and above":    {Place{At: Point{0, 2}}, Point{-1, 1}, 3 * math.Pi / 4},
		"behind and below":    {Place{At: Point{0, 0}}, Point{-1, -1}, -3 * math.Pi / 4},
		"where one has moved": {Place{At: Point{1, 5}, Velocity: Point{X: 4}, Since: then, Until: then.Add(time.Minute)}, Point{4, 4}, math.Pi / 4},
	} {
		plane := Plane{"a": {At: Point{1, 1}}, "b": c.to}
		got := plane.Way(ctx, "a", "b")
		if !same(got, c.want) || !near(got.bearing(), c.bearing) || !near(got.length(), plane.Distance(ctx, "a", "b")) {
			t.Errorf("%s: the way is %+v, %v round, want %+v, %v round", name, got, got.bearing(), c.want, c.bearing)
		}
		if back := plane.Way(ctx, "b", "a"); !same(back, c.want.times(-1)) {
			t.Errorf("%s: the way back is %+v, want the way there the other way round", name, back)
		}
	}
}

func TestStandStopsAFighterWhereTheyAreNow(t *testing.T) {
	plane := Plane{"a": {At: Point{1, 5}, Velocity: Point{2, -1}, Since: then, Until: then.Add(3 * time.Second)}}
	plane.Stand(newTestContext(testConfig(), then.Add(time.Second)), "a")
	if got := plane.At(newTestContext(testConfig(), then.Add(time.Minute)), "a"); !same(got, Point{3, 4}) {
		t.Errorf("one stopped after a second at 2 m/s up and 1 m/s down from 1, 5 is at %+v a minute later, want 3, 4", got)
	}
	if got := plane["a"].Velocity; got != (Point{}) {
		t.Errorf("one who was stopped still moves, at %+v", got)
	}
	// One who had stopped already stands where they stopped.
	plane = Plane{"a": {At: Point{1, 5}, Velocity: Point{2, -1}, Since: then, Until: then.Add(time.Second)}}
	plane.Stand(newTestContext(testConfig(), then.Add(time.Minute)), "a")
	if got := plane.At(newTestContext(testConfig(), then.Add(time.Hour)), "a"); !same(got, Point{3, 4}) {
		t.Errorf("one stopped after their movement was over is at %+v, want 3, 4", got)
	}
}

func TestTwoWhoHaveTheDistanceTheyWantStand(t *testing.T) {
	f := face(t, 1.2)
	// No rolls are handed out: rolling footwork fails the test.
	if look := f.move(0, pressedWanting(1.2), pressedWanting(1.2)); !look.IsZero() {
		t.Errorf("two who are content must be looked at again at %v, want never", look)
	}
	if along(t, f.plane["a"].Velocity) != 0 || along(t, f.plane["d"].Velocity) != 0 || f.distance(time.Minute) != 1.2 {
		t.Errorf("two who are content move: %+v", f.plane)
	}
}

func TestTwoWhoWantToBeNearerRunUntilTheFirstHasTheirDistance(t *testing.T) {
	f := face(t, 10)
	// They close at 16 m/s, and the one who wants 2 m has it after half
	// a second. No rolls are handed out: footwork is not rolled.
	look := f.move(0, wanting(1), wanting(2))
	if !look.Equal(then.Add(500 * ms)) {
		t.Errorf("they must be looked at again at %v, want after half a second", look.Sub(then))
	}
	ctx := f.ctx(500 * ms)
	if a, d := along(t, f.plane.At(ctx, "a")), along(t, f.plane.At(ctx, "d")); !near(a, 6) || !near(d, 4) {
		t.Errorf("after half a second the two are at %v and %v, want 6 and 4", a, d)
	}
	// One who is not looked at in time stands, and does not run on.
	if got := f.distance(time.Minute); !near(got, 2) {
		t.Errorf("left alone they are %v m apart, want 2", got)
	}
}

func TestNobodyMovesForLongerThanAStep(t *testing.T) {
	f := face(t, 40)
	step := DefaultCombatRules().Step.Duration()
	if look := f.move(0, wanting(1), wanting(2)); !look.Equal(then.Add(step)) {
		t.Errorf("a long run must be looked at again after %v, want the step of %v", look.Sub(then), step)
	}
	if got := f.distance(time.Minute); !near(got, 40-16*step.Seconds()) {
		t.Errorf("after one step of running they are %v m apart, want %v", got, 40-16*step.Seconds())
	}
}

func TestBackingIsSlowerUnlessTurned(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	f := face(t, 1)
	f.move(0, wanting(15), wanting(10))
	if got, want := f.distance(500*ms), 1+backing; !near(got, want) {
		t.Errorf("two who back off are %v m apart after half a second, want %v", got, want)
	}
	f = face(t, 1)
	turned := wanting(15)
	turned.Flees = true
	f.move(0, turned, wanting(10))
	if got, want := f.distance(500*ms), 1+4+backing/2; !near(got, want) {
		t.Errorf("with one turned to run they are %v m apart after half a second, want %v", got, want)
	}
}

func TestOneWhoHasTheirDistanceKeepsItAsFarAsTheyAreQuickEnough(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	// Whichever of the two is asked for: the other comes at 8 m/s, and
	// backing off is slower, so the closer gains.
	for _, wants := range [][2]float64{{1, 10}, {10, 1}} {
		f := face(t, 10)
		f.move(0, wanting(wants[0]), wanting(wants[1]))
		if got, want := f.distance(time.Second), 10-8+backing; !near(got, want) {
			t.Errorf("wanting %v: one who backs off from a closer is %v m away after a second, want %v", wants, got, want)
		}
	}
	// One who has turned is as quick, and keeps the distance.
	f := face(t, 10)
	turned := wanting(10)
	turned.Flees = true
	f.move(0, wanting(1), turned)
	if got := f.distance(time.Second); !near(got, 10) {
		t.Errorf("one who runs as fast as the closer is %v m away after a second, want 10", got)
	}
	if along(t, f.plane["d"].Velocity) >= 0 {
		t.Errorf("the one who keeps their distance moves at %v m/s, want away from the closer up the axis from them", along(t, f.plane["d"].Velocity))
	}
}

func TestRunningStopsAtTheEdgeOfAReach(t *testing.T) {
	// Both want to be nearer, so nothing is in anybody's way, but inside
	// the reach it may be: they are looked at again at its edge.
	for name, reaches := range map[string][2]float64{"the closer's": {3, 0}, "the other's": {0, 3}} {
		f := face(t, 8)
		mine, theirs := wanting(0.5), wanting(0.5)
		mine.Reach, theirs.Reach = reaches[0], reaches[1]
		look := f.move(0, mine, theirs)
		if want := then.Add(312500 * time.Microsecond); !look.Equal(want) || !near(f.distance(time.Minute), 3) {
			t.Errorf("%s reach: looked at again after %v at %v m, want after 312.5ms at 3 m", name, look.Sub(then), f.distance(time.Minute))
		}
	}
}

func TestFootworkDecidesWhenTheyWantDifferentWaysAndOneIsPressed(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	closing := DefaultCombatRules().ClosingPace
	// A roll of 0.6 against 0.2 wins half the way. Closing inside a
	// reach gets less far. The loser backs off half as far as the
	// distance changes, so at a third of the closer's 8 m/s.
	f := face(t, 1.5)
	if look := f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.6, 0.2); !look.Equal(then.Add(step)) {
		t.Errorf("a struggle must be looked at again after %v, want the step of %v", look.Sub(then), step)
	}
	if got, want := f.distance(25*ms), 1.5-0.025*(8-8.0/3); !near(got, want) {
		t.Errorf("25 ms into it the winner has the other at %v m, want %v", got, want)
	}
	if got, want := f.distance(time.Minute), 1.5-0.5*closing; !near(got, want) {
		t.Errorf("the closer won their way to %v m, want %v", got, want)
	}
	// The other wins, and gets half of the metre more they want.
	f = face(t, 1.5)
	f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.2, 0.6)
	if got := f.distance(time.Minute); !near(got, 2) {
		t.Errorf("when the one who backs off won the two ended %v m apart, want 2", got)
	}
	// Even rolls move nobody, and it is still a step until the next.
	f = face(t, 1.5)
	look := f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.4, 0.4)
	if !look.Equal(then.Add(step)) || f.distance(time.Minute) != 1.5 {
		t.Errorf("after even rolls they are %v m apart and looked at after %v, want 1.5 m and %v", f.distance(time.Minute), look.Sub(then), step)
	}
	if f.d.Unsafe.Skills["footwork"].LastUsedAt == 0 {
		t.Errorf("footwork was not rolled in a struggle")
	}
	// Two who were running when it came to a struggle stop for it.
	f = face(t, 1.5)
	f.plane["a"] = Place{At: Point{X: 1.5}, Velocity: Point{X: 3}, Since: then, Until: then.Add(time.Minute)}
	f.plane["d"] = Place{Velocity: Point{X: 3}, Since: then, Until: then.Add(time.Minute)}
	f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.4, 0.4)
	if a, d := along(t, f.plane.At(f.ctx(time.Second), "a")), along(t, f.plane.At(f.ctx(time.Second), "d")); a != 1.5 || d != 0 {
		t.Errorf("after even rolls two who were running are at %v and %v a second later, want still at 1.5 and 0", a, d)
	}
}

func TestFootworkDecidesWhicheverOfTheTwoIsPressed(t *testing.T) {
	for _, reaches := range [][2]float64{{inReach, 0}, {0, inReach}, {inReach, inReach}} {
		f := face(t, 1.5)
		mine, theirs := wanting(2.5), wanting(0.5)
		mine.Reach, theirs.Reach = reaches[0], reaches[1]
		// Even rolls leave the distance alone. Speed alone would not: the
		// closer is quicker than one who backs.
		f.move(0, mine, theirs, 0.5, 0.5)
		if got := f.distance(time.Second); got != 1.5 {
			t.Errorf("reaches %v: even footwork ended at %v m, want 1.5", reaches, got)
		}
	}
	// With nobody pressed nothing is rolled, and speed decides.
	f := face(t, 1.5)
	f.move(0, wanting(2.5), wanting(0.5))
	if got, want := f.distance(100*ms), 1.5-0.8+0.8*DefaultCombatRules().BackingPace; !near(got, want) {
		t.Errorf("with nobody pressed they are %v m apart after 100 ms, want %v", got, want)
	}
}

// Both move in a struggle. The winner goes the way they want and the
// loser gives ground before them, so the two go the same way along the
// axis, and the distance ends where the winner won it to.
func TestAStruggleMovesBothTheWayTheWinnerGoes(t *testing.T) {
	closing, backing := DefaultCombatRules().ClosingPace, DefaultCombatRules().BackingPace
	// The first stands up the axis from the other or down it, and each
	// wins once.
	// The winner of 0.6 against 0.2 has a margin of a half, so the loser
	// goes half as far as the distance changes: at a third of the
	// winner's speed.
	for _, at := range []float64{5, 2} {
		up := math.Copysign(1, at-3.5)
		for _, rolls := range [][]float64{{0.6, 0.2}, {0.2, 0.6}} {
			f := face(t, 0)
			f.plane["a"], f.plane["d"] = Place{At: Point{X: at}}, Place{At: Point{X: 3.5}}
			f.move(0, pressedWanting(0.5), pressedWanting(2.5), rolls...)
			ctx := f.ctx(time.Minute)
			// The closer wins 0.4 m at 8 m/s against the loser's backing.
			fast := 8.0
			want, a, d := 1.5-0.5*closing, -up*fast, -up*fast/3
			if rolls[0] < rolls[1] {
				// The one who backs off wins 0.5 m at their backing pace.
				fast = 8 * backing
				want, a, d = 2, -up*fast/3, -up*fast
			}
			took := math.Abs(want-1.5) / (fast - fast/3)
			if got := f.distance(time.Minute); !near(got, want) {
				t.Errorf("from %v with rolls %v: they ended %v m apart, want %v", at, rolls, got, want)
			}
			if gotA, gotD := along(t, f.plane.At(ctx, "a")), along(t, f.plane.At(ctx, "d")); !near(gotA, at+a*took) || !near(gotD, 3.5+d*took) {
				t.Errorf("from %v with rolls %v: they ended at %v and %v, want %v and %v", at, rolls, gotA, gotD, at+a*took, 3.5+d*took)
			}
			if pa, pd := f.plane["a"], f.plane["d"]; !pa.Until.Equal(pd.Until) || !pa.Until.Before(then.Add(time.Second)) {
				t.Errorf("from %v with rolls %v: they stop after %v and %v, want at the same moment within the step", at, rolls, pa.Until.Sub(then), pd.Until.Sub(then))
			}
			// The loser has gone half as far as the distance changed.
			if lost, changed := math.Abs(min(math.Abs(a), math.Abs(d))*took), math.Abs(want-1.5); !near(lost, 0.5*changed) {
				t.Errorf("from %v with rolls %v: the loser is to go %v m, want half of the %v m the distance changes", at, rolls, lost, changed)
			}
		}
	}
}

// The more clearly one loses the footwork, the less ground they hold:
// they go 1-margin as far as the distance changes, and the winner that
// far more. So the loser's speed is that share of the winner's.
func TestTheLoserOfAStruggleGivesGroundSlowerTheMoreClearlyTheyLost(t *testing.T) {
	backing := DefaultCombatRules().BackingPace
	speeds := func(mine, theirs Footing, rolls ...float64) (a, d float64) {
		f := face(t, 1.5)
		f.move(0, mine, theirs, rolls...)
		return along(t, f.plane["a"].Velocity), along(t, f.plane["d"].Velocity)
	}
	closer, backer := pressedWanting(0.5), pressedWanting(2.5)
	for _, c := range []struct {
		rolls  []float64
		margin float64
	}{{[]float64{0.6, 0.4}, 0.2}, {[]float64{0.6, 0.2}, 0.5}, {[]float64{0.999, 0.001}, 0.998}} {
		share := (1 - c.margin) / (2 - c.margin)
		// The closer wins and comes down the axis. The loser backs off
		// before them, the same way.
		a, d := speeds(closer, backer, c.rolls...)
		if want := -share * 8; a != -8 || !near(d, want) {
			t.Errorf("won by %v: the closer goes at %v and the loser at %v, want -8 and %v", c.margin, a, d, want)
		}
		// The one who backs off wins. The loser comes after them.
		a, d = speeds(closer, backer, c.rolls[1], c.rolls[0])
		if want := -share * 8 * backing; !near(d, -8*backing) || !near(a, want) {
			t.Errorf("lost by %v: the one backing goes at %v and the loser at %v, want %v and %v", c.margin, d, a, -8*backing, want)
		}
	}
	if _, d := speeds(closer, backer, 0.999, 0.001); math.Abs(d) > 0.02 {
		t.Errorf("one who lost outright gives ground at %v m/s, want next to none", d)
	}
}

// A win by next to nothing moves both next to nothing, whichever of the
// two wins: there is no jump between even rolls and nearly even ones.
func TestAStruggleNearlyEvenMovesBothNearlyNothing(t *testing.T) {
	for name, rolls := range map[string][]float64{"the closer": {0.5005, 0.4995}, "the one backing": {0.4995, 0.5005}} {
		f := face(t, 1.5)
		f.move(0, pressedWanting(0.5), pressedWanting(2.5), rolls...)
		ctx := f.ctx(time.Minute)
		a, d := math.Abs(along(t, f.plane.At(ctx, "a"))-1.5), math.Abs(along(t, f.plane.At(ctx, "d")))
		if a == 0 || d == 0 || a > 0.003 || d > 0.003 {
			t.Errorf("%s won by a thousandth: they moved %v and %v m, want both a millimetre or two", name, a, d)
		}
	}
}

// The loser gives ground no faster than they can go: one whose speed
// roll is poor holds less ground than their share.
func TestTheLoserOfAStruggleGoesNoFasterThanTheyCan(t *testing.T) {
	backing := DefaultCombatRules().BackingPace
	speed := Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8}
	// speeds are those of a, who closes, and d, who backs, after
	// footwork with those rolls and an even speed roll for each.
	speeds := func(a, d float32, footwork ...float64) (float64, float64) {
		f := face(t, 1.5)
		f.config.SetSpeed(speed)
		f.a.Unsafe.Skills["running"] = Skill{Name: "running", Practical: a, Theoretical: a}
		f.d.Unsafe.Skills["running"] = Skill{Name: "running", Practical: d, Theoretical: d}
		f.move(0, pressedWanting(0.5), pressedWanting(2.5), append(footwork, 0.5, 0.5, 0.5, 0.5)...)
		for _, o := range []*Object{f.a, f.d} {
			if o.Unsafe.Skills["running"].LastUsedAt == 0 {
				t.Errorf("%v did not roll their speed in a struggle that moved them", o.Unsafe.ID)
			}
		}
		return math.Abs(along(t, f.plane["a"].Velocity)), math.Abs(along(t, f.plane["d"].Velocity))
	}
	// Won by 0.2, the loser's share of the winner's speed is 0.8/1.8.
	const share = 0.8 / 1.8
	// As quick as the winner, the loser goes at their share.
	if winner, loser := speeds(10, 10, 0.6, 0.4); !near(winner, 8) || !near(loser, 8*share) {
		t.Errorf("an equal loser goes at %v against the winner's %v, want %v and 8", loser, winner, 8*share)
	}
	// Far slower, they back at their own backing pace, which is less.
	config := testConfig()
	config.SetSpeed(speed)
	slow := fighter("x", 100, map[string]float32{"running": -40}).Speed(newTestContext(config, then), "a", Requirement{}, fixedRng(t, 0.5, 0.5))
	if _, loser := speeds(10, -40, 0.6, 0.4); !near(loser, slow*backing) || loser >= 8*share {
		t.Errorf("a slow loser backs at %v, want their own backing pace of %v", loser, slow*backing)
	}
	// One who comes after a winner is not backing: a slow loser who can
	// still go their share forwards goes it.
	if loser, winner := speeds(-40, 10, 0.4, 0.6); !near(winner, 8*backing) || !near(loser, 8*backing*share) || loser <= slow*backing || loser >= slow {
		t.Errorf("a slow loser follows at %v a winner backing at %v, want %v, which is between their backing pace of %v and their pace of %v", loser, winner, 8*backing*share, slow*backing, slow)
	}
}

// What the winner won is how far the distance changes if there is time
// for it. If the step is up first, it has not changed as far.
func TestAStruggleChangesTheDistanceNoFurtherThanTheStepAllows(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	f := face(t, 1.5)
	// Half of the 28.5 m more that the one backing wants, whose stride
	// is longer than that, at their backing pace of 5.6 m/s less the
	// third of it that the loser follows at: far more than a step
	// allows.
	long := pressedWanting(30)
	long.Stride = 100
	f.move(0, pressedWanting(0.5), long, 0.2, 0.6)
	gain := 8 * DefaultCombatRules().BackingPace * 2 / 3
	if got, want := f.distance(time.Minute), 1.5+gain*step.Seconds(); !near(got, want) || got >= 1.5+28.5/2 {
		t.Errorf("a struggle won for 14 m ended %v m apart, want the %v that the step allows", got, want)
	}
	if pa, pd := f.plane["a"], f.plane["d"]; !pa.Until.Equal(then.Add(step)) || !pd.Until.Equal(then.Add(step)) {
		t.Errorf("they move for %v and %v, want both for the step", pa.Until.Sub(then), pd.Until.Sub(then))
	}
}

func TestOneWhoDoesNotContestKeepsMovingAsTheyWere(t *testing.T) {
	// The other runs off at 2 m/s for half a second more. The mover's
	// own movement is worked out no further than that.
	f := face(t, 10)
	running := Place{Velocity: Point{X: -2}, Since: then, Until: then.Add(500 * ms)}
	f.plane["d"] = running
	if look := f.move(0, wanting(1), Footing{}); !look.Equal(running.Until) {
		t.Errorf("one who moves for a runner must be looked at again after %v, want when the runner stops", look.Sub(then))
	}
	if got := f.plane["d"]; got != running {
		t.Errorf("one who is not moved for was changed from %+v to %+v", running, got)
	}
	if got := f.distance(time.Minute); !near(got, 10-4+1) {
		t.Errorf("after the runner's half second they are %v m apart, want 7", got)
	}
	// One who runs on for long is looked at again after a step, and is
	// still left as they were.
	f = face(t, 10)
	running.Until = then.Add(time.Minute)
	f.plane["d"] = running
	if look := f.move(0, wanting(1), Footing{}); !look.Equal(then.Add(DefaultCombatRules().Step.Duration())) || f.plane["d"] != running {
		t.Errorf("one who moves for a long runner is looked at after %v and the runner is now %+v", look.Sub(then), f.plane["d"])
	}
	// Up to one who stands it is a walk, with nothing in the way.
	f = face(t, 10)
	if look := f.move(0, wanting(1), Footing{}); !look.Equal(then.Add(1125*ms)) || !near(f.distance(time.Minute), 1) || f.plane["d"].At != (Point{}) {
		t.Errorf("walking up to one who stands: looked at after %v, at %v m, the other at %v", look.Sub(then), f.distance(time.Minute), f.plane["d"].At)
	}
	// One who has what they want from one who stands does nothing.
	f = face(t, 10)
	if look := f.move(0, wanting(10), Footing{}); !look.IsZero() || along(t, f.plane["a"].Velocity) != 0 {
		t.Errorf("one who is content with one who stands moves at %v and is looked at again at %v", along(t, f.plane["a"].Velocity), look)
	}
}

func TestOneWhoIsContentKeepsUpWithOneWhoDoesNotContest(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	// The other comes at the mover, slowly and then faster than the
	// mover can back off.
	for speed, want := range map[float64]float64{2: 10, 7: 10 - 0.4*(7-backing)} {
		f := face(t, 10)
		f.plane["d"] = Place{Velocity: Point{X: speed}, Since: then, Until: then.Add(400 * ms)}
		if look := f.move(0, wanting(10), Footing{}); !look.Equal(then.Add(400 * ms)) {
			t.Errorf("one who keeps up must be looked at again after %v, want when the other stops", look.Sub(then))
		}
		if got := f.distance(time.Minute); !near(got, want) {
			t.Errorf("from one who comes at %v m/s the mover ended %v m away, want %v", speed, got, want)
		}
	}
}

func TestOneStepOnThePlaneChangesTheDistanceToEverybody(t *testing.T) {
	config := testConfig()
	plane := Plane{"a": {}, "b": {At: Point{X: 3}}, "c": {At: Point{X: 4}}, "side": {At: Point{-8, 5}}}
	a, b := fighter("a", 100, nil), fighter("b", 100, nil)
	away := Footing{Skills: testFootwork, Distance: 20, Flees: true}
	plane.Move(Act(newTestContext(config, then)), a, b, away, nil, fixedRng(t))

	// A second at 8 m/s.
	ctx := newTestContext(config, then.Add(time.Second))
	if got := plane.Distance(ctx, "a", "b"); !near(got, 11) {
		t.Fatalf("a ran to %v m from b, want 11", got)
	}
	if got := plane.Distance(ctx, "a", "c"); !near(got, 12) {
		t.Errorf("the run from b left a %v m from c, want 12", got)
	}
	if got := plane.Distance(ctx, "a", "side"); !near(got, 5) {
		t.Errorf("the run from b left a %v m from one 5 m to the side of where they got to, want 5", got)
	}
	if plane["b"].At != (Point{X: 3}) || plane["b"].Velocity != (Point{}) {
		t.Errorf("b did not contest and is now at %+v", plane["b"])
	}
}

func TestTwoWhoArrivedDoNotSetOutAgainForARoundingError(t *testing.T) {
	a, d := fighter("a", 100, nil), fighter("d", 100, nil)
	config := testConfig()
	// Places that are no round numbers: 0.1+0.2 is not 0.3 in floating
	// point, and neither is a place 1.2 m from one. Nor are a third of
	// 4 m and of 5 m.
	for _, at := range []float64{0.1 + 0.2, 1e3 / 3, -7.7} {
		plane := Plane{"a": {At: Point{X: at + 5}}, "d": {At: Point{X: at}}}
		now := then
		// walk takes a to that distance from d, who stands.
		walk := func(distance float64) *Action {
			if look := plane.Move(Act(newTestContext(config, now)), a, d, Footing{Distance: distance}, nil, fixedRng(t)); !look.IsZero() {
				now = look
			}
			return Act(newTestContext(config, now))
		}
		for _, want := range []float64{1.2, 4.0 / 3} {
			act := walk(want)
			same := pressedWanting(want)
			if look := plane.Move(act, a, d, same, &same, fixedRng(t)); !look.IsZero() || along(t, plane["a"].Velocity) != 0 || along(t, plane["d"].Velocity) != 0 {
				t.Errorf("from %v: two at the %v m both want move: %+v", at, want, plane)
			}
			// Nor does one of them alone.
			if look := plane.Move(act, d, a, same, nil, fixedRng(t)); !look.IsZero() || along(t, plane["d"].Velocity) != 0 {
				t.Errorf("from %v: one at the %v m they want from one who stands moves: %+v", at, want, plane)
			}
		}
		// One who is at the edge of a reach of 5/3 m is inside it,
		// though the plane may measure a hair more: footwork decides, and
		// with even rolls nobody moves. Outside it both would run.
		reach := 5.0 / 3
		act := walk(reach)
		in, out := wanting(1), wanting(20)
		for _, reaches := range [][2]float64{{reach, 0}, {0, reach}} {
			in.Reach, out.Reach = reaches[0], reaches[1]
			plane.Move(act, a, d, in, &out, fixedRng(t, 0.4, 0.4))
			if along(t, plane["a"].Velocity) != 0 || along(t, plane["d"].Velocity) != 0 {
				t.Errorf("from %v, reaches %v: one at the edge of a reach of 5/3 m was not pressed: %+v", at, reaches, plane)
			}
		}
	}
}

func TestLimitsAHairApartAreTheSameWhereverTheFightersStart(t *testing.T) {
	// Sums and products that are a rounding error off the number written.
	best, outer, part := 0.41, 0.5, 0.4
	// Two who want the same distance run to it from far off and are
	// content there: nothing is rolled, and nobody moves on.
	f := face(t, 3)
	look := f.move(0, wanting(1.2), wanting(part*3))
	if again := f.move(look.Sub(then), wanting(1.2), wanting(part*3)); !again.IsZero() || !near(f.distance(time.Minute), 1.2) {
		t.Errorf("two who want 1.2 m and 3 times 0.4 m are %v m apart and looked at again at %v", f.distance(time.Minute), again)
	}
	// One who wants to be at the edge of a reach is inside it there:
	// footwork decides, and with even rolls nobody gets further.
	f = face(t, 3)
	short, edge := wanting(best), wanting(0.91)
	edge.Reach = best + outer
	look = f.move(0, short, edge)
	f.move(look.Sub(then), short, edge, 0.4, 0.4)
	if got := f.distance(time.Minute); !near(got, 0.91) {
		t.Errorf("one closed past the edge of a reach without a struggle, to %v m", got)
	}
}

func TestNoReachIsNoReachHoweverNearTheOpponent(t *testing.T) {
	ctx, o := bodied(t)
	if footing := o.Retreating(ctx, hair/2, 0, 20); !footing.Turned(hair/2) || footing.Reach != 0 {
		t.Errorf("one half a hair from an unarmed opponent backs away from a reach: %+v", footing)
	}
	// Nor is it one when two move. No rolls are handed out: with a reach
	// this would be a struggle.
	f := face(t, hair/2)
	f.move(0, wanting(5), wanting(3))
	if got := f.distance(100 * ms); got < 0.5 {
		t.Errorf("one half a hair from an unarmed opponent got %v m away in 100 ms, want to back off freely", got)
	}
}

func TestAHairsBreadthIsNoDistance(t *testing.T) {
	ctx, defender := bodied(t)
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	blade := *testSword
	blade.Distance, blade.Outer = 1, 1.0/3
	reach := func(distance float64) bool {
		return !blade.Resolve(Act(ctx), attacker, defender, Defences{}, Blow{Took: 2 * time.Second}, distance, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)).OutOfReach
	}
	if furthest := blade.Range(ctx); !reach(furthest+hair/10) || reach(furthest+hair*10) {
		t.Errorf("a blow from a tenth of a hair beyond its range reached: %v, and from ten hairs beyond: %v", reach(furthest+hair/10), reach(furthest+hair*10))
	}
}

func TestOneWhoFleesIsPressedAHairOutsideAReach(t *testing.T) {
	ctx, o := bodied(t)
	reach := 5.0 / 3
	if footing := o.Retreating(ctx, reach+hair/10, reach, 20); footing.Turned(reach + hair/10) {
		t.Errorf("one a tenth of a hair outside a reach turned to run: %+v", footing)
	}
	if footing := o.Retreating(ctx, reach+hair*10, reach, 20); !footing.Turned(reach + hair*10) {
		t.Errorf("one ten hairs outside a reach did not turn to run: %+v", footing)
	}
}

func TestWhenIsTheNextTimeTwoAreThatFarApart(t *testing.T) {
	ctx := newTestContext(testConfig(), then)
	long := then.Add(time.Minute)
	for name, c := range map[string]struct {
		a, b  Place
		want  time.Duration
		never bool
	}{
		"two who close":              {a: Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: long}, b: Place{Velocity: Point{X: 3}, Since: then, Until: long}, want: time.Second},
		"one who closes":             {a: Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: long}, want: 2500 * ms},
		"the other comes from above": {a: Place{At: Point{X: -10}}, b: Place{Velocity: Point{X: -5}, Since: then, Until: long}, want: time.Second},
		"two who stand":              {a: Place{At: Point{X: 10}}, never: true},
		"two who move apart":         {a: Place{At: Point{X: 10}, Velocity: Point{X: 1}, Since: then, Until: long}, never: true},
		"one who stops short":        {a: Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: then.Add(time.Second)}, never: true},
		"one stops and the other comes on": {
			a: Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: then.Add(time.Second)},
			b: Place{Velocity: Point{X: 1}, Since: then, Until: long}, want: 3 * time.Second,
		},
		"two who are there and stay": {a: Place{At: Point{X: 5}, Velocity: Point{X: 1}, Since: then, Until: long}, b: Place{Velocity: Point{X: 1}, Since: then, Until: long}, never: true},
		"coming from nearer":         {a: Place{At: Point{X: 1}, Velocity: Point{X: 2}, Since: then, Until: long}, want: 2 * time.Second},
	} {
		at, found := Plane{"a": c.a, "b": c.b}.When(ctx, "a", "b", 5)
		if found == c.never || found && !at.Equal(then.Add(c.want)) {
			t.Errorf("%s: 5 m apart after %v, found %v; want after %v, never %v", name, at.Sub(then), found, c.want, c.never)
		}
	}
}

// A wanted distance of 0 is a place to get to like any other: two who
// both want to be at each other stop when they meet.
func TestTwoWhoBothWantNoDistanceMeetAndStop(t *testing.T) {
	f := face(t, 3)
	// They close at 16 m/s.
	look := f.move(0, wanting(0), wanting(0))
	if got, want := look.Sub(then), 187500*time.Microsecond; got != want {
		t.Fatalf("two who run at each other from 3 m must be looked at after %v, want when they meet after %v", got, want)
	}
	if got := f.distance(time.Minute); !near(got, 0) {
		t.Errorf("left alone they are %v m apart, want 0", got)
	}
	if look := f.move(look.Sub(then), wanting(0), wanting(0)); !look.IsZero() || f.distance(time.Minute) > hair {
		t.Errorf("two who have met set out again: looked at %v, %v m apart", look, f.distance(time.Minute))
	}
}

// The time of a crossing is rounded to a nanosecond, and up: at the time
// given the limit is reached, not nearly reached.
func TestACrossingIsReachedAtItsTime(t *testing.T) {
	look := then.Add(time.Minute)
	at := crossing(look, then, Point{X: 10}, Point{X: -3}, 5)
	if after := at.Sub(then); 10-3*after.Seconds() > 5 || after > 1666666667 {
		t.Errorf("a distance of 10 m closing at 3 m/s is said to be 5 m after %v, when it is %v m", after, 10-3*after.Seconds())
	}
}

// A crossing too far off to be told as a time is not before look, and
// so look it is.
func TestACrossingBeyondAllTimeIsNotInThePast(t *testing.T) {
	look := then.Add(time.Minute)
	for name, at := range map[string]time.Time{
		"a rate of next to nothing": crossing(look, then, Point{}, Point{X: 1e-11}, 1),
		"a limit far beyond":        crossing(look, then, Point{}, Point{X: 1}, 1e12),
	} {
		if !at.Equal(look) {
			t.Errorf("%s: the crossing is %v from now, want the look %v from now", name, at.Sub(then), look.Sub(then))
		}
	}
}

// Two a hair off a distance are at it already, and are not said to come
// to it in the next instant.
func TestWhenTakesAHairsBreadthForNoDistance(t *testing.T) {
	ctx := newTestContext(testConfig(), then)
	plane := Plane{"a": {At: Point{X: 5 + hair/2}, Velocity: Point{X: -2}, Since: then, Until: then.Add(time.Second)}, "b": {}}
	if at, found := plane.When(ctx, "a", "b", 5); found {
		t.Errorf("two half a hair off 5 m, closing for a second, are said to be 5 m apart after %v", at.Sub(then))
	}
}

// Winning the footwork by next to nothing wins less than a hair's
// breadth, which is no distance: nobody moves, and no speed is rolled.
func TestAStruggleWonByAHairMovesNobody(t *testing.T) {
	f := face(t, 1.5)
	f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.4, 0.4000001)
	if a, d := f.plane["a"], f.plane["d"]; a.Velocity != (Point{}) || d.Velocity != (Point{}) || f.distance(time.Minute) != 1.5 {
		t.Errorf("after a struggle won by a hair they move at %v and %v and end %v m apart, want nobody to move", a.Velocity, d.Velocity, f.distance(time.Minute))
	}
}

// Two at one place have no way from one to the other, and any will do:
// they part along the X axis, the one the movement is worked out for up
// it, wherever on the plane they are.
func TestTwoAtOnePlacePartAlongTheXAxis(t *testing.T) {
	for _, at := range []Point{{}, {3, -4}} {
		for name, mover := range map[string]string{"a moves": "a", "d moves": "d"} {
			f := face(t, 0)
			f.plane["a"], f.plane["d"] = Place{At: at}, Place{At: at}
			if mover == "a" {
				f.move(0, wanting(2), wanting(2))
			} else {
				theirs := wanting(2)
				f.plane.Move(Act(f.ctx(0)), f.d, f.a, wanting(2), &theirs, fixedRng(t))
			}
			ctx := f.ctx(time.Minute)
			a, d := f.plane.At(ctx, "a"), f.plane.At(ctx, "d")
			up := a.X > d.X
			if !near(f.distance(time.Minute), 2) || a.Y != at.Y || d.Y != at.Y || up != (mover == "a") {
				t.Errorf("from %+v, %s: the two ended at %+v and %+v, want 2 m apart along the X axis with the mover up it", at, name, a, d)
			}
		}
	}
}

// Footwork decides only while one of the two is in the other's reach.
// A winner who backs out of it has the movement worked out again when
// they have got as far as they won, and it is then a run. Not as they
// pass the edge: see TestFootworkIsNotRolledOverAndOverAtTheEdgeOfAReach.
func TestAStruggleEndsWhereTheWinnerGotToOutOfReach(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	backing := DefaultCombatRules().BackingPace
	// A margin of a half: the winner backs at their backing pace and
	// the loser follows at a third of that, to half the way to the wish.
	rate := 8 * backing * 2 / 3
	for name, c := range map[string]struct {
		wish, mine, theirs float64
		rolls              []float64
		out                bool
	}{
		"out of the one reach":            {5, 2, 0, []float64{0.6, 0.2}, true},
		"out of the other's reach":        {5, 0, 2, []float64{0.6, 0.2}, true},
		"out of the larger, theirs":       {9, 2, 4, []float64{0.6, 0.2}, true},
		"out of the larger, mine":         {9, 4, 2, []float64{0.6, 0.2}, true},
		"won to just past the edge":       {2.5 + 6*hair, 2, 2, []float64{0.6, 0.2}, true},
		"won to inside the reach":         {1.9, 2, 2, []float64{0.6, 0.2}, false},
		"won to the edge and no further":  {2.5, 2, 2, []float64{0.6, 0.2}, false},
		"won to a hair past the edge":     {2.5 + 2*hair, 2, 2, []float64{0.6, 0.2}, false},
		"won to inside the larger reach":  {5, 2, 4, []float64{0.6, 0.2}, false},
		"the closer wins":                 {5, 2, 2, []float64{0.2, 0.6}, false},
		"even rolls":                      {5, 2, 2, []float64{0.4, 0.4}, false},
		"a reach that reaches everywhere": {5, 2, inReach, []float64{0.6, 0.2}, false},
	} {
		f := face(t, 1.5)
		mine, theirs := wanting(c.wish), wanting(0.5)
		mine.Reach, theirs.Reach = c.mine, c.theirs
		// A stride that is not what limits the win here.
		mine.Stride = 100
		look := f.move(0, mine, theirs, c.rolls...)
		if !c.out {
			if !look.Equal(then.Add(step)) {
				t.Errorf("%s: looked at again after %v, want after the step", name, look.Sub(then))
			}
			continue
		}
		goal := 1.5 + (c.wish-1.5)/2
		want := time.Duration((goal - 1.5) / rate * float64(time.Second))
		after := look.Sub(then)
		if after < want || after > want+time.Microsecond {
			t.Errorf("%s: looked at again after %v, want when they are %v m apart, after %v", name, after, goal, want)
			continue
		}
		// They are where the winner won to, out of reach by more than
		// is taken for the edge, and both have stopped.
		if got := f.distance(after); Within(goal, got) != got || got <= max(c.mine, c.theirs)+hair {
			t.Errorf("%s: they are %v m apart then, want %v", name, got, goal)
		}
		if a, d := f.plane["a"].Until, f.plane["d"].Until; !a.Equal(look) || !d.Equal(look) {
			t.Errorf("%s: they move until %v and %v, want both until they are looked at again, %v", name, a.Sub(then), d.Sub(then), after)
		}
		// Nobody is pressed, so nothing is rolled: it is a run. The one
		// who backs goes on at their backing pace, and the other after
		// them at their own.
		f.move(after, mine, theirs)
		if a, d := along(t, f.plane["a"].Velocity), along(t, f.plane["d"].Velocity); a != 8*backing || d != 8 {
			t.Errorf("%s: out of reach they go at %v and %v, want a run at %v and 8", name, a, d, 8*backing)
		}
	}
}

// One with the better footwork who flees from a quicker pursuer wins
// their way out of reach and is caught again, over and over. Each time
// takes its time: were the two looked at as the runner passes the edge
// of the reach, the pursuer would be back at it in a millionth of a
// second, and footwork would be rolled many times in one instant.
func TestFootworkIsNotRolledOverAndOverAtTheEdgeOfAReach(t *testing.T) {
	config := kitContext().ServerConfig()
	config.SetSpeed(DefaultSpeed())
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	for name, level := range map[string]float32{"footwork": 20, "running": 10} {
		runner.Unsafe.Skills[name] = Skill{Name: name, Practical: level, Theoretical: level}
	}
	for name, level := range map[string]float32{"footwork": 10, "running": 20} {
		chaser.Unsafe.Skills[name] = Skill{Name: name, Practical: level, Theoretical: level}
	}
	const reach, fight = 1.5, 30 * time.Second
	step := DefaultCombatRules().Step.Duration()
	rng := rand.New(rand.NewPCG(1, 1))
	plane := Plane{"h": {At: Point{X: 1}}, "chaser": {}}
	struggles, soon := 0, 0
	var last time.Time
	for now := then; now.Before(then.Add(fight)); {
		ctx := newTestContext(config, now)
		distance := plane.Distance(ctx, "h", "chaser")
		away := runner.Retreating(ctx, distance, reach, 20)
		if distance <= reach {
			struggles++
			if now.Sub(last) < ms {
				soon++
			}
			last = now
		}
		after := chaser.Footing(ctx, 1)
		look := plane.Move(Act(ctx), runner, chaser, away, &after, rng)
		if look.IsZero() {
			look = now.Add(step)
		}
		if !look.After(now) {
			t.Fatalf("%v into the flight no time passes", now.Sub(then))
		}
		now = look
	}
	if struggles < 10 {
		t.Fatalf("the runner was in reach %v times in %v, want a flight in which they are caught again and again", struggles, fight)
	}
	if soon > 0 {
		t.Errorf("of %v times the two were looked at in reach, %v came within a millisecond of the last", struggles, soon)
	}
}

// One who flees backs off inside a reach, and turns to run when a won
// stride has taken them out of it: not when the step is over.
func TestOneWhoFleesTurnsToRunWhenAStrideHasTakenThemOutOfReach(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetSpeed(Speed{Pace: 8})
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	plane := Plane{"h": {At: Point{X: 1}}, "chaser": {}}
	const reach = 1.5
	away := runner.Retreating(ctx, 1, reach, 20)
	after := chaser.Footing(ctx, 1)
	look := plane.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t, 0.75, 0.25))
	if step := ctx.ServerConfig().GetCombatRules().Step.Duration(); !look.Before(ctx.Now().Add(step)) {
		t.Fatalf("one who won their way out of reach is looked at again after %v, want before the step of %v is over", look.Sub(ctx.Now()), step)
	}
	later := newTestContext(ctx.ServerConfig(), look)
	away = runner.Retreating(later, plane.Distance(later, "h", "chaser"), reach, 20)
	// A stride of 2 m won by a half is 1 m, from 1 m.
	if got := plane.Distance(later, "h", "chaser"); !near(got, 2) {
		t.Fatalf("the one fleeing is looked at again %v m from the pursuer, want where the won stride took them, 2 m", got)
	}
	if !away.Turned(plane.Distance(later, "h", "chaser")) {
		t.Fatalf("%v m from a weapon that reaches %v, the one fleeing has not turned to run", plane.Distance(later, "h", "chaser"), reach)
	}
	// Nothing is rolled: it is a race, at the full pace of one who has turned.
	after = chaser.Footing(later, 1)
	plane.Move(Act(later), runner, chaser, away, &after, fixedRng(t))
	if got := along(t, plane["h"].Velocity); got != 8 {
		t.Errorf("out of reach the one fleeing goes at %v m/s, want 8", got)
	}
}

// Footwork trains against the footwork it is up against: much against an
// equal, little against one far better. That holds for both of the two.
func TestFootworkTrainsAgainstTheOpponentsFootwork(t *testing.T) {
	grown := func(learner string, opponent float32) float32 {
		f := face(t, 2)
		who, other := f.a, f.d
		if learner == "d" {
			who, other = f.d, f.a
		}
		who.Unsafe.Learning = true
		other.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: opponent, Theoretical: opponent}
		f.move(0, pressedWanting(1), pressedWanting(2.5), 0.5, 0.5)
		return who.Unsafe.Skills["footwork"].Theoretical - 10
	}
	for _, learner := range []string{"a", "d"} {
		equal, better := grown(learner, 10), grown(learner, 40)
		if equal <= 0 {
			t.Fatalf("%v learned nothing from footwork against an equal", learner)
		}
		if better >= equal/2 {
			t.Errorf("%v learned %v from footwork against one 30 levels better, and %v against an equal: want far less", learner, better, equal)
		}
	}
}

// One without footwork skills walks and struggles with nobody: where two
// with footwork would struggle, nothing is rolled and each goes where
// they want at their speed.
func TestOneWithoutFootworkStrugglesAtLevelZero(t *testing.T) {
	// Alone nothing is rolled, and the other is not touched.
	f := face(t, 1)
	before := f.plane["d"]
	if look := f.plane.Move(Act(f.ctx(0)), f.a, f.d, Footing{Distance: 3, Reach: inReach}, nil, fixedRng(t)); look.IsZero() {
		t.Fatalf("one without footwork who wants to be further off does not move")
	}
	if got, want := along(t, f.plane["a"].Velocity), 8*DefaultCombatRules().BackingPace; !near(got, want) {
		t.Errorf("one without footwork backs away at %v m/s, want their speed, %v", got, want)
	}
	if got := f.plane["d"]; got.At != before.At || got.Velocity != (Point{}) {
		t.Errorf("the other was changed from %+v to %+v", before, got)
	}
	// As a pair the two struggle, on two rolls, like any other pair. On
	// equal dice the one with ten levels of footwork wins and closes.
	bare := Footing{Distance: 3, Reach: inReach}
	f = face(t, 1)
	f.pair(0, bare, pressedWanting(0.5), 0.5, 0.5)
	if got := f.d.Unsafe.Skills["footwork"]; got.LastUsedAt == 0 {
		t.Errorf("the footwork of one who struggles with one that has none was not used")
	}
	if got := f.distance(time.Minute); got >= 1 {
		t.Errorf("one without footwork was not closed in on by one with 10 levels, on equal dice: %v m apart, from 1", got)
	}
	// It goes as for one who has the skill at level 0.
	unlearnt := face(t, 1)
	unlearnt.a = fighter("a", 100, map[string]float32{"footwork": 0})
	unlearnt.pair(0, pressedWanting(3), pressedWanting(0.5), 0.5, 0.5)
	if got, want := f.distance(time.Minute), unlearnt.distance(time.Minute); !near(got, want) {
		t.Errorf("without footwork the two end %v m apart, and with footwork at level 0 %v", got, want)
	}
	// Two without any are even: the better roll wins.
	f = face(t, 1)
	f.pair(0, bare, Footing{Distance: 0.5, Reach: inReach}, 0.6, 0.2)
	if got := f.distance(time.Minute); got <= 1 {
		t.Errorf("of two without footwork the better roll did not win: %v m apart, from 1", got)
	}
}

func TestABodyMovesWhileAPartThatCarriesItWorks(t *testing.T) {
	// The built-in bodies as they are: the test config lets the object
	// body move.
	config := NewServerConfig()
	for name, body := range DefaultBodyConfigs() {
		config.SetBodyConfig(name, body)
	}
	ctx := newTestContext(config, then)
	gone := BodyPartState{Damage: 1000}
	for name, tc := range map[string]struct {
		parts  map[string]BodyPartState
		health float32
		want   bool
	}{
		"a healthy person":      {nil, 100, true},
		"both feet disabled":    {map[string]BodyPartState{"leftFoot": gone, "rightFoot": gone}, 100, false},
		"both feet severed":     {map[string]BodyPartState{"leftFoot": {Severed: true}, "rightFoot": {Severed: true}}, 100, false},
		"both legs disabled":    {map[string]BodyPartState{"leftLeg": gone, "rightLeg": gone}, 100, false},
		"both legs severed":     {map[string]BodyPartState{"leftLeg": {Severed: true}, "rightLeg": {Severed: true}}, 100, false},
		"one foot disabled":     {map[string]BodyPartState{"leftFoot": gone}, 100, true},
		"a foot and a leg gone": {map[string]BodyPartState{"leftFoot": {Severed: true}, "rightLeg": gone}, 100, false},
		"one leg severed":       {map[string]BodyPartState{"rightLeg": {Severed: true}}, 100, true},
		"unconscious":           {map[string]BodyPartState{"head": gone}, 100, false},
		"dead":                  {nil, 0, false},
	} {
		o := human()
		o.Unsafe.BodyParts, o.Unsafe.Health = tc.parts, tc.health
		if got := o.Mobile(ctx); got != tc.want {
			t.Errorf("%s: mobile is %v, want %v", name, got, tc.want)
		}
	}
	if fighter("crate", 10, nil).Mobile(ctx) {
		t.Errorf("the built-in object body, which no part carries, can move")
	}
	if (&Object{Unsafe: &ObjectDO{ID: "ghost"}}).Mobile(ctx) {
		t.Errorf("an object without a body can move")
	}
}

// rooted makes the fighters named have a body that no part carries.
func (f *facing) rooted(who ...*Object) {
	f.config.SetBodyConfig("rooted", BodyConfig{Parts: map[string]BodyPartConfig{"body": {HealthFraction: 1, HitWeight: 1}}})
	for _, o := range who {
		o.Unsafe.BodyConfigID = "rooted"
	}
}

func TestOneWhoCannotMoveStandsAndTheOtherMovesAsIfAlone(t *testing.T) {
	unused := func(f *facing) {
		t.Helper()
		for _, o := range []*Object{f.a, f.d} {
			if got := o.Unsafe.Skills["footwork"]; got.LastUsedAt != 0 {
				t.Errorf("the footwork of %s was used: %+v", o.Unsafe.ID, got)
			}
		}
	}
	// Alone: they stand, with no time to look again and nothing rolled.
	f := face(t, 1)
	f.rooted(f.a)
	before := f.plane["d"]
	if look := f.plane.Move(Act(f.ctx(0)), f.a, f.d, pressedWanting(3), nil, fixedRng(t)); !look.IsZero() {
		t.Errorf("one who cannot move is to be looked at again at %v", look)
	}
	if got := f.plane["a"]; got.Velocity != (Point{}) || got.At != (Point{X: 1}) {
		t.Errorf("one who cannot move is at %+v, want standing at 1", got)
	}
	if got := f.plane["d"]; got != before {
		t.Errorf("the other was changed from %+v to %+v", before, got)
	}
	unused(f)

	// In a pair, pressed and wanting different ways, the other goes
	// where they want at their speed. No footwork is rolled, and the
	// time is the other's: here when they have their half metre, at 8
	// m/s from one metre.
	arrives := then.Add(time.Second / 16)
	f = face(t, 1)
	f.rooted(f.a)
	look := f.pair(0, pressedWanting(3), pressedWanting(0.5))
	if got := f.plane["a"]; got.Velocity != (Point{}) || got.At != (Point{X: 1}) {
		t.Errorf("one who cannot move, in a pair, is at %+v, want standing at 1", got)
	}
	if got := along(t, f.plane["d"].Velocity); !near(got, 8) {
		t.Errorf("the other of one who cannot move closes at %v m/s, want their speed, 8", got)
	}
	if look.Sub(arrives).Abs() > time.Microsecond || !f.plane["d"].Until.Equal(look) {
		t.Errorf("the pair is to be looked at again at %v and the other moves until %v, want both when they arrive, %v", look, f.plane["d"].Until, arrives)
	}
	if got := f.distance(time.Minute); !near(got, 0.5) {
		t.Errorf("the other of one who cannot move ends %v m off, want their 0.5", got)
	}
	unused(f)

	// The same with the one who cannot move as the other of the two.
	f = face(t, 1)
	f.rooted(f.d)
	look = f.pair(0, pressedWanting(0.5), pressedWanting(3))
	if got := f.plane["d"]; got.Velocity != (Point{}) || got.At != (Point{}) {
		t.Errorf("the other, who cannot move, is at %+v, want standing at 0", got)
	}
	if got := along(t, f.plane["a"].Velocity); !near(got, -8) {
		t.Errorf("one whose opponent cannot move closes at %v m/s, want -8", got)
	}
	if look.Sub(arrives).Abs() > time.Microsecond {
		t.Errorf("the pair is to be looked at again at %v, want when the mover arrives, %v", look, arrives)
	}
	if got := f.distance(time.Minute); !near(got, 0.5) {
		t.Errorf("one whose opponent cannot move ends %v m off, want their 0.5", got)
	}
	unused(f)

	// Neither can move: both stand.
	f = face(t, 1)
	f.rooted(f.a, f.d)
	if look := f.pair(0, pressedWanting(3), pressedWanting(0.5)); !look.IsZero() {
		t.Errorf("two who cannot move are to be looked at again at %v", look)
	}
	if a, d := f.plane["a"], f.plane["d"]; a.Velocity != (Point{}) || d.Velocity != (Point{}) || f.distance(time.Minute) != 1 {
		t.Errorf("two who cannot move are at %+v and %+v", a, d)
	}
	unused(f)
}

func TestOneWhoCanNoLongerMoveIsStoppedWhereTheyAre(t *testing.T) {
	for name, paired := range map[string]bool{"alone": false, "in a pair": true} {
		f := face(t, 10)
		f.plane["a"] = Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: then.Add(time.Minute)}
		f.plane["d"] = Place{Velocity: Point{X: 1}, Since: then, Until: then.Add(time.Minute)}
		f.rooted(f.a, f.d)
		if paired {
			f.pair(time.Second, wanting(1), wanting(1))
		} else {
			f.plane.Move(Act(f.ctx(time.Second)), f.a, f.d, wanting(1), nil, fixedRng(t))
		}
		if got := along(t, f.plane.At(f.ctx(time.Minute), "a")); !near(got, 8) {
			t.Errorf("%s: one who was moving and can no longer is at %v a minute on, want where they were stopped, 8", name, got)
		}
		// One who is not moved by the call keeps moving as they were.
		if got, want := along(t, f.plane.At(f.ctx(time.Minute), "d")), map[bool]float64{true: 1, false: 60}[paired]; !near(got, want) {
			t.Errorf("%s: the other is at %v a minute on, want %v", name, got, want)
		}
	}
}

// One who is slowed on the way goes on slower from where they are, to
// where they were going, and is there as much later. Nothing is rolled
// for it and nobody else is touched. Said twice it is done once.
func TestOneWhoIsSlowedOnTheWayGoesOnByTheSpeedTheyHaveLeft(t *testing.T) {
	f := face(t, 10)
	f.config.SetEffect("mud", EffectConfig{Slows: 0.5})
	// They close at 8 m/s each, to be looked at after half a second.
	look := f.move(0, wanting(1), wanting(2))
	other := f.plane["d"]
	f.a.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: 1}}
	for range 2 {
		f.plane.Slow(f.ctx(250*ms), f.a)
		// A quarter of a second was left, and takes twice as long.
		if got, want := f.plane["a"], (Place{At: Point{X: 8}, Velocity: Point{X: -4}, Since: then.Add(250 * ms), Until: look.Add(250 * ms), Left: 0.5}); got != want {
			t.Fatalf("slowed to half after a quarter of a second, a goes %+v, want %+v", got, want)
		}
	}
	if got := f.plane["d"]; got != other {
		t.Errorf("the other goes %+v, want them left as they were: %+v", got, other)
	}
}

// A change of speed changes when a fighter gets where they were going,
// and not where that is: quicker, slower, or slowed and then let go.
func TestAChangeOfSpeedKeepsWhereAFighterWasGoing(t *testing.T) {
	mud := func(slows float64) map[string]Effect {
		return map[string]Effect{"mud": {ConfigID: "mud", Strength: float32(slows)}}
	}
	for name, c := range map[string]struct {
		before, first, then float64
		sooner              int
	}{
		"quicker":                   {0.5, 0, 0, -1},
		"far quicker":               {0.98, 0, 0, -1},
		"slower":                    {0, 0.5, 0.5, 1},
		"slowed and let go":         {0, 0.5, 0, 1},
		"slowed and slowed further": {0, 0.5, 0.9, 1},
	} {
		f := face(t, 10)
		f.config.SetEffect("mud", EffectConfig{Slows: 1})
		f.a.Unsafe.Effects = mud(c.before)
		// a closes at what the mud leaves of 8 m/s, to be looked at
		// when they have d at 1 m or the step is up.
		look := f.move(0, wanting(1), Footing{})
		to := along(t, f.plane.At(f.ctx(time.Hour), "a"))
		f.a.Unsafe.Effects = mud(c.first)
		f.plane.Slow(f.ctx(100*ms), f.a)
		f.a.Unsafe.Effects = mud(c.then)
		f.plane.Slow(f.ctx(200*ms), f.a)
		got := f.plane["a"]
		if want := -8 * (1 - c.then); !near(along(t, got.Velocity), want) || !near(got.Left, 1-c.then) {
			t.Errorf("%s: a goes %+v, want at %v with %v of their speed", name, got, want, 1-c.then)
		}
		if got.Until.Compare(look) != c.sooner {
			t.Errorf("%s: a goes on until %v, had until %v, want them there %v (-1 sooner, 1 later)", name, got.Until.Sub(then), look.Sub(then), c.sooner)
		}
		if at := along(t, f.plane.At(f.ctx(time.Hour), "a")); !near(at, to) {
			t.Errorf("%s: a ends at %v, want where they were going: %v", name, at, to)
		}
	}
}

// One who cannot move for now is stopped on their way, and goes on to
// where they were going when they can again, as much later as they were
// stopped for.
func TestOneWhoIsStoppedOnTheWayGoesOnWhenTheyCan(t *testing.T) {
	f := face(t, 10)
	f.config.SetEffect("held", EffectConfig{Slows: 1})
	look := f.move(0, wanting(1), wanting(2))
	to := along(t, f.plane.At(f.ctx(time.Hour), "a"))
	f.a.Unsafe.Effects = map[string]Effect{"held": {ConfigID: "held", Strength: 1}}
	f.plane.Slow(f.ctx(250*ms), f.a)
	for _, after := range []time.Duration{250 * ms, 400 * ms, time.Hour} {
		if got := along(t, f.plane.At(f.ctx(after), "a")); !near(got, 8) || f.plane.Going(f.ctx(after), "a") != (Point{}) {
			t.Errorf("held fast a quarter of a second in, a is at %v and goes %+v after %v, want them standing at 8", got, f.plane.Going(f.ctx(after), "a"), after)
		}
	}
	// Still held, nothing changes; and one who is stopped is not taken
	// for one who stands, and left where they are.
	f.plane.Slow(f.ctx(300*ms), f.a)
	f.a.Unsafe.Effects = nil
	f.plane.Slow(f.ctx(400*ms), f.a)
	if got := f.plane["a"]; got.Stopped || !near(along(t, got.Velocity), -8) || !got.Until.Equal(look.Add(150*ms)) {
		t.Errorf("let go after 150 ms, a goes %+v, want at -8 until %v", got, look.Add(150*ms).Sub(then))
	}
	if at := along(t, f.plane.At(f.ctx(time.Hour), "a")); !near(at, to) {
		t.Errorf("let go again, a ends at %v, want where they were going: %v", at, to)
	}
}

// One who moves for somebody who is stopped on their way finds them
// standing, and does not go with them the way they went.
func TestOneWhoMovesForSomebodyStoppedFindsThemStanding(t *testing.T) {
	f := face(t, 10)
	f.config.SetEffect("held", EffectConfig{Slows: 1})
	// d goes across the way between the two, and is held fast.
	f.plane["d"] = Place{Velocity: Point{Y: 3}, Since: then, Until: then.Add(time.Minute), Left: 1}
	f.d.Unsafe.Effects = map[string]Effect{"held": {ConfigID: "held", Strength: 1}}
	f.plane.Slow(f.ctx(0), f.d)
	f.move(0, wanting(10), Footing{})
	if got := f.plane.Going(f.ctx(10*ms), "a"); got != (Point{}) {
		t.Errorf("at the distance they want from one who is stopped, a goes %+v, want them standing too", got)
	}
	if got := f.plane["d"]; !got.Stopped || got.Velocity != (Point{Y: 3}) {
		t.Errorf("the one stopped is now %+v, want them left stopped on their way", got)
	}
}

// One who was stopped on their way and is set moving anew goes as the
// new movement has them, alone or as one of a pair: nothing is left of
// having been stopped.
func TestOneSetMovingAnewIsStoppedNoLonger(t *testing.T) {
	for _, paired := range []bool{false, true} {
		f := face(t, 10)
		f.config.SetEffect("held", EffectConfig{Slows: 1})
		f.pair(0, wanting(1), wanting(1))
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Effects = map[string]Effect{"held": {ConfigID: "held", Strength: 1}}
			f.plane.Slow(f.ctx(100*ms), o)
			o.Unsafe.Effects = nil
		}
		if paired {
			f.pair(200*ms, wanting(1), wanting(1))
		} else {
			f.move(200*ms, wanting(1), Footing{})
			f.plane.Move(Act(f.ctx(200*ms)), f.d, f.a, wanting(1), nil, fixedRng(t))
		}
		for _, id := range []string{"a", "d"} {
			if got := f.plane[id]; got.Stopped || f.plane.Going(f.ctx(210*ms), id) == (Point{}) {
				t.Errorf("paired %v: set moving anew, %s goes %+v, want on their way and stopped no longer", paired, id, got)
			}
		}
	}
}

// One with so little of their speed left that no time holds how long
// their way would take is stopped, and goes on to where they were
// going when they are let go.
func TestOneWithNextToNoSpeedIsStopped(t *testing.T) {
	f := face(t, 10)
	f.config.SetEffect("mud", EffectConfig{Slows: 1})
	f.config.SetEffect("net", EffectConfig{Slows: 1})
	f.move(0, wanting(1), wanting(2))
	to := f.plane.At(f.ctx(time.Hour), "a")
	all := math.Nextafter32(1, 0)
	f.a.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: all}, "net": {ConfigID: "net", Strength: all}}
	f.plane.Slow(f.ctx(100*ms), f.a)
	if got := f.plane["a"]; !f.a.Mobile(f.ctx(100*ms)) || !got.Stopped || got.Until.Before(then) {
		t.Fatalf("with next to none of their speed, a can move: %v, and goes %+v; want them able to and stopped", f.a.Mobile(f.ctx(100*ms)), got)
	}
	f.a.Unsafe.Effects = nil
	f.plane.Slow(f.ctx(200*ms), f.a)
	if got := f.plane.At(f.ctx(time.Hour), "a"); !near(got.X, to.X) || !near(got.Y, to.Y) {
		t.Errorf("let go, a ends at %+v, want where they were going: %+v", got, to)
	}
}

// One whose velocity was set by hand with no share of their speed is
// never slowed by degrees: there is nothing to tell by how much. They
// are stopped all the same.
func TestOneMovingWithNoShareOfTheirSpeedIsOnlyStopped(t *testing.T) {
	f := face(t, 10)
	f.config.SetEffect("mud", EffectConfig{Slows: 1})
	set := Place{At: Point{X: 10}, Velocity: Point{X: -2}, Since: then, Until: then.Add(time.Minute)}
	f.plane["a"] = set
	f.a.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: 0.5}}
	f.plane.Slow(f.ctx(0), f.a)
	if got := f.plane["a"]; got != set {
		t.Errorf("slowed to half, one set moving by hand goes %+v, want as they were set: %+v", got, set)
	}
	f.a.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: 1}}
	f.plane.Slow(f.ctx(0), f.a)
	if got := f.plane.Going(f.ctx(time.Second), "a"); got != (Point{}) {
		t.Errorf("held fast, one set moving by hand goes %+v, want them stopped", got)
	}
}

// Whichever of two it is, and whether footwork decided their movement
// or not, they are slowed by what has changed since it was set. What
// footwork decided is marked as such until it is looked at again, and
// what it did not is not.
func TestEitherOfTwoIsSlowedInAndOutOfAStruggle(t *testing.T) {
	for _, c := range []struct {
		name         string
		apart        float64
		mine, theirs Footing
		rolls        []float64
		contested    bool
	}{
		{"free", 10, wanting(1), wanting(2), nil, false},
		{"struggle", 1.5, pressedWanting(0.5), pressedWanting(2.5), []float64{0.6, 0.2}, true},
	} {
		for _, who := range []string{"a", "d"} {
			f := face(t, c.apart)
			f.config.SetEffect("mud", EffectConfig{Slows: 0.5})
			o := map[string]*Object{"a": f.a, "d": f.d}[who]
			o.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: 1}}
			look := f.move(0, c.mine, c.theirs, c.rolls...)
			before := f.plane[who]
			for _, id := range []string{"a", "d"} {
				if got := f.plane.Contested(f.ctx(10*ms), id); got != c.contested {
					t.Errorf("%s: footwork decided how %s moves: %v, want %v", c.name, id, got, c.contested)
				}
				if f.plane.Contested(f.ctx(look.Sub(then)), id) {
					t.Errorf("%s: footwork still decides how %s moves when it is time to look again", c.name, id)
				}
			}
			if before.Velocity == (Point{}) {
				t.Fatalf("%s: %s stands: the test shows nothing", c.name, who)
			}
			o.Unsafe.Effects = nil
			f.plane.Slow(f.ctx(10*ms), o)
			if got, want := along(t, f.plane[who].Velocity), 2*along(t, before.Velocity); !near(got, want) {
				t.Errorf("%s: out of the mud %s goes at %v, want twice the %v they went in it", c.name, who, got, along(t, before.Velocity))
			}
		}
	}
}

// One who is knocked out on the way stops where they are, with all of
// their speed left.
func TestOneWhoPassesOutOnTheWayStops(t *testing.T) {
	f := face(t, 10)
	f.move(0, wanting(1), wanting(2))
	f.a.Unsafe.Health = 0
	f.plane.Slow(f.ctx(250*ms), f.a)
	if got := along(t, f.plane.At(f.ctx(time.Minute), "a")); !near(got, 8) {
		t.Errorf("one who dropped a quarter of a second in is at %v a minute on, want where they fell, 8", got)
	}
}

// Working a fighter's movement out anew ends what footwork had decided
// for them.
func TestWorkingMovementOutAnewEndsWhatFootworkDecided(t *testing.T) {
	f := face(t, 1.5)
	f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.6, 0.2)
	f.move(10*ms, wanting(0.5), Footing{})
	if f.plane.Contested(f.ctx(10*ms), "a") || !f.plane.Contested(f.ctx(10*ms), "d") {
		t.Errorf("after a's movement alone was worked out anew, footwork decides for a: %v and for d: %v; want only for d", f.plane.Contested(f.ctx(10*ms), "a"), f.plane.Contested(f.ctx(10*ms), "d"))
	}
}

// Working the movement of a pair out anew ends what footwork had
// decided for both of them, and so does standing.
func TestWorkingAPairOutAnewEndsWhatFootworkDecidedForBoth(t *testing.T) {
	f := face(t, 1.5)
	f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.6, 0.2)
	f.pair(10*ms, wanting(1.5), wanting(1.5))
	for _, id := range []string{"a", "d"} {
		if f.plane.Contested(f.ctx(10*ms), id) {
			t.Errorf("after the two were worked out anew with nothing in their way, footwork still decides for %s", id)
		}
	}
	f.move(20*ms, pressedWanting(0.5), pressedWanting(2.5), 0.6, 0.2)
	f.plane.Stand(f.ctx(30*ms), "a")
	if f.plane.Contested(f.ctx(30*ms), "a") || !f.plane.Contested(f.ctx(30*ms), "d") {
		t.Errorf("after a was stood, footwork decides for a: %v and for d: %v; want only for d", f.plane.Contested(f.ctx(30*ms), "a"), f.plane.Contested(f.ctx(30*ms), "d"))
	}
}

// One who can no longer move is stopped where they are by the same
// call, and it sets nobody moving and puts nobody on the plane.
func TestOneWhoCanNoLongerMoveIsStoppedWithNothingRolled(t *testing.T) {
	f := face(t, 10)
	look := f.move(0, wanting(1), wanting(2))
	f.rooted(f.a)
	f.plane.Slow(f.ctx(250*ms), f.a)
	if got := along(t, f.plane.At(f.ctx(time.Minute), "a")); !near(got, 8) {
		t.Errorf("one who can no longer move is at %v a minute on, want where they were stopped, 8", got)
	}
	// One who stands is left alone, also when they can move again: that
	// is for Move.
	f.plane.Stand(f.ctx(300*ms), "a")
	stood := f.plane["a"]
	f.a.Unsafe.BodyConfigID = f.d.Unsafe.BodyConfigID
	f.plane.Slow(f.ctx(300*ms), f.a)
	if got := f.plane["a"]; got != stood {
		t.Errorf("one who stood is at %+v after the call, want them left at %+v", got, stood)
	}
	f.plane.Slow(f.ctx(300*ms), fighter("x", 100, nil))
	if _, on := f.plane["x"]; on || len(f.plane) != 2 {
		t.Errorf("one who is not in the fight was put on the plane: %+v", f.plane)
	}
	if got := f.plane["d"].Until; !got.Equal(look) {
		t.Errorf("the other is looked at again at %v, want as before at %v", got, look)
	}
}
