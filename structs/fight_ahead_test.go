package structs

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// bleeding gives an object wounds that opened now, each draining rate a
// second at first and closing after lasts, and settles it now.
func bleeding(ctx *testContext, o *Object, health float32, wounds ...Wound) {
	now := Stamp(ctx.now).Uint64()
	o.Unsafe.Health, o.Unsafe.MaxHealth, o.Unsafe.SettledAt = health, health, now
	o.Unsafe.Wounds = nil
	for _, wound := range wounds {
		wound.OpenedAt, wound.ClosesAt = now, now+wound.ClosesAt
		o.Unsafe.Wounds = append(o.Unsafe.Wounds, wound)
	}
}

// wound is a wound for bleeding.
func wound(rate float32, lasts time.Duration) Wound {
	return Wound{Part: "torso", Rate: rate, ClosesAt: uint64(lasts)}
}

// The time a body bleeds out at is the first at which settling it finds
// it dead: a body settled a little before is alive, whatever wounds
// close on the way and whether it heals meanwhile.
func TestWhenABodyBleedsOutIsWhenSettlingFindsItDead(t *testing.T) {
	for name, tc := range map[string]struct {
		heal   float32
		wounds []Wound
		// after is when it dies, 0 for never.
		after time.Duration
	}{
		// 10 - 2t + t*t/100 is 0 after 5.132 s.
		"one wound":               {0, []Wound{wound(2, 100*time.Second)}, 5132 * time.Millisecond},
		"a wound that closes":     {0, []Wound{wound(2, 5*time.Second)}, 0},
		"one that only just does": {0, []Wound{wound(2, 9900*time.Millisecond)}, 0},
		// The first drains 5 in its 2 s, and the second the rest: 5 -
		// t + t*t/40 is 0 after 5.858 s.
		"a wound closes on the way": {0, []Wound{wound(5, 2*time.Second), wound(1, 20*time.Second)}, 5858 * time.Millisecond},
		// The first has closed after 1 s, with 7.96 left: 7.96 - 1.98t +
		// t*t/100 is 0 after 4.105 s more.
		"a slight wound beside": {0, []Wound{wound(0.1, time.Second), wound(2, 100*time.Second)}, 5105 * time.Millisecond},
		// 10 - 1.5t + t*t/100 is 0 after 6.992 s.
		"healing meanwhile":       {0.5, []Wound{wound(2, 100*time.Second)}, 6992 * time.Millisecond},
		"healing that outdoes it": {2, []Wound{wound(2, 100*time.Second)}, 0},
		// 10 - 2t + t*t/10 is 0 after 10 s and at no other time.
		"gone as the wound closes":   {0, []Wound{wound(2, 10*time.Second)}, 10 * time.Second},
		"wounds listed out of order": {0, []Wound{wound(1, 20*time.Second), wound(5, 2*time.Second)}, 5858 * time.Millisecond},
	} {
		ctx := kitContext().(*testContext)
		start := ctx.now
		body := func() *Object {
			o := brawler("a").Object
			bleeding(ctx, o, 10, tc.wounds...)
			o.Unsafe.HealRate = tc.heal
			return o
		}
		got := body().bleedsOut(ctx)
		if tc.after == 0 {
			o := body()
			ctx.now = start.Add(time.Hour)
			o.SettleBody(ctx)
			if !got.IsZero() || o.Dead() {
				t.Errorf("%s: bleeds out after %v, and is dead an hour on: %v; want neither", name, got.Sub(start), o.Dead())
			}
			continue
		}
		if got.Before(start.Add(tc.after)) || got.After(start.Add(tc.after+2*time.Millisecond)) {
			t.Errorf("%s: bleeds out after %v, want %v", name, got.Sub(start), tc.after)
			continue
		}
		for at, dead := range map[time.Time]bool{got: true, got.Add(-2 * time.Millisecond): false} {
			o := body()
			ctx.now = at
			o.SettleBody(ctx)
			if o.Dead() != dead {
				t.Errorf("%s: settled after %v the body is dead: %v, want %v", name, at.Sub(start), o.Dead(), dead)
			}
			ctx.now = start
		}
	}
}

