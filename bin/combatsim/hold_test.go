package main

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// hold puts the built-in hold on a fighter at a strength, for that long
// from now.
func (b *battle) hold(f *fighter, strength float32, lasts time.Duration) time.Time {
	until := b.ctx.now.Add(lasts)
	f.Object.Unsafe.Effects = map[string]structs.Effect{structs.Held: {ConfigID: structs.Held, Strength: strength, ExpiresAt: structs.Stamp(until).Uint64()}}
	return until
}

// thrown plays the fight until the net lands or falls short, and
// returns who threw it from which hand, and how many blows the throw
// was counted as landed.
func thrown(t *testing.T, b *battle) (*fighter, string, int) {
	t.Helper()
	for range 20 {
		at, thrower, key := b.next()
		if at.IsZero() {
			break
		}
		b.ctx.now = at
		if thrower == nil {
			b.plan()
			continue
		}
		net := thrower.Held[key] != nil && thrower.Held[key].Unsafe.WeaponConfigID == "net"
		before := b.result.Landed
		b.strike(thrower, key)
		b.plan()
		if net {
			return thrower, key, b.result.Landed - before
		}
	}
	t.Fatalf("no net was thrown")
	return nil, "", 0
}

// A thrown net that lands is on the one it was thrown at, and they go
// on by the speed it leaves them at once.
func TestAThrownNetHoldsTheOneItLandsOn(t *testing.T) {
	sure := func(s *side) { s.Skills["throwing"] = 60 }
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: with(with(person("B", 10), netted), sure)})
	a := b.teams[0][0]
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Left != 1 || got.Velocity == (structs.Point{}) {
		t.Fatalf("before the net is thrown the runner has %v of their speed and goes %+v, want all of it and on their way", got.Left, got.Velocity)
	}

	_, _, landed := thrown(t, b)

	left, _ := a.Object.Slowed(b.ctx)
	if len(a.Object.Unsafe.Effects) != 1 || left >= 1 || landed != 1 || a.Object.Unsafe.Health != a.Health {
		t.Fatalf("after the throw the runner has the effects %+v and %v of their speed, with %d blows landed and health %v; want one hold, one landed and nobody hurt", a.Object.Unsafe.Effects, left, landed, a.Object.Unsafe.Health)
	}
	// Held fast they stand, and otherwise they go on by what is left.
	if got := b.fight.Plane.Going(b.ctx, a.Object.Unsafe.ID); (got != structs.Point{}) != (left > 0) || left > 0 && b.fight.Plane[a.Object.Unsafe.ID].Left != left {
		t.Errorf("the runner goes %+v by %v of their speed, want by the %v the hold leaves", got, b.fight.Plane[a.Object.Unsafe.ID].Left, left)
	}
}

// A net is thrown once: whether it lands or not the hand it was in is
// empty afterwards, and fights on as a fist.
func TestANetIsThrownOnce(t *testing.T) {
	for name, throwing := range map[string]float32{"a throw that lands": 60, "a throw that is dodged": -60} {
		skilled := func(s *side) { s.Skills["throwing"] = throwing }
		b := mustered(t, scenario{A: person("A", 10), B: with(with(person("B", 10), netted), skilled)})

		thrower, hand, landed := thrown(t, b)

		// Only a throw that takes hold counts as landed.
		if held := b.teams[0][0].Object.Unsafe.Effects; (len(held) > 0) != (throwing > 0) || landed != len(held) {
			t.Fatalf("%s: the effects on the other are %+v, with %d landed", name, held, landed)
		}
		if item, found := thrower.Held[hand]; found {
			t.Errorf("%s: the hand still holds %v", name, item.Unsafe.WeaponConfigID)
		}
		if begun, found := b.blows(thrower)[hand]; found && begun.With != "" {
			t.Errorf("%s: a blow with the net is still on its way", name)
		}
		if struck, did := b.blow(thrower, hand); !did || struck.Attack.Hold.Effect != "" || struck.Attack.Weapon.Item != nil {
			t.Errorf("%s: the hand strikes with %+v, struck %v; want its fist", name, struck.Attack, did)
		}
	}
}

