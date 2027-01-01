package structs

import (
	"math"
	"slices"
	"testing"
	"time"
)

// These tests look at what a Fight works out on the way to what shows
// from outside: the footing it asks the plane for, the turn each takes,
// which way a fighter faces as a blow lands, and when it wants to be
// looked at for a distance. The rules they protect show from outside
// only as odds.

// melee is a fight of brawlers that is not yet settled. Each aims their
// right fist at the one aims names for them, or at nobody, and stands
// where at says. They join in the order of ids, and are too healthy to
// go down from a few blows.
func melee(t *testing.T, ids []string, aims map[string]string, at map[string]Point) (ctx *testContext, fight *Fight, cast map[string]*Fighter) {
	t.Helper()
	ctx = kitContext().(*testContext)
	fight, cast = NewFight(ctx), map[string]*Fighter{}
	for _, id := range ids {
		x := brawler(id)
		x.Object.Unsafe.Health, x.Object.Unsafe.MaxHealth = 1e6, 1e6
		x.Aims = map[string]string{}
		if target, found := aims[id]; found {
			x.Aims["rightHand"] = target
		}
		cast[id] = x
		fight.Join(id)
		fight.Put(id, at[id])
	}
	return ctx, fight, cast
}

// fist is the attack a brawler makes with their right hand.
func fist(t *testing.T, ctx Context) *Attack {
	t.Helper()
	attacks, _ := brawler("x").Object.Kit(ctx, nil, nil, nil, nil)
	attack, found := attacks["rightHand"]
	if !found || attack.Distance <= 0 || attack.Reach(ctx) <= 0 {
		t.Fatalf("the right fist of a brawler is %+v, found %v", attack, found)
	}
	return &attack
}

// roundAbout is the place that far from the origin, that many radians
// anticlockwise from the X axis.
func roundAbout(distance, turn float64) Point {
	return Point{X: distance * math.Cos(turn), Y: distance * math.Sin(turn)}
}

// sideOf lands the right fist of an attacker now, and returns how far
// round the blow came from for the one it was aimed at, and whether it
// could land.
func sideOf(t *testing.T, ctx Context, fight *Fight, cast map[string]*Fighter, attacker string) (side float64, inReach bool) {
	t.Helper()
	events := fight.Strike(ctx, cast, attacker, "rightHand", fightRng())
	if len(events) == 0 {
		t.Fatalf("%s struck no blow", attacker)
	}
	struck := events[0].(Struck)
	return fight.members[struck.Defender].Defences.Side, !struck.Result.OutOfReach
}

// A fighter who does not flee has the stride of their body too.
func TestTheFootingOfOneWhoFightsHasTheStrideOfTheirBody(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	body, _ := ctx.config.GetBodyConfig("humanoid")
	body.Stride = 5
	ctx.config.SetBodyConfig("humanoid", body)
	settled(t, ctx, fight, cast, fightRng())
	p := fight.pass(cast)
	x, y := p.by["a"], p.by["b"]
	footing, _ := x.footing(ctx, y, p.Plane.Distance(ctx, "a", "b"))
	if reach := y.reach(ctx); reach <= 0 || footing.Stride != 5 || footing.Reach != reach || footing.Distance != x.Attacks[x.Lead].Distance {
		t.Errorf("one who fights has the footing %+v, want the body's stride of 5, the opponent's reach of %v and the best distance of their attack", footing, reach)
	}
}

// A fighter faces the one they move for: a blow from that one comes from
// in front, and one from anybody else from as far round as they stand.
func TestABlowComesFromAsFarRoundAsItsAttackerStandsFromTheOneFaced(t *testing.T) {
	for name, c := range map[string]struct {
		turn, want float64
	}{
		"opposite":              {math.Pi, math.Pi},
		"to the left":           {math.Pi / 2, math.Pi / 2},
		"to the right":          {-math.Pi / 2, math.Pi / 2},
		"a little round":        {0.5, 0.5},
		"most of the way round": {4, 2*math.Pi - 4},
	} {
		best := fist(t, kitContext()).Distance
		ctx, fight, cast := melee(t, []string{"one", "faced", "other"},
			map[string]string{"one": "faced", "faced": "one", "other": "one"},
			map[string]Point{"faced": {X: best}, "other": roundAbout(best, c.turn)})
		settled(t, ctx, fight, cast, fightRng())
		if fight.Partner(ctx, cast, "one") != "faced" || fight.Partner(ctx, cast, "faced") != "one" || fight.Partner(ctx, cast, "other") != "one" {
			t.Fatalf("%s: the three do not move for each other as the test wants", name)
		}
		got, first := sideOf(t, ctx, fight, cast, "other")
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: the blow of the one not faced comes from %v round, want %v", name, got, c.want)
		}
		// What one blow came from is nothing to the next.
		got, second := sideOf(t, ctx, fight, cast, "faced")
		if got != 0 {
			t.Errorf("%s: the blow of the one faced comes from %v round, want 0", name, got)
		}
		got, third := sideOf(t, ctx, fight, cast, "one")
		if got != 0 {
			t.Errorf("%s: a blow at one who faces its attacker comes from %v round, want 0", name, got)
		}
		if !first || !second || !third {
			t.Fatalf("%s: of the three blows those that could land are %v, %v and %v", name, first, second, third)
		}
	}
}

// chase is a fight of one who flees, at the origin, and two pursuers
// at the places given, settled. The runner is hardy like the others.
func chase(t *testing.T, first, second Point) (ctx *testContext, fight *Fight, cast map[string]*Fighter) {
	t.Helper()
	ctx, fight, cast = melee(t, []string{"first", "second", "runner"},
		map[string]string{"first": "runner", "second": "runner"},
		map[string]Point{"first": first, "second": second})
	cast["runner"].Flees, cast["runner"].Margin = true, 20
	settled(t, ctx, fight, cast, fightRng())
	return ctx, fight, cast
}

// One who has turned to run faces the way they go, whoever they run
// from: a blow from a pursuer behind them comes from behind.
func TestOneWhoHasTurnedToRunFacesTheWayTheyGo(t *testing.T) {
	ctx, fight, cast := chase(t, Point{X: 3}, Point{X: -3})
	if runner := fight.members["runner"]; fight.Partner(ctx, cast, "runner") != "first" || !runner.Turned {
		t.Fatalf("the one fleeing has not turned to run from the first pursuer as the test wants: %+v, turned %v", runner.Wish, runner.Turned)
	}
	// Between two up and down the X axis they go up the Y axis.
	for _, pursuer := range []string{"first", "second"} {
		if got, _ := sideOf(t, ctx, fight, cast, pursuer); math.Abs(got-math.Pi/2) > 1e-9 {
			t.Errorf("a blow from beside one who runs out sideways comes from %v round, want a quarter turn", got)
		}
	}
	for name, c := range map[string]struct {
		going                 Point
		fromFirst, fromSecond float64
	}{
		"away from the first":       {Point{X: -5}, math.Pi, 0},
		"away from the second":      {Point{X: 5}, 0, math.Pi},
		"a little off from the one": {Point{X: -5 * math.Cos(0.3), Y: -5 * math.Sin(0.3)}, math.Pi - 0.3, 0.3},
		"nowhere":                   {Point{}, 0, 0},
	} {
		place := fight.Plane["runner"]
		place.Velocity, place.Since, place.Until = c.going, ctx.now, ctx.now.Add(time.Second)
		fight.Plane["runner"] = place
		if got, _ := sideOf(t, ctx, fight, cast, "first"); math.Abs(got-c.fromFirst) > 1e-9 {
			t.Errorf("running %s: the blow of the first pursuer comes from %v round, want %v", name, got, c.fromFirst)
		}
		if got, _ := sideOf(t, ctx, fight, cast, "second"); math.Abs(got-c.fromSecond) > 1e-9 {
			t.Errorf("running %s: the blow of the second pursuer comes from %v round, want %v", name, got, c.fromSecond)
		}
	}
}

// One who flees and is still in reach backs away with their face to the
// pursuer they back away from.
func TestOneWhoBacksAwayFacesThePursuer(t *testing.T) {
	reach := fist(t, kitContext()).Reach(kitContext())
	ctx, fight, cast := chase(t, Point{X: reach * 0.6}, Point{Y: reach * 0.8})
	if runner := fight.members["runner"]; fight.Partner(ctx, cast, "runner") != "first" || runner.Turned {
		t.Fatalf("the one fleeing does not back away from the first pursuer as the test wants: %+v, turned %v", runner.Wish, runner.Turned)
	}
	if going := fight.Plane.Going(ctx, "runner"); going.X >= 0 {
		t.Fatalf("the one fleeing goes %+v, want away from the pursuer up the X axis", going)
	}
	if got, _ := sideOf(t, ctx, fight, cast, "first"); got != 0 {
		t.Errorf("the blow of the pursuer backed away from comes from %v round, want 0", got)
	}
	if got, _ := sideOf(t, ctx, fight, cast, "second"); math.Abs(got-math.Pi/2) > 1e-9 {
		t.Errorf("the blow of the pursuer beside them comes from %v round, want a quarter turn", got)
	}
}