// A body that was last settled long ago and has bled out since is to be
// looked at now, not in the past.
func TestABodyThatHasBledOutUnseenIsLookedAtNow(t *testing.T) {
	ctx := kitContext().(*testContext)
	o := brawler("a").Object
	bleeding(ctx, o, 10, wound(2, 100*time.Second))
	ctx.now = ctx.now.Add(time.Minute)
	if got := o.bleedsOut(ctx); !got.Equal(ctx.now) {
		t.Errorf("a minute after it was settled, a body that bled out after 5 s does so at %v, want now, at %v", got, ctx.now)
	}
}

// A wound that had closed when the body was last settled, and is still
// listed, changes nothing.
func TestAWoundThatHadClosedDoesNotMoveWhenABodyBleedsOut(t *testing.T) {
	ctx := kitContext().(*testContext)
	o := brawler("a").Object
	bleeding(ctx, o, 10, wound(2, 100*time.Second))
	now := Stamp(ctx.now).Uint64()
	o.Unsafe.Wounds = append(o.Unsafe.Wounds, Wound{Part: "torso", Rate: 3, OpenedAt: now - uint64(10*time.Second), ClosesAt: now - uint64(time.Second)})
	if got := o.bleedsOut(ctx).Sub(ctx.now).Round(10 * time.Millisecond); got != 5130*time.Millisecond {
		t.Errorf("a body with a closed wound beside an open one bleeds out after %v, want 5.13s", got)
	}
}

// A body that is dead, or was never hurt and so never settled, is not
// waited for.
func TestABodyThatIsDeadOrWasNeverSettledDoesNotBleedOut(t *testing.T) {
	ctx := kitContext().(*testContext)
	dead := brawler("a").Object
	bleeding(ctx, dead, 10, wound(2, 100*time.Second))
	dead.Unsafe.Health = 0
	unsettled := brawler("b").Object
	bleeding(ctx, unsettled, 10, wound(2, 100*time.Second))
	unsettled.Unsafe.SettledAt = 0
	for name, o := range map[string]*Object{"dead": dead, "never settled": unsettled} {
		if got := o.bleedsOut(ctx); !got.IsZero() {
			t.Errorf("a body that is %s bleeds out at %v, want never", name, got)
		}
	}
}

// One who bleeds to death while nothing else happens in the fight is
// reported when they die: the fight asks for attention then.
func TestOneWhoBleedsToDeathWithNothingElseHappeningIsReportedThen(t *testing.T) {
	ctx, fight, cast, a, b := brawl(t)
	a.Aims, b.Aims = nil, nil
	start := ctx.now
	bleeding(ctx, a.Object, 10, wound(2, 100*time.Second))
	bleeding(ctx, b.Object, 10, wound(2, 5*time.Second))
	settled(t, ctx, fight, cast, fightRng())
	next := fight.Next(ctx, cast)
	if next.Before(start.Add(5132*time.Millisecond)) || next.After(start.Add(5134*time.Millisecond)) {
		t.Fatalf("with one who bleeds out after 5.132 s the fight next needs attention after %v", next.Sub(start))
	}
	ctx.now = next
	got := fight.Advance(ctx, cast, fightRng())
	if died, ok := got[0].(Died); len(got) != 1 || !ok || died.Fighter != "a" || !died.Bled {
		t.Fatalf("at that time %+v happened, want only the death of a by bleeding", got)
	}
	// The other's wound closes before it kills.
	settled(t, ctx, fight, cast, fightRng())
	if got := fight.Next(ctx, cast); !got.IsZero() {
		t.Errorf("with one left whose wound closes in time, the fight next needs attention after %v, want never", got.Sub(start))
	}
}

