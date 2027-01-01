package structs

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"
)

// brawler is a person who fights with their fists.
func brawler(id string) *Fighter {
	o := fighter(id, 10, map[string]float32{"unarmed": 10})
	o.Unsafe.BodyConfigID = "humanoid"
	return &Fighter{Object: o}
}

// brawl is a fight of two brawlers, a and b, who aim their right fists
// at each other, not yet settled. cast is what the fight is told of
// them.
func brawl(t *testing.T) (ctx *testContext, fight *Fight, cast map[string]*Fighter, a, b *Fighter) {
	t.Helper()
	ctx = kitContext().(*testContext)
	fight, a, b = NewFight(ctx), brawler("a"), brawler("b")
	a.Aims, b.Aims = map[string]string{"rightHand": "b"}, map[string]string{"rightHand": "a"}
	fight.Join("a")
	fight.Join("b")
	return ctx, fight, map[string]*Fighter{"a": a, "b": b}, a, b
}

// settled has a fight settled that nothing is to come of.
func settled(t *testing.T, ctx Context, fight *Fight, cast map[string]*Fighter, rng *rand.Rand) {
	t.Helper()
	if got := fight.Settle(ctx, cast, rng); len(got) != 0 || !fight.settled {
		t.Fatalf("settling the fight made %+v happen and left it settled: %v, want nothing and settled", got, fight.settled)
	}
}

// fightRng is an rng with a fixed seed.
func fightRng() *rand.Rand {
	return rand.New(rand.NewPCG(1, 1))
}

// played has a fight go on from its own times until seen says to stop,
// and fails the test after a hundred game seconds.
func played(t *testing.T, ctx *testContext, fight *Fight, cast map[string]*Fighter, rng *rand.Rand, seen func(FightEvent) bool) {
	t.Helper()
	end := ctx.now.Add(100 * time.Second)
	for {
		events := fight.Settle(ctx, cast, rng)
		if len(events) == 0 {
			at := fight.Next(ctx, cast)
			if at.IsZero() || at.After(end) {
				t.Fatalf("the fight next needs attention at %v, want what the test waits for within 100 s", at)
			}
			ctx.now = at
			events = fight.Advance(ctx, cast, rng)
		}
		for _, event := range events {
			if seen(event) {
				return
			}
		}
	}
}

func TestAFightIsWorkedOutBeforeAnythingHappensInIt(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	if got := fight.Next(ctx, cast); !got.Equal(ctx.now) {
		t.Fatalf("a new fight next needs attention at %v, want now", got)
	}
	if got := fight.Settle(ctx, cast, fightRng()); len(got) != 0 {
		t.Fatalf("settling a fight made %+v happen", got)
	}
	if a := fight.members["a"]; a.Lead != "rightHand" || a.Targets["rightHand"] != "b" || len(a.Attacks) != 1 || fight.Partner(ctx, cast, "a") != "b" {
		t.Errorf("one who aims their right fist leads with %q at %v with %d attacks", a.Lead, a.Targets, len(a.Attacks))
	}
	// Nobody said where they come in: the rules' distance apart.
	if got, want := fight.Distance(ctx, "a", "b"), ctx.config.GetCombatRules().Start; math.Abs(got-want) > 1e-9 {
		t.Errorf("the two came in %v m apart, want the %v of the combat rules", got, want)
	}
	// They walk up to each other, and that is looked at later.
	if got := fight.Plane.Going(ctx, "a"); got == (Point{}) {
		t.Errorf("one with the target out of reach stands")
	}
	if got := fight.Next(ctx, cast); !got.After(ctx.now) {
		t.Errorf("the fight that was just settled next needs attention at %v, want later", got.Sub(ctx.now))
	}
}

func TestAFightDrivenFromItsOwnTimesIsFoughtToTheEnd(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	rng := fightRng()
	struck := 0
	dead := ""
	played(t, ctx, fight, cast, rng, func(event FightEvent) bool {
		switch e := event.(type) {
		case Struck:
			struck++
			if e.Attacker == e.Defender || (e.Attacker != "a" && e.Attacker != "b") || e.Part != "rightHand" {
				t.Errorf("a blow was struck by %v at %v with the %s", e.Attacker, e.Defender, e.Part)
			}
			if !e.Result.OutOfReach && e.Distance > e.Attack.Range(ctx) {
				t.Errorf("a blow landed from %v m, further than the %v it reaches", e.Distance, e.Attack.Range(ctx))
			}
		case Died:
			dead = e.Fighter
		}
		return dead != ""
	})
	if struck == 0 || !cast[dead].Object.Dead() || cast[dead].Object.Unsafe.Health > 0 {
		t.Fatalf("after %d blows %v died with %v health", struck, dead, cast[dead].Object.Unsafe.Health)
	}
	if _, there := fight.Plane[dead]; there {
		t.Errorf("the dead are still on the plane")
	}
	// The one left aims at nobody who is in the fight, and so attacks
	// nobody: nothing more happens.
	if got := fight.Next(ctx, cast); !got.Equal(ctx.now) {
		t.Fatalf("after a death the fight next needs attention at %v, want now", got)
	}
	settled(t, ctx, fight, cast, rng)
	winner := "a"
	if dead == "a" {
		winner = "b"
	}
	if attacks, blows := fight.members[winner].Attacks, fight.Blows(winner); len(attacks) != 0 || len(blows) != 0 || !fight.Next(ctx, cast).IsZero() {
		t.Errorf("the one left has %d attacks and %d blows, and the fight next needs attention at %v; want nothing", len(attacks), len(blows), fight.Next(ctx, cast))
	}
}

