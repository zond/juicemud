package structs

import (
	"maps"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// brawler is a person who fights with their fists.
func brawler(id string) *Fighter {
	o := fighter(id, 10, map[string]float32{"unarmed": 10})
	o.Unsafe.BodyConfigID = "humanoid"
	return &Fighter{Object: o}
}

// brawl is a fight of two brawlers who aim their right fists at each
// other, not yet worked out.
func brawl(t *testing.T) (ctx *testContext, fight *Fight, a, b *Fighter) {
	t.Helper()
	ctx = kitContext().(*testContext)
	fight, a, b = NewFight(ctx), brawler("a"), brawler("b")
	a.Aims, b.Aims = map[string]*Fighter{"rightHand": b}, map[string]*Fighter{"rightHand": a}
	fight.Join(a)
	fight.Join(b)
	return ctx, fight, a, b
}

// fightRng is an rng with a fixed seed.
func fightRng() *rand.Rand {
	return rand.New(rand.NewPCG(1, 1))
}

// played has a fight go on from its own times until seen says to stop,
// and fails the test after a hundred game seconds.
func played(t *testing.T, ctx *testContext, fight *Fight, rng *rand.Rand, seen func(FightEvent) bool) {
	t.Helper()
	end := ctx.now.Add(100 * time.Second)
	for {
		at := fight.Next(ctx)
		if at.IsZero() || at.After(end) {
			t.Fatalf("the fight next needs attention at %v, want what the test waits for within 100 s", at)
		}
		ctx.now = at
		for _, event := range fight.Advance(ctx, rng) {
			if seen(event) {
				return
			}
		}
	}
}

func TestAFightIsWorkedOutBeforeAnythingHappensInIt(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	if got := fight.Next(ctx); !got.Equal(ctx.now) {
		t.Fatalf("a new fight next needs attention at %v, want now", got)
	}
	if got := fight.Advance(ctx, fightRng()); len(got) != 0 {
		t.Fatalf("working a fight out made %+v happen", got)
	}
	if a.Lead != "rightHand" || a.Targets["rightHand"] != b || len(a.Attacks) != 1 || fight.Partner(ctx, a) != b {
		t.Errorf("one who aims their right fist leads with %q at %v with %d attacks", a.Lead, a.Targets, len(a.Attacks))
	}
	// Nobody said where they come in: the rules' distance apart.
	if got, want := fight.Distance(ctx, a, b), ctx.config.GetCombatRules().Start; math.Abs(got-want) > 1e-9 {
		t.Errorf("the two came in %v m apart, want the %v of the combat rules", got, want)
	}
	// They walk up to each other, and that is looked at later.
	if got := fight.Plane.Going(ctx, "a"); got == (Point{}) {
		t.Errorf("one with the target out of reach stands")
	}
	if got := fight.Next(ctx); !got.After(ctx.now) {
		t.Errorf("the fight that was just worked out next needs attention at %v, want later", got.Sub(ctx.now))
	}
}

func TestAFightDrivenFromItsOwnTimesIsFoughtToTheEnd(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	struck := 0
	var dead *Fighter
	played(t, ctx, fight, rng, func(event FightEvent) bool {
		switch e := event.(type) {
		case Struck:
			struck++
			if e.Attacker == e.Defender || (e.Attacker != a && e.Attacker != b) || e.Part != "rightHand" {
				t.Errorf("a blow was struck by %v at %v with the %s", e.Attacker, e.Defender, e.Part)
			}
			if !e.Result.OutOfReach && e.Distance > e.Attack.Range(ctx) {
				t.Errorf("a blow landed from %v m, further than the %v it reaches", e.Distance, e.Attack.Range(ctx))
			}
		case Died:
			dead = e.Fighter
		}
		return dead != nil
	})
	if struck == 0 || !dead.Object.Dead() || dead.Object.Unsafe.Health > 0 {
		t.Fatalf("after %d blows %v died with %v health", struck, dead.Object.Unsafe.ID, dead.Object.Unsafe.Health)
	}
	if _, there := fight.Plane[dead.Object.Unsafe.ID]; there {
		t.Errorf("the dead are still on the plane")
	}
	// The one left aims at nobody who is in the fight, and so attacks
	// nobody: nothing more happens.
	if got := fight.Next(ctx); !got.Equal(ctx.now) {
		t.Fatalf("after a death the fight next needs attention at %v, want now", got)
	}
	fight.Advance(ctx, rng)
	winner := a
	if dead == a {
		winner = b
	}
	if len(winner.Attacks) != 0 || len(winner.Blows) != 0 || !fight.Next(ctx).IsZero() {
		t.Errorf("the one left has %d attacks and %d blows, and the fight next needs attention at %v; want nothing", len(winner.Attacks), len(winner.Blows), fight.Next(ctx))
	}
}

func TestOneWhoBleedsToDeathIsTakenOutAndNoBlowLands(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	fight.Advance(ctx, rng)
	if len(a.Blows) != 1 || len(b.Blows) != 1 {
		t.Fatalf("two in reach of each other have begun %d and %d blows", len(a.Blows), len(b.Blows))
	}
	ctx.now = fight.Next(ctx)
	b.Object.Unsafe.Health = 0
	got := fight.Advance(ctx, rng)
	if died, ok := got[0].(Died); len(got) != 1 || !ok || died.Fighter != b || !died.Bled {
		t.Errorf("when one had no health left as a blow was due, %+v happened; want only their death by bleeding", got)
	}
}

func TestOneWhoIsClearIsReportedOnceAndStaysUntilTheyLeave(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	got := fight.Advance(ctx, rng)
	if clear, ok := got[0].(GotClear); len(got) != 1 || !ok || clear.Fighter != a {
		t.Fatalf("one who flees and came in far from the only fist aimed at them: %+v happened, want that they got clear", got)
	}
	if len(b.Blows) != 0 || fight.Plane.Going(ctx, "b") != (Point{}) || !fight.Next(ctx).Equal(ctx.now) {
		t.Errorf("the fight went on before the one who got clear could be taken out")
	}
	// They are not taken out: the fight goes on with them in it.
	if got := fight.Advance(ctx, rng); len(got) != 0 {
		t.Errorf("one who is clear and stayed was reported again: %+v", got)
	}
	if fight.Plane.Going(ctx, "b") == (Point{}) {
		t.Errorf("the pursuer of one who stayed stands")
	}
	fight.Leave(a)
	if _, there := fight.Plane["a"]; there || !fight.Next(ctx).Equal(ctx.now) {
		t.Errorf("one who left is on the plane: %v, and the fight next needs attention at %v, want now", there, fight.Next(ctx))
	}
	fight.Advance(ctx, rng)
	if len(b.Attacks) != 0 {
		t.Errorf("the one left attacks somebody who is not in the fight")
	}
}

func TestOneWhoIsHeldAgainIsReportedClearAgain(t *testing.T) {
	ctx, fight, a, _ := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	fight.Advance(ctx, rng)
	fight.Advance(ctx, rng)
	// The pursuer is put next to them, and then far off again.
	for _, at := range []float64{0.5, 50} {
		fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: at}}
		fight.Changed()
		got := fight.Advance(ctx, rng)
		if clear := len(got) == 1; clear != (at == 50) {
			t.Errorf("with the pursuer %v m off, %+v happened", at, got)
		}
	}
}