// winningOut is a fight, settled, of one who flees with far better
// footwork and a pursuer who has them in reach: footwork has the runner
// winning their way out, down the X axis. reach is the pursuer's.
func winningOut(t *testing.T) (ctx *testContext, fight *Fight, cast map[string]*Fighter, reach float64) {
	t.Helper()
	reach = fist(t, kitContext()).Reach(kitContext())
	ctx, fight, cast = melee(t, []string{"runner", "pursuer"}, map[string]string{"pursuer": "runner"}, map[string]Point{"pursuer": {X: reach * 0.7}})
	runner := cast["runner"]
	runner.Flees, runner.Margin = true, 20
	runner.Object.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: 60, Theoretical: 60}
	settled(t, ctx, fight, cast, fightRng())
	if !fight.Plane.Contested(ctx, "runner") || !fight.Plane.Contested(ctx, "pursuer") || fight.Plane.Going(ctx, "runner").X >= 0 {
		t.Fatalf("one who flees with far better footwork goes %+v, with footwork deciding: %v; want them winning their way out", fight.Plane.Going(ctx, "runner"), fight.Plane.Contested(ctx, "runner"))
	}
	return ctx, fight, cast, reach
}

// One who won their way out of a reach by footwork still backs away
// until they are where they won, so they face the pursuer: a blow of
// that one's comes from in front, though they are out of the reach and
// the fight was settled again there.
func TestOneWhoWonTheirWayOutOfReachFacesThePursuerUntilTheyAreThere(t *testing.T) {
	ctx, fight, cast, reach := winningOut(t)
	start, won := ctx.now, fight.Plane["runner"].Contest
	ctx.now = start.Add(won.Sub(start) * 9 / 10)
	if got := fight.Distance(ctx, "runner", "pursuer"); got <= reach+0.01 {
		t.Fatalf("most of the way to where they won the two are %v m apart, want out of the reach of %v m; the test shows nothing", got, reach)
	}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got, _ := sideOf(t, ctx, fight, cast, "pursuer"); math.Abs(got) > 1e-9 {
		t.Errorf("a blow of the pursuer at one past the edge who has not turned comes from %v round, want from in front", got)
	}
}

// looks is when the movement of each of some fighters is next worked
// out.
func looks(fight *Fight, ids ...string) []time.Time {
	var result []time.Time
	for _, id := range ids {
		result = append(result, fight.members[id].Look)
	}
	return result
}

// Two who move for each other are worked out together, and have one
// time at which they are worked out again.
func TestThoseWhoMoveForEachOtherAreLookedAtAtOneTime(t *testing.T) {
	ctx, fight, _, _ := winningOut(t)
	if got := looks(fight, "runner", "pursuer"); got[0].IsZero() || !got[0].Equal(got[1]) || !got[0].Equal(fight.Plane["runner"].Contest) {
		t.Errorf("two in a struggle are looked at again at %v and %v, want both when it is over, at %v", got[0], got[1], fight.Plane["runner"].Contest)
	}
	// Two who walk up to each other, with nothing in the way.
	ctx, fight, cast, _, _ := brawl(t)
	fight.Put("a", Point{})
	fight.Put("b", Point{X: 5})
	settled(t, ctx, fight, cast, fightRng())
	if got := looks(fight, "a", "b"); !got[0].After(ctx.now) || !got[0].Equal(got[1]) {
		t.Errorf("two who walk up to each other are looked at again at %v and %v, want one time for the pair, after %v", got[0], got[1], ctx.now)
	}
}

// When a fighter's movement is worked out again is decided when it is
// worked out: a fight that is settled with nothing new leaves it, and
// needs attention no sooner and no later for it.
func TestSettlingWithNothingNewLeavesTheTimeToLook(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	fight.Put("a", Point{})
	fight.Put("b", Point{X: 5})
	settled(t, ctx, fight, cast, fightRng())
	was, next := looks(fight, "a", "b"), fight.Next(ctx, cast)
	if !was[0].After(ctx.now.Add(20*time.Millisecond)) || !next.After(ctx.now.Add(20*time.Millisecond)) {
		t.Fatalf("two who walk up to each other from 5 m are looked at again at %v, and the fight at %v, now being %v: the test shows nothing", was[0], next, ctx.now)
	}
	for range 10 {
		ctx.now = ctx.now.Add(time.Millisecond)
		fight.Changed()
		settled(t, ctx, fight, cast, fightRng())
	}
	if got := looks(fight, "a", "b"); !got[0].Equal(was[0]) || !got[1].Equal(was[1]) {
		t.Errorf("settled ten times with nothing new, the two are looked at again at %v, was %v", got, was)
	}
	if got := fight.Next(ctx, cast); !got.Equal(next) {
		t.Errorf("settled ten times with nothing new, the fight needs attention at %v, was %v", got, next)
	}
}

// What footwork decided stands until its time is up, though one of the
// two is slower from a wound: they go on slower, and neither is worked
// out again sooner or later for it.
func TestAChangeOfSpeedInAStruggleLeavesItsTime(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	ctx.now = ctx.now.Add(fight.Plane["runner"].Contest.Sub(ctx.now) / 10)
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	was, next, went := looks(fight, "runner", "pursuer"), fight.Next(ctx, cast), fight.Plane.Going(ctx, "runner")
	cast["runner"].Object.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Severed: true}}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Plane.Going(ctx, "runner"); math.Abs(got.X-went.X/2) > 1e-9 || !fight.Plane.Contested(ctx, "runner") {
		t.Fatalf("one who lost a foot in a struggle goes %+v, with footwork deciding: %v; want at half of %+v, in the struggle still", got, fight.Plane.Contested(ctx, "runner"), went)
	}
	if got := looks(fight, "runner", "pursuer"); !got[0].Equal(was[0]) || !got[1].Equal(was[1]) {
		t.Errorf("after a wound in a struggle the two are looked at again at %v, was %v", got, was)
	}
	if got := fight.Next(ctx, cast); !got.Equal(next) {
		t.Errorf("after a wound in a struggle the fight needs attention at %v, was %v", got, next)
	}
}

// What a fighter defends with is worked out anew each time the fight is
// settled: one who has let their shield go has its block and its load
// no longer.
func TestWhatAFighterDefendsWithIsWorkedOutEachTimeTheFightIsSettled(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	body, _ := ctx.config.GetBodyConfig("humanoid")
	body.Effort = Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 2}, Penalty: 10}
	ctx.config.SetBodyConfig("humanoid", body)
	heavy, _ := ctx.config.GetWeaponConfig("shield")
	heavy.Load = 1
	ctx.config.SetWeaponConfig("shield", heavy)
	a.Held = map[string]*Object{"leftHand": weapon("shield", 10)}
	fistsApart(fight)
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.members["a"].Defences; len(got.Block.Skills) == 0 || got.Effort.Challenge.Level <= 2 {
		t.Fatalf("with a shield the fighter defends with %+v, want a block and an effort above the 2 of the bare body", got)
	}

	delete(a.Held, "leftHand")
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())

	if got := fight.members["a"].Defences; len(got.Block.Skills) != 0 || got.Effort.Challenge.Level != 2 {
		t.Errorf("with the shield gone the fighter defends with %+v, want no block and the effort of the bare body, 2", got)
	}
}

// What a fighter leads with is picked anew each time the fight is
// settled: one who takes up a sword beside a fist leads with the
// sword, and moves for the one it is aimed at.
func TestTheLeadIsPickedAnewWhenWhatIsHeldChanges(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"a", "b", "c"}, nil, map[string]Point{"b": {X: 0.5}, "c": {Y: 0.5}})
	a := cast["a"]
	a.Aims = map[string]string{"leftHand": "b", "rightHand": "c"}
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Partner(ctx, cast, "a"); got != "b" {
		t.Fatalf("one with two fists moves for %q, want for the target of the left, which leads of two alike", got)
	}
	a.Object.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 10, Theoretical: 10}
	a.Held = map[string]*Object{"rightHand": weapon("sword", 10)}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Partner(ctx, cast, "a"); got != "c" {
		t.Errorf("with a sword in the right hand the fighter moves for %q, want for the target of the sword", got)
	}
}