func TestOneWhoBleedsToDeathIsTakenOutAndNoBlowLands(t *testing.T) {
	ctx, fight, cast, _, b := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	settled(t, ctx, fight, cast, rng)
	if mine, theirs := fight.Blows("a"), fight.Blows("b"); len(mine) != 1 || len(theirs) != 1 {
		t.Fatalf("two in reach of each other have begun %d and %d blows", len(mine), len(theirs))
	}
	ctx.now = fight.Next(ctx, cast)
	b.Object.Unsafe.Health = 0
	got := fight.Advance(ctx, cast, rng)
	if died, ok := got[0].(Died); len(got) != 1 || !ok || died.Fighter != "b" || !died.Bled {
		t.Errorf("when one had no health left as a blow was due, %+v happened; want only their death by bleeding", got)
	}
}

func TestOneWhoIsClearIsReportedOnceAndStaysUntilTheyLeave(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	got := fight.Settle(ctx, cast, rng)
	if clear, ok := got[0].(GotClear); len(got) != 1 || !ok || clear.Fighter != "a" {
		t.Fatalf("one who flees and came in far from the only fist aimed at them: %+v happened, want that they got clear", got)
	}
	if len(fight.Blows("b")) != 0 || fight.Plane.Going(ctx, "b") != (Point{}) || !fight.Next(ctx, cast).Equal(ctx.now) {
		t.Errorf("the fight went on before the one who got clear could be taken out")
	}
	// They are not taken out: the fight goes on with them in it.
	if got := fight.Settle(ctx, cast, rng); len(got) != 0 {
		t.Errorf("one who is clear and stayed was reported again: %+v", got)
	}
	if fight.Plane.Going(ctx, "b") == (Point{}) {
		t.Errorf("the pursuer of one who stayed stands")
	}
	// Settled, it is not worked out again until something changes.
	before := fight.Plane["b"]
	ctx.now = ctx.now.Add(time.Millisecond)
	if got := fight.Settle(ctx, cast, rng); got != nil || fight.Plane["b"] != before {
		t.Errorf("settling a fight that was settled made %+v happen, and the pursuer goes %+v, was %+v", got, fight.Plane["b"], before)
	}
	fight.Leave(cast, "a")
	if _, there := fight.Plane["a"]; there || !fight.Next(ctx, cast).Equal(ctx.now) {
		t.Errorf("one who left is on the plane: %v, and the fight next needs attention at %v, want now", there, fight.Next(ctx, cast))
	}
	settled(t, ctx, fight, cast, rng)
	if len(fight.members["b"].Attacks) != 0 {
		t.Errorf("the one left attacks somebody who is not in the fight")
	}
}

func TestOneWhoIsHeldAgainIsReportedClearAgain(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	fight.Settle(ctx, cast, rng)
	settled(t, ctx, fight, cast, rng)
	// The pursuer is put next to them, and then far off again.
	for _, at := range []float64{0.5, 50} {
		fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: at}}
		fight.Changed()
		got := fight.Settle(ctx, cast, rng)
		if clear := len(got) == 1; clear != (at == 50) {
			t.Errorf("with the pursuer %v m off, %+v happened", at, got)
		}
	}
}

func TestAChangeIsWorkedOutAtOnce(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	settled(t, ctx, fight, cast, rng)
	if got := fight.Blows("a"); len(got) != 1 {
		t.Fatalf("one in reach of their target has begun %d blows", len(got))
	}
	// The part is aimed at nobody any more.
	delete(a.Aims, "rightHand")
	if fight.Next(ctx, cast).Equal(ctx.now) {
		t.Fatalf("the fight needs attention now before it was told of a change")
	}
	fight.Changed()
	if !fight.Next(ctx, cast).Equal(ctx.now) {
		t.Fatalf("the fight was told of a change and next needs attention at %v, want now", fight.Next(ctx, cast))
	}
	settled(t, ctx, fight, cast, rng)
	if a := fight.members["a"]; len(a.Attacks) != 0 || len(fight.Blows("a")) != 0 || a.Lead != "" || fight.Partner(ctx, cast, "a") != "" {
		t.Errorf("one who aims at nobody has %d attacks and %d blows, and moves for %q", len(a.Attacks), len(fight.Blows("a")), fight.Partner(ctx, cast, "a"))
	}
	if len(fight.Blows("b")) != 1 {
		t.Errorf("the other gave up their blow for it")
	}
}

func TestAnAimAtOneWhoIsNotInTheFightIsNone(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	a.Aims["rightHand"] = "c"
	cast["c"] = brawler("c")
	if got := fight.Settle(ctx, cast, fightRng()); len(got) != 0 || len(fight.members["a"].Attacks) != 0 {
		t.Errorf("one who aims at somebody outside the fight has %d attacks, and %+v happened", len(fight.members["a"].Attacks), got)
	}
}

func TestAPartThatTurnsToAnotherLetsGoAndGivesUpItsBlow(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	rng := fightRng()
	cast["c"] = brawler("c")
	fight.Join("c")
	a.Uses = map[string]string{"rightHand": "grab"}
	for id, at := range map[string]float64{"a": 0, "b": 0.5, "c": -0.5} {
		fight.Plane[id] = Place{At: Point{X: at}}
	}
	settled(t, ctx, fight, cast, rng)
	hold, holding := Held+"/a/rightHand", "holding/rightHand/on/b"
	b.Object.Unsafe.Effects = map[string]Effect{hold: {ConfigID: Held, Strength: 0.3}}
	a.Object.Unsafe.Effects = map[string]Effect{holding: {ConfigID: Holding, Strength: 0.3, Spares: "b"}}
	began := fight.Blows("a")["rightHand"]
	if began.Lands.IsZero() {
		t.Fatalf("a hand that grabs one in reach has begun no blow")
	}
	// Settled again with nothing changed, it holds on.
	ctx.now = ctx.now.Add(time.Millisecond)
	fight.Changed()
	settled(t, ctx, fight, cast, rng)
	if len(b.Object.Unsafe.Effects) != 1 || len(a.Object.Unsafe.Effects) != 1 || fight.Blows("a")["rightHand"] != began {
		t.Fatalf("a hand that kept its target let go or gave up its blow")
	}
	a.Aims["rightHand"] = "c"
	fight.Changed()
	settled(t, ctx, fight, cast, rng)
	if len(b.Object.Unsafe.Effects) != 0 || len(a.Object.Unsafe.Effects) != 0 {
		t.Errorf("a hand that turned to another left %+v on the one it held and %+v on its holder", b.Object.Unsafe.Effects, a.Object.Unsafe.Effects)
	}
	if got := fight.Blows("a")["rightHand"]; got == began || fight.members["a"].Targets["rightHand"] != "c" {
		t.Errorf("a hand that turned to another goes on with the blow it had begun")
	}
}