func TestAChangeIsWorkedOutAtOnce(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	fight.Advance(ctx, rng)
	if len(a.Blows) != 1 {
		t.Fatalf("one in reach of their target has begun %d blows", len(a.Blows))
	}
	// The part is aimed at nobody any more.
	delete(a.Aims, "rightHand")
	if fight.Next(ctx).Equal(ctx.now) {
		t.Fatalf("the fight needs attention now before it was told of a change")
	}
	fight.Changed()
	if !fight.Next(ctx).Equal(ctx.now) {
		t.Fatalf("the fight was told of a change and next needs attention at %v, want now", fight.Next(ctx))
	}
	fight.Advance(ctx, rng)
	if len(a.Attacks) != 0 || len(a.Blows) != 0 || a.Lead != "" || fight.Partner(ctx, a) != nil {
		t.Errorf("one who aims at nobody has %d attacks and %d blows, and moves for %v", len(a.Attacks), len(a.Blows), fight.Partner(ctx, a))
	}
	if len(b.Blows) != 1 {
		t.Errorf("the other gave up their blow for it")
	}
}

func TestAnAimAtOneWhoIsNotInTheFightIsNone(t *testing.T) {
	ctx, fight, a, _ := brawl(t)
	a.Aims["rightHand"] = brawler("c")
	if got := fight.Advance(ctx, fightRng()); len(got) != 0 || len(a.Attacks) != 0 {
		t.Errorf("one who aims at somebody outside the fight has %d attacks, and %+v happened", len(a.Attacks), got)
	}
}