// One who moves for nobody faces no way, and nobody is behind them.
func TestABlowAtOneWhoMovesForNobodyComesFromNowhere(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"one", "first", "second"},
		map[string]string{"first": "one", "second": "one"},
		map[string]Point{"first": {X: 0.5}, "second": {X: -0.5}})
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Partner(ctx, cast, "one"); got != "" {
		t.Fatalf("the one without a target moves for %v", got)
	}
	for _, attacker := range []string{"first", "second"} {
		if got, _ := sideOf(t, ctx, fight, cast, attacker); got != 0 {
			t.Errorf("the blow of the %s at one who moves for nobody comes from %v round, want 0", attacker, got)
		}
	}
}

// Which weapon parries best depends on which is open at that moment, so
// the defender's parry is picked as the blow lands.
func TestTheParryIsPickedAsTheBlowLands(t *testing.T) {
	ctx, fight, cast, a, d := brawl(t)
	// A sword that takes time, so that one can be open for half a blow.
	slow, _ := ctx.config.GetWeaponConfig("sword")
	slow.Pace = 2
	ctx.config.SetWeaponConfig("sword", slow)
	sword := func(id string) *Object {
		o := weapon("sword", 10)
		o.Unsafe.ID = id
		return o
	}
	a.Held = map[string]*Object{"rightHand": sword("blade")}
	d.Held = map[string]*Object{"leftHand": sword("left"), "rightHand": sword("right")}
	fistsApart(fight)
	settled(t, ctx, fight, cast, fightRng())
	blow, begun := fight.Blows("a")["rightHand"]
	best := fight.members["b"].Defences.Parry.Item
	if !begun || blow.Took <= 0 || best == nil {
		t.Fatalf("at the start: blow begun %v, taking %v, and the defender parries with %+v", begun, blow.Took, fight.members["b"].Defences.Parry.Gear)
	}
	// The better sword was parried a moment ago and is back before the
	// blow lands.
	best.Unsafe.Effects = map[string]Effect{Opened: {ExpiresAt: Stamp(ctx.now.Add(blow.Took / 2)).Uint64()}}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if fight.members["b"].Defences.Parry.Item == best {
		t.Fatalf("with one sword open the defender still means to parry with it; the check below shows nothing")
	}

	ctx.now = blow.Lands
	fight.Strike(ctx, cast, "a", "rightHand", fightRng())

	if fight.members["b"].Defences.Parry.Item != best {
		t.Errorf("the blow was parried with the sword that was open when it began, want the one free again as it landed")
	}
}

// longbow is a bow for two hands that is spoilt by moving and takes a
// long time to loose.
func longbow(ctx *testContext) *Object {
	shot := Attack{Skills: map[string]bool{"bow": true}, Damage: map[string]float64{"piercing": 6}, Distance: 15, Inner: 14, Outer: 45, MovePenalty: 5, Missile: true}
	ctx.config.SetWeaponConfig("bow", WeaponConfig{Default: "shot", Attacks: map[string]Attack{"shot": shot}, Hands: 2, Pace: 20})
	return weapon("bow", 10)
}

// What a fighter walks between two attacks is counted as moved, by the
// way gone from where the fight last saw them, whatever is settled in
// between, and the blow that lands then knows of it, see
// Attack.MovePenalty. One who is put somewhere has not walked there.
func TestWalkingIsCountedAsMoving(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	bow := longbow(ctx)
	a.Held, a.Aims = map[string]*Object{"leftHand": bow, "rightHand": bow}, map[string]string{"leftHand": "b", "rightHand": "b"}
	b.Aims = nil
	fight.Put("a", Point{})
	fight.Put("b", Point{X: 15})
	rng := fightRng()
	settled(t, ctx, fight, cast, rng)
	start, blows := ctx.now, fight.Blows("a")
	if len(blows) != 1 {
		t.Fatalf("an archer with the target in range has begun %+v, want one shot", blows)
	}
	var shot Swing
	for _, shot = range blows {
	}
	if !shot.Lands.After(start.Add(4 * time.Second)) {
		t.Fatalf("the shot lands after %v, want later than the walking of the test", shot.Lands.Sub(start))
	}
	// One who stands to shoot has no movement to look at, and one whom
	// nobody moves for stands too.
	if got := fight.Next(ctx, cast); !got.Equal(shot.Lands) {
		t.Errorf("with the archer and the target standing the fight needs attention after %v, want when the shot lands, after %v", got.Sub(start), shot.Lands.Sub(start))
	}
	walk := func(velocity Point) {
		fight.Plane["a"] = Place{At: fight.Plane.At(ctx, "a"), Velocity: velocity, Since: ctx.now, Until: ctx.now.Add(time.Minute)}
	}
	quiet := func(lasts time.Duration) {
		t.Helper()
		ctx.now = start.Add(lasts)
		if got := fight.Advance(ctx, cast, rng); len(got) != 0 {
			t.Fatalf("after %v this happened: %+v, want nothing before the shot lands", lasts, got)
		}
		settled(t, ctx, fight, cast, rng)
	}
	// 2 m along the X axis.
	walk(Point{X: 2})
	quiet(time.Second)
	// Then 6 m one way and 8 m the other in two seconds, which is 10 m
	// gone. The fight is settled halfway, with nothing else happening.
	walk(Point{X: 3, Y: -4})
	ctx.now = start.Add(2 * time.Second)
	fight.Changed()
	settled(t, ctx, fight, cast, rng)
	quiet(3 * time.Second)
	if got, want := fight.Plane.At(ctx, "a"), (Point{X: 8, Y: -8}); math.Hypot(got.X-want.X, got.Y-want.Y) > 1e-9 {
		t.Fatalf("the archer has walked to %+v, want to %+v: the test shows nothing", got, want)
	}
	// Set down where they began, which is no walking.
	fight.Put("a", Point{})
	settled(t, ctx, fight, cast, rng)

	ctx.now = shot.Lands
	events := fight.Advance(ctx, cast, rng)
	if len(events) == 0 {
		t.Fatalf("nothing happened when the shot was to land")
	}
	if struck, ok := events[0].(Struck); !ok || struck.Attacker != "a" || math.Abs(struck.Attack.Moved-12) > 1e-9 {
		t.Errorf("the shot landed as %+v, want as one of an archer who has moved 12 m since their last", events[0])
	}
}

func TestTheFightIsLookedAtWhenATargetComesToADistanceThatMatters(t *testing.T) {
	for name, c := range map[string]struct {
		bare, kites bool
		from        func(lead Attack, ctx Context) float64
		speed       float64
	}{
		// The target is 10 m out of reach, and comes at 5 m/s.
		"one with a free fist, when the target comes into its reach": {
			bare:  true,
			from:  func(fist Attack, ctx Context) float64 { return fist.Range(ctx) + 10 },
			speed: -5,
		},
		// The target is 10 m inside the range, and leaves at 5 m/s.
		"one who stands to shoot, when the target leaves their range": {
			from:  func(bow Attack, ctx Context) float64 { return bow.Range(ctx) - 10 },
			speed: 5,
		},
		// The target is 10 m beyond the best distance, and comes at 5 m/s.
		"one who kites, when the target comes to their best distance": {
			kites: true,
			from:  func(bow Attack, _ Context) float64 { return bow.Distance + 10 },
			speed: -5,
		},
	} {
		ctx, fight, cast, a, _ := brawl(t)
		if !c.bare {
			bow := longbow(ctx)
			a.Held, a.Kites = map[string]*Object{"leftHand": bow, "rightHand": bow}, c.kites
			a.Aims = map[string]string{"leftHand": "b", "rightHand": "b"}
		}
		attacks, _ := a.Object.Kit(ctx, a.Held, nil, nil, nil)
		lead, _ := a.Object.MainAttack(ctx, attacks)
		from := c.from(attacks[lead], ctx)
		fight.Put("a", Point{})
		fight.Put("b", Point{X: from})
		settled(t, ctx, fight, cast, fightRng())
		archer, target := fight.members["a"], fight.members["b"]
		if attack := archer.Attacks[archer.Lead]; attack.Missile == c.bare || (attack.MovePenalty > 0) == c.bare || archer.Targets[archer.Lead] != "b" || len(archer.Blows) != 0 && c.bare {
			t.Fatalf("%s: the fighter leads with %+v at %q and has begun %+v; want with the bow at the target, or with a free fist", name, attack, archer.Targets[archer.Lead], archer.Blows)
		}
		// Nobody's movement is to be worked out for a long time, and
		// one who flees keeps their pursuer as long.
		later := ctx.now.Add(30 * time.Second)
		archer.Look, target.Look, archer.Keep = later, later, later
		fight.Plane["a"] = Place{}
		fight.Plane["b"] = Place{At: Point{X: from}, Velocity: Point{X: c.speed}, Since: ctx.now, Until: ctx.now.Add(time.Minute)}
		if got, want := fight.pass(cast).horizon(ctx).Sub(ctx.now), 2*time.Second; got < want || got > want+time.Millisecond {
			t.Errorf("%s: the fight is looked at after %v, want after %v", name, got, want)
		}
	}
}