// A hand lets go as the one it holds gets out of its reach: the fight
// is looked at at that moment, and not only when something else
// happens.
func TestAHandLetsGoAsTheOneItHoldsGetsOutOfReach(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	rng := fightRng()
	b := cast["b"].Object
	// The holder cannot follow.
	crippled(ctx, cast["a"], time.Hour)
	b.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.2}}
	settled(t, ctx, fight, cast, rng)
	grab := fight.members["a"].Attacks["rightHand"]
	reach := grab.Range(ctx)
	if fight.Plane.Going(ctx, "b").X <= 0 || fight.Distance(ctx, "a", "b") >= reach {
		t.Fatalf("b goes %+v, %v m from a hand that reaches %v m: want them in reach and walking off; the test shows nothing", fight.Plane.Going(ctx, "b"), fight.Distance(ctx, "a", "b"), reach)
	}
	for range 100 {
		ctx.now = fight.Next(ctx, cast)
		fight.Advance(ctx, cast, rng)
		for len(fight.Settle(ctx, cast, rng)) > 0 {
		}
		if len(b.Unsafe.Effects) == 0 {
			if got := fight.Distance(ctx, "a", "b"); got <= reach || got > reach+1e-4 {
				t.Errorf("the hand let go with the two %v m apart, want as they passed its reach of %v m", got, reach)
			}
			return
		}
		if got := fight.Distance(ctx, "a", "b"); got > reach+1e-4 {
			t.Fatalf("the hand still holds with the two %v m apart, beyond its reach of %v m", got, reach)
		}
	}
	t.Fatalf("the hand never let go")
}

// A hand has a hold on somebody whatever it does now: one switched to
// an attack that does not hold still lets go as they get out of its
// reach.
func TestAHandThatNoLongerGrabsLetsGoBeyondItsReach(t *testing.T) {
	ctx, fight, cast := walkingHeld(t)
	rng := fightRng()
	b := cast["b"].Object
	crippled(ctx, cast["a"], time.Hour)
	b.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.2}}
	cast["a"].Uses = nil
	settled(t, ctx, fight, cast, rng)
	punch := fight.members["a"].Attacks["rightHand"]
	reach := punch.Range(ctx)
	if punch.Hold.Effect != "" || len(b.Unsafe.Effects) == 0 || fight.Distance(ctx, "a", "b") >= reach {
		t.Fatalf("a hand that punches has the attack %+v, with %+v on the one it held: want no hold in the attack and the hold still on; the test shows nothing", punch, b.Unsafe.Effects)
	}
	for range 100 {
		ctx.now = fight.Next(ctx, cast)
		fight.Advance(ctx, cast, rng)
		for len(fight.Settle(ctx, cast, rng)) > 0 {
		}
		if len(b.Unsafe.Effects) == 0 {
			return
		}
		if got := fight.Distance(ctx, "a", "b"); got > reach+1e-4 {
			t.Fatalf("the hand still holds with the two %v m apart, beyond its reach of %v m", got, reach)
		}
	}
	t.Fatalf("the hand never let go")
}

// walkedFrom is a settled fight in which b walks off from a, who cannot
// follow, with a blow of a's right hand under way, and when b passes
// the reach of that hand. hold is whether the hand has a hold on b, and
// thrown whether what it attacks with is thrown.
func walkedFrom(t *testing.T, hold, thrown bool) (ctx *testContext, fight *Fight, cast map[string]*Fighter, passes time.Time) {
	t.Helper()
	ctx, fight, cast = walkingHeld(t)
	if thrown {
		cfg, _ := ctx.config.GetWeaponConfig("fist")
		grab := cfg.Attacks["grab"]
		grab.Thrown = true
		cfg.Attacks["grab"] = grab
		ctx.config.SetWeaponConfig("fist", cfg)
	}
	crippled(ctx, cast["a"], time.Hour)
	if hold {
		cast["b"].Object.Unsafe.Effects = map[string]Effect{Held + "/a/rightHand": {ConfigID: Held, Strength: 0.2}}
	}
	settled(t, ctx, fight, cast, fightRng())
	grab := fight.members["a"].Attacks["rightHand"]
	passes, found := fight.Plane.When(ctx, "a", "b", beyond(grab.Range(ctx)))
	if _, busy := fight.Blows("a")["rightHand"]; !busy || !found || grab.Thrown != thrown {
		t.Fatalf("the hand has a blow under way: %v, b passes its reach: %v, and its attack is %+v; the test shows nothing", busy, found, grab)
	}
	return ctx, fight, cast, passes
}