func TestAPartThatTurnsToAnotherLetsGoAndGivesUpItsBlow(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	c := brawler("c")
	fight.Join(c)
	a.Uses = map[string]string{"rightHand": "grab"}
	for id, at := range map[string]float64{"a": 0, "b": 0.5, "c": -0.5} {
		fight.Plane[id] = Place{At: Point{X: at}}
	}
	fight.Advance(ctx, rng)
	hold, holding := Held+"/a/rightHand", "holding/rightHand/on/b"
	b.Object.Unsafe.Effects = map[string]Effect{hold: {ConfigID: Held, Strength: 0.3}}
	a.Object.Unsafe.Effects = map[string]Effect{holding: {ConfigID: Holding, Strength: 0.3, Spares: "b"}}
	began := a.Blows["rightHand"]
	if began.Lands.IsZero() {
		t.Fatalf("a hand that grabs one in reach has begun no blow")
	}
	// Worked out again with nothing changed, it holds on.
	ctx.now = ctx.now.Add(time.Millisecond)
	fight.Changed()
	fight.Advance(ctx, rng)
	if len(b.Object.Unsafe.Effects) != 1 || len(a.Object.Unsafe.Effects) != 1 || a.Blows["rightHand"] != began {
		t.Fatalf("a hand that kept its target let go or gave up its blow")
	}
	a.Aims["rightHand"] = c
	fight.Changed()
	fight.Advance(ctx, rng)
	if len(b.Object.Unsafe.Effects) != 0 || len(a.Object.Unsafe.Effects) != 0 {
		t.Errorf("a hand that turned to another left %+v on the one it held and %+v on its holder", b.Object.Unsafe.Effects, a.Object.Unsafe.Effects)
	}
	if got := a.Blows["rightHand"]; got == began || a.Targets["rightHand"] != c {
		t.Errorf("a hand that turned to another goes on with the blow it had begun")
	}
}

func TestOneWhoLeavesLetsGo(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	a.Uses = map[string]string{"rightHand": "grab"}
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	fight.Advance(ctx, fightRng())
	b.Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	fight.Leave(a)
	if len(b.Object.Unsafe.Effects) != 0 {
		t.Errorf("one who left the fight still holds: %+v", b.Object.Unsafe.Effects)
	}
}

func TestStrikeLandsABlowNow(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	fight.Advance(ctx, rng)
	a.Moved = 3
	got := fight.Strike(ctx, a, "rightHand", rng)
	struck, ok := got[0].(Struck)
	if !ok || struck.Attacker != a || struck.Defender != b || struck.Part != "rightHand" || struck.Result.OutOfReach || struck.Result.Force == 0 {
		t.Fatalf("a blow that was landed by hand gave %+v", got)
	}
	if len(a.Blows) != 0 || a.Moved != 0 || !fight.Next(ctx).Equal(ctx.now) {
		t.Errorf("after the blow %d are on their way, the attacker has moved %v m, and the fight next needs attention at %v", len(a.Blows), a.Moved, fight.Next(ctx))
	}
	// From out of reach it falls short, and is a blow all the same.
	fight.Advance(ctx, rng)
	fight.Plane["b"] = Place{At: Point{X: 30}}
	got = fight.Strike(ctx, a, "rightHand", rng)
	if struck := got[0].(Struck); len(got) != 1 || !struck.Result.OutOfReach || struck.Distance != 30 {
		t.Errorf("a blow from 30 m gave %+v, want one that fell short", got)
	}
}