// turnOf is the turn a fighter has to take now, by whom everybody moved
// for when their movement was last worked out, and 0 for one who moves
// for nobody.
func turnOf(ctx Context, fight *Fight, cast map[string]*Fighter, id string) float64 {
	p := fight.pass(cast)
	partners := map[*combatant]*combatant{}
	for _, other := range p.fighters {
		partners[other] = p.by[other.Wish.Partner]
	}
	if partners[p.by[id]] == nil {
		return 0
	}
	return p.turn(ctx, p.by[id], partners)
}

// Those who move for the same opponent have places evenly round them,
// one of them straight in front, where the one the opponent moves for
// is. One who has the opponent to themselves has no turn to take.
func TestTheTurnSpreadsThoseWhoMoveForTheSameOpponent(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	settled(t, ctx, fight, cast, fightRng())
	for _, id := range []string{"a", "b"} {
		if got := turnOf(ctx, fight, cast, id); got != 0 {
			t.Errorf("in a fight of two %s has a turn of %v to take, want none", id, got)
		}
	}

	// Three stand a third of a radian apart, anticlockwise, 3 m from
	// the target.
	const apart = 1.0 / 3
	ctx, fight, cast = melee(t, []string{"first", "middle", "last", "target"},
		map[string]string{"first": "target", "middle": "target", "last": "target", "target": "first"},
		map[string]Point{"first": roundAbout(3, 0), "middle": roundAbout(3, apart), "last": roundAbout(3, 2*apart)})
	settled(t, ctx, fight, cast, fightRng())
	middle, last, target := fight.members["middle"], fight.members["last"], fight.members["target"]
	if target.Wish.Partner != "first" {
		t.Fatalf("the target moves for %v, want the first of the three", target.Wish.Partner)
	}
	third := 2 * math.Pi / 3
	turns := func(want map[string]float64, when string) {
		t.Helper()
		for id, turn := range want {
			if got := turnOf(ctx, fight, cast, id); math.Abs(got-turn) > 1e-9 {
				t.Errorf("%s %s has a turn of %v to take, want %v", when, id, got, turn)
			}
		}
	}
	turns(map[string]float64{
		"first":  0,
		"middle": third - apart,
		// The short way round to two thirds of a turn is back past the first.
		"last":   2*third - 2*apart - 2*math.Pi,
		"target": 0,
	}, "of three,")
	// One who flees is not one to make room for, and nor is one who
	// moves for somebody else.
	last.Fleeing = true
	turns(map[string]float64{"first": 0, "middle": math.Pi - apart}, "with the last of three fleeing,")
	last.Fleeing = false
	middle.Wish.Partner = ""
	turns(map[string]float64{"first": 0, "last": math.Pi - 2*apart}, "with the middle one of three moving for nobody,")
	middle.Wish.Partner = "target"
	// The place in front is where the one the opponent moves for is.
	target.Wish.Partner = "last"
	turns(map[string]float64{"last": 0, "first": third + 2*apart, "middle": 2*third + apart - 2*math.Pi}, "with the target moving for the last,")
	target.Wish.Partner = "first"
	// There is no getting round one who has turned to run.
	target.Turned = true
	turns(map[string]float64{"first": 0, "middle": 0, "last": 0}, "with the target turned to run,")
	target.Turned = false
	// With a target who moves for nobody, the first of the team is in front.
	target.Wish.Partner = ""
	turns(map[string]float64{"first": 0, "middle": third - apart, "last": 2*third - 2*apart - 2*math.Pi}, "with the target moving for nobody,")

	// Two against two, each with an opponent of their own: no turn.
	ctx, fight, cast = melee(t, []string{"a1", "a2", "b1", "b2"},
		map[string]string{"a1": "b1", "b1": "a1", "a2": "b2", "b2": "a2"},
		map[string]Point{"a1": {X: 3}, "a2": {X: 3, Y: 1}, "b2": {Y: 1}})
	settled(t, ctx, fight, cast, fightRng())
	for id := range cast {
		if got := turnOf(ctx, fight, cast, id); got != 0 {
			t.Errorf("two against two, each with their own opponent: %s has a turn of %v to take, want none", id, got)
		}
	}
	// In front is whoever the opponent moves for, though they fight
	// somebody else: one alone on such an opponent goes behind them.
	fight.members["b1"].Wish.Partner = "a2"
	bearing := func(to string) float64 {
		way := fight.Plane.Way(ctx, "b1", to)
		return math.Atan2(way.Y, way.X)
	}
	if got, want := turnOf(ctx, fight, cast, "a1"), math.Remainder(bearing("a2")+math.Pi-bearing("a1"), 2*math.Pi); math.Abs(got-want) > 1e-9 || math.Abs(got) < 1 {
		t.Errorf("one alone on an opponent who moves for somebody else has a turn of %v to take, want %v: to behind them", got, want)
	}
}

// The turn a fighter has to take is not part of what they want: it
// changes all the time as others move, and nobody's movement is worked
// out anew for that alone.
func TestANewTurnAloneIsNoReasonToWorkOutMovementAnew(t *testing.T) {
	// Three stand evenly round a target who cannot move, at their
	// distance, so that nobody has anywhere to go.
	best := fist(t, kitContext()).Distance
	third := 2 * math.Pi / 3
	ctx, fight, cast := melee(t, []string{"faced", "first", "other", "target"},
		map[string]string{"faced": "target", "first": "target", "other": "target", "target": "faced"},
		map[string]Point{"faced": roundAbout(best, 0), "first": roundAbout(best, third), "other": roundAbout(best, 2*third)})
	cast["target"].Object.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Severed: true}, "rightFoot": {Severed: true}}
	if cast["target"].Object.Mobile(ctx) {
		t.Fatal("the target can move: the test shows nothing")
	}
	settled(t, ctx, fight, cast, fightRng())
	ids := []string{"faced", "first", "other", "target"}
	for _, id := range ids {
		if going := fight.Plane.Going(ctx, id); going != (Point{}) || !fight.members[id].Look.IsZero() {
			t.Fatalf("%s, at their place, goes %+v and is looked at again at %v: the test shows nothing", id, going, fight.members[id].Look)
		}
	}
	was, wish, places := turnOf(ctx, fight, cast, "first"), fight.members["first"].Wish, map[string]Place{}
	for _, id := range ids {
		places[id] = fight.Plane[id]
	}
	// The other is now a tenth of a radian from where the first is round
	// the target, on the side they were not on: the two have changed
	// places in the order they stand in.
	ctx.now = ctx.now.Add(time.Millisecond)
	places["other"] = Place{At: roundAbout(best, third-0.1)}
	fight.Plane["other"] = places["other"]
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := turnOf(ctx, fight, cast, "first"); math.Abs(got-was) < 0.1 {
		t.Fatalf("with a team mate moved next to them the first has a turn of %v to take, and had %v: the test shows nothing", got, was)
	}
	if got := fight.members["first"].Wish; got != wish {
		t.Errorf("a new turn to take changed what the first wants from %+v to %+v", wish, got)
	}
	for _, id := range ids {
		if got := fight.Plane[id]; got != places[id] || !fight.members[id].Look.IsZero() {
			t.Errorf("the movement of %s was worked out anew for a new turn alone: %+v, was %+v", id, got, places[id])
		}
	}
}

// ends is where a fighter is going: where they are when their movement
// is over.
func ends(ctx *testContext, fight *Fight, id string) Point {
	later := *ctx
	later.now = ctx.now.Add(time.Hour)
	return fight.Plane.At(&later, id)
}

// quiet has a fight go on at a time at which nothing is to happen in
// it, and settles it again.
func quiet(t *testing.T, ctx *testContext, fight *Fight, cast map[string]*Fighter, at time.Time) {
	t.Helper()
	for id := range cast {
		for part, blow := range fight.Blows(id) {
			if !blow.Lands.After(at) {
				t.Fatalf("the %s of %s lands %v before the time of the test: it shows nothing", part, id, at.Sub(blow.Lands))
			}
		}
	}
	ctx.now = at
	if got := fight.Advance(ctx, cast, fightRng()); len(got) != 0 {
		t.Fatalf("this happened with nothing due: %+v", got)
	}
	settled(t, ctx, fight, cast, fightRng())
}