// One who flees and is held fast cannot, and goes on fleeing when the
// hold is over.
func TestOneWhoFleesAndIsHeldFastFleesAgainWhenItIsOver(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5})
	a, other := b.teams[0][0], b.teams[1][0]
	if b.attacks(a, other) {
		t.Fatalf("one who flees attacks: the test shows nothing")
	}
	until := b.hold(a, 1, 10*time.Second)
	b.plan()
	if !b.attacks(a, other) || !a.Flees || b.going(a) != (structs.Point{}) {
		t.Fatalf("held fast, they attack %v, flee %v and go %+v; want one who would flee and cannot, and fights on where they are", b.attacks(a, other), a.Flees, b.going(a))
	}
	b.ctx.now = until
	b.plan()
	if b.attacks(a, other) || b.going(a) == (structs.Point{}) {
		t.Errorf("when the hold is over they attack %v and go %+v, want them on their way", b.attacks(a, other), b.going(a))
	}
}

// A net that falls short is thrown all the same, and the hand is empty.
func TestANetThatFallsShortIsGoneToo(t *testing.T) {
	// Slow enough not to be clear away before the throw is made, and
	// the thrower slower still.
	slow := func(levels float32) func(*side) { return func(s *side) { s.Skills["running"] = levels } }
	b := mustered(t, scenario{A: with(with(person("A", 10), fleer), slow(-50)), B: with(with(person("B", 10), netted), slow(-100)), Start: 5.9})
	runner := b.teams[0][0]
	before := b.result.Attacks

	thrower, hand, landed := thrown(t, b)

	if b.result.Attacks != before || landed != 0 || len(runner.Object.Unsafe.Effects) != 0 {
		t.Fatalf("the throw was resolved as a blow (%d), landed %d times and left the effects %+v; want it to fall short: the test shows nothing", b.result.Attacks-before, landed, runner.Object.Unsafe.Effects)
	}
	if item, found := thrower.Held[hand]; found {
		t.Errorf("the hand still holds %v after a throw that fell short", item.Unsafe.WeaponConfigID)
	}
	if struck, did := b.blow(thrower, hand); !did || struck.Attack.Hold.Effect != "" || struck.Attack.Weapon.Item != nil {
		t.Errorf("the hand strikes with %+v, struck %v; want its fist", struck.Attack, did)
	}
}

// Under several effects that slow, nothing about what a fighter wants
// changes from one look to the next, and their movement is left alone.
func TestSeveralEffectsThatSlowDoNotWorkTheMovementOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5})
	a := b.teams[0][0]
	a.Object.Unsafe.Effects = map[string]structs.Effect{}
	// Shares with no short binary form: three factors of few digits
	// multiply to the same number in any order.
	for i, name := range []string{"tar", "glue", "mud"} {
		b.ctx.config.SetEffect(name, structs.EffectConfig{Slows: 0.9 - 0.3*float64(i)})
		a.Object.Unsafe.Effects[name] = structs.Effect{ConfigID: name, Strength: 0.32 + 0.23*float32(i)}
	}
	b.plan()
	place := b.place(a)
	next, _, _ := b.next()
	if place.Velocity == (structs.Point{}) {
		t.Fatalf("the runner stands: %+v; the test shows nothing", place)
	}
	for range 200 {
		b.plan()
		at, _, _ := b.next()
		if got := b.place(a); got != place || !at.Equal(next) {
			t.Fatalf("with nothing changed the runner goes %+v and the fight needs attention at %v, was %+v and %v", got, at, place, next)
		}
	}
}