func TestWhatWasReadyBeforeTheFightLandsAtOnce(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	a.Drawn = true
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	fight.Advance(ctx, rng)
	if got := a.Blows["rightHand"]; !got.Lands.Equal(ctx.now) || got.Took != 0 {
		t.Fatalf("the first blow of one who came ready lands %v from now", got.Lands.Sub(ctx.now))
	}
	if got := b.Blows["rightHand"]; !got.Lands.After(ctx.now) {
		t.Errorf("the first blow of one who did not come ready lands at once")
	}
	if got := fight.Next(ctx); !got.Equal(ctx.now) {
		t.Fatalf("with a blow landing now the fight next needs attention at %v", got.Sub(ctx.now))
	}
	if got := fight.Advance(ctx, rng); len(got) == 0 {
		t.Fatalf("the blow that was ready did not land")
	}
	fight.Advance(ctx, rng)
	if got := a.Blows["rightHand"]; !got.Lands.After(ctx.now) {
		t.Errorf("the second blow lands at once too")
	}
}

func TestEnterSaysWhereAFighterComesOntoThePlane(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	var asked [][2]*Fighter
	fight.Enter = func(_ Context, who, toward *Fighter) {
		asked = append(asked, [2]*Fighter{who, toward})
		fight.Plane[who.Object.Unsafe.ID] = Place{At: Point{Y: float64(len(asked))}}
	}
	fight.Advance(ctx, fightRng())
	if len(asked) != 2 || asked[0] != [2]*Fighter{a, b} || asked[1] != [2]*Fighter{b, a} {
		t.Fatalf("the fighters were brought in as %v, want each once, to fight the other", asked)
	}
	if a.At != (Point{Y: 1}) || b.At != (Point{Y: 2}) || fight.Distance(ctx, a, b) != 1 {
		t.Errorf("the two are at %+v and %+v, want where they were put", a.At, b.At)
	}
}

func TestThoseWhoAimAtOneWhoFleesHoldThemUntilTheyAreClear(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	c := brawler("c")
	c.Aims = map[string]*Fighter{"rightHand": a}
	fight.Join(c)
	a.Flees, a.Margin = true, 10
	for id, at := range map[string]float64{"a": 0, "b": 3, "c": -2} {
		fight.Plane[id] = Place{At: Point{X: at}}
	}
	fight.Advance(ctx, fightRng())
	if got := fight.Pursuers(ctx, a); len(got) != 2 || got[0] != c || got[1] != b {
		t.Errorf("the pursuers of one with a fist aimed at them from 2 m and from 3 m are %v, want the nearest first", got)
	}
	if got := fight.Partner(ctx, a); got != c || !a.Fleeing || len(a.Attacks) != 0 {
		t.Errorf("one who flees runs from %v, fleeing %v, with %d attacks; want from the nearest, attacking nobody", got, a.Fleeing, len(a.Attacks))
	}
	// Far enough from one of them, only the other holds them.
	fight.Plane["b"] = Place{At: Point{X: 30}}
	if got := fight.Holding(ctx, a); len(got) != 1 || got[0] != c {
		t.Errorf("30 m from the one and 2 m from the other, one who flees is held by %v", got)
	}
}

// fistsApart puts the two brawlers of a brawl where each reaches the other.
func fistsApart(fight *Fight) {
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
}

func TestAFightWithNothingToDoNeverNeedsAttention(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	a.Aims, b.Aims = nil, nil
	fight.Advance(ctx, fightRng())
	if got := fight.Next(ctx); !got.IsZero() {
		t.Fatalf("a fight in which nobody aims at anybody next needs attention at %v, want never", got)
	}
	// Until it is told of something.
	a.Aims = map[string]*Fighter{"rightHand": b}
	fight.Changed()
	if got := fight.Next(ctx); !got.Equal(ctx.now) {
		t.Errorf("told of a change, the fight next needs attention at %v, want now", got)
	}
}

func TestOneWhoJoinsDeadIsTakenOutAndStrikesNobody(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	a.Object.Unsafe.Health = 0
	got := fight.Advance(ctx, rng)
	if died, ok := got[0].(Died); len(got) != 1 || !ok || died.Fighter != a || died.Bled {
		t.Fatalf("with one dead on joining, %+v happened; want only their death, not by bleeding", got)
	}
	if _, there := fight.Plane["a"]; there || len(a.Blows) != 0 || len(a.Attacks) != 0 {
		t.Errorf("the dead one is on the plane: %v, with %d attacks and %d blows", there, len(a.Attacks), len(a.Blows))
	}
	if got := fight.Advance(ctx, rng); len(got) != 0 || len(b.Blows) != 0 {
		t.Errorf("after the dead one was taken out %+v happened, and the other began %d blows", got, len(b.Blows))
	}
}

