package structs

import (
	"math"
	"testing"
	"time"
)

// However far the winner of a struggle wants to go, they win a share of
// their stride at most.
func TestAStruggleWinsNoMoreThanAShareOfAStride(t *testing.T) {
	for name, c := range map[string]struct {
		from, wish, stride float64
		rolls              []float64
		want               float64
	}{
		"a wish far off, half won":          {1.5, 30, 0, []float64{0.6, 0.2}, 2.5},
		"a wish far off, all won":           {1.5, 30, 0, []float64{0.9, 0}, 3.5},
		"a wish nearer than a stride":       {1.5, 2.5, 0, []float64{0.6, 0.2}, 2},
		"a longer stride":                   {1.5, 30, 5, []float64{0.6, 0.2}, 4},
		"a shorter stride":                  {1.5, 30, 0.5, []float64{0.6, 0.2}, 1.75},
		"a stride longer than the wish":     {1.5, 2.5, 5, []float64{0.6, 0.2}, 2},
		"closing, slowed by the weapon":     {10, 0.5, 0, []float64{0.6, 0.2}, 10 - 2*0.5*DefaultCombatRules().ClosingPace},
		"closing a wish nearer than that":   {1.5, 0.5, 0, []float64{0.6, 0.2}, 1.5 - 0.5*DefaultCombatRules().ClosingPace},
		"the stride of the loser is no use": {1.5, 0.5, 0, []float64{0.2, 0.6}, 2.5},
	} {
		f := face(t, c.from)
		mine, theirs := pressedWanting(c.wish), pressedWanting(30)
		if c.wish > c.from {
			theirs = pressedWanting(0.5)
		}
		mine.Stride = c.stride
		if name == "the stride of the loser is no use" {
			mine.Stride = 0.1
		}
		f.move(0, mine, theirs, c.rolls...)
		if got := f.distance(time.Minute); !near(got, c.want) {
			t.Errorf("%s: the struggle ended %v m apart, want %v", name, got, c.want)
		}
	}
}

// The stride and the footwork skills are the body's, for one who flees
// as for anybody.
func TestFootingsHaveTheStrideAndTheFootworkOfTheBody(t *testing.T) {
	ctx := kitContext()
	config := ctx.ServerConfig()
	reshape := func(change func(*BodyConfig)) {
		body, _ := config.GetBodyConfig("humanoid")
		change(&body)
		config.SetBodyConfig("humanoid", body)
	}
	strides := func() (float64, float64) {
		return human().Footing(ctx, 1).Stride, human().Retreating(ctx, 1, 1.5, 20).Stride
	}
	// The built-in person names none, and so has DefaultStride.
	if stood, fled := strides(); stood != 0 || fled != 0 {
		t.Errorf("a person's footing names a stride of %v, and %v when they flee, want none", stood, fled)
	}
	reshape(func(body *BodyConfig) { body.Stride = 5 })
	if stood, fled := strides(); stood != 5 || fled != 5 {
		t.Errorf("a body with a stride of 5 has %v, and %v when it flees", stood, fled)
	}
	reshape(func(body *BodyConfig) { body.Footwork = map[string]bool{"climbing": true} })
	if got := human().Retreating(ctx, 1, 1.5, 20).Skills; len(got) != 1 || !got["climbing"] {
		t.Errorf("one who flees rolls %v, want the footwork skills of their body", got)
	}
	bodiless := &Object{Unsafe: &ObjectDO{ID: "ghost"}}
	if got := bodiless.Footing(ctx, 1).Stride; got != 0 {
		t.Errorf("with no body the stride is %v, want none named", got)
	}
}