func TestOneWhoLeavesLetsGo(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	a.Uses = map[string]string{"rightHand": "grab"}
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	settled(t, ctx, fight, cast, fightRng())
	b.Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	fight.Leave(cast, "a")
	if len(b.Object.Unsafe.Effects) != 0 {
		t.Errorf("one who left the fight still holds: %+v", b.Object.Unsafe.Effects)
	}
}

func TestStrikeLandsABlowNow(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	rng := fightRng()
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	settled(t, ctx, fight, cast, rng)
	me := fight.members["a"]
	me.Moved = 3
	got := fight.Strike(ctx, cast, "a", "rightHand", rng)
	struck, ok := got[0].(Struck)
	if !ok || struck.Attacker != "a" || struck.Defender != "b" || struck.Part != "rightHand" || struck.Result.OutOfReach || struck.Result.Force == 0 {
		t.Fatalf("a blow that was landed by hand gave %+v", got)
	}
	if len(fight.Blows("a")) != 0 || me.Moved != 0 || !fight.Next(ctx, cast).Equal(ctx.now) {
		t.Errorf("after the blow %d are on their way, the attacker has moved %v m, and the fight next needs attention at %v", len(fight.Blows("a")), me.Moved, fight.Next(ctx, cast))
	}
	// From out of reach it falls short, and is a blow all the same.
	settled(t, ctx, fight, cast, rng)
	fight.Plane["b"] = Place{At: Point{X: 30}}
	got = fight.Strike(ctx, cast, "a", "rightHand", rng)
	if struck := got[0].(Struck); len(got) != 1 || !struck.Result.OutOfReach || struck.Distance != 30 {
		t.Errorf("a blow from 30 m gave %+v, want one that fell short", got)
	}
}

func TestWhatWasReadyBeforeTheFightLandsAtOnce(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Drawn = true
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
	settled(t, ctx, fight, cast, rng)
	if got := fight.Blows("a")["rightHand"]; !got.Lands.Equal(ctx.now) || got.Took != 0 {
		t.Fatalf("the first blow of one who came ready lands %v from now", got.Lands.Sub(ctx.now))
	}
	if got := fight.Blows("b")["rightHand"]; !got.Lands.After(ctx.now) {
		t.Errorf("the first blow of one who did not come ready lands at once")
	}
	if got := fight.Next(ctx, cast); !got.Equal(ctx.now) {
		t.Fatalf("with a blow landing now the fight next needs attention at %v", got.Sub(ctx.now))
	}
	if got := fight.Advance(ctx, cast, rng); len(got) == 0 {
		t.Fatalf("the blow that was ready did not land")
	}
	settled(t, ctx, fight, cast, rng)
	if got := fight.Blows("a")["rightHand"]; !got.Lands.After(ctx.now) {
		t.Errorf("the second blow lands at once too")
	}
}

func TestEnterSaysWhereAFighterComesOntoThePlane(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	var asked [][2]string
	fight.Enter = func(_ Context, who, toward string) {
		asked = append(asked, [2]string{who, toward})
		fight.Plane[who] = Place{At: Point{Y: float64(len(asked))}}
	}
	settled(t, ctx, fight, cast, fightRng())
	if len(asked) != 2 || asked[0] != [2]string{"a", "b"} || asked[1] != [2]string{"b", "a"} {
		t.Fatalf("the fighters were brought in as %v, want each once, to fight the other", asked)
	}
	if a, b := fight.members["a"], fight.members["b"]; a.At != (Point{Y: 1}) || b.At != (Point{Y: 2}) || fight.Distance(ctx, "a", "b") != 1 {
		t.Errorf("the two are at %+v and %+v, want where they were put", a.At, b.At)
	}
}

func TestThoseWhoAimAtOneWhoFleesHoldThemUntilTheyAreClear(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	c := brawler("c")
	c.Aims = map[string]string{"rightHand": "a"}
	cast["c"] = c
	fight.Join("c")
	a.Flees, a.Margin = true, 10
	for id, at := range map[string]float64{"a": 0, "b": 3, "c": -2} {
		fight.Plane[id] = Place{At: Point{X: at}}
	}
	settled(t, ctx, fight, cast, fightRng())
	r := fight.pass(cast)
	if got := named(r.pursuers(ctx, r.by["a"])); len(got) != 2 || got[0] != "c" || got[1] != "b" {
		t.Errorf("the pursuers of one with a fist aimed at them from 2 m and from 3 m are %v, want the nearest first", got)
	}
	if got, a := fight.Partner(ctx, cast, "a"), fight.members["a"]; got != "c" || !a.Fleeing || len(a.Attacks) != 0 {
		t.Errorf("one who flees runs from %v, fleeing %v, with %d attacks; want from the nearest, attacking nobody", got, a.Fleeing, len(a.Attacks))
	}
	// Far enough from one of them, only the other holds them.
	fight.Plane["b"] = Place{At: Point{X: 30}}
	if got := fight.Holding(ctx, cast, "a"); len(got) != 1 || got[0] != "c" {
		t.Errorf("30 m from the one and 2 m from the other, one who flees is held by %v", got)
	}
}