// One who is held is slowed when it happens, not when their time to be
// looked at comes: nothing else about what they want changed.
func TestOneWhoIsHeldIsSlowedAtOnce(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5})
	a := b.teams[0][0]
	b.ctx.now = b.ctx.now.Add(50 * time.Millisecond)
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity == (structs.Point{}) || !b.ctx.now.Before(b.due(a)) {
		t.Fatalf("the runner goes %+v for %v more, want them on their way and not due: the test shows nothing", got.Velocity, b.due(a).Sub(b.ctx.now))
	}
	b.hold(a, 1, time.Minute)
	b.plan()
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity != (structs.Point{}) {
		t.Errorf("one held fast 50 ms ago still moves: %+v", got)
	}
}

// The end of a hold is an event of the fight. With one held fast and a
// pursuer who cannot walk nobody moves and no blow is on its way, and
// the fight would stand still for good.
func TestTheFightIsLookedAtWhenAHoldEnds(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Start: 5})
	a := b.teams[0][0]
	until := b.hold(a, 1, 10*time.Second)
	b.plan()
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity != (structs.Point{}) || !b.due(a).IsZero() {
		t.Fatalf("one held fast goes %+v until %v, want them standing with no time to look at", got.Velocity, b.due(a))
	}
	// The time the pursuer is kept for comes first, and changes nothing.
	for events := 0; b.ctx.now.Before(until); events++ {
		at, attacker, _ := b.next()
		if at.IsZero() || at.After(until) || attacker != nil || events > 2 {
			t.Fatalf("event %d after %v is at %v with a blow by %v, want the end of the hold at %v after no more than one other event", events, b.ctx.now.Sub(b.ctx.start), at, attacker, until)
		}
		b.ctx.now = at
		b.plan()
	}
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity == (structs.Point{}) || got.Since != until {
		t.Errorf("when the hold ended the runner was set moving at %v and goes %+v, want on their way from %v", got.Since, got.Velocity, until)
	}
}

// A hold that takes no hold is not counted as a blow that landed.
func TestAHoldThatTakesNoHoldIsNotCountedAsLanded(t *testing.T) {
	sure := func(s *side) { s.Skills["throwing"] = 60 }
	b := mustered(t, scenario{A: person("A", 10), B: with(with(person("B", 10), netted), sure)})
	net, _ := b.ctx.config.GetWeaponConfig("net")
	attack := net.Attacks[net.Default]
	attack.Hold.Time = 0
	net.Attacks = map[string]structs.Attack{net.Default: attack}
	b.ctx.config.SetWeaponConfig("net", net)
	b.plan()

	if _, _, landed := thrown(t, b); landed != 0 || len(b.teams[0][0].Object.Unsafe.Effects) != 0 {
		t.Errorf("a net that holds for no time counted as %d landed and left the effects %+v, want neither", landed, b.teams[0][0].Object.Unsafe.Effects)
	}
}

// wrestler has empty hands, of which the left grabs.
func wrestler(name string) side {
	return with(with(person(name, 10), holding("", "")), grabs)
}

// A hand that is said to grab holds, beside the fist that leads.
func TestAHandThatGrabsHoldsBesideTheFistThatLeads(t *testing.T) {
	// Each hand goes for its own opponent: the one a fighter moves for
	// is the target of the attack they lead with.
	b := mustered(t, scenario{A: with(wrestler("A"), func(s *side) { s.Spread = true }), B: person("B", 10), Abreast: 2})
	a := b.teams[0][0]
	led := b.partner(a)
	left, grabbed := b.blow(a, "leftHand")
	right, punched := b.blow(a, "rightHand")
	if grab, punch := left.Attack, right.Attack; !grabbed || !punched || grab.Hold.Effect != structs.Held || punch.Hold.Effect != "" || len(punch.Damage) == 0 {
		t.Errorf("the left hand strikes with %+v and the right with %+v; want a grab beside a punch", grab, punch)
	}
	if left.Defender == right.Defender || led == nil || led.id() != right.Defender {
		t.Errorf("the left hand grabs %s and the right punches %s, and the fighter moves for %v; want for the one of two that the fist is for", left.Defender, right.Defender, led)
	}
}