// A body that names no stride has a person's.
func TestABodyThatNamesNoStrideHasAPersons(t *testing.T) {
	ends := func(stride float64) float64 {
		ctx := kitContext()
		config := ctx.ServerConfig()
		config.SetSpeed(Speed{Pace: 8})
		body, _ := config.GetBodyConfig("humanoid")
		body.Stride = stride
		config.SetBodyConfig("humanoid", body)
		runner, chaser := human(), human()
		chaser.Unsafe.ID = "chaser"
		plane := Plane{"h": {At: Point{X: 1}}, "chaser": {}}
		after := chaser.Footing(ctx, 1)
		plane.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 1, inReach, 20), &after, fixedRng(t, 0.75, 0.25))
		return plane.Distance(newTestContext(config, ctx.Now().Add(time.Minute)), "h", "chaser")
	}
	if DefaultStride != 2 {
		t.Fatalf("the stride of a body that names none is %v m, want 2", DefaultStride)
	}
	if named, unnamed := ends(2), ends(0); !near(unnamed, 2) || unnamed != named {
		t.Errorf("half a stride won from 1 m ends at %v m for a body that names none, want 2 as the %v of one that names 2", unnamed, named)
	}
	if got := ends(4); !near(got, 3) {
		t.Errorf("half a stride of 4 m won from 1 m ends at %v m, want 3", got)
	}
}

// fleeing is the footing of one who flees, a at 1.5 m in face, from a
// weapon that reaches 2 m, with a way to go that far round.
func fleeing(turn float64) Footing {
	return Footing{Skills: testFootwork, Distance: 30, Reach: 2, Flees: true, Turn: turn}
}

// One who flees has one way to go. What they win in a struggle is how
// far they go, and they go it that way: as fast and as long as straight
// away, so the further round the way is the less of it they gain on the
// other, who follows what they make straight away and goes beside them.
func TestOneWhoFleesGoesWhatTheyWonTheirWay(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	straight := face(t, 1.5)
	straight.pair(0, fleeing(0), wanting(0.5), 0.6, 0.2)
	took := straight.plane["a"].Until.Sub(then)
	if !near(backing*took.Seconds(), 1.5) || !near(straight.distance(took), 2.5) {
		t.Fatalf("straight away, half a stride won moves the runner %v m to %v m apart, want 1.5 and 2.5", backing*took.Seconds(), straight.distance(took))
	}
	for _, turn := range []float64{math.Pi / 3, -math.Pi / 3, math.Pi / 6, math.Pi / 4, math.Pi / 2} {
		f := face(t, 1.5)
		look := f.pair(0, fleeing(turn), wanting(0.5), 0.6, 0.2)
		sin, cos := math.Sincos(turn)
		if got := f.plane["a"].Velocity; !near(got.X, backing*cos) || !near(got.Y, backing*sin) {
			t.Errorf("turn %v: one who won goes at %+v, want their backing pace of %v that far round from straight away", turn, got, backing)
		}
		// Won by a half, the pursuer follows at a third of what the
		// runner makes straight away, and goes beside them.
		if got := f.plane["d"].Velocity; !near(got.X, backing*cos/3) || !near(got.Y, backing*sin) {
			t.Errorf("turn %v: the pursuer goes at %+v, want %v after them and %v beside them", turn, got, backing*cos/3, backing*sin)
		}
		// The way is as long as straight away, whatever the turn.
		if got := f.plane["a"].Until.Sub(then); got != took || !f.plane["d"].Until.Equal(f.plane["a"].Until) {
			t.Errorf("turn %v: they move for %v, want the %v it takes straight away", turn, got, took)
		}
		// The metre gained straight away is less the further round.
		if got := f.distance(took); !near(got, 1.5+cos) {
			t.Errorf("turn %v: they end %v m apart, want %v: the metre won, by how much of the way leads away", turn, got, 1.5+cos)
		}
		// Out of the reach of 2 m they are looked at when they get
		// there, and otherwise when the step is up: no sooner.
		want := then.Add(DefaultCombatRules().Step.Duration())
		if 1.5+cos > 2 {
			want = then.Add(took)
		}
		if !look.Equal(want) {
			t.Errorf("turn %v: ending %v m apart they are looked at after %v, want %v", turn, 1.5+cos, look.Sub(then), want.Sub(then))
		}
	}
}