func TestOneWhoJoinsAgainHasDoneNothingInTheFight(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	if got := fight.Advance(ctx, rng); len(got) != 1 {
		t.Fatalf("one who flees and came in far off: %+v happened, want that they got clear", got)
	}
	// With more room to win they are held, and run.
	a.Margin = 10
	fight.Changed()
	fight.Advance(ctx, rng)
	ctx.now = ctx.now.Add(time.Second)
	fight.Advance(ctx, rng)
	if a.Moved == 0 || a.Wish == (Wish{}) || a.Keep.IsZero() {
		t.Fatalf("one who ran for a second has moved %v m, wishes %+v and keeps until %v: the test shows nothing", a.Moved, a.Wish, a.Keep)
	}
	// Clear again, so that they leave as one who was reported clear.
	a.Margin = 1
	fight.Changed()
	if got := fight.Advance(ctx, rng); len(got) != 1 {
		t.Fatalf("one who ran for a second and needs 1 m of room: %+v happened, want that they got clear", got)
	}
	fight.Leave(a)
	fight.Join(a)
	if a.Moved != 0 || a.Wish != (Wish{}) || !a.Look.IsZero() || !a.Keep.IsZero() || a.Turned || a.Fleeing || a.Lead != "" || a.At != (Point{}) {
		t.Errorf("one who joined again is left with %+v from before", *a)
	}
	if !a.Flees || a.Margin != 1 || a.Aims["rightHand"] != b || a.Object == nil {
		t.Errorf("one who joined again lost what the caller set: %+v", *a)
	}
	// They come in far off as before, and are reported clear anew.
	if got := fight.Advance(ctx, rng); len(got) != 1 {
		t.Errorf("one who joined again and is clear: %+v happened, want that they got clear", got)
	}
}

func TestOneWhoLeavesIsLetGoOfAtOnceAndNotWrittenToAgain(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	a.Uses = map[string]string{"rightHand": "grab"}
	fight.Advance(ctx, rng)
	b.Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	a.Object.Unsafe.Effects = map[string]Effect{"holding/rightHand/on/b": {ConfigID: Holding, Strength: 0.3, Spares: "b"}}
	fight.Leave(b)
	if len(b.Object.Unsafe.Effects) != 0 || len(a.Object.Unsafe.Effects) != 0 {
		t.Errorf("after the one held left, they are under %+v and the holder under %+v", b.Object.Unsafe.Effects, a.Object.Unsafe.Effects)
	}
	if got := fight.Strike(ctx, a, "rightHand", rng); got != nil {
		t.Errorf("a blow at one who left gave %+v", got)
	}
	// What they come under afterwards is not the fight's to end.
	later := map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	b.Object.Unsafe.Effects = maps.Clone(later)
	fight.Advance(ctx, rng)
	if _, there := fight.Plane["b"]; there || !maps.Equal(b.Object.Unsafe.Effects, later) {
		t.Errorf("the fight went on to put one who left on the plane: %v, or to end their effects: %+v", there, b.Object.Unsafe.Effects)
	}
	if len(a.Blows) != 0 || len(a.Attacks) != 0 {
		t.Errorf("the one left goes on with %d blows and %d attacks at one who left", len(a.Blows), len(a.Attacks))
	}
}

func TestOnlyThoseInTheFightStrikeAndAreMeasured(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	fight.Advance(ctx, rng)
	if got := fight.Strike(ctx, a, "leftHand", rng); got != nil {
		t.Errorf("a blow with a part that does not attack gave %+v", got)
	}
	fight.Leave(a)
	if got := fight.Strike(ctx, a, "rightHand", rng); got != nil {
		t.Errorf("a blow by one who left gave %+v", got)
	}
	if b.Object.Unsafe.Health != b.Object.Unsafe.MaxHealth {
		t.Errorf("one who left hurt somebody")
	}
	if got := fight.Distance(ctx, b, a); !math.IsInf(got, 1) {
		t.Errorf("it is %v m to one who left, want without end", got)
	}
	if got := fight.Distance(ctx, brawler("c"), b); !math.IsInf(got, 1) {
		t.Errorf("it is %v m from one who never joined, want without end", got)
	}
	if len(fight.Plane) != 1 {
		t.Errorf("asking put somebody on the plane: %+v", fight.Plane)
	}
}

