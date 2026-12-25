package main

import (
	"time"

	"github.com/zond/juicemud/structs"
)

func sword() *structs.Attack {
	return &structs.Attack{
		Skills:      map[string]bool{"sword": true},
		Damage:      map[string]float64{"slashing": 40},
		Speed:       structs.Challenge{Skills: map[string]bool{"speed": true}, Level: 10},
		MinInterval: 2,
		MaxInterval: 4,
	}
}

// dagger does half the sword's damage twice as often.
func dagger() *structs.Attack {
	d := sword()
	d.Damage = map[string]float64{"piercing": 20}
	d.MinInterval, d.MaxInterval = 1, 2
	return d
}

// person is a fighter with a sword and every skill at the same level.
func person(name string, level float32) side {
	return side{
		Name:   name,
		Health: 100,
		Skills: map[string]float32{"sword": level, "dodge": level, "speed": level},
		Attack: sword(),
		Dodge:  structs.Dodge{Skills: map[string]bool{"dodge": true}},
	}
}

func with(s side, change func(*side)) side {
	change(&s)
	return s
}

func scenarios() []scenario {
	tiring := structs.SkillConfig{Recharge: structs.Duration(6 * time.Second), Forget: structs.DefaultSkillConfig().Forget}
	return []scenario{
		{Name: "equal", A: person("A", 10), B: person("B", 10)},
		{Name: "A 1 level better", A: person("A", 11), B: person("B", 10)},
		{Name: "A 2 levels better", A: person("A", 12), B: person("B", 10)},
		{Name: "A 5 levels better", A: person("A", 15), B: person("B", 10)},
		{Name: "A 10 levels better", A: person("A", 20), B: person("B", 10)},
		{Name: "A 20 levels better", A: person("A", 30), B: person("B", 10)},
		{
			Name: "A 2 better at sword only",
			A:    with(person("A", 10), func(s *side) { s.Skills["sword"] = 12 }),
			B:    person("B", 10),
		},
		{
			Name: "A 5 better at sword only",
			A:    with(person("A", 10), func(s *side) { s.Skills["sword"] = 15 }),
			B:    person("B", 10),
		},
		{
			Name: "equal at level 40",
			A:    person("A", 40), B: person("B", 40),
		},
		{
			Name: "A all sword, B all dodge",
			A:    with(person("A", 10), func(s *side) { s.Skills["sword"], s.Skills["dodge"] = 20, 0 }),
			B:    with(person("B", 10), func(s *side) { s.Skills["sword"], s.Skills["dodge"] = 0, 20 }),
		},
		{
			Name: "A only faster by 10",
			A:    with(person("A", 10), func(s *side) { s.Skills["speed"] = 20 }),
			B:    person("B", 10),
		},
		{
			Name: "A dagger, B sword",
			A:    with(person("A", 10), func(s *side) { s.Attack = dagger() }),
			B:    person("B", 10),
		},
		{
			Name:         "equal, skills tire",
			A:            person("A", 10),
			B:            person("B", 10),
			SkillConfigs: map[string]structs.SkillConfig{"sword": tiring, "dodge": tiring},
		},
		{
			Name: "A against a crate",
			A:    person("A", 10),
			B:    side{Name: "B", Health: 100},
		},
	}
}