// The fight is looked at as somebody passes the reach of a hand only if
// the hand has a hold on them, and not for what was thrown: that is in
// no hand, and holds however far off its thrower is.
func TestOnlyAHoldByHandHasTheFightLookedAtAtItsReach(t *testing.T) {
	for name, c := range map[string]struct{ hold, thrown, looked bool }{
		"a hold":          {true, false, true},
		"no hold":         {false, false, false},
		"a hold by throw": {true, true, false},
	} {
		ctx, fight, cast, passes := walkedFrom(t, c.hold, c.thrown)
		if got := fight.Next(ctx, cast); got.Equal(passes) != c.looked {
			t.Errorf("%s: the fight next needs attention after %v, and the reach is passed after %v; want it looked at then: %v", name, got.Sub(ctx.now), passes.Sub(ctx.now), c.looked)
		}
		if !c.thrown {
			continue
		}
		ctx.now = passes.Add(time.Millisecond)
		fight.Changed()
		settled(t, ctx, fight, cast, fightRng())
		if len(cast["b"].Object.Unsafe.Effects) == 0 {
			t.Errorf("%s: beyond the reach of the thrower the hold is gone, want it to stay", name)
		}
	}
}

// One who was knocked out comes to when the part has healed, however
// the numbers fall: a part that has healed to full to the last digit is
// of no use yet, and the fight must not be looked at every millisecond
// for healing too slight to be stored.
func TestOneWhoWasKnockedOutComesToWhateverTheBlow(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 4))
	out := 0
	for range 400 {
		ctx, fight, cast, a, b := brawl(t)
		a.Aims, b.Aims = nil, nil
		o := a.Object
		o.Unsafe.MaxHealth, o.Unsafe.Health = 100, 100
		cfg, _ := o.bodyConfig(ctx)
		blow := map[string]float64{"bludgeoning": 20 + 40*r.Float64()}
		o.takeHit(ctx, cfg, "head", blow)
		if o.Dead() {
			continue
		}
		o.openWound(ctx, cfg, "head", blow, false, r)
		if !o.Unconscious(ctx) || o.Unsafe.HealRate == 0 {
			continue
		}
		out++
		rng, looks := fightRng(), 0
		for ; looks < 100; looks++ {
			for len(fight.Settle(ctx, cast, rng)) > 0 {
			}
			next := fight.Next(ctx, cast)
			if next.IsZero() {
				break
			}
			ctx.now = next
			fight.Advance(ctx, cast, rng)
		}
		if looks >= 100 || !o.Dead() && o.Unconscious(ctx) {
			t.Fatalf("one knocked out by a blow of %v is looked at %d times and is still out: %v, with %+v and healing %v a second", blow, looks, o.Unconscious(ctx), o.Unsafe.BodyParts, o.Unsafe.HealRate)
		}
	}
	if out < 50 {
		t.Fatalf("%d of 400 blows knocked somebody out: the test shows little", out)
	}
}

// Whoever has an opponent of their own comes onto the plane to fight
// toward that one, and not toward somebody who aims a second weapon at
// them.
func TestOneComesOntoThePlaneTowardTheOneWhoContestsDistanceWithThem(t *testing.T) {
	ctx := kitContext().(*testContext)
	fight, cast := NewFight(ctx), map[string]*Fighter{}
	for _, id := range []string{"a", "b", "c", "d"} {
		cast[id] = brawler(id)
		fight.Join(id)
	}
	cast["a"].Held = map[string]*Object{"rightHand": blade(ctx, "s")}
	cast["a"].Object.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 30, Theoretical: 30}
	cast["a"].Aims = map[string]string{"rightHand": "b", "leftHand": "c"}
	cast["d"].Aims = map[string]string{"rightHand": "c"}
	var entered []string
	fight.Enter = func(_ Context, who, toward string) {
		entered = append(entered, who+" toward "+toward)
		fight.Plane[who] = Place{At: Point{X: float64(len(fight.Plane))}}
	}
	settled(t, ctx, fight, cast, fightRng())
	want := []string{"a toward b", "d toward c", "b toward a", "c toward d"}
	if lead := fight.members["a"].Lead; lead != "rightHand" || !slices.Equal(entered, want) {
		t.Errorf("a leads with %s, and they came onto the plane as %v, want %v", lead, entered, want)
	}
}