func TestABlowUnderWayKnowsItsItemThoughItIsLoadedAnew(t *testing.T) {
	ctx, fight, a, _ := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	sword := func(id string) *Object {
		return &Object{Unsafe: &ObjectDO{ID: id, Health: 10, MaxHealth: 10, BodyConfigID: "object", WeaponConfigID: "sword"}}
	}
	a.Held = map[string]*Object{"rightHand": sword("sword")}
	fight.Advance(ctx, rng)
	began := a.Blows["rightHand"]
	if began.Lands.IsZero() || began.With != "sword" {
		t.Fatalf("one with a sword in reach of their target has begun %+v", began)
	}
	again := func(item *Object) Swing {
		ctx.now = ctx.now.Add(time.Millisecond)
		a.Held["rightHand"] = item
		fight.Changed()
		fight.Advance(ctx, rng)
		return a.Blows["rightHand"]
	}
	if got := again(sword("sword")); got != began {
		t.Errorf("with the sword loaded anew the blow became %+v, want the %+v that was under way", got, began)
	}
	if got := again(sword("another")); got == began || got.With != "another" {
		t.Errorf("with another sword in the hand the blow is %+v, want a new one", got)
	}
}

func TestOneWhoIsClearAndStaysIsHeldAnewAtTheMargin(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 5
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 50}}
	if got := fight.Advance(ctx, rng); len(got) != 1 {
		t.Fatalf("one who flees 50 m off: %+v happened, want that they got clear", got)
	}
	end := ctx.now.Add(100 * time.Second)
	for len(fight.Holding(ctx, a)) == 0 {
		at := fight.Next(ctx)
		if at.IsZero() || at.After(end) {
			t.Fatalf("the pursuer never came to hold the one who stayed")
		}
		ctx.now = at
		fight.Advance(ctx, rng)
	}
	held := 5 + b.reach(ctx)
	if got := fight.Distance(ctx, a, b); got > held || got < held-0.01 {
		t.Errorf("one who stayed was seen to be held anew at %v m, want as the pursuer came within %v m", got, held)
	}
}

func TestOneWhoFleesKeepsAPursuerWhoMovesForSomebodyElse(t *testing.T) {
	ctx, fight, a, b := brawl(t)
	c, d := brawler("c"), brawler("d")
	c.Aims = map[string]*Fighter{"rightHand": a, "leftHand": d}
	fight.Join(c)
	fight.Join(d)
	a.Flees, a.Margin = true, 10
	place := func(at map[string]float64) {
		for id, x := range at {
			fight.Plane[id] = Place{At: Point{X: x}}
		}
		fight.Changed()
		fight.Advance(ctx, fightRng())
	}
	place(map[string]float64{"a": 0, "b": 3, "c": -2, "d": -3})
	if c.Targets[c.Lead] != d || fight.Partner(ctx, a) != c {
		t.Fatalf("the nearest pursuer leads with the %s and the one who flees runs from the nearest: %v; the test shows nothing", c.Lead, fight.Partner(ctx, a) == c)
	}
	// The other is put nearer within the time the first is kept for.
	place(map[string]float64{"a": 0, "b": 1, "c": -2})
	if got := fight.Partner(ctx, a); got != c {
		t.Errorf("with another pursuer nearer at once, one who flees runs from %v, want still from the first", got.Object.Unsafe.ID)
	}
	ctx.now = a.Keep
	place(map[string]float64{"a": 0, "b": 1, "c": -2})
	if got := fight.Partner(ctx, a); got != b {
		t.Errorf("when the time they keep a pursuer for is up, one who flees runs from %v, want from the nearest", got.Object.Unsafe.ID)
	}
}

func TestBlowsDueAtOnceLandInAnOrderTheRngPicks(t *testing.T) {
	rng := fightRng()
	first := map[string]int{}
	for range 40 {
		ctx, fight, a, b := brawl(t)
		a.Drawn, b.Drawn = true, true
		fistsApart(fight)
		fight.Advance(ctx, rng)
		got := fight.Advance(ctx, rng)
		first[got[0].(Struck).Attacker.Object.Unsafe.ID]++
	}
	if first["a"] < 5 || first["b"] < 5 {
		t.Errorf("of 40 pairs of blows due at once, the first landed was %v; want neither side favoured", first)
	}
}