// How far one goes their way is what they won: a narrow win is a short
// move however far round the way is.
func TestANarrowWinIsAShortMoveWhateverTheWay(t *testing.T) {
	backing := 8 * DefaultCombatRules().BackingPace
	for name, c := range map[string]struct {
		mine, theirs float64
		want         float64
	}{
		// Won by 1/81 of a stride of 2 m.
		"by a hair": {0.41, 0.40, 2.0 / 81},
		// Won by 89/91: the pursuer hardly follows.
		"outright": {0.9, 0.01, 2 * 89.0 / 91},
	} {
		for _, turn := range []float64{0, math.Pi / 4, math.Pi / 2} {
			f := face(t, 1.5)
			f.pair(0, fleeing(turn), wanting(0.5), c.mine, c.theirs)
			margin := (c.mine - c.theirs) / (c.mine + c.theirs)
			// The runner goes the distance won and what the pursuer
			// follows by, as they would straight away.
			path := c.want * (2 - margin)
			if got := backing * f.plane["a"].Until.Sub(then).Seconds(); !near(got, path) {
				t.Errorf("%s, turn %v: the runner goes %v m, want %v", name, turn, got, path)
			}
			if got, want := f.distance(time.Minute), 1.5+c.want*math.Cos(turn); !near(got, want) {
				t.Errorf("%s, turn %v: they end %v m apart, want %v", name, turn, got, want)
			}
		}
	}
}

// One who loses gives ground straight back, and the pursuer who won
// spends their pace on closing. One who gets no further away does not go
// round: footwork holds them.
func TestOneWhoFleesGoesTheirWayOnlyWhenTheyGetAway(t *testing.T) {
	const turn = math.Pi / 3
	// The pursuer wins by a half and comes at 8 m/s. The runner gives
	// ground at a third of that.
	f := face(t, 1.5)
	f.pair(0, fleeing(turn), wanting(0.5), 0.2, 0.6)
	if got := along(t, f.plane["a"].Velocity); !near(got, 8.0/3) {
		t.Errorf("one who lost goes at %v m/s, want 8/3 straight back", got)
	}
	if got := along(t, f.plane["d"].Velocity); !near(got, 8) {
		t.Errorf("the pursuer who won goes at %v m/s, want straight at them at 8", got)
	}
	// Even rolls move nobody, whatever way the runner wants.
	f = face(t, 1.5)
	f.pair(0, fleeing(turn), wanting(0.5), 0.4, 0.4)
	if a, d := f.plane["a"].Velocity, f.plane["d"].Velocity; a != (Point{}) || d != (Point{}) {
		t.Errorf("after even rolls they go at %+v and %+v, want both to stand", a, d)
	}
	// Their way is for getting away: coming nearer they go straight.
	f = face(t, 1.5)
	nearer := fleeing(turn)
	nearer.Distance = 0.5
	f.pair(0, nearer, pressedWanting(30), 0.6, 0.2)
	if got := along(t, f.plane["a"].Velocity); got >= 0 {
		t.Errorf("one who won their way nearer goes at %v m/s, want towards the other", got)
	}
	// One who does not flee goes straight, whatever turn they want.
	f = face(t, 1.5)
	mine := pressedWanting(30)
	mine.Turn = turn
	f.pair(0, mine, pressedWanting(0.5), 0.6, 0.2)
	along(t, f.plane["a"].Velocity)
}

