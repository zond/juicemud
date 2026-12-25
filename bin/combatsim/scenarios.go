package main

import (
	"maps"
	"time"

	"github.com/zond/juicemud/structs"
)

func sword() *structs.Attack {
	return &structs.Attack{
		Skills:      map[string]bool{"sword": true},
		Damage:      map[string]float64{"slashing": 10},
		Distance:    1.2,
		Speed:       structs.Challenge{Skills: map[string]bool{"speed": true}, Level: 10},
		MinInterval: 2,
		MaxInterval: 4,
	}
}

// dagger does half the sword's damage twice as often.
func dagger() *structs.Attack {
	d := sword()
	d.Damage = map[string]float64{"piercing": 5}
	d.Distance = 0.6
	d.MinInterval, d.MaxInterval = 1, 2
	return d
}

// person is a fighter with a sword and every skill at the same level. They
// dodge, and parry with the sword.
func person(name string, level float32) side {
	return side{
		Name:     name,
		Health:   10,
		Skills:   map[string]float32{"sword": level, "parry": level, "dodge": level, "block": level, "speed": level, "footwork": level},
		Attack:   sword(),
		Footwork: map[string]bool{"footwork": true},
		Defences: structs.Defences{
			Parry: structs.Defence{Skills: map[string]bool{"parry": true}, Recovery: "swordRecovery"},
			Dodge: structs.Defence{Skills: map[string]bool{"dodge": true}},
		},
	}
}

// spear does the sword's damage from twice as far away.
func spear() *structs.Attack {
	s := sword()
	s.Damage = map[string]float64{"piercing": 10}
	s.Distance = 2.5
	return s
}

func footwork(edge float32) func(*side) {
	return func(s *side) { s.Skills["footwork"] += edge }
}

// daggerFighter swaps the sword for a dagger that parries at a bonus.
func daggerFighter(parryBonus float64) func(*side) {
	return func(s *side) {
		s.Attack = dagger()
		s.Defences.Parry.Bonus = parryBonus
		s.Defences.Parry.Recovery = "daggerRecovery"
	}
}

// recoveries are how long each kind of item takes to be ready to defend
// again. The sword's matches its shortest time between blows, so two swords
// do not hurry each other.
var recoveries = map[string]structs.SkillConfig{
	"swordRecovery":  {Recharge: 2, Reuse: 0.2},
	"shieldRecovery": {Recharge: 2, Reuse: 0.2},
	"daggerRecovery": {Recharge: 0.5, Reuse: 0.2},
}

func unarmoured(s *side) { s.Defences.Parry = structs.Defence{} }

func shield(s *side) {
	s.Defences.Block = structs.Defence{Skills: map[string]bool{"block": true}, Recovery: "shieldRecovery"}
}

func with(s side, change func(*side)) side {
	change(&s)
	return s
}

func both(sc scenario, change func(*side)) scenario {
	sc.A, sc.B = with(sc.A, change), with(sc.B, change)
	return sc
}

func scenarios() []scenario {
	tiring := structs.SkillConfig{Recharge: structs.Duration(6 * time.Second), Forget: structs.DefaultSkillConfig().Forget}
	tire := map[string]structs.SkillConfig{"sword": tiring, "parry": tiring, "dodge": tiring, "block": tiring}
	swordOnly := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["sword"] += edge }
	}
	all := []scenario{
		both(scenario{Name: "dodge only, equal", A: person("A", 10), B: person("B", 10)}, unarmoured),
		{Name: "parry and dodge, equal", A: person("A", 10), B: person("B", 10)},
		both(scenario{Name: "all three, equal", A: person("A", 10), B: person("B", 10)}, shield),
		{Name: "A 2 better at everything", A: person("A", 12), B: person("B", 10)},
		{Name: "A 5 better at everything", A: person("A", 15), B: person("B", 10)},
		{Name: "A 10 better at everything", A: person("A", 20), B: person("B", 10)},
		{Name: "A 2 better at sword only", A: with(person("A", 10), swordOnly(2)), B: person("B", 10)},
		{Name: "A 5 better at sword only", A: with(person("A", 10), swordOnly(5)), B: person("B", 10)},
		both(scenario{Name: "all three, A 2 better at sword", A: with(person("A", 10), swordOnly(2)), B: person("B", 10)}, shield),
		both(scenario{Name: "all three, A 5 better at sword", A: with(person("A", 10), swordOnly(5)), B: person("B", 10)}, shield),
		{Name: "A has a shield, B has none", A: with(person("A", 10), shield), B: person("B", 10)},
		{Name: "A 10 better at speed only", A: with(person("A", 10), func(s *side) { s.Skills["speed"] += 10 }), B: person("B", 10)},
		{Name: "A cannot parry, B can", A: with(person("A", 10), unarmoured), B: person("B", 10)},
		{Name: "A dagger, B sword", A: with(person("A", 10), daggerFighter(0)), B: person("B", 10)},
		{Name: "A dagger that parries 5 worse, B sword", A: with(person("A", 10), daggerFighter(-5)), B: person("B", 10)},
		{Name: "A dagger, 5 better footwork, B sword", A: with(with(person("A", 10), daggerFighter(0)), footwork(5)), B: person("B", 10)},
		{Name: "A dagger, 10 better footwork, B sword", A: with(with(person("A", 10), daggerFighter(0)), footwork(10)), B: person("B", 10)},
		{Name: "A dagger, B sword with 5 better footwork", A: with(person("A", 10), daggerFighter(0)), B: with(person("B", 10), footwork(5))},
		{Name: "A dagger, B dagger", A: with(person("A", 10), daggerFighter(0)), B: with(person("B", 10), daggerFighter(0))},
		{Name: "A spear, B sword", A: with(person("A", 10), func(s *side) { s.Attack = spear() }), B: person("B", 10)},
		{Name: "A spear, B sword with 5 better footwork", A: with(person("A", 10), func(s *side) { s.Attack = spear() }), B: with(person("B", 10), footwork(5))},
		{Name: "A spear, B dagger", A: with(person("A", 10), func(s *side) { s.Attack = spear() }), B: with(person("B", 10), daggerFighter(0))},
		{Name: "parry and dodge, skills tire", A: person("A", 10), B: person("B", 10), SkillConfigs: tire},
		both(scenario{Name: "all three, skills tire", A: person("A", 10), B: person("B", 10), SkillConfigs: tire}, shield),
		{Name: "A against a crate", A: person("A", 10), B: side{Name: "B", Health: 10}},
	}
	for i := range all {
		configs := maps.Clone(recoveries)
		maps.Copy(configs, all[i].SkillConfigs)
		all[i].SkillConfigs = configs
	}
	return all
}