// fistsApart puts the two brawlers of a brawl where each reaches the other.
func fistsApart(fight *Fight) {
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 0.5}}
}

func TestAFightWithNothingToDoNeverNeedsAttention(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	a.Aims, b.Aims = nil, nil
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Next(ctx, cast); !got.IsZero() {
		t.Fatalf("a fight in which nobody aims at anybody next needs attention at %v, want never", got)
	}
	// Until it is told of something.
	a.Aims = map[string]string{"rightHand": "b"}
	fight.Changed()
	if got := fight.Next(ctx, cast); !got.Equal(ctx.now) {
		t.Errorf("told of a change, the fight next needs attention at %v, want now", got)
	}
}

func TestOneWhoJoinsDeadIsTakenOutAndStrikesNobody(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	a.Object.Unsafe.Health = 0
	got := fight.Settle(ctx, cast, rng)
	if died, ok := got[0].(Died); len(got) != 1 || !ok || died.Fighter != "a" || died.Bled {
		t.Fatalf("with one dead on joining, %+v happened; want only their death, not by bleeding", got)
	}
	if _, there := fight.Plane["a"]; there || len(fight.Blows("a")) != 0 || fight.members["a"] != nil {
		t.Errorf("the dead one is on the plane: %v, with %d blows, remembered as %+v", there, len(fight.Blows("a")), fight.members["a"])
	}
	if got := fight.Settle(ctx, cast, rng); len(got) != 0 || len(fight.Blows("b")) != 0 {
		t.Errorf("after the dead one was taken out %+v happened, and the other began %d blows", got, len(fight.Blows("b")))
	}
}

func TestOneWhoJoinsAgainHasDoneNothingInTheFight(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 1
	if got := fight.Settle(ctx, cast, rng); len(got) != 1 {
		t.Fatalf("one who flees and came in far off: %+v happened, want that they got clear", got)
	}
	// With more room to win they are held, and run.
	a.Margin = 10
	fight.Changed()
	settled(t, ctx, fight, cast, rng)
	ctx.now = ctx.now.Add(time.Second)
	fight.Advance(ctx, cast, rng)
	was := fight.members["a"]
	if was.Moved == 0 || was.Wish == (Wish{}) || was.Keep.IsZero() {
		t.Fatalf("one who ran for a second has moved %v m, wishes %+v and keeps until %v: the test shows nothing", was.Moved, was.Wish, was.Keep)
	}
	// One who is in the fight and joins stays as they are.
	fight.Join("a")
	if fight.members["a"] != was || len(fight.order) != 2 {
		t.Fatalf("one who was in the fight and joined is remembered anew, among %v", fight.order)
	}
	// Clear again, so that they leave as one who was reported clear.
	a.Margin = 1
	fight.Changed()
	if got := fight.Settle(ctx, cast, rng); len(got) != 1 {
		t.Fatalf("one who ran for a second and needs 1 m of room: %+v happened, want that they got clear", got)
	}
	fight.Leave(cast, "a")
	fight.Join("a")
	if now := fight.members["a"]; now.Moved != 0 || now.Wish != (Wish{}) || !now.Look.IsZero() || !now.Keep.IsZero() || now.Turned || now.Fleeing || now.Lead != "" || now.At != (Point{}) || now.Clear {
		t.Errorf("one who joined again is left with %+v from before", *now)
	}
	if !a.Flees || a.Margin != 1 || a.Aims["rightHand"] != "b" || a.Object == nil {
		t.Errorf("one who joined again lost what the caller set: %+v", *a)
	}
	// They come in far off as before, and are reported clear anew.
	if got := fight.Settle(ctx, cast, rng); len(got) != 1 {
		t.Errorf("one who joined again and is clear: %+v happened, want that they got clear", got)
	}
}

func TestOneWhoLeavesIsLetGoOfAtOnceAndNotWrittenToAgain(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	a.Uses = map[string]string{"rightHand": "grab"}
	settled(t, ctx, fight, cast, rng)
	b.Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	a.Object.Unsafe.Effects = map[string]Effect{"holding/rightHand/on/b": {ConfigID: Holding, Strength: 0.3, Spares: "b"}}
	fight.Leave(cast, "b")
	if len(b.Object.Unsafe.Effects) != 0 || len(a.Object.Unsafe.Effects) != 0 {
		t.Errorf("after the one held left, they are under %+v and the holder under %+v", b.Object.Unsafe.Effects, a.Object.Unsafe.Effects)
	}
	if got := fight.Strike(ctx, cast, "a", "rightHand", rng); got != nil {
		t.Errorf("a blow at one who left gave %+v", got)
	}
	// What they come under afterwards is not the fight's to end.
	later := map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}
	b.Object.Unsafe.Effects = maps.Clone(later)
	settled(t, ctx, fight, cast, rng)
	if _, there := fight.Plane["b"]; there || !maps.Equal(b.Object.Unsafe.Effects, later) {
		t.Errorf("the fight went on to put one who left on the plane: %v, or to end their effects: %+v", there, b.Object.Unsafe.Effects)
	}
	if blows, attacks := fight.Blows("a"), fight.members["a"].Attacks; len(blows) != 0 || len(attacks) != 0 {
		t.Errorf("the one left goes on with %d blows and %d attacks at one who left", len(blows), len(attacks))
	}
}