// One who flees goes their way whenever they get further off, also with
// no footwork to it: in reach of one who does not move for them, and of
// one who wants more room too.
func TestOneWhoFleesGoesTheirWayInReachWithNoStruggle(t *testing.T) {
	const turn = math.Pi / 3
	sin, cos := math.Sincos(turn)
	backing := 8 * DefaultCombatRules().BackingPace
	for name, c := range map[string]struct {
		distance, speed float64
	}{
		"in reach":     {1.5, backing},
		"out of reach": {2.5, 8},
	} {
		f := face(t, c.distance)
		f.move(0, fleeing(turn), Footing{})
		if got := f.plane["a"].Velocity; !near(got.X, c.speed*cos) || !near(got.Y, c.speed*sin) {
			t.Errorf("%s of one who does not move for them, the runner goes at %+v, want %v m/s their way", name, got, c.speed)
		}
		f = face(t, c.distance)
		f.pair(0, fleeing(turn), wanting(3), 0.6, 0.2)
		if got := f.plane["a"].Velocity; !near(got.X, c.speed*cos) || !near(got.Y, c.speed*sin) {
			t.Errorf("%s of one who wants more room too, the runner goes at %+v, want %v m/s their way", name, got, c.speed)
		}
	}
}

// A small margin is no small wish: in reach one who flees wants a stride
// of room beyond it, so that a win gets them a share of a whole stride
// and out of the reach as soon as with any margin.
func TestOneWhoFleesGetsOutOfReachAsSoonWithNoMargin(t *testing.T) {
	const reach = 1.7
	wins := func(margin float64) int {
		ctx, runner, chaser, plane := flight(t)
		plane["h"] = Place{At: Point{X: 1.2}}
		for n := 0; n < 20; n++ {
			distance := plane.Distance(ctx, "h", "chaser")
			away := runner.Retreating(ctx, distance, reach, margin)
			if !away.pressed(distance) {
				return n
			}
			after := chaser.Footing(ctx, 1)
			after.Reach = inReach
			look := plane.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t, 0.6, 0.2))
			ctx = newTestContext(ctx.ServerConfig(), look)
		}
		return 20
	}
	want := wins(20)
	if want != 1 {
		t.Fatalf("with a margin of 20 m it takes %v wins by a half to get out of a reach of %v m from 1.2 m, want 1", want, reach)
	}
	for _, margin := range []float64{0, 0.5, 1} {
		if got := wins(margin); got != want {
			t.Errorf("with a margin of %v m it takes %v wins to get out of reach, want %v as with 20 m", margin, got, want)
		}
	}
}

// The pursuer goes beside one who goes round only as fast as they can:
// a slow one is left behind sideways, and the runner gains more on them
// than the way leads away.
func TestASlowPursuerDoesNotKeepBesideOneWhoGoesRound(t *testing.T) {
	speed := Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8}
	backing := 8 * DefaultCombatRules().BackingPace
	config := testConfig()
	config.SetSpeed(speed)
	slow := fighter("x", 100, map[string]float32{"running": -40}).Speed(newTestContext(config, then), "a", Requirement{}, fixedRng(t, 0.5, 0.5))
	if slow <= 0 || slow >= backing/2 {
		t.Fatalf("the slow pursuer goes at %v, want well under the runner's %v", slow, backing)
	}
	f := face(t, 1.5)
	f.config.SetSpeed(speed)
	f.a.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 10, Theoretical: 10}
	f.d.Unsafe.Skills["running"] = Skill{Name: "running", Practical: -40, Theoretical: -40}
	f.pair(0, fleeing(math.Pi/2), wanting(0.5), 0.6, 0.2, 0.5, 0.5, 0.5, 0.5)
	if got := f.plane["a"].Velocity; !near(got.X, 0) || !near(got.Y, backing) {
		t.Fatalf("the runner goes at %+v, want %v a quarter turn round", got, backing)
	}
	if got := f.plane["d"].Velocity; !near(got.X, 0) || !near(got.Y, slow) {
		t.Errorf("the slow pursuer goes at %+v, want their own pace of %v beside the runner", got, slow)
	}
	took := f.plane["a"].Until.Sub(then)
	if got := f.distance(took); got <= 1.5+hair {
		t.Errorf("the runner ends %v m from a pursuer who cannot keep beside them, want further than the 1.5 m they began at", got)
	}
}