// rolls is what each of some fighters has stored of each of some
// skills: it changes when one of them is rolled.
func rolls(cast map[string]*Fighter, skills ...string) []Skill {
	var result []Skill
	for _, id := range []string{"a", "b", "runner", "pursuer"} {
		if x := cast[id]; x != nil {
			for _, skill := range skills {
				result = append(result, x.Object.Unsafe.Skills[skill])
			}
		}
	}
	return result
}

// held is an effect that holds somebody with a strength until a time.
func held(strength float32, until time.Time) map[string]Effect {
	return map[string]Effect{Held: {ConfigID: Held, Strength: strength, ExpiresAt: Stamp(until).Uint64()}}
}

// A leg that heals gives speed back by degrees, and that is no event:
// one who walks on it is not worked out anew for it, and nothing is
// rolled, however often the fight is looked at. What it gave back
// counts when their movement is next worked out.
func TestALegThatHealsSetsNothingToBeWorkedOut(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"a", "b"}, map[string]string{"a": "b", "b": "a"}, map[string]Point{"b": {X: 8}})
	a := cast["a"].Object
	cfg, _ := a.bodyConfig(ctx)
	_, full := a.partHealth("leftFoot", cfg.Parts["leftFoot"])
	a.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Damage: float32(full / 2)}}
	a.Unsafe.HealRate, a.Unsafe.SettledAt = float32(full/2), Stamp(ctx.now).Uint64()
	settled(t, ctx, fight, cast, fightRng())
	start, lame := ctx.now, a.going(ctx)
	places, looked, next, rolled := []Place{fight.Plane["a"], fight.Plane["b"]}, looks(fight, "a", "b"), fight.Next(ctx, cast), rolls(cast, "running", "footwork")
	if lame <= 0 || lame >= 1 || places[0].Left != lame || fight.Plane.Going(ctx, "a") == (Point{}) || !next.After(start.Add(200*time.Millisecond)) {
		t.Fatalf("one with a hurt foot has %v of their speed and goes %+v, with the fight to be looked at after %v: the test shows nothing", lame, places[0], next.Sub(start))
	}
	for i := range 4 {
		quiet(t, ctx, fight, cast, start.Add(time.Duration(i+1)*50*time.Millisecond))
	}
	if got := a.going(ctx); got <= lame {
		t.Fatalf("after 200 ms of healing the hurt one has %v of their speed, had %v: the test shows nothing", got, lame)
	}
	if got := []Place{fight.Plane["a"], fight.Plane["b"]}; got[0] != places[0] || got[1] != places[1] {
		t.Errorf("while a leg healed the two were set moving anew: they go %+v, went %+v", got, places)
	}
	if got := looks(fight, "a", "b"); !got[0].Equal(looked[0]) || !got[1].Equal(looked[1]) || !fight.Next(ctx, cast).Equal(next) {
		t.Errorf("while a leg healed the two are looked at again at %v, and the fight at %v; want as before, at %v and %v", got, fight.Next(ctx, cast), looked, next)
	}
	if got := rolls(cast, "running", "footwork"); !slices.Equal(got, rolled) {
		t.Errorf("something was rolled for a leg that healed: %+v, was %+v", got, rolled)
	}
	// When its time comes the movement is worked out with what healed.
	quiet(t, ctx, fight, cast, looked[0])
	if got := fight.Plane["a"]; got.Left != a.going(ctx) || got.Left <= lame {
		t.Errorf("worked out anew when its time came, the hurt one goes by %v of their speed, want by the %v they have now", got.Left, a.going(ctx))
	}
}

// One who is slowed in a struggle and let go again before its time is
// up has lost time and no ground: they get where the footwork had them
// going, as much later as the slowing cost. The struggle stands all the
// while, and the end of the hold is acted on when it comes.
func TestOneWhoIsSlowedAndLetGoInAStruggleGetsWhereTheyWon(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	start, before, to := ctx.now, fight.Plane["runner"], ends(ctx, fight, "runner")
	other, rolled := fight.Plane["pursuer"], rolls(cast, "footwork")
	// Half their speed, for 40 ms from 20 ms into the struggle.
	slowed, free := start.Add(20*time.Millisecond), start.Add(60*time.Millisecond)
	if !before.Until.After(start.Add(200 * time.Millisecond)) {
		t.Fatalf("the runner is on their way for %v: the test shows nothing", before.Until.Sub(start))
	}
	ctx.now = slowed
	cast["runner"].Object.Unsafe.Effects = held(0.25, free)
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Plane.Going(ctx, "runner"); math.Abs(got.X-before.Velocity.X/2) > 1e-9 {
		t.Fatalf("held so as to lose half their speed, the runner goes %+v, want at half of %+v", got, before.Velocity)
	}
	if got := fight.Next(ctx, cast); !got.Equal(free) {
		t.Fatalf("with a hold to end after %v the fight needs attention after %v", free.Sub(start), got.Sub(start))
	}
	quiet(t, ctx, fight, cast, free)
	got := fight.Plane["runner"]
	if got.Velocity != before.Velocity || got.Left != 1 || got.Until.Sub(before.Until) != 20*time.Millisecond {
		t.Errorf("let go again, the runner goes %+v, want at %+v again and there 20 ms later than %v", got, before.Velocity, before.Until.Sub(start))
	}
	if end := ends(ctx, fight, "runner"); math.Hypot(end.X-to.X, end.Y-to.Y) > 1e-6 {
		t.Errorf("slowed and let go again, the runner is on their way to %+v, want to where the footwork had them going: %+v", end, to)
	}
	if !got.Contest.Equal(before.Contest) || fight.Plane["pursuer"] != other || !slices.Equal(rolls(cast, "footwork"), rolled) {
		t.Errorf("the struggle was worked out anew: footwork decides until %v, was %v; the pursuer goes %+v, went %+v", got.Contest, before.Contest, fight.Plane["pursuer"], other)
	}
}

// Being held fast in a struggle is no new struggle, and neither is
// being let go: the one held stands on their way, the other goes on as
// the footwork had them going, and the one held goes on when they can.
// So it is for one who flees, who fights on where they are while they
// cannot move, and for the one who holds them in reach.
func TestAFirmHoldInAStruggleRollsNoFootwork(t *testing.T) {
	for _, who := range []string{"runner", "pursuer"} {
		ctx, fight, cast, _ := winningOut(t)
		start := ctx.now
		before := map[string]Place{"runner": fight.Plane["runner"], "pursuer": fight.Plane["pursuer"]}
		to, looked, rolled := ends(ctx, fight, "runner"), looks(fight, "runner", "pursuer"), rolls(cast, "footwork")
		fast, free := start.Add(20*time.Millisecond), start.Add(60*time.Millisecond)
		other := map[string]string{"runner": "pursuer", "pursuer": "runner"}[who]

		ctx.now = fast
		cast[who].Object.Unsafe.Effects = held(1, free)
		fight.Changed()
		settled(t, ctx, fight, cast, fightRng())
		if cast[who].Object.Mobile(ctx) || fight.Plane.Going(ctx, who) != (Point{}) {
			t.Fatalf("the %s held fast can move: %v, and goes %+v; want them stopped", who, cast[who].Object.Mobile(ctx), fight.Plane.Going(ctx, who))
		}
		same := func(when string) {
			t.Helper()
			if got := looks(fight, "runner", "pursuer"); !got[0].Equal(looked[0]) || !got[1].Equal(looked[1]) {
				t.Errorf("the %s %s: the two are looked at again at %v, want when the time of the struggle is up as before, at %v", who, when, got, looked)
			}
			if got := fight.Plane[other]; got != before[other] {
				t.Errorf("the %s %s: the other goes %+v, want as the footwork had them going: %+v", who, when, got, before[other])
			}
			if got := fight.Plane[who].Contest; !got.Equal(before[who].Contest) {
				t.Errorf("the %s %s: footwork decides for them until %v, was %v", who, when, got, before[who].Contest)
			}
			if got := rolls(cast, "footwork"); !slices.Equal(got, rolled) {
				t.Errorf("the %s %s: footwork was rolled: %+v, was %+v", who, when, got, rolled)
			}
		}
		same("held fast")
		quiet(t, ctx, fight, cast, free)
		same("let go again")
		if got := fight.Plane[who]; got.Stopped || got.Velocity != before[who].Velocity {
			t.Errorf("the %s let go again goes %+v, want as the footwork had them going: %+v", who, got, before[who].Velocity)
		}
		if end := ends(ctx, fight, "runner"); math.Hypot(end.X-to.X, end.Y-to.Y) > 1e-6 {
			t.Errorf("with the %s held fast and let go, the runner is on their way to %+v, want to where the footwork had them going: %+v", who, end, to)
		}
	}
}