func TestOnlyThoseInTheFightStrikeAndAreMeasured(t *testing.T) {
	ctx, fight, cast, _, b := brawl(t)
	rng := fightRng()
	if got := fight.Distance(ctx, "a", "b"); !math.IsInf(got, 1) || len(fight.Plane) != 0 {
		t.Errorf("it is %v m between two who have not come onto the plane, and asking left %+v on it", got, fight.Plane)
	}
	fistsApart(fight)
	settled(t, ctx, fight, cast, rng)
	if got := fight.Strike(ctx, cast, "a", "leftHand", rng); got != nil {
		t.Errorf("a blow with a part that does not attack gave %+v", got)
	}
	fight.Leave(cast, "a")
	if got := fight.Strike(ctx, cast, "a", "rightHand", rng); got != nil {
		t.Errorf("a blow by one who left gave %+v", got)
	}
	if b.Object.Unsafe.Health != b.Object.Unsafe.MaxHealth {
		t.Errorf("one who left hurt somebody")
	}
	if got := fight.Distance(ctx, "b", "a"); !math.IsInf(got, 1) {
		t.Errorf("it is %v m to one who left, want without end", got)
	}
	if got := fight.Distance(ctx, "c", "b"); !math.IsInf(got, 1) {
		t.Errorf("it is %v m from one who never joined, want without end", got)
	}
	if len(fight.Plane) != 1 {
		t.Errorf("asking put somebody on the plane: %+v", fight.Plane)
	}
}

func TestABlowUnderWayKnowsItsItemThoughItIsLoadedAnew(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	sword := func(id string) *Object {
		return &Object{Unsafe: &ObjectDO{ID: id, Health: 10, MaxHealth: 10, BodyConfigID: "object", WeaponConfigID: "sword"}}
	}
	a.Held = map[string]*Object{"rightHand": sword("sword")}
	settled(t, ctx, fight, cast, rng)
	began := fight.Blows("a")["rightHand"]
	if began.Lands.IsZero() || began.With != "sword" {
		t.Fatalf("one with a sword in reach of their target has begun %+v", began)
	}
	again := func(item *Object) Swing {
		ctx.now = ctx.now.Add(time.Millisecond)
		a.Held["rightHand"] = item
		fight.Changed()
		settled(t, ctx, fight, cast, rng)
		return fight.Blows("a")["rightHand"]
	}
	if got := again(sword("sword")); got != began {
		t.Errorf("with the sword loaded anew the blow became %+v, want the %+v that was under way", got, began)
	}
	if got := again(sword("another")); got == began || got.With != "another" {
		t.Errorf("with another sword in the hand the blow is %+v, want a new one", got)
	}
}

func TestOneWhoIsClearAndStaysIsHeldAnewAtTheMargin(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Flees, a.Margin = true, 5
	fight.Plane["a"], fight.Plane["b"] = Place{}, Place{At: Point{X: 50}}
	if got := fight.Settle(ctx, cast, rng); len(got) != 1 {
		t.Fatalf("one who flees 50 m off: %+v happened, want that they got clear", got)
	}
	end := ctx.now.Add(100 * time.Second)
	for len(fight.Holding(ctx, cast, "a")) == 0 {
		if !fight.settled {
			settled(t, ctx, fight, cast, rng)
			continue
		}
		at := fight.Next(ctx, cast)
		if at.IsZero() || at.After(end) {
			t.Fatalf("the pursuer never came to hold the one who stayed")
		}
		ctx.now = at
		fight.Advance(ctx, cast, rng)
	}
	held := 5 + fight.pass(cast).by["b"].reach(ctx)
	if got := fight.Distance(ctx, "a", "b"); got > held || got < held-0.01 {
		t.Errorf("one who stayed was seen to be held anew at %v m, want as the pursuer came within %v m", got, held)
	}
}

func TestOneWhoFleesKeepsAPursuerWhoMovesForSomebodyElse(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	c, d := brawler("c"), brawler("d")
	c.Aims = map[string]string{"rightHand": "a", "leftHand": "d"}
	cast["c"], cast["d"] = c, d
	fight.Join("c")
	fight.Join("d")
	a.Flees, a.Margin = true, 10
	place := func(at map[string]float64) {
		for id, x := range at {
			fight.Plane[id] = Place{At: Point{X: x}}
		}
		fight.Changed()
		settled(t, ctx, fight, cast, fightRng())
	}
	place(map[string]float64{"a": 0, "b": 3, "c": -2, "d": -3})
	if c := fight.members["c"]; c.Targets[c.Lead] != "d" || fight.Partner(ctx, cast, "a") != "c" {
		t.Fatalf("the nearest pursuer leads with the %s and the one who flees runs from the nearest: %v; the test shows nothing", c.Lead, fight.Partner(ctx, cast, "a") == "c")
	}
	// The other is put nearer within the time the first is kept for.
	place(map[string]float64{"a": 0, "b": 1, "c": -2})
	if got := fight.Partner(ctx, cast, "a"); got != "c" {
		t.Errorf("with another pursuer nearer at once, one who flees runs from %v, want still from the first", got)
	}
	ctx.now = fight.members["a"].Keep
	place(map[string]float64{"a": 0, "b": 1, "c": -2})
	if got := fight.Partner(ctx, cast, "a"); got != "b" {
		t.Errorf("when the time they keep a pursuer for is up, one who flees runs from %v, want from the nearest", got)
	}
}

func TestBlowsDueAtOnceLandInAnOrderTheRngPicks(t *testing.T) {
	rng := fightRng()
	first := map[string]int{}
	for range 40 {
		ctx, fight, cast, a, b := brawl(t)
		a.Drawn, b.Drawn = true, true
		fistsApart(fight)
		settled(t, ctx, fight, cast, rng)
		got := fight.Advance(ctx, cast, rng)
		first[got[0].(Struck).Attacker]++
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
		ctx, fight, cast, _, b := brawl(t)
		rng := fightRng()
		fistsApart(fight)
		b.Aims = nil
		if out {
			knockedOut(t, ctx, b)
		}
		b.Object.Unsafe.Health = 0.001
		var died *Died
		played(t, ctx, fight, cast, rng, func(event FightEvent) bool {
			if e, ok := event.(Died); ok {
				died = &e
			}
			return died != nil
		})
		if died.Fighter != "b" || died.Bled || died.Helpless != out {
			t.Errorf("one killed by a blow while passed out: %v, died as %+v", out, *died)
		}
	}
}

