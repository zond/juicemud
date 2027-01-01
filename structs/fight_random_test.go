package structs

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// randomFight plays a fight of two to five brawlers, some with a sword
// or a hand that grabs, who are held, let go, turned to other targets,
// set fleeing and taken out at random, and returns what happened in
// it. After every settling it checks what must hold in any fight, and
// reports each kind of fault once. again has the fight settled a second
// time each time, and restart has it stored and loaded: neither may
// change what happens.
func randomFight(t *testing.T, seed uint64, again, restart bool) []string {
	t.Helper()
	ctx := kitContext().(*testContext)
	choice, rng := rand.New(rand.NewPCG(seed, 99)), rand.New(rand.NewPCG(seed, 7))
	fight, cast := NewFight(ctx), map[string]*Fighter{}
	var ids, log []string
	faults := map[string]bool{}
	fault := func(what string) {
		if !faults[what] {
			faults[what] = true
			t.Errorf("seed %d, %v into the fight: %s", seed, ctx.now.Sub(fight.began), what)
		}
	}
	for i := range 2 + choice.IntN(4) {
		id := string(rune('a' + i))
		x := brawler(id)
		x.Object.Unsafe.Health, x.Object.Unsafe.MaxHealth = 60, 60
		x.Object.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: float32(5 + choice.IntN(30)), Theoretical: 30}
		x.Aims, x.Uses, x.Margin = map[string]string{}, map[string]string{}, 2
		if choice.IntN(3) == 0 {
			x.Uses["rightHand"] = "grab"
		}
		if choice.IntN(3) == 0 {
			x.Held = map[string]*Object{"leftHand": blade(ctx, id+"-sword")}
		}
		cast[id], ids = x, append(ids, id)
		fight.Join(id)
		fight.Put(id, Point{choice.Float64() * 4, choice.Float64() * 4})
	}
	aim := func(x *Fighter) {
		for _, part := range []string{"rightHand", "leftHand"} {
			delete(x.Aims, part)
			if target := ids[choice.IntN(len(ids))]; choice.IntN(5) > 0 && target != x.Object.Unsafe.ID {
				x.Aims[part] = target
			}
		}
	}
	for _, id := range ids {
		aim(cast[id])
	}
	settle := func() {
		for events := fight.Settle(ctx, cast, rng); len(events) > 0; events = fight.Settle(ctx, cast, rng) {
			for _, event := range events {
				log = append(log, fmt.Sprintf("%v %T %v", ctx.now.Sub(fight.began), event, event))
				if clear, ok := event.(GotClear); ok && choice.IntN(2) == 0 {
					cast[clear.Fighter].Flees = false
					aim(cast[clear.Fighter])
				}
			}
		}
	}
	was := map[string]Point{}
	check := func() {
		p := fight.pass(cast)
		for _, x := range p.fighters {
			place, on := fight.Plane[x.id]
			if !on {
				continue
			}
			at, mobile := place.at(ctx.now), x.Object.Mobile(ctx)
			if math.IsNaN(at.X + at.Y) {
				fault("somebody is nowhere")
			}
			if before, seen := was[x.id]; seen && at.minus(before).length() > hair {
				fault("somebody moved in no time")
			}
			if place.velocity(ctx.now) != (Point{}) && !mobile {
				fault("somebody who cannot move is moving")
			}
			if place.velocity(ctx.now).length() > 20 {
				fault("somebody goes faster than 20 m a second")
			}
			if mobile != x.Mobile {
				fault("the fight is wrong about who can move")
			}
			if _, until := x.Object.Slowed(ctx); !until.Equal(x.Slows) {
				fault("the fight is wrong about when a hold ends")
			}
			if !x.Look.IsZero() && x.Look.Before(ctx.now) {
				fault("somebody was to be looked at in the past")
			}
			if x.Flees && mobile != x.Fleeing {
				fault("one who wants to flee and can does not, or cannot and does")
			}
			if fight.Plane.Contested(ctx, x.id) {
				if other := p.by[x.Wish.Partner]; other == nil || !fight.Plane.Contested(ctx, other.id) || other.Wish.Partner != x.id {
					fault("footwork decides for one of two only")
				}
				if x.Object.Unconscious(ctx) {
					fault("one who has passed out is in a struggle")
				}
			}
		}
	}
	same, last := 0, time.Time{}
	for step := 0; step < 400 && len(fight.order) > 1; step++ {
		settle()
		if again {
			fight.settled = false
			if events := fight.Settle(ctx, cast, rng); len(events) > 0 {
				fault(fmt.Sprintf("settling a second time made this happen: %+v", events))
			}
		}
		if restart {
			fight = restarted(t, fight)
			if events := fight.Settle(ctx, cast, rng); len(events) > 0 {
				fault(fmt.Sprintf("settling after a restart made this happen: %+v", events))
			}
		}
		check()
		next := fight.Next(ctx, cast)
		if next.IsZero() {
			log = append(log, "never")
			break
		}
		if next.Before(ctx.now) {
			fault("the fight needs attention in the past")
		}
		if same++; !next.Equal(last) {
			same, last = 0, next
		} else if same > 40 {
			fault("the fight does not get on from one instant")
			break
		}
		// Now and then something is done before the time of the fight.
		moment := next
		if choice.IntN(4) == 0 && next.After(ctx.now) {
			moment = ctx.now.Add(time.Duration(choice.Int64N(int64(next.Sub(ctx.now)))))
		}
		ctx.now = moment
		clear(was)
		for id := range fight.Plane {
			was[id] = fight.Plane.At(ctx, id)
		}
		id := fight.order[choice.IntN(len(fight.order))]
		x := cast[id]
		switch act := choice.IntN(16); {
		case moment.Equal(next) && act > 6:
			for _, event := range fight.Advance(ctx, cast, rng) {
				if struck, ok := event.(Struck); ok {
					struck.Attack = Attack{}
					event = struck
				}
				log = append(log, fmt.Sprintf("%v %T %+v", ctx.now.Sub(fight.began), event, event))
			}
		case act == 0:
			x.Flees = !x.Flees
			fight.Changed()
		case act == 1:
			aim(x)
			fight.Changed()
		case act <= 4:
			if x.Object.Unsafe.Effects == nil {
				x.Object.Unsafe.Effects = map[string]Effect{}
			}
			ends := ctx.now.Add(time.Duration(choice.IntN(900)+1) * time.Millisecond)
			x.Object.Unsafe.Effects[fmt.Sprint("test", choice.IntN(2))] = Effect{ConfigID: Held, Strength: []float32{0.2, 0.5, 1}[choice.IntN(3)], ExpiresAt: Stamp(ends).Uint64()}
			fight.Changed()
		case act == 5:
			delete(x.Object.Unsafe.Effects, "test0")
			fight.Changed()
		case act == 6 && len(fight.order) > 2:
			fight.Leave(ctx, cast, id)
			delete(was, id)
		default:
			fight.Changed()
		}
		for _, id := range fight.order {
			if _, on := fight.Plane[id]; on {
				at := fight.Plane.At(ctx, id)
				log = append(log, fmt.Sprintf("%v %s %.6f,%.6f", ctx.now.Sub(fight.began), id, at.X, at.Y))
			}
		}
	}
	return log
}

// Whatever happens in a fight, nobody moves in no time or while they
// cannot move, nothing is due in the past, the fight gets on, and what
// it remembers of who can move, whose hold ends when and who struggles
// with whom is true. Settling it once more, or storing and loading it,
// changes nothing that happens.
func TestRandomFightsKeepToTheRules(t *testing.T) {
	for seed := range uint64(150) {
		plain := randomFight(t, seed, false, false)
		if !slices.Equal(randomFight(t, seed, false, false), plain) {
			t.Errorf("seed %d: the same fight went another way the second time", seed)
		}
		if !slices.Equal(randomFight(t, seed, true, false), plain) {
			t.Errorf("seed %d: settled once more each time, the fight went another way", seed)
		}
		if !slices.Equal(randomFight(t, seed, false, true), plain) {
			t.Errorf("seed %d: stored and loaded each time, the fight went another way", seed)
		}
	}
}