// What footwork decided stands until its time is up, whatever either of
// the two wants meanwhile: one who gives up fleeing in the middle of it
// goes on as it had them going, and is worked out anew for what they
// want when its time comes.
func TestWhatFootworkDecidedStandsThoughOneWantsSomethingElse(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	start, over := ctx.now, fight.Plane["runner"].Contest
	before, rolled := []Place{fight.Plane["runner"], fight.Plane["pursuer"]}, rolls(cast, "footwork")
	ctx.now = start.Add(20 * time.Millisecond)
	cast["runner"].Flees = false
	cast["runner"].Aims = map[string]string{"rightHand": "pursuer"}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := []Place{fight.Plane["runner"], fight.Plane["pursuer"]}; got[0] != before[0] || got[1] != before[1] || !slices.Equal(rolls(cast, "footwork"), rolled) {
		t.Errorf("the runner turned to fight in a struggle and the two go %+v, want as the footwork had them going: %+v", got, before)
	}
	if got := fight.Next(ctx, cast); got.After(over) {
		t.Errorf("the fight needs attention after %v, want no later than when the time of the struggle is up, after %v", got.Sub(start), over.Sub(start))
	}
	ctx.now = over
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Plane["runner"]; got.Since != over || fight.Plane.Going(ctx, "runner").X <= 0 {
		t.Errorf("when the time of the struggle is up, the one who turned to fight goes %+v, want worked out anew and towards the pursuer", got)
	}
}

// A struggle with one who has left the fight is over: the one who is
// still there is worked out anew at once.
func TestAStruggleWithOneWhoLeavesIsOver(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	ctx.now = ctx.now.Add(20 * time.Millisecond)
	fight.Leave(ctx, cast, "pursuer")
	if fight.Plane.Contested(ctx, "runner") {
		t.Errorf("footwork still decides how the runner moves, with the pursuer gone")
	}
	for events := fight.Settle(ctx, cast, fightRng()); len(events) > 0; events = fight.Settle(ctx, cast, fightRng()) {
	}
	if got := fight.Plane.Going(ctx, "runner"); got != (Point{}) {
		t.Errorf("with nobody to run from the runner goes %+v, want them standing", got)
	}
}

// One who stands because they cannot move is set moving when they can
// again, and not when somebody's time to be looked at comes: they have
// none. So it is when a hold runs out, and when the fight is told that
// something has changed and finds them free.
func TestOneWhoCanMoveAgainIsSetMovingAtOnce(t *testing.T) {
	for name, lasts := range map[string]time.Duration{"a hold that runs out": 300 * time.Millisecond, "a hold that is taken off": 0} {
		ctx, fight, cast := melee(t, []string{"a", "b"}, map[string]string{"a": "b"}, map[string]Point{"b": {X: 8}})
		start := ctx.now
		free := start.Add(300 * time.Millisecond)
		cast["a"].Object.Unsafe.Effects = held(1, start.Add(lasts))
		if lasts == 0 {
			cast["a"].Object.Unsafe.Effects = map[string]Effect{Held: {ConfigID: Held, Strength: 1}}
		}
		settled(t, ctx, fight, cast, fightRng())
		if got := fight.Plane.Going(ctx, "a"); got != (Point{}) {
			t.Fatalf("%s: one held fast goes %+v, want them standing", name, got)
		}
		if lasts > 0 {
			if got := fight.Next(ctx, cast); !got.Equal(free) {
				t.Fatalf("%s: with one held fast for %v the fight needs attention after %v", name, free.Sub(start), got.Sub(start))
			}
			quiet(t, ctx, fight, cast, free)
		} else {
			if got := fight.Next(ctx, cast); !got.IsZero() {
				t.Fatalf("%s: with one held fast and nobody moving the fight needs attention after %v, want never", name, got.Sub(start))
			}
			ctx.now = free
			cast["a"].Object.Unsafe.Effects = nil
			fight.Changed()
			settled(t, ctx, fight, cast, fightRng())
		}
		if got := fight.Plane.Going(ctx, "a"); got.X <= 0 {
			t.Errorf("%s: let go, the one who was held goes %+v, want on their way to the other", name, got)
		}
	}
}

// walkingHeld is a fight of three, settled: b walks up to c, who is far
// off, and a stands beside b with a hand that grabs aimed at them.
func walkingHeld(t *testing.T) (ctx *testContext, fight *Fight, cast map[string]*Fighter) {
	t.Helper()
	ctx, fight, cast = melee(t, []string{"a", "b", "c"}, map[string]string{"a": "b", "b": "c"}, map[string]Point{"a": {Y: 0.5}, "c": {X: 30}})
	cast["a"].Uses = map[string]string{"rightHand": "grab"}
	return ctx, fight, cast
}

// A blow that takes hold slows the one it lands on as it lands, and not
// when their time to be looked at comes.
func TestABlowThatSlowsIsActedOnAsItLands(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	rng := fightRng()
	settled(t, ctx, fight, cast, rng)
	b := cast["b"].Object
	for range 200 {
		ctx.now = ctx.now.Add(time.Millisecond)
		fight.Put("a", fight.Plane.At(ctx, "b").plus(Point{Y: 0.5}))
		settled(t, ctx, fight, cast, rng)
		before := fight.Plane["b"]
		if before.Left != 1 || fight.Plane.Going(ctx, "b").X <= 0 || !fight.members["b"].Look.After(ctx.now) {
			t.Fatalf("b goes %+v and is looked at at %v: want them on their way with all their speed; the test shows nothing", before, fight.members["b"].Look)
		}
		fight.Strike(ctx, cast, "a", "rightHand", rng)
		left := b.going(ctx)
		if left == 1 {
			continue
		}
		got := fight.Plane["b"]
		if got.Since != ctx.now || got.Left != left && !got.Stopped || math.Abs(fight.Plane.Going(ctx, "b").X-before.Velocity.X*left) > 1e-9 {
			t.Errorf("held so as to keep %v of their speed, b goes %+v as the blow has landed, want at that share of %+v from now", left, got, before.Velocity)
		}
		if look := fight.members["b"].Look; !look.Equal(ctx.now) {
			t.Errorf("after the blow b is looked at again at %v, want now, at %v", look, ctx.now)
		}
		return
	}
	t.Fatalf("no grab took hold in 200 tries: the test shows nothing")
}

// One who is let go has their speed back as they are let go: they go on
// quicker from then, and are worked out anew.
func TestOneWhoIsLetGoIsQuickerAtOnce(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	b := cast["b"].Object
	b.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.2}}
	settled(t, ctx, fight, cast, fightRng())
	slow := fight.Plane["b"]
	if slow.Left <= 0 || slow.Left >= 1 || fight.Plane.Going(ctx, "b").X <= 0 {
		t.Fatalf("b, held loosely, goes %+v: want them on their way with a share of their speed; the test shows nothing", slow)
	}
	ctx.now = ctx.now.Add(10 * time.Millisecond)
	fight.Leave(ctx, cast, "a")
	if got := fight.Plane["b"]; got.Since != ctx.now || got.Left != 1 || math.Abs(got.Velocity.X-slow.Velocity.X/slow.Left) > 1e-9 {
		t.Errorf("let go by one who left, b goes %+v, want with all their speed from now: %v", got, slow.Velocity.X/slow.Left)
	}
	if look := fight.members["b"].Look; !look.Equal(ctx.now) {
		t.Errorf("let go, b is looked at again at %v, want now, at %v", look, ctx.now)
	}
}

// atRest is a fight of two who aim at each other and stand at the best
// distance of their fists, settled: nothing is to happen in it.
func atRest(t *testing.T) (ctx *testContext, fight *Fight, cast map[string]*Fighter, best float64) {
	t.Helper()
	best = fist(t, kitContext()).Distance
	ctx, fight, cast = melee(t, []string{"a", "b"}, map[string]string{"a": "b", "b": "a"}, map[string]Point{"b": {X: best}})
	settled(t, ctx, fight, cast, fightRng())
	if fight.Plane.Going(ctx, "a") != (Point{}) || fight.Plane.Going(ctx, "b") != (Point{}) {
		t.Fatalf("two at their best distance move: the test shows nothing")
	}
	return ctx, fight, cast, best
}