func TestOneWhoPassesOutFromABlowIsReportedOnce(t *testing.T) {
	rng := fightRng()
	passed := 0
	for range 200 {
		ctx, fight, cast, _, b := brawl(t)
		fistsApart(fight)
		settled(t, ctx, fight, cast, rng)
		// Any blow to the head is enough, and none kills.
		cfg, _ := b.Object.bodyConfig(ctx)
		_, full := b.Object.partHealth("head", cfg.Parts["head"])
		b.Object.Unsafe.BodyParts = map[string]BodyPartState{"head": {Damage: float32(full) - 1e-3}}
		for blow := range 2 {
			was := b.Object.Unconscious(ctx)
			got := fight.Strike(ctx, cast, "a", "rightHand", rng)
			if b.Object.Dead() {
				break
			}
			_, said := got[len(got)-1].(PassedOut)
			if want := !was && b.Object.Unconscious(ctx); said != want || (said && got[1].(PassedOut).Fighter != "b") {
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
		ctx, fight, cast, a, b := brawl(t)
		fistsApart(fight)
		rope := &Object{Unsafe: &ObjectDO{ID: "rope", Health: 10, MaxHealth: 10, BodyConfigID: "object", WeaponConfigID: "sword"}}
		b.Held = map[string]*Object{"rightHand": rope}
		settled(t, ctx, fight, cast, rng)
		a.Object.Unsafe.Effects = map[string]Effect{Held + "/b/rope": {ConfigID: Held, Strength: 0.3}}
		b.Object.Unsafe.Effects = map[string]Effect{"holding/rope/on/a": {ConfigID: Holding, Strength: 0.3, Spares: "a"}}
		cut := fight.members["a"].Attacks["rightHand"]
		cut.Damage = map[string]float64{"slashing": 1e6}
		fight.members["a"].Attacks["rightHand"] = cut
		struck := fight.Strike(ctx, cast, "a", "rightHand", rng)[0].(Struck)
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

func TestACallThatIsNotGivenOneOfTheFightPanics(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	for name, given := range map[string]map[string]*Fighter{
		"without one of the fight":    {"a": cast["a"]},
		"with another under their ID": {"a": cast["a"], "b": brawler("c")},
		"with one who has no object":  {"a": cast["a"], "b": {}},
	} {
		func() {
			defer func() {
				if got, want := recover(), "structs: the fight was not given b, who is in it"; got != want {
					t.Errorf("%s, settling the fight panicked with %v, want %q", name, got, want)
				}
			}()
			fight.Settle(ctx, given, fightRng())
		}()
	}
	// Others may be given with them, and are no part of the fight.
	cast["c"] = brawler("c")
	settled(t, ctx, fight, cast, fightRng())
	if _, there := fight.Plane["c"]; there || fight.Member("c") != nil {
		t.Errorf("one who was given and is not in the fight is on the plane: %v, or remembered", there)
	}
}

func TestWhatIsAskedOfTheFightIsNotItsOwnToChange(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	fistsApart(fight)
	settled(t, ctx, fight, cast, fightRng())
	blows := fight.Blows("a")
	if len(blows) != 1 {
		t.Fatalf("one in reach of their target has begun %d blows", len(blows))
	}
	delete(blows, "rightHand")
	if got := fight.Blows("a"); len(got) != 1 {
		t.Errorf("taking a blow out of what was asked for took it out of the fight: %v", got)
	}
	if fight.Blows("c") != nil || fight.Partner(ctx, cast, "c") != "" || fight.Holding(ctx, cast, "c") != nil {
		t.Errorf("one who is not in the fight has blows, a partner or somebody holding them")
	}
}

// stored is what a Fight must have stored to go on after a restart.
type stored struct {
	Plane   Plane
	Order   []string
	Began   time.Time
	Members map[string]memory
}

// restarted is the fight as it is after the server stored it and
// loaded it again: with what it remembers, through JSON and back, and
// nothing of what it works out each time.
func restarted(t *testing.T, fight *Fight) *Fight {
	t.Helper()
	was := stored{Plane: fight.Plane, Order: fight.order, Began: fight.began, Members: map[string]memory{}}
	for id, member := range fight.members {
		was.Members[id] = member.memory
	}
	data, err := json.Marshal(was)
	if err != nil {
		t.Fatal(err)
	}
	var now stored
	if err := json.Unmarshal(data, &now); err != nil {
		t.Fatal(err)
	}
	loaded := &Fight{Plane: now.Plane, Enter: fight.Enter, order: now.Order, began: now.Began, members: map[string]*Member{}}
	for id, memory := range now.Members {
		loaded.members[id] = &Member{memory: memory, kit: kit{landed: map[string]landing{}}}
	}
	return loaded
}

// reloaded has every fighter, and everything they hold, loaded anew:
// each object is a copy of what it was.
func reloaded(t *testing.T, cast map[string]*Fighter) {
	t.Helper()
	copied := func(o *Object) *Object {
		c, err := Clone(o)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, x := range cast {
		x.Object = copied(x.Object)
		for part, item := range x.Held {
			x.Held[part] = copied(item)
		}
	}
}

// blade is a sword whose blows take a time that is rolled, and that is
// worn by what it deals.
func blade(ctx Context, id string) *Object {
	cut := Attack{
		Skills: map[string]bool{"sword": true}, Speed: map[string]bool{"sword": true},
		Damage: map[string]float64{"slashing": 6}, WearFactor: 0.25,
	}
	ctx.ServerConfig().SetWeaponConfig("blade", WeaponConfig{Default: "cut", Attacks: map[string]Attack{"cut": cut}, Parry: Defence{Skills: map[string]bool{"parry": true}}, Pace: 1.5})
	return &Object{Unsafe: &ObjectDO{ID: id, Health: 10, MaxHealth: 10, BodyConfigID: "object", WeaponConfigID: "blade"}}
}

// duel plays a fight of two with swords for twelve events, and returns
// what happened, what is left of the fighters and their swords, and
// how much health the swords have lost. If
// reload, every object is loaded anew before every call. If restart,
// the fight is stored and loaded each time it is settled.
func duel(t *testing.T, reload, restart bool) (told []string, left map[string]string, worn float32) {
	t.Helper()
	ctx, fight, cast, a, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	for _, x := range []*Fighter{a, b} {
		x.Held = map[string]*Object{"rightHand": blade(ctx, x.Object.Unsafe.ID+"-sword")}
	}
	fresh := func() {
		if reload {
			reloaded(t, cast)
		}
	}
	for len(told) < 12 {
		fresh()
		events := fight.Settle(ctx, cast, rng)
		if len(events) == 0 {
			if restart {
				fight = restarted(t, fight)
				fresh()
				settled(t, ctx, fight, cast, rng)
			}
			fresh()
			at := fight.Next(ctx, cast)
			if at.IsZero() {
				t.Fatalf("the fight has nothing to do after %v", told)
			}
			ctx.now = at
			fresh()
			events = fight.Advance(ctx, cast, rng)
		}
		for _, event := range events {
			if struck, ok := event.(Struck); ok {
				// What it was struck with points at an object.
				struck.Attack = Attack{}
				event = struck
			}
			told = append(told, fmt.Sprintf("%v %T %+v", ctx.now.UnixNano(), event, event))
		}
	}
	// Printed, so that a map with nothing in it is the same loaded or not.
	left = map[string]string{}
	for id, x := range cast {
		sword := x.Held["rightHand"].Unsafe
		left[id], left[id+"-sword"] = fmt.Sprintf("%+v", *x.Object.Unsafe), fmt.Sprintf("%+v", *sword)
		worn += sword.MaxHealth - sword.Health
	}
	return told, left, worn
}

// Nothing of the objects is kept from one call to the next: a fight
// whose objects are loaded anew for every call is the same fight, down
// to the wear of the swords.
func TestAFightIsTheSameWithItsObjectsLoadedAnewForEveryCall(t *testing.T) {
	told, left, worn := duel(t, false, false)
	if worn == 0 {
		t.Fatalf("no sword was worn in %d events: the test shows nothing", len(told))
	}
	again, leftAgain, _ := duel(t, true, false)
	if !reflect.DeepEqual(told, again) {
		t.Errorf("with its objects loaded anew the fight went\n%v\nwant\n%v", again, told)
	}
	if !reflect.DeepEqual(left, leftAgain) {
		t.Errorf("with its objects loaded anew the fight left %+v, want %+v", leftAgain, left)
	}
}

// What is remembered is plain data that names fighters by ID, and what
// is worked out each time is not needed to go on: a fight that is
// stored and loaded whenever it is settled, with its objects loaded
// anew, is the same fight.
func TestAFightGoesOnAfterItIsStoredAndLoaded(t *testing.T) {
	told, left, _ := duel(t, false, false)
	again, leftAgain, _ := duel(t, true, true)
	if !reflect.DeepEqual(told, again) {
		t.Errorf("stored and loaded the fight went\n%v\nwant\n%v", again, told)
	}
	if !reflect.DeepEqual(left, leftAgain) {
		t.Errorf("stored and loaded the fight left %+v, want %+v", leftAgain, left)
	}
}

func TestInAFightThatWasLoadedNobodyStrikesUntilItIsSettled(t *testing.T) {
	ctx, fight, cast, _, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	settled(t, ctx, fight, cast, rng)
	fight = restarted(t, fight)
	began, health := fight.Blows("a"), b.Object.Unsafe.Health
	if got := fight.Strike(ctx, cast, "a", "rightHand", rng); got != nil {
		t.Errorf("a blow landed by hand in a fight that was loaded and not settled gave %+v", got)
	}
	if got := fight.Blows("a"); !reflect.DeepEqual(got, began) || b.Object.Unsafe.Health != health {
		t.Errorf("after it the blows under way are %+v, were %+v, and the target has %v health of %v", got, began, b.Object.Unsafe.Health, health)
	}
	settled(t, ctx, fight, cast, rng)
	if got := fight.Strike(ctx, cast, "a", "rightHand", rng); len(got) == 0 {
		t.Errorf("once the fight was settled no blow could be landed by hand")
	}
}

func TestNothingHappensInAFightThatIsNotSettled(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	settled(t, ctx, fight, cast, rng)
	ctx.now = fight.Next(ctx, cast)
	fight.Changed()
	began := [2]map[string]Swing{fight.Blows("a"), fight.Blows("b")}
	if got := fight.Advance(ctx, cast, rng); got != nil {
		t.Errorf("with a blow due, a fight that was not settled went on: %+v", got)
	}
	if got := [2]map[string]Swing{fight.Blows("a"), fight.Blows("b")}; !reflect.DeepEqual(got, began) {
		t.Errorf("the blows under way are %+v, were %+v", got, began)
	}
	settled(t, ctx, fight, cast, rng)
	if got := fight.Advance(ctx, cast, rng); len(got) == 0 {
		t.Errorf("once the fight was settled the blow that was due did not land")
	}
}

// landedAt has a brawl go on until a blow of a lands, and returns the
// time it did.
func landedAt(t *testing.T, ctx *testContext, fight *Fight, cast map[string]*Fighter, rng *rand.Rand) time.Time {
	t.Helper()
	fistsApart(fight)
	played(t, ctx, fight, cast, rng, func(event FightEvent) bool {
		struck, ok := event.(Struck)
		return ok && struck.Attacker == "a"
	})
	return ctx.now
}

// A blow begins in the action of the one before it only in the instant
// that one landed. One that begins later is an action of its own, as
// it is in a fight that has forgotten the action.
func TestABlowThatBeginsLaterThanTheLastLandedIsAnActionOfItsOwn(t *testing.T) {
	play := func(forget bool) (Swing, map[string]Skill) {
		ctx, fight, cast, a, _ := brawl(t)
		rng := fightRng()
		a.Held = map[string]*Object{"rightHand": blade(ctx, "sword")}
		landedAt(t, ctx, fight, cast, rng)
		if len(fight.members["a"].landed) != 1 {
			t.Fatalf("after a blow landed the fight keeps %d actions of the attacker, want the one of the blow", len(fight.members["a"].landed))
		}
		if forget {
			clear(fight.members["a"].landed)
		}
		ctx.now = ctx.now.Add(5 * time.Second)
		settled(t, ctx, fight, cast, rng)
		if kept := len(fight.members["a"].landed); kept != 0 {
			t.Errorf("a fight that is settled keeps %d actions, want none", kept)
		}
		return fight.Blows("a")["rightHand"], a.Object.Unsafe.Skills
	}
	blow, skills := play(false)
	want, wantSkills := play(true)
	if blow.Lands.IsZero() || blow != want || !reflect.DeepEqual(skills, wantSkills) {
		t.Errorf("a blow begun 5 s after the last landed is %+v with the skills at %+v, want %+v and %+v", blow, skills, want, wantSkills)
	}
}

func TestOnlyABlowBegunAsTheFightBeginsWasReadyBeforeIt(t *testing.T) {
	ctx, fight, cast, a, _ := brawl(t)
	rng := fightRng()
	a.Drawn = true
	settled(t, ctx, fight, cast, rng)
	if len(fight.Blows("a")) != 0 {
		t.Fatalf("one who came in out of reach has begun a blow: the test shows nothing")
	}
	for len(fight.Blows("a")) == 0 {
		at := fight.Next(ctx, cast)
		if at.IsZero() {
			t.Fatalf("the two never came into reach")
		}
		ctx.now = at
		fight.Advance(ctx, cast, rng)
		settled(t, ctx, fight, cast, rng)
	}
	if got := fight.Blows("a")["rightHand"]; got.Took == 0 || !got.Lands.After(ctx.now) {
		t.Errorf("the first blow of one who came ready, begun after the fight began, is %+v: want one that takes its time", got)
	}
}

func TestAHandAimedAtOneWhoLeftHasNoTargetUntilTheFightIsSettled(t *testing.T) {
	ctx, fight, cast, _, b := brawl(t)
	rng := fightRng()
	fistsApart(fight)
	settled(t, ctx, fight, cast, rng)
	fight.Leave(cast, "b")
	fight.Join("b")
	health := b.Object.Unsafe.Health
	if got := fight.Strike(ctx, cast, "a", "rightHand", rng); got != nil || b.Object.Unsafe.Health != health {
		t.Errorf("a hand aimed at one who left struck them as they joined again: %+v", got)
	}
}

// One who cannot be loaded can still be taken out, or the fight could
// never go on.
func TestOneWhoseObjectIsGoneCanLeave(t *testing.T) {
	for name, gone := range map[string]*Fighter{"not given": nil, "given without an object": {}} {
		ctx, fight, cast, a, b := brawl(t)
		rng := fightRng()
		a.Uses = map[string]string{"rightHand": "grab"}
		fistsApart(fight)
		settled(t, ctx, fight, cast, rng)
		a.Object.Unsafe.Effects = map[string]Effect{Holding + "/rightHand/on/b": {ConfigID: Holding, Strength: 0.3}}
		b.Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.3}}

		// The one held is gone: the hand on them lets go.
		without := map[string]*Fighter{"a": a}
		if gone != nil {
			without["b"] = gone
		}
		fight.Leave(without, "b")
		if fight.Member("b") != nil || len(a.Object.Unsafe.Effects) != 0 || fight.members["a"].Targets["rightHand"] != "" {
			t.Errorf("%s, the one held left: they are remembered: %v, and the holder has the effects %+v and aims at %q", name, fight.Member("b") != nil, a.Object.Unsafe.Effects, fight.members["a"].Targets["rightHand"])
		}
		settled(t, ctx, fight, without, rng)

		// The one who holds is gone: their bare hand lets go.
		fight.Join("b")
		b.Aims = nil
		fistsApart(fight)
		settled(t, ctx, fight, cast, rng)
		without = map[string]*Fighter{"b": b}
		if gone != nil {
			without["a"] = gone
		}
		fight.Leave(without, "a")
		if fight.Member("a") != nil || len(b.Object.Unsafe.Effects) != 0 {
			t.Errorf("%s, the holder left: they are remembered: %v, and the one held has the effects %+v", name, fight.Member("a") != nil, b.Object.Unsafe.Effects)
		}
		settled(t, ctx, fight, without, rng)
	}
}

func TestAnEnterThatPlacesNobodyLeavesItToTheFight(t *testing.T) {
	ctx, fight, cast, _, _ := brawl(t)
	asked := 0
	fight.Enter = func(Context, string, string) { asked++ }
	settled(t, ctx, fight, cast, fightRng())
	if want := ctx.ServerConfig().GetCombatRules().Start; asked == 0 || fight.Distance(ctx, "a", "b") != want {
		t.Errorf("asked %d times, the two came in %v m apart, want %v", asked, fight.Distance(ctx, "a", "b"), want)
	}
}