// A grab that takes hold firmly hurts, and is written and counted as a
// blow that landed.
func TestAGrabThatWrenchesIsABlowThatLanded(t *testing.T) {
	master := func(s *side) { s.Skills["wrestling"] = 60 }
	b := mustered(t, scenario{A: with(wrestler("A"), master), B: person("B", 10), Start: 0.5})
	a, other := b.teams[0][0], b.teams[1][0]
	grab, begun := b.blows(a)["leftHand"]
	if !begun {
		t.Fatalf("a wrestler in reach has begun %+v, want a grab with the left hand", b.blows(a))
	}
	b.ctx.now = grab.Lands
	b.strike(a, "leftHand")
	if _, held := other.Object.Unsafe.Effects[structs.Held+"/A/leftHand"]; !held || other.Object.Unsafe.Health >= other.Health {
		t.Fatalf("after the grab of a master the other has the effects %+v and health %v of %v, want them held and hurt", other.Object.Unsafe.Effects, other.Object.Unsafe.Health, other.Health)
	}
	if b.result.Landed != 1 || b.result.Criticals != 1 {
		t.Errorf("%d blows landed and %d were critical, want the one", b.result.Landed, b.result.Criticals)
	}
}

// A hand that turns to somebody else lets go of the one it held, and
// of nobody while it keeps to the one it has.
func TestAHandThatTurnsToAnotherLetsGo(t *testing.T) {
	// The left hand grabs the first of two and the right goes for the
	// second, all in reach.
	b := mustered(t, scenario{A: with(wrestler("A"), func(s *side) { s.Spread = true }), B: person("B", 10), Abreast: 2})
	a, first, second := b.teams[0][0], b.teams[1][0], b.teams[1][1]
	b.put(a, structs.Point{})
	b.put(first, structs.Point{X: 0.5})
	b.put(second, structs.Point{X: -0.5})
	hold := structs.Effect{ConfigID: structs.Held, Strength: 1}
	held := func() map[string]structs.Effect {
		return map[string]structs.Effect{structs.Held + "/A/leftHand": hold, structs.Held + "/A/rightHand": hold, structs.Held + "/C/leftHand": hold}
	}
	if a.targets["leftHand"] != first {
		t.Fatalf("the left hand is on %v, want the first of the two", a.targets["leftHand"])
	}
	first.Object.Unsafe.Effects = held()

	b.plan()
	if got := a.targets["leftHand"]; got != first || a.Aims["leftHand"] != first.id() || len(first.Object.Unsafe.Effects) != 3 {
		t.Errorf("a hand that keeps to %v left the effects %+v on them, want all three", got.Name, first.Object.Unsafe.Effects)
	}
	// The first is not worth attacking any more.
	out(first)
	b.plan()
	got := a.targets["leftHand"]
	if _, still := first.Object.Unsafe.Effects[structs.Held+"/A/leftHand"]; got != second || still || len(first.Object.Unsafe.Effects) != 2 {
		t.Errorf("a hand that turned to %v left the effects %+v on the one it held, want only its own gone", got.Name, first.Object.Unsafe.Effects)
	}
}