// One who is set down elsewhere, and those who move for them, are
// worked out anew: where somebody stands is no part of what they want,
// so nothing else would have them move.
func TestOneWhoIsPutElsewhereHasMovementWorkedOutAnew(t *testing.T) {
	ctx, fight, cast, best := atRest(t)
	fight.Put("b", Point{X: 20})
	settled(t, ctx, fight, cast, fightRng())
	if a, b := fight.Plane.Going(ctx, "a"), fight.Plane.Going(ctx, "b"); a.X <= 0 || b.X >= 0 {
		t.Fatalf("with one set down 20 m off the two go %+v and %+v, want towards each other", a, b)
	}
	played(t, ctx, fight, cast, fightRng(), func(FightEvent) bool { return true })
	_ = best
}

// One who is set down elsewhere in a struggle is out of it, and so is
// the one they struggled with: both are worked out anew for where they
// are, with the footing each has.
func TestOneWhoIsPutElsewhereIsOutOfTheirStruggle(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	ctx.now = ctx.now.Add(20 * time.Millisecond)
	cast["runner"].Flees = false
	cast["runner"].Aims = map[string]string{"rightHand": "pursuer"}
	fight.Put("runner", Point{X: 3})
	for _, id := range []string{"runner", "pursuer"} {
		if fight.Plane.Contested(ctx, id) {
			t.Errorf("footwork still decides for the %s, with the runner set down elsewhere", id)
		}
	}
	settled(t, ctx, fight, cast, fightRng())
	best := fist(t, ctx).Distance
	if got := []float64{fight.members["runner"].Wish.Distance, fight.members["pursuer"].Wish.Distance}; got[0] != best || got[1] != best {
		t.Errorf("the two were worked out wanting each other at %v, want both at the best distance of a fist, %v", got, best)
	}
	if runner, pursuer := fight.Plane.Going(ctx, "runner"), fight.Plane.Going(ctx, "pursuer"); runner.X >= 0 || pursuer.X <= 0 {
		t.Errorf("3 m apart and both wanting to fight, the two go %+v and %+v, want towards each other", runner, pursuer)
	}
	later := *ctx
	later.now = ctx.now.Add(time.Hour)
	if got := fight.Distance(&later, "runner", "pursuer"); got > 2.5 {
		t.Errorf("the two are on their way to %v m apart, want nearer than they were set down", got)
	}
}

// crippled has both feet of a fighter useless, and healing so that they
// have some use again after lasts.
func crippled(ctx *testContext, x *Fighter, lasts time.Duration) {
	o := x.Object
	cfg, _ := o.bodyConfig(ctx)
	o.Unsafe.BodyParts = map[string]BodyPartState{}
	for id, part := range cfg.Parts {
		if part.Carries {
			_, full := o.partHealth(id, part)
			// A tenth of a part's health over what it has.
			o.Unsafe.BodyParts[id] = BodyPartState{Damage: float32(full * 1.1)}
			o.Unsafe.HealRate = float32(full * 0.1 / part.HealthFraction / lasts.Seconds())
		}
	}
	o.Unsafe.SettledAt = Stamp(ctx.now).Uint64()
}

// One who cannot move until their legs have healed is looked at when
// they have, though nothing else happens in the fight, and is set
// moving then.
func TestOneWhoseLegsHealIsSetMovingWhenTheyCanMove(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"a", "b"}, map[string]string{"a": "b"}, map[string]Point{"b": {X: 8}})
	start := ctx.now
	crippled(ctx, cast["a"], 2*time.Second)
	settled(t, ctx, fight, cast, fightRng())
	if cast["a"].Object.Mobile(ctx) || fight.Plane.Going(ctx, "a") != (Point{}) {
		t.Fatalf("one with no use of their feet can move: the test shows nothing")
	}
	next := fight.Next(ctx, cast)
	if next.Before(start.Add(2*time.Second)) || next.After(start.Add(2100*time.Millisecond)) {
		t.Fatalf("with one whose feet have some use again after 2 s the fight needs attention after %v", next.Sub(start))
	}
	quiet(t, ctx, fight, cast, next)
	if got := fight.Plane.Going(ctx, "a"); !cast["a"].Object.Mobile(ctx) || got.X <= 0 {
		t.Errorf("after %v the one who healed can move: %v, and goes %+v; want them on their way", next.Sub(start), cast["a"].Object.Mobile(ctx), got)
	}
	if got := fight.members["a"].Stirs; !got.IsZero() {
		t.Errorf("one who can move is still waited for, until %v", got.Sub(start))
	}
}

// One who has passed out and comes to as they heal is looked at then.
func TestOneWhoComesToIsLookedAtThen(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"a", "b"}, map[string]string{"a": "b"}, map[string]Point{"b": {X: 8}})
	start, o := ctx.now, cast["a"].Object
	cfg, _ := o.bodyConfig(ctx)
	for id, part := range cfg.Parts {
		if part.Parent == "" {
			_, full := o.partHealth(id, part)
			o.Unsafe.BodyParts = map[string]BodyPartState{id: {Damage: float32(full * 1.1)}}
			o.Unsafe.HealRate, o.Unsafe.SettledAt = float32(full*0.1/part.HealthFraction), Stamp(ctx.now).Uint64()
		}
	}
	settled(t, ctx, fight, cast, fightRng())
	next := fight.Next(ctx, cast)
	if !o.Unconscious(ctx) || next.Before(start.Add(time.Second)) || next.After(start.Add(1100*time.Millisecond)) {
		t.Fatalf("one who is out: %v, to come to after 1 s, has the fight need attention after %v", o.Unconscious(ctx), next.Sub(start))
	}
	quiet(t, ctx, fight, cast, next)
	if got := fight.Plane.Going(ctx, "a"); o.Unconscious(ctx) || got.X <= 0 {
		t.Errorf("after %v the one who was out is still out: %v, and goes %+v; want them up and on their way", next.Sub(start), o.Unconscious(ctx), got)
	}
}

// One who flees and is let go by the hand that held them fast is free
// to flee in the same settling, whichever of the two joined first.
func TestOneWhoIsLetGoFleesAtOnceWhoeverJoinedFirst(t *testing.T) {
	for _, order := range [][]string{{"runner", "holder"}, {"holder", "runner"}} {
		ctx, fight, cast := melee(t, order, map[string]string{"holder": "runner"}, map[string]Point{"holder": {X: 0.5}})
		cast["holder"].Uses = map[string]string{"rightHand": "grab"}
		cast["runner"].Flees, cast["runner"].Margin = true, 20
		cast["runner"].Object.Unsafe.Effects = map[string]Effect{Held + "/holder/rightHand": {ConfigID: Held, Strength: 1}}
		settled(t, ctx, fight, cast, fightRng())
		if fight.members["runner"].Fleeing {
			t.Fatalf("%v: one who is held fast flees: the test shows nothing", order)
		}
		ctx.now = ctx.now.Add(10 * time.Millisecond)
		cast["holder"].Aims = map[string]string{}
		fight.Changed()
		events := fight.Settle(ctx, cast, fightRng())
		if len(events) != 1 || events[0] != (GotClear{Fighter: "runner"}) || !fight.members["runner"].Fleeing {
			t.Errorf("%v: the holder gave up and this happened: %+v, with the runner fleeing: %v; want the runner clear", order, events, fight.members["runner"].Fleeing)
		}
	}
}

// While footwork decides how somebody moves, the one they struggle
// with is the one they move for and face, whatever they want next: a
// blow from that one comes from in front.
func TestOneInAStruggleFacesTheOneTheyStruggleWith(t *testing.T) {
	reach := fist(t, kitContext()).Reach(kitContext())
	ctx, fight, cast := melee(t, []string{"runner", "pursuer", "c"}, map[string]string{"pursuer": "runner"}, map[string]Point{"pursuer": {X: reach * 0.7}, "c": {X: -3}})
	runner := cast["runner"]
	runner.Flees, runner.Margin = true, 20
	runner.Object.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: 60, Theoretical: 60}
	settled(t, ctx, fight, cast, fightRng())
	over := fight.Plane["runner"].Contest
	if !fight.Plane.Contested(ctx, "runner") {
		t.Fatalf("footwork did not decide between the two: the test shows nothing")
	}
	ctx.now = ctx.now.Add(10 * time.Millisecond)
	runner.Flees, runner.Aims = false, map[string]string{"rightHand": "c"}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Partner(ctx, cast, "runner"); got != "pursuer" {
		t.Errorf("turned to another in a struggle, the runner moves for %q, want for the one they struggle with until its time is up", got)
	}
	if got, _ := sideOf(t, ctx, fight, cast, "pursuer"); math.Abs(got) > 1e-9 {
		t.Errorf("a blow of the one they struggle with comes from %v round, want from in front", got)
	}
	ctx.now = over
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Partner(ctx, cast, "runner"); got != "c" {
		t.Errorf("when the time of the struggle is up the runner moves for %q, want for the one they turned to", got)
	}
}