// knockedOut leaves a fighter passed out: their head has no health
// left.
func knockedOut(t *testing.T, ctx Context, x *Fighter) {
	t.Helper()
	cfg, _ := x.Object.bodyConfig(ctx)
	_, full := x.Object.partHealth("head", cfg.Parts["head"])
	x.Object.Unsafe.BodyParts = map[string]BodyPartState{"head": {Damage: float32(full)}}
	if !x.Object.Unconscious(ctx) {
		t.Fatalf("one with no health left in the head has not passed out")
	}
}

func TestADeathSaysWhetherTheOneWhoDiedWasHelpless(t *testing.T) {
	for _, out := range []bool{false, true} {
		ctx, fight, _, b := brawl(t)
		rng := fightRng()
		fistsApart(fight)
		b.Aims = nil
		if out {
			knockedOut(t, ctx, b)
		}
		b.Object.Unsafe.Health = 0.001
		var died *Died
		played(t, ctx, fight, rng, func(event FightEvent) bool {
			if e, ok := event.(Died); ok {
				died = &e
			}
			return died != nil
		})
		if died.Fighter != b || died.Bled || died.Helpless != out {
			t.Errorf("one killed by a blow while passed out: %v, died as %+v", out, *died)
		}
	}
}

func TestOneWhoPassesOutFromABlowIsReportedOnce(t *testing.T) {
	rng := fightRng()
	passed := 0
	for range 200 {
		ctx, fight, a, b := brawl(t)
		fistsApart(fight)
		fight.Advance(ctx, rng)
		// Any blow to the head is enough, and none kills.
		cfg, _ := b.Object.bodyConfig(ctx)
		_, full := b.Object.partHealth("head", cfg.Parts["head"])
		b.Object.Unsafe.BodyParts = map[string]BodyPartState{"head": {Damage: float32(full) - 1e-3}}
		for blow := range 2 {
			was := b.Object.Unconscious(ctx)
			got := fight.Strike(ctx, a, "rightHand", rng)
			if b.Object.Dead() {
				break
			}
			_, said := got[len(got)-1].(PassedOut)
			if want := !was && b.Object.Unconscious(ctx); said != want || (said && got[1].(PassedOut).Fighter != b) {
				t.Fatalf("blow %d: passed out before %v and after %v, and %+v happened", blow, was, b.Object.Unconscious(ctx), got)
			} else if said {
				passed++
			}
		}
	}
	if passed == 0 {
		t.Fatalf("nobody passed out from a blow in 200 fights: the test shows nothing")
	}
}

func TestAHandThatIsCutOffLetsGoOfWhomItsItemHeld(t *testing.T) {
	rng := fightRng()
	for range 500 {
		ctx, fight, a, b := brawl(t)
		fistsApart(fight)
		rope := &Object{Unsafe: &ObjectDO{ID: "rope", Health: 10, MaxHealth: 10, BodyConfigID: "object", WeaponConfigID: "sword"}}
		b.Held = map[string]*Object{"rightHand": rope}
		fight.Advance(ctx, rng)
		a.Object.Unsafe.Effects = map[string]Effect{Held + "/b/rope": {ConfigID: Held, Strength: 0.3}}
		b.Object.Unsafe.Effects = map[string]Effect{"holding/rope/on/a": {ConfigID: Holding, Strength: 0.3, Spares: "a"}}
		cut := a.Attacks["rightHand"]
		cut.Damage = map[string]float64{"slashing": 1e6}
		a.Attacks["rightHand"] = cut
		struck := fight.Strike(ctx, a, "rightHand", rng)[0].(Struck)
		cfg, _ := b.Object.bodyConfig(ctx)
		if !struck.Result.Severed || b.Object.Dead() || !cfg.Under("rightHand", struck.Result.Part) {
			continue
		}
		// The item is still in the hand: the caller takes it away after.
		if len(a.Object.Unsafe.Effects) != 0 || len(b.Object.Unsafe.Effects) != 0 {
			t.Errorf("with the %s cut off, the one held is under %+v and the holder under %+v", struck.Result.Part, a.Object.Unsafe.Effects, b.Object.Unsafe.Effects)
		}
		return
	}
	t.Fatalf("no blow cut the holding hand off in 500 fights: the test shows nothing")
}