// A hand that no longer attacks has let go of whom it held: when its
// holder passes out or turns to run, and when it is cut off. A hand
// that still attacks has not, and nobody lets go for another.
func TestAHandThatNoLongerAttacksLetsGo(t *testing.T) {
	hold := structs.Effect{ConfigID: structs.Held, Strength: 0.3}
	left, right, other := structs.Held+"/A/leftHand", structs.Held+"/A/rightHand", structs.Held+"/C/leftHand"
	for name, tc := range map[string]struct {
		change func(b *battle, a *fighter)
		want   []string
	}{
		"nothing happens": {func(*battle, *fighter) {}, []string{left, right, other}},
		"the holder passes out": {func(b *battle, a *fighter) {
			a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"head": {Damage: 10}}
			if !a.Object.Unconscious(b.ctx) {
				t.Fatalf("A with a disabled head is not out")
			}
		}, []string{other}},
		"the holder turns to run": {func(_ *battle, a *fighter) { a.Flees = true }, []string{other}},
		"the hand is cut off": {func(b *battle, a *fighter) {
			a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftHand": {Severed: true}}
			b.land(a, structs.AttackResult{Part: "leftHand", Severed: true})
		}, []string{right, other}},
		"the holder dies": {func(b *battle, a *fighter) { b.kill(a) }, []string{other}},
	} {
		b := mustered(t, scenario{A: wrestler("A"), B: person("B", 10)})
		a, held := b.teams[0][0], b.teams[1][0]
		// In reach of the hands, so that none lets go for the distance.
		b.put(a, structs.Point{})
		b.put(held, structs.Point{X: 0.5})
		held.Object.Unsafe.Effects = map[string]structs.Effect{left: hold, right: hold, other: hold}
		tc.change(b, a)
		b.plan()

		got := slices.Sorted(maps.Keys(held.Object.Unsafe.Effects))
		if want := slices.Sorted(slices.Values(tc.want)); !slices.Equal(got, want) {
			t.Errorf("%s: the holds left are %v, want %v", name, got, want)
		}
	}
}

// A hand lets go of one it holds who is further off than its hold
// reaches, and of nobody in reach. What was thrown holds by itself,
// however far its thrower is.
func TestAHandLetsGoOfOneOutOfItsReach(t *testing.T) {
	for name, tc := range map[string]struct {
		a     side
		apart float64
		stays bool
	}{
		"a grip in reach":     {wrestler("A"), 0.9, true},
		"a grip out of reach": {wrestler("A"), 1.5, false},
		"a net far off":       {with(person("A", 10), netted), 60, true},
	} {
		b := mustered(t, scenario{A: tc.a, B: person("B", 10)})
		a, held := b.teams[0][0], b.teams[1][0]
		b.put(a, structs.Point{})
		b.put(held, structs.Point{X: tc.apart})
		key := structs.Held + "/A/leftHand"
		if item := a.Held["leftHand"]; item != nil {
			key = structs.Held + "/A/" + item.Unsafe.ID
		}
		const holding = "holding/leftHand/on/B"
		held.Object.Unsafe.Effects = map[string]structs.Effect{key: {ConfigID: structs.Held, Strength: 0.3}}
		a.Object.Unsafe.Effects = map[string]structs.Effect{holding: {ConfigID: structs.Holding, Strength: 0.3, Spares: "B"}}
		b.plan()
		_, grips := held.Object.Unsafe.Effects[key]
		_, exposed := a.Object.Unsafe.Effects[holding]
		// The net put nothing on its thrower, so what is there stays.
		if grips != tc.stays || exposed != tc.stays {
			t.Errorf("%s: the hold is there %v and what holding does to the holder %v, want both %v", name, grips, exposed, tc.stays)
		}
	}
}

// One who is dead is nowhere, and no hand that still has them as its
// target puts them back by asking how far off they are.
func TestAHandDoesNotAskHowFarOffTheDeadAre(t *testing.T) {
	b := mustered(t, scenario{A: wrestler("A"), B: person("B", 10), Abreast: 2})
	a, dead := b.teams[0][0], b.teams[1][0]
	if a.targets["leftHand"] != dead {
		t.Fatalf("the left hand is on %v, want the first of the two", a.targets["leftHand"])
	}
	b.kill(dead)
	b.plan()
	if _, there := b.fight.Plane[dead.Object.Unsafe.ID]; there {
		t.Errorf("after the one the hand was on died, they are on the plane again")
	}
}

// A team with a mate has every second fighter of the other kind.
func TestEverySecondOfATeamIsTheMate(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: wrestler("B"), Mate: mate(person("B", 10)), Abreast: 3})
	var grabs []bool
	for _, f := range b.teams[1] {
		grabs = append(grabs, f.side.Uses["leftHand"] == "grab")
	}
	if !slices.Equal(grabs, []bool{true, false, true}) {
		t.Errorf("of three with a mate, those who grab are %v; want the first and the third", grabs)
	}
}