// What footwork decided for two must end for both at once: working one
// of them out anew while it stands for them is a fault in the Fight,
// and is not passed over.
func TestWorkingOutOneOfAStruggleAnewIsRefused(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	ctx.now = ctx.now.Add(20 * time.Millisecond)
	fight.Plane.release("runner")
	fight.members["runner"].Look = ctx.now
	fight.Changed()
	defer func() {
		if recover() == nil {
			t.Errorf("the pursuer was worked out anew as the runner's partner while footwork decided for them")
		}
	}()
	fight.Settle(ctx, cast, fightRng())
}

// When a hold ends is told as it stands when the fight is settled: also
// when settling itself let go of it, or it was changed for a longer or
// a shorter one.
func TestWhenAHoldEndsIsKeptTrue(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	start, b := ctx.now, cast["b"].Object
	hold := func(lasts time.Duration) {
		b.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.2, ExpiresAt: Stamp(start.Add(lasts)).Uint64()}}
		fight.Changed()
		settled(t, ctx, fight, cast, fightRng())
	}
	for _, lasts := range []time.Duration{300 * time.Millisecond, 900 * time.Millisecond, 100 * time.Millisecond} {
		hold(lasts)
		if got := fight.members["b"].Slows; !got.Equal(start.Add(lasts)) {
			t.Errorf("held for %v, the fight has the hold end after %v", lasts, got.Sub(start))
		}
		if got := fight.Next(ctx, cast); got.After(start.Add(lasts)) {
			t.Errorf("held for %v, the fight needs attention after %v, want no later than when the hold ends", lasts, got.Sub(start))
		}
	}
	// The hand gives up, and settling lets go.
	ctx.now = start.Add(10 * time.Millisecond)
	cast["a"].Aims = map[string]string{}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.members["b"].Slows; len(b.Unsafe.Effects) != 0 || !got.IsZero() {
		t.Errorf("let go as the fight was settled, b is under %+v and the fight has a hold end after %v, want none", b.Unsafe.Effects, got.Sub(start))
	}
}

// One who passes out in a struggle is out of it: the other does not go
// on giving ground to somebody helpless, and is worked out anew.
func TestOneWhoPassesOutIsOutOfTheirStruggle(t *testing.T) {
	ctx, fight, cast, _ := winningOut(t)
	ctx.now = ctx.now.Add(20 * time.Millisecond)
	o := cast["runner"].Object
	cfg, _ := o.bodyConfig(ctx)
	for id, part := range cfg.Parts {
		if part.Parent == "" {
			_, full := o.partHealth(id, part)
			o.Unsafe.BodyParts = map[string]BodyPartState{id: {Damage: float32(full)}}
		}
	}
	fight.Changed()
	settled(t, ctx, fight, cast, fightRng())
	if !o.Unconscious(ctx) {
		t.Fatalf("the runner has not passed out: the test shows nothing")
	}
	for _, id := range []string{"runner", "pursuer"} {
		if fight.Plane.Contested(ctx, id) {
			t.Errorf("footwork still decides for the %s, with the runner passed out", id)
		}
	}
	if got := fight.Plane.Going(ctx, "runner"); got != (Point{}) || fight.Plane["runner"].Stopped {
		t.Errorf("the runner who passed out goes %+v, stopped on their way: %v; want them standing with nowhere to go", got, fight.Plane["runner"].Stopped)
	}
	if got := fight.Plane["pursuer"]; got.Since != ctx.now {
		t.Errorf("the pursuer goes %+v, want worked out anew from now", got)
	}
}

// The attacker's speed is acted on as their blow lands too, and so is
// the holder's as they let go: a hold can slow the one who holds.
func TestHoldingThatSlowsTheHolderIsActedOnAtOnce(t *testing.T) {
	ctx, fight, cast := melee(t, []string{"a", "b", "c"}, map[string]string{"a": "c", "b": "c"}, map[string]Point{"b": {Y: 0.5}, "c": {X: 30}})
	cast["a"].Uses = map[string]string{"leftHand": "grab"}
	cast["a"].Aims["leftHand"] = "b"
	cfg, _ := ctx.ServerConfig().GetEffect(Holding)
	cfg.Slows = 1
	ctx.config.SetEffect(Holding, cfg)
	rng := fightRng()
	settled(t, ctx, fight, cast, rng)
	a := cast["a"].Object
	for range 200 {
		ctx.now = ctx.now.Add(time.Millisecond)
		fight.Put("b", fight.Plane.At(ctx, "a").plus(Point{Y: 0.5}))
		settled(t, ctx, fight, cast, rng)
		before := fight.Plane["a"]
		if before.Left != 1 || fight.Plane.Going(ctx, "a").X <= 0 {
			t.Fatalf("a goes %+v, want on their way to c with all their speed: the test shows nothing", before)
		}
		fight.Strike(ctx, cast, "a", "leftHand", rng)
		left := a.going(ctx)
		if left == 1 {
			continue
		}
		if got := fight.Plane["a"]; got.Since != ctx.now || got.Left != left && !got.Stopped {
			t.Errorf("slowed to %v of their speed by their own hold, a goes %+v as the blow has landed, want by that share from now", left, got)
		}
		settled(t, ctx, fight, cast, rng)
		ctx.now = ctx.now.Add(time.Millisecond)
		fight.Leave(ctx, cast, "b")
		if got := fight.Plane["a"]; a.going(ctx) != 1 || got.Since != ctx.now || got.Left != 1 || got.Stopped {
			t.Errorf("with the one they held gone, a has %v of their speed and goes %+v, want with all of it from now", a.going(ctx), got)
		}
		return
	}
	t.Fatalf("no grab took hold in 200 tries: the test shows nothing")
}

// A blow landed from outside the fight's own times finds bodies that
// were not brought up to date: what healing has given back by then is
// not taken for something the blow did, and sets nothing to be worked
// out.
func TestABlowLandedByHandDoesNotTakeHealingForAChangeOfSpeed(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	cast["a"].Uses = nil
	for _, id := range []string{"a", "b"} {
		o := cast[id].Object
		cfg, _ := o.bodyConfig(ctx)
		_, full := o.partHealth("leftFoot", cfg.Parts["leftFoot"])
		o.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Damage: float32(full / 2)}}
		o.Unsafe.HealRate, o.Unsafe.SettledAt = float32(full/cfg.Parts["leftFoot"].HealthFraction/100), Stamp(ctx.now).Uint64()
	}
	cast["a"].Aims["leftHand"] = "c"
	rng := fightRng()
	settled(t, ctx, fight, cast, rng)
	for range 50 {
		ctx.now = ctx.now.Add(time.Millisecond)
		fight.Put("a", fight.Plane.At(ctx, "b").plus(Point{Y: 0.5}))
		settled(t, ctx, fight, cast, rng)
		looked := looks(fight, "a", "b")
		ctx.now = ctx.now.Add(50 * time.Millisecond)
		events := fight.Strike(ctx, cast, "a", "rightHand", rng)
		struck, ok := events[0].(Struck)
		if !ok {
			t.Fatalf("the blow gave %+v", events)
		}
		if struck.Result.Part == "leftFoot" || struck.Result.Part == "rightFoot" || struck.Result.Part == "leftLeg" || struck.Result.Part == "rightLeg" {
			continue
		}
		if got := looks(fight, "a", "b"); !got[0].Equal(looked[0]) || !got[1].Equal(looked[1]) {
			t.Fatalf("a blow to the %q of one whose foot heals has the two looked at again at %v, was %v", struck.Result.Part, got, looked)
		}
	}
}

// One who stands where they want to be and is slowed, but can still
// move, has nothing to be worked out: only one who is on their way, or
// whose being able to move has changed, is looked at for it.
func TestOneWhoStandsAndIsSlowedIsNotWorkedOutAnew(t *testing.T) {
	ctx, fight, cast, _ := atRest(t)
	cast["a"].Object.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Severed: true}}
	p := fight.pass(cast)
	p.pace(ctx, p.by["a"])
	if got := looks(fight, "a", "b"); !got[0].IsZero() || !got[1].IsZero() {
		t.Errorf("after one who stands lost a foot the two are looked at again at %v, want never", got)
	}
	cast["a"].Object.Unsafe.BodyParts["rightFoot"] = BodyPartState{Severed: true}
	p.pace(ctx, p.by["a"])
	if got := looks(fight, "a", "b"); !got[0].Equal(ctx.now) || !got[1].Equal(ctx.now) {
		t.Errorf("after one who stands lost both feet the two are looked at again at %v, want now: they can no longer move", got)
	}
}
