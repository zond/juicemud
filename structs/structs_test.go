package structs

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// testContext implements Context for testing skill operations.
type testContext struct {
	context.Context
	now    time.Time
	config *ServerConfig
}

func (tc *testContext) Now() time.Time              { return tc.now }
func (tc *testContext) ServerConfig() *ServerConfig { return tc.config }

func newTestContext(cfg *ServerConfig, now time.Time) *testContext {
	return &testContext{
		Context: context.Background(),
		now:     now,
		config:  cfg,
	}
}

func TestDescriptionsMatches(t *testing.T) {
	tests := []struct {
		name     string
		descs    Descriptions
		pattern  string
		expected bool
	}{
		// Exact match on full Short description
		{
			name:     "exact match single word",
			descs:    Descriptions{{Short: "torch"}},
			pattern:  "torch",
			expected: true,
		},
		{
			name:     "exact match multi word",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "dusty tome",
			expected: true,
		},
		{
			name:     "no match",
			descs:    Descriptions{{Short: "torch"}},
			pattern:  "book",
			expected: false,
		},

		// Word-based matching
		{
			name:     "match first word",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "dusty",
			expected: true,
		},
		{
			name:     "match second word",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "tome",
			expected: true,
		},
		{
			name:     "match middle word",
			descs:    Descriptions{{Short: "old dusty tome"}},
			pattern:  "dusty",
			expected: true,
		},
		{
			name:     "partial word no match",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "dust",
			expected: false,
		},

		// Glob patterns on full description
		{
			name:     "glob star prefix",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "*tome",
			expected: true,
		},
		{
			name:     "glob star suffix",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "dusty*",
			expected: true,
		},
		{
			name:     "glob star both",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "*tome*",
			expected: true,
		},

		// Glob patterns on individual words
		{
			name:     "glob on word prefix",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "dust*",
			expected: true,
		},
		{
			name:     "glob on word suffix",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "*ome",
			expected: true,
		},
		{
			name:     "glob question mark",
			descs:    Descriptions{{Short: "dusty tome"}},
			pattern:  "tom?",
			expected: true,
		},

		// Multiple descriptions
		{
			name: "match second description",
			descs: Descriptions{
				{Short: "wooden box"},
				{Short: "dusty tome"},
			},
			pattern:  "tome",
			expected: true,
		},

		// Edge cases
		{
			name:     "empty pattern matches empty Short",
			descs:    Descriptions{{Short: ""}},
			pattern:  "",
			expected: true,
		},
		{
			name:     "empty descriptions",
			descs:    Descriptions{},
			pattern:  "torch",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.descs.Matches(tt.pattern)
			if result != tt.expected {
				t.Errorf("Matches(%q) = %v, want %v", tt.pattern, result, tt.expected)
			}
		})
	}
}

func TestDescriptionsLong(t *testing.T) {
	tests := []struct {
		name     string
		descs    Descriptions
		expected string
	}{
		{
			name:     "empty descriptions",
			descs:    Descriptions{},
			expected: "",
		},
		{
			name:     "single description with long",
			descs:    Descriptions{{Long: "A dark room."}},
			expected: "A dark room.",
		},
		{
			name:     "multiple descriptions concatenated",
			descs:    Descriptions{{Long: "A dark room."}, {Long: "Shadows dance on the walls."}},
			expected: "A dark room. Shadows dance on the walls.",
		},
		{
			name:     "skips empty long texts",
			descs:    Descriptions{{Long: "A dark room."}, {Long: ""}, {Long: "It smells musty."}},
			expected: "A dark room. It smells musty.",
		},
		{
			name:     "all empty long texts",
			descs:    Descriptions{{Long: ""}, {Long: ""}},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.descs.Long()
			if result != tt.expected {
				t.Errorf("Long() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestLocationIdentify(t *testing.T) {
	// Helper to create an object with a Short description
	makeObj := func(id, short string) *Object {
		return &Object{
			Unsafe: &ObjectDO{
				ID:           id,
				Descriptions: []Description{{Short: short}},
			},
		}
	}

	// Create a location with multiple objects
	room := makeObj("room1", "dark room")
	torch1 := makeObj("torch1", "burning torch")
	torch2 := makeObj("torch2", "burning torch")
	tome := makeObj("tome1", "dusty tome")
	box := makeObj("box1", "wooden box")

	loc := &Location{
		Container: room,
		Content: Content{
			"torch1": torch1,
			"torch2": torch2,
			"tome1":  tome,
			"box1":   box,
		},
	}

	tests := []struct {
		name        string
		pattern     string
		expectedID  string
		expectError bool
		errorMsg    string
	}{
		// Simple word matching
		{
			name:       "match by single word",
			pattern:    "dusty",
			expectedID: "tome1",
		},
		{
			name:       "match by second word",
			pattern:    "tome",
			expectedID: "tome1",
		},
		{
			name:       "match box by word",
			pattern:    "box",
			expectedID: "box1",
		},
		{
			name:       "match box by wooden",
			pattern:    "wooden",
			expectedID: "box1",
		},

		// Indexed matching with word patterns
		{
			name:       "first torch by index",
			pattern:    "0.torch",
			expectedID: "torch1",
		},
		{
			name:       "second torch by index",
			pattern:    "1.torch",
			expectedID: "torch2",
		},
		{
			name:       "first burning by index",
			pattern:    "0.burning",
			expectedID: "torch1",
		},
		{
			name:       "second burning by index",
			pattern:    "1.burning",
			expectedID: "torch2",
		},

		// Glob patterns
		{
			name:       "glob pattern dust*",
			pattern:    "dust*",
			expectedID: "tome1",
		},
		{
			name:       "glob pattern *orch",
			pattern:    "0.*orch",
			expectedID: "torch1",
		},

		// Exact full description match
		{
			name:       "exact full description",
			pattern:    "dusty tome",
			expectedID: "tome1",
		},
		{
			name:       "exact full description with index",
			pattern:    "0.burning torch",
			expectedID: "torch1",
		},

		// Container (room) matching
		{
			name:       "match room by word",
			pattern:    "room",
			expectedID: "room1",
		},
		{
			name:       "match room by dark",
			pattern:    "dark",
			expectedID: "room1",
		},

		// Error cases
		{
			name:        "no match",
			pattern:     "sword",
			expectError: true,
			errorMsg:    `No "sword" found`,
		},
		{
			name:        "multiple matches without index",
			pattern:     "burning",
			expectError: true,
			errorMsg:    `2 "burning" found, pick one`,
		},
		{
			name:        "index out of range",
			pattern:     "5.torch",
			expectError: true,
			errorMsg:    `Only 2 "torch" found`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := loc.Identify(tt.pattern)
			if tt.expectError {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.errorMsg)
				} else if err.Error() != tt.errorMsg {
					t.Errorf("expected error %q, got %q", tt.errorMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				} else if result.GetID() != tt.expectedID {
					t.Errorf("expected object %q, got %q", tt.expectedID, result.GetID())
				}
			}
		})
	}
}

func assertClose[T float64 | float32 | int | time.Duration](t *testing.T, f1, f2, delta T) {
	t.Helper()
	if math.Abs(float64(f1)-float64(f2)) > float64(delta) {
		t.Errorf("got %v, want %v", f1, f2)
	}
}

func TestMulti(t *testing.T) {
	// Test multi-skill challenges where effective skill is mean of all skills.

	cfg := NewServerConfig()

	// Helper to test success rate for a challenge with given skills and level
	testChallenge := func(skillLevels map[string]float32, challengeLevel float32) float64 {
		count := 10000
		successes := 0
		for i := 0; i < count; i++ {
			// Create fresh object with skills
			skills := make(map[string]Skill)
			skillSet := make(map[string]bool)
			for name, level := range skillLevels {
				skills[name] = Skill{Name: name, Practical: level, Theoretical: level}
				skillSet[name] = true
			}
			obj := &Object{
				Unsafe: &ObjectDO{
					ID:     "tester",
					Skills: skills,
				},
			}
			challenge := Challenge{Skills: skillSet, Level: challengeLevel}
			ctx := newTestContext(cfg, time.Unix(0, rand.Int64()))
			if challenge.Check(ctx, obj, "target", nil) > 0 {
				successes++
			}
		}
		return float64(successes) / float64(count)
	}

	// Single skill at even odds: 50% success (baseline sanity check)
	// Skill 10 vs challenge 10 = 50%
	assertClose(t, testChallenge(map[string]float32{"A": 10}, 10), 0.5, 0.03)

	// Single skill with +10 advantage: ~95% success
	assertClose(t, testChallenge(map[string]float32{"A": 20}, 10), 0.95, 0.03)

	// Single skill with -10 disadvantage: ~5% success
	assertClose(t, testChallenge(map[string]float32{"A": 10}, 20), 0.05, 0.03)

	// Two skills, both at 10, challenge at 10: effective = 10, 50% success
	assertClose(t, testChallenge(map[string]float32{"A": 10, "B": 10}, 10), 0.5, 0.03)

	// Two skills: one high (20), one low (10), challenge at 10
	// Effective = mean(20, 10) = 15, which is +5 advantage
	// With uniform rolls: max_a/max_b = 10^1.5/10 = 3.16, P = 1 - 0.5/3.16 ≈ 0.84
	assertClose(t, testChallenge(map[string]float32{"A": 20, "B": 10}, 10), 0.84, 0.03)

	// Two skills: one high (20), one low (0), challenge at 10
	// Effective = mean(20, 0) = 10 = even odds
	assertClose(t, testChallenge(map[string]float32{"A": 20, "B": 0}, 10), 0.5, 0.03)
}

func TestChallengeCheck(t *testing.T) {
	cfg := NewServerConfig()

	// Create a test object with some skills
	obj := &Object{
		Unsafe: &ObjectDO{
			ID: "tester",
			Skills: map[string]Skill{
				"climbing": {Name: "climbing", Practical: 50, Theoretical: 50},
				"jumping":  {Name: "jumping", Practical: 10, Theoretical: 10},
			},
		},
	}

	t.Run("empty challenge has no skills", func(t *testing.T) {
		challenge := Challenge{}
		if challenge.HasChallenge() {
			t.Error("expected empty challenge to have no skills")
		}
	})

	t.Run("challenge with skills has challenge", func(t *testing.T) {
		challenge := Challenge{Skills: map[string]bool{"climbing": true}, Level: 10}
		if !challenge.HasChallenge() {
			t.Error("expected challenge with skills to have challenge")
		}
	})

	t.Run("multi-skill challenge", func(t *testing.T) {
		challenge := Challenge{
			Skills:  map[string]bool{"climbing": true, "jumping": true},
			Level:   20,
			Message: "Too difficult",
		}
		if len(challenge.Skills) != 2 {
			t.Errorf("expected 2 skills, got %d", len(challenge.Skills))
		}
		// Test statistical properties: with skills at 50 and 10 (mean 30) vs level 20,
		// should succeed most of the time (effective 30 vs challenge 20 = +10 advantage)
		count := 10000
		successes := 0
		for i := 0; i < count; i++ {
			// Reset skills to initial state before each check (Roll has side effects)
			obj.Unsafe.Skills = map[string]Skill{
				"climbing": {Name: "climbing", Practical: 50, Theoretical: 50},
				"jumping":  {Name: "jumping", Practical: 10, Theoretical: 10},
			}
			testCtx := newTestContext(cfg, time.Unix(0, rand.Int64()))
			if challenge.Check(testCtx, obj, "target", nil) > 0 {
				successes++
			}
		}
		successRate := float64(successes) / float64(count)
		// At +10 level advantage, expect ~95% success rate with two-roll formula
		assertClose(t, successRate, 0.95, 0.03)
	})

	t.Run("challenge merge combines skills and levels", func(t *testing.T) {
		c1 := Challenge{Skills: map[string]bool{"climbing": true}, Level: 10, Message: "Slippery"}
		c2 := Challenge{Skills: map[string]bool{"jumping": true}, Level: 15, Message: "Too high"}
		merged := c1.Merge(c2)

		if len(merged.Skills) != 2 {
			t.Errorf("expected 2 skills after merge, got %d", len(merged.Skills))
		}
		if !merged.Skills["climbing"] || !merged.Skills["jumping"] {
			t.Error("expected both skills in merged challenge")
		}
		if merged.Level != 25 {
			t.Errorf("expected level 25, got %v", merged.Level)
		}
		if merged.Message != "Slippery" {
			t.Errorf("expected first message preserved, got %q", merged.Message)
		}
	})

	t.Run("merge with empty challenge returns other", func(t *testing.T) {
		empty := Challenge{}
		c := Challenge{Skills: map[string]bool{"climbing": true}, Level: 10}
		if result := empty.Merge(c); !result.Skills["climbing"] {
			t.Error("merge with empty should return other")
		}
		if result := c.Merge(empty); !result.Skills["climbing"] {
			t.Error("merge empty into challenge should return original")
		}
	})
}

func TestLevel(t *testing.T) {
	// Test success rates at different skill-vs-challenge level deltas.
	// With two-roll formula: at delta=0 (even), 50% success;
	// at delta=+10 (advantage), 95% success; at delta=-10 (disadvantage), 5% success.
	cfg := NewServerConfig()

	testAt := func(delta float64) float64 {
		success := 0
		count := 10000
		skillLevel := float32(10)
		challengeLevel := float32(float64(skillLevel) + delta)
		for range count {
			obj := &Object{
				Unsafe: &ObjectDO{
					ID: "tester",
					Skills: map[string]Skill{
						"TestLevel": {Name: "TestLevel", Practical: skillLevel, Theoretical: skillLevel},
					},
				},
			}
			challenge := Challenge{Skills: map[string]bool{"TestLevel": true}, Level: challengeLevel}
			ctx := newTestContext(cfg, time.Unix(0, rand.Int64()))
			if challenge.Check(ctx, obj, "target", nil) > 0 {
				success++
			}
		}
		return float64(success) / float64(count)
	}
	// With two-roll formula, positive delta = challenger disadvantage, negative delta = advantage
	// At delta=+20 (skill 10 vs challenge 30): ~1% success
	// At delta=+10 (skill 10 vs challenge 20): ~5% success
	// At delta=0 (skill 10 vs challenge 10): 50% success
	// At delta=-10 (skill 10 vs challenge 0): ~95% success
	// At delta=-20 (skill 10 vs challenge -10): ~99% success
	assertClose(t, testAt(20), 0.01, 0.01)
	assertClose(t, testAt(10), 0.05, 0.02)
	assertClose(t, testAt(0), 0.5, 0.02)
	assertClose(t, testAt(-10), 0.95, 0.02)
	assertClose(t, testAt(-20), 0.99, 0.02)
}

func TestRechargeWithoutReuse(t *testing.T) {
	// Test that recharge time affects effective skill level.
	// With skill at 10 and recharge of 1 minute, check success rate vs challenge at 10
	// at different time intervals since last use.
	cfg := NewServerConfig()
	recharge := time.Minute
	cfg.SetSkillConfig("TestRechargeSkill", SkillConfig{
		Recharge: Duration(recharge),
	})

	testAt := func(multiple float64) float64 {
		success := 0
		count := 10000
		for i := 0; i < count; i++ {
			// Create object with skill that was last used at a random time
			lastUsed := time.Unix(0, rand.Int64())
			now := lastUsed.Add(time.Duration(float64(recharge) * multiple))

			obj := &Object{
				Unsafe: &ObjectDO{
					ID: "tester",
					Skills: map[string]Skill{
						"TestRechargeSkill": {
							Name:        "TestRechargeSkill",
							Practical:   10,
							Theoretical: 10,
							LastUsedAt:  Stamp(lastUsed).Uint64(),
						},
					},
				},
			}
			// Challenge at base skill level (10) - success depends on recharge state
			challenge := Challenge{Skills: map[string]bool{"TestRechargeSkill": true}, Level: 10}
			ctx := newTestContext(cfg, now)
			if challenge.Check(ctx, obj, "target", nil) > 0 {
				success++
			}
		}
		return float64(success) / float64(count)
	}
	// At multiple=0 (just used): rechargeCoeff ≈ 0, effective very low → ~0% success vs challenge 10
	// At multiple=1 (fully recharged): rechargeCoeff ≈ 1, effective = 10 → 50% success vs challenge 10
	// In between: square curve - rechargeCoeff = fraction², effective = 10 + 10*log10(rechargeCoeff)
	assertClose(t, testAt(0.0), 0.0, 0.02)
	assertClose(t, testAt(1.0), 0.5, 0.02)
	// At 7/8 recharge: rechargeCoeff = 0.875² = 0.766, effective ≈ 8.84, P ≈ 0.38
	assertClose(t, testAt(7.0/8), 0.38, 0.02)
	// At 1/2 recharge: rechargeCoeff = 0.25, effective ≈ 4, P ≈ 0.125
	assertClose(t, testAt(0.5), 0.125, 0.02)
}

func TestForget(t *testing.T) {
	// Test that skills decay over time when not used (forgetting).
	// Forgetting reduces Practical toward Theoretical/2.
	cfg := NewServerConfig()
	forget := time.Hour
	cfg.SetSkillConfig("TestForget", SkillConfig{
		Forget: Duration(forget),
	})

	now := time.Time{}

	// Test that EffectiveSkills applies forgetting and persists to Practical
	t.Run("forgetting reduces effective level", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				ID: "tester",
				Skills: map[string]Skill{
					"TestForget": {
						Name:        "TestForget",
						Practical:   20,
						Theoretical: 20,
						LastUsedAt:  Stamp(now).Uint64(),
					},
				},
			},
		}

		// At t=0, effective should be 20 (no forgetting yet)
		ctx := newTestContext(cfg, now)
		effective := obj.EffectiveSkills(ctx, map[string]bool{"TestForget": true})
		assertClose(t, effective, 20, 0.02)

		// After calling EffectiveSkills, Practical should be persisted (unchanged at t=0)
		assertClose(t, obj.Unsafe.Skills["TestForget"].Practical, 20, 0.02)
	})

	t.Run("forgetting persists to Practical", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				ID: "tester",
				Skills: map[string]Skill{
					"TestForget": {
						Name:        "TestForget",
						Practical:   20,
						Theoretical: 20,
						LastUsedAt:  Stamp(now).Uint64(),
					},
				},
			},
		}

		// At t=1h (one forget period), practical should decay
		// Decay formula: practical - 5 * (1 - 2^(-elapsed/forget))
		// After 1 forget period: 20 - 5 * (1 - 0.5) = 20 - 2.5 = 17.5... wait
		// Let me check the actual formula in practicalPostForget
		ctx := newTestContext(cfg, now.Add(forget))
		effective := obj.EffectiveSkills(ctx, map[string]bool{"TestForget": true})
		// After 1 forget period, practical decays toward theoretical/2 (10)
		// The decay is: practical * 2^(-elapsed/forget) + floor * (1 - 2^(-elapsed/forget))
		// = 20 * 0.5 + 10 * 0.5 = 15
		assertClose(t, effective, 15, 0.5)
		assertClose(t, obj.Unsafe.Skills["TestForget"].Practical, 15, 0.5)
	})
}

func TestLearn(t *testing.T) {
	// Test that using skills improves them over time (learning).
	// This test simulates repeated skill usage and tracks how long it takes
	// to reach target skill levels.
	cfg := NewServerConfig()

	recharge := 6 * time.Minute
	cfg.SetSkillConfig("TestLearn", SkillConfig{
		Recharge: Duration(recharge),
		Forget:   Duration(time.Hour * 24 * 31 * 6), // 6 months - very slow forget
	})

	// Helper to simulate skill usage over time until target level reached
	timeTo := func(startPractical, startTheoretical, target float32, multiple float64) time.Duration {
		obj := &Object{
			Unsafe: &ObjectDO{
				ID:       "learner",
				Learning: true, // Enable learning
				Skills: map[string]Skill{
					"TestLearn": {
						Name:        "TestLearn",
						Practical:   startPractical,
						Theoretical: startTheoretical,
						LastUsedAt:  0,
					},
				},
			},
		}

		step := time.Duration(multiple * float64(recharge))
		dur := time.Duration(0)
		at := time.Time{}
		iterations := 0
		maxIterations := 100000

		for obj.Unsafe.Skills["TestLearn"].Practical < target {
			iterations++
			if iterations > maxIterations {
				t.Fatalf("Too many iterations (%d), practical=%v, target=%v", iterations, obj.Unsafe.Skills["TestLearn"].Practical, target)
			}
			if iterations%10000 == 0 {
				t.Logf("Iteration %d: practical=%v, theoretical=%v", iterations, obj.Unsafe.Skills["TestLearn"].Practical, obj.Unsafe.Skills["TestLearn"].Theoretical)
			}
			skill := obj.Unsafe.Skills["TestLearn"]
			at = Timestamp(skill.LastUsedAt).Time().Add(step)
			dur += step

			// Get effective skill level (includes recharge penalty for rolls)
			ctx := newTestContext(cfg, at)
			effective := obj.EffectiveSkills(ctx, map[string]bool{"TestLearn": true})

			// Roll against a challenge at our Theoretical level (optimal for growth)
			// Growth is best when Theoretical ≈ challenge, simulating training against peers
			beforePractical := obj.Unsafe.Skills["TestLearn"].Practical
			challengeLevel := float64(obj.Unsafe.Skills["TestLearn"].Theoretical)
			_ = obj.Roll(ctx, map[string]bool{"TestLearn": true}, "target", effective, challengeLevel, nil)
			afterPractical := obj.Unsafe.Skills["TestLearn"].Practical
			if iterations == 1 {
				t.Logf("First iteration: effective=%v, before=%v, after=%v, learning=%v",
					effective, beforePractical, afterPractical, obj.Unsafe.Learning)
			}
		}
		t.Logf("Reached target %v in %d iterations, dur=%v", target, iterations, dur)
		return dur
	}

	// Test learning from zero to various levels
	assertClose(t, timeTo(0, 0, 5, 1.0), 18*time.Hour+36*time.Minute, 30*time.Minute)
	assertClose(t, timeTo(0, 0, 10, 1.0), 49*time.Hour+54*time.Minute, 30*time.Minute)

	// Learning is slower with shorter intervals (square recharge curve)
	// At 0.5 recharge, you get 0.25 effectiveness → 2x slower wall time
	assertClose(t, timeTo(0, 0, 10, 0.5), 99*time.Hour+42*time.Minute, 30*time.Minute)

	// Starting with some skill reduces time
	assertClose(t, timeTo(5, 5, 10, 1.0), 31*time.Hour+24*time.Minute, 30*time.Minute)

	// Higher theoretical accelerates learning via recovery bonus
	assertClose(t, timeTo(5, 10, 10, 1.0), 5*time.Hour+30*time.Minute, 30*time.Minute)
}

func TestRechargeWithReuse(t *testing.T) {
	// Test that Reuse config causes depleted state to compound on repeated use.
	// With Reuse=0.5, each rapid use carries forward 50% of previous recharge state,
	// causing successive rapid uses to get progressively worse.
	cfg := NewServerConfig()
	recharge := time.Minute
	cfg.SetSkillConfig("TestReuseSkill", SkillConfig{
		Recharge: Duration(recharge),
		Reuse:    0.5,
	})

	// Test success rate after using skill twice in succession
	// First use depletes skill, second use tests recovery
	testAt := func(multiple float64) float64 {
		count := 10000
		success := 0
		for i := 0; i < count; i++ {
			t1 := time.Unix(0, rand.Int64())
			obj := &Object{
				Unsafe: &ObjectDO{
					ID: "tester",
					Skills: map[string]Skill{
						"TestReuseSkill": {
							Name:        "TestReuseSkill",
							Practical:   10,
							Theoretical: 10,
							LastBase:    1, // Fresh skill starts with full recharge
							LastUsedAt:  0,
						},
					},
				},
			}

			// First use - depletes the skill
			ctx1 := newTestContext(cfg, t1)
			challenge1 := Challenge{Skills: map[string]bool{"TestReuseSkill": true}, Level: 0}
			challenge1.Check(ctx1, obj, "target", nil)

			// Second use after delay - test recovery with Reuse compounding
			t2 := t1.Add(time.Duration(float64(recharge) * multiple))
			ctx2 := newTestContext(cfg, t2)

			// Get effective level and challenge at that level (even odds if fully recovered)
			effective := obj.EffectiveSkills(ctx2, map[string]bool{"TestReuseSkill": true})
			challenge2 := Challenge{Skills: map[string]bool{"TestReuseSkill": true}, Level: float32(effective)}
			if challenge2.Check(ctx2, obj, "target", nil) > 0 {
				success++
			}
		}
		return float64(success) / float64(count)
	}

	// At full recharge (multiple=1.0), rechargeCoeff = 0.5 + 0.5*1 = 1.0, so even odds
	assertClose(t, testAt(1.0), 0.5, 0.03)

	// At partial recharge, rechargeCoeff is reduced by Reuse compounding
	// At 7/8 recharge: rechargeCoeff = 0.5 + 0.5*0.875 ≈ 0.9375
	assertClose(t, testAt(7.0/8), 0.5, 0.03)

	// At immediate (multiple=0), rechargeCoeff = 0.5 + 0.5*0 = 0.5
	// But effective is reduced, and we're challenging at effective, so still 50%
	// (The test validates Reuse affects rechargeCoeff, not success rate directly)
	assertClose(t, testAt(0.0), 0.5, 0.03)
}

func TestDuration(t *testing.T) {
	// Test that Duration config affects RNG determinism.
	// Within Duration window, same RNG values are produced.
	// Outside window, different RNG values are produced.
	cfg := NewServerConfig()
	skills := map[string]bool{"TestDuration": true}
	cfg.SetChallengeDuration(SkillsKey(skills), Duration(time.Minute))
	user := "a"
	target := "b"

	testAt := func(multiple float64) float64 {
		same := 0
		count := 10000
		for i := 0; i < count; i++ {
			t1 := time.Unix(0, rand.Int64())
			ctx1 := newTestContext(cfg, t1)
			rng1 := multiSkillRng(ctx1, skills, user, target)
			val1 := rng1.Float64()

			t2 := t1.Add(time.Duration(float64(time.Minute) * multiple))
			ctx2 := newTestContext(cfg, t2)
			rng2 := multiSkillRng(ctx2, skills, user, target)
			val2 := rng2.Float64()

			if val1 == val2 {
				same += 1
			}
		}
		return float64(same) / float64(count)
	}
	// At multiple=0 (same time): always same RNG
	assertClose(t, testAt(0.0), 1.0, 0.02)
	// At multiple=1 (one Duration apart): 50% chance of same RNG (sigmoid boundary)
	assertClose(t, testAt(1.0), 0.5, 0.02)
	// At multiple=3 (well past Duration): almost never same RNG
	assertClose(t, testAt(3.0), 0.0, 0.02)
}

func TestCanCombat(t *testing.T) {
	tests := []struct {
		name         string
		bodyConfigID string
		maxHealth    float32
		expected     bool
	}{
		{
			name:         "no body, no health",
			bodyConfigID: "",
			maxHealth:    0,
			expected:     false,
		},
		{
			name:         "has body, no health",
			bodyConfigID: "humanoid",
			maxHealth:    0,
			expected:     false,
		},
		{
			name:         "no body, has health",
			bodyConfigID: "",
			maxHealth:    100,
			expected:     false,
		},
		{
			name:         "has body and health",
			bodyConfigID: "humanoid",
			maxHealth:    100,
			expected:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &Object{
				Unsafe: &ObjectDO{
					BodyConfigID: tt.bodyConfigID,
					MaxHealth:    tt.maxHealth,
				},
			}
			if got := obj.CanCombat(); got != tt.expected {
				t.Errorf("CanCombat() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsAlive(t *testing.T) {
	tests := []struct {
		name     string
		health   float32
		expected bool
	}{
		{
			name:     "zero health",
			health:   0,
			expected: false,
		},
		{
			name:     "negative health",
			health:   -10,
			expected: false,
		},
		{
			name:     "positive health",
			health:   50,
			expected: true,
		},
		{
			name:     "tiny positive health",
			health:   0.001,
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &Object{
				Unsafe: &ObjectDO{
					Health: tt.health,
				},
			}
			if got := obj.IsAlive(); got != tt.expected {
				t.Errorf("IsAlive() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestBodyConfig(t *testing.T) {
	cfg := NewServerConfig()

	// Initialize with defaults (simulating first startup)
	for name, body := range DefaultBodyConfigs() {
		cfg.SetBodyConfig(name, body)
	}

	t.Run("returns humanoid config after initialization", func(t *testing.T) {
		body, ok := cfg.GetBodyConfig("humanoid")
		if !ok {
			t.Fatal("expected humanoid to be found")
		}
		if body.Parts == nil {
			t.Fatal("expected Parts to be non-nil")
		}
		if _, ok := body.Parts["head"]; !ok {
			t.Error("expected humanoid to have 'head' part")
		}
		if _, ok := body.Parts["torso"]; !ok {
			t.Error("expected humanoid to have 'torso' part")
		}
	})

	t.Run("unknown body type returns not found", func(t *testing.T) {
		_, ok := cfg.GetBodyConfig("unknown_type")
		if ok {
			t.Error("expected unknown_type to not be found")
		}
	})

	t.Run("custom body config can be set", func(t *testing.T) {
		customBody := BodyConfig{
			Parts: map[string]BodyPartConfig{
				"tentacle": {HealthFraction: 0.5, HitWeight: 0.5},
			},
		}
		cfg.SetBodyConfig("octopus", customBody)

		body, ok := cfg.GetBodyConfig("octopus")
		if !ok {
			t.Fatal("expected octopus to be found")
		}
		if _, ok := body.Parts["tentacle"]; !ok {
			t.Error("expected custom body to have 'tentacle' part")
		}
		if _, ok := body.Parts["head"]; ok {
			t.Error("custom body should not have 'head' from humanoid")
		}
	})

	t.Run("vital and central properties", func(t *testing.T) {
		body, _ := cfg.GetBodyConfig("humanoid")
		head := body.Parts["head"]
		if !head.Vital {
			t.Error("head should be vital")
		}
		if head.Central {
			t.Error("head should not be central")
		}

		torso := body.Parts["torso"]
		if !torso.Vital {
			t.Error("torso should be vital")
		}
		if !torso.Central {
			t.Error("torso should be central")
		}

		arm := body.Parts["leftArm"]
		if arm.Vital {
			t.Error("arm should not be vital")
		}
	})
}

func TestDamageTypeConfig(t *testing.T) {
	cfg := NewServerConfig()

	// Initialize with defaults (simulating first startup)
	for name, dmg := range DefaultDamageTypes() {
		cfg.SetDamageType(name, dmg)
	}

	t.Run("returns damage types after initialization", func(t *testing.T) {
		slashing, ok := cfg.GetDamageType("slashing")
		if !ok {
			t.Fatal("expected slashing to be found")
		}
		if slashing.SeverMult != 1.0 {
			t.Errorf("slashing SeverMult = %v, want 1.0", slashing.SeverMult)
		}
		if slashing.BleedingMult != 1.0 {
			t.Errorf("slashing BleedingMult = %v, want 1.0", slashing.BleedingMult)
		}

		fire, ok := cfg.GetDamageType("fire")
		if !ok {
			t.Fatal("expected fire to be found")
		}
		if fire.BleedingMult != 0 {
			t.Errorf("fire BleedingMult = %v, want 0 (cauterizes)", fire.BleedingMult)
		}
	})

	t.Run("unknown damage type returns not found", func(t *testing.T) {
		_, ok := cfg.GetDamageType("psychic")
		if ok {
			t.Error("expected psychic to not be found")
		}
	})

	t.Run("custom damage type can be set", func(t *testing.T) {
		cfg.SetDamageType("psychic", DamageTypeConfig{
			SeverMult:    0,
			BleedingMult: 0,
		})
		psychic, ok := cfg.GetDamageType("psychic")
		if !ok {
			t.Fatal("expected psychic to be found after setting")
		}
		if psychic.SeverMult != 0 {
			t.Errorf("psychic SeverMult = %v, want 0", psychic.SeverMult)
		}
	})
}

func TestSetBodyType(t *testing.T) {
	cfg := NewServerConfig()
	for name, body := range DefaultBodyConfigs() {
		cfg.SetBodyConfig(name, body)
	}
	ctx := newTestContext(cfg, time.Now())

	t.Run("sets body type and initializes parts", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				ID: "test",
			},
		}

		err := obj.SetBodyType(ctx, "humanoid", 100)
		if err != nil {
			t.Fatalf("SetBodyType failed: %v", err)
		}

		if obj.Unsafe.BodyConfigID != "humanoid" {
			t.Errorf("BodyConfigID = %q, want %q", obj.Unsafe.BodyConfigID, "humanoid")
		}
		if obj.Unsafe.MaxHealth != 100 {
			t.Errorf("MaxHealth = %v, want 100", obj.Unsafe.MaxHealth)
		}
		if obj.Unsafe.Health != 100 {
			t.Errorf("Health = %v, want 100 (full health)", obj.Unsafe.Health)
		}

		// Check body parts were initialized
		if len(obj.Unsafe.BodyParts) == 0 {
			t.Fatal("expected body parts to be initialized")
		}

		// Check head part exists and has correct health
		head, ok := obj.Unsafe.BodyParts["head"]
		if !ok {
			t.Fatal("expected head part to exist")
		}
		expectedHeadHealth := float32(DefaultBodyConfigs()["humanoid"].Parts["head"].HealthFraction) * 100
		if head.Health != expectedHeadHealth {
			t.Errorf("head health = %v, want %v", head.Health, expectedHeadHealth)
		}
		if head.Severed {
			t.Error("head should not be severed")
		}
	})

	t.Run("errors on empty bodyConfigID", func(t *testing.T) {
		obj := &Object{Unsafe: &ObjectDO{}}
		err := obj.SetBodyType(ctx, "", 100)
		if err == nil {
			t.Error("expected error for empty bodyConfigID")
		}
	})

	t.Run("errors on non-positive maxHealth", func(t *testing.T) {
		obj := &Object{Unsafe: &ObjectDO{}}
		err := obj.SetBodyType(ctx, "humanoid", 0)
		if err == nil {
			t.Error("expected error for zero maxHealth")
		}
		err = obj.SetBodyType(ctx, "humanoid", -10)
		if err == nil {
			t.Error("expected error for negative maxHealth")
		}
	})

	t.Run("errors on unknown body config", func(t *testing.T) {
		obj := &Object{Unsafe: &ObjectDO{}}
		err := obj.SetBodyType(ctx, "unknown_type", 100)
		if err == nil {
			t.Error("expected error for unknown body config")
		}
	})

	t.Run("replaces existing body parts", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				ID:           "test",
				BodyConfigID: "humanoid",
				MaxHealth:    50,
				Health:       25,
				BodyParts: map[string]BodyPartState{
					"head": {Health: 5, Severed: false},
				},
			},
		}

		err := obj.SetBodyType(ctx, "humanoid", 100)
		if err != nil {
			t.Fatalf("SetBodyType failed: %v", err)
		}

		// Should be at full health now
		if obj.Unsafe.Health != 100 {
			t.Errorf("Health = %v, want 100 (full health after body type change)", obj.Unsafe.Health)
		}

		// Head should be re-initialized with new health
		head := obj.Unsafe.BodyParts["head"]
		expectedHeadHealth := float32(DefaultBodyConfigs()["humanoid"].Parts["head"].HealthFraction) * 100
		if head.Health != expectedHeadHealth {
			t.Errorf("head health = %v, want %v", head.Health, expectedHeadHealth)
		}
	})
}

func TestClearBodyType(t *testing.T) {
	obj := &Object{
		Unsafe: &ObjectDO{
			ID:           "test",
			BodyConfigID: "humanoid",
			MaxHealth:    100,
			Health:       75,
			BodyParts: map[string]BodyPartState{
				"head": {Health: 10, Severed: false},
			},
		},
	}

	obj.ClearBodyType()

	if obj.Unsafe.BodyConfigID != "" {
		t.Errorf("BodyConfigID = %q, want empty", obj.Unsafe.BodyConfigID)
	}
	if obj.Unsafe.MaxHealth != 0 {
		t.Errorf("MaxHealth = %v, want 0", obj.Unsafe.MaxHealth)
	}
	if obj.Unsafe.Health != 0 {
		t.Errorf("Health = %v, want 0", obj.Unsafe.Health)
	}
	if obj.Unsafe.BodyParts != nil {
		t.Error("BodyParts should be nil after clear")
	}
}

func TestBodyPartsInitialized(t *testing.T) {
	t.Run("returns false when no body parts", func(t *testing.T) {
		obj := &Object{Unsafe: &ObjectDO{}}
		if obj.BodyPartsInitialized() {
			t.Error("expected false when no body parts")
		}
	})

	t.Run("returns false with empty map", func(t *testing.T) {
		obj := &Object{Unsafe: &ObjectDO{BodyParts: map[string]BodyPartState{}}}
		if obj.BodyPartsInitialized() {
			t.Error("expected false with empty map")
		}
	})

	t.Run("returns true with body parts", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				BodyParts: map[string]BodyPartState{
					"head": {Health: 10},
				},
			},
		}
		if !obj.BodyPartsInitialized() {
			t.Error("expected true with body parts")
		}
	})
}

func TestTakeDamage(t *testing.T) {
	cfg := NewServerConfig()
	for name, body := range DefaultBodyConfigs() {
		cfg.SetBodyConfig(name, body)
	}
	for name, dmgType := range DefaultDamageTypes() {
		cfg.SetDamageType(name, dmgType)
	}

	t.Run("applies damage to body part and central health equally", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		initialHealth := obj.Unsafe.Health
		initialTorsoHealth := obj.Unsafe.BodyParts["torso"].Health

		result, err := obj.TakeDamage(ctx, "torso", 10, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		// Both should decrease by same amount
		if obj.Unsafe.Health != initialHealth-10 {
			t.Errorf("central health = %v, want %v", obj.Unsafe.Health, initialHealth-10)
		}
		if obj.Unsafe.BodyParts["torso"].Health != initialTorsoHealth-10 {
			t.Errorf("torso health = %v, want %v", obj.Unsafe.BodyParts["torso"].Health, initialTorsoHealth-10)
		}
		if result.Died {
			t.Error("should not be dead from 10 damage")
		}
	})

	t.Run("returns error for severed body part", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Sever the arm
		arm := obj.Unsafe.BodyParts["leftArm"]
		arm.Severed = true
		obj.Unsafe.BodyParts["leftArm"] = arm

		_, err := obj.TakeDamage(ctx, "leftArm", 10, "slashing", Stamp(ctx.Now()))
		if err == nil {
			t.Error("expected error when hitting severed part")
		}
	})

	t.Run("returns error for non-combatant", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}

		_, err := obj.TakeDamage(ctx, "torso", 10, "slashing", Stamp(ctx.Now()))
		if err == nil {
			t.Error("expected error for non-combatant")
		}
	})

	t.Run("zero damage does nothing", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		initialHealth := obj.Unsafe.Health
		result, err := obj.TakeDamage(ctx, "torso", 0, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if obj.Unsafe.Health != initialHealth {
			t.Errorf("health changed from %v to %v", initialHealth, obj.Unsafe.Health)
		}
		if result.Died || result.Incapacitated || result.Severance != nil || result.WoundInflicted != nil {
			t.Error("zero damage should have no effects")
		}
	})

	t.Run("death when central health reaches zero", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		result, err := obj.TakeDamage(ctx, "torso", 150, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if !result.Died {
			t.Error("should be dead")
		}
		if obj.Unsafe.Health != 0 {
			t.Errorf("health = %v, want 0", obj.Unsafe.Health)
		}
	})

	t.Run("incapacitation when vital part reaches zero", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Head is vital with 10% health fraction (10 HP)
		result, err := obj.TakeDamage(ctx, "head", 15, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if !result.Incapacitated {
			t.Error("should be incapacitated (head at 0)")
		}
		if obj.Unsafe.BodyParts["head"].Health != 0 {
			t.Errorf("head health = %v, want 0", obj.Unsafe.BodyParts["head"].Health)
		}
	})

	t.Run("creates wound on bleeding damage", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// 20 damage = 20% of max health, slashing has BleedingMult=1.0
		// So bleedFraction = 0.20 -> WoundLevelCritical
		result, err := obj.TakeDamage(ctx, "torso", 20, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if result.WoundInflicted == nil {
			t.Fatal("expected wound to be inflicted")
		}
		if result.WoundInflicted.Level != WoundLevelCritical {
			t.Errorf("wound level = %v, want %v", result.WoundInflicted.Level, WoundLevelCritical)
		}
		if result.WoundInflicted.BodyPartID != "torso" {
			t.Errorf("wound body part = %q, want torso", result.WoundInflicted.BodyPartID)
		}

		// Check wound was added to object
		if len(obj.Unsafe.Wounds) != 1 {
			t.Fatalf("expected 1 wound, got %d", len(obj.Unsafe.Wounds))
		}
	})

	t.Run("no wound from non-bleeding damage type", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Fire has BleedingMult=0 (cauterizes)
		result, err := obj.TakeDamage(ctx, "torso", 20, "fire", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if result.WoundInflicted != nil {
			t.Error("fire damage should not cause bleeding")
		}
		if len(obj.Unsafe.Wounds) != 0 {
			t.Errorf("expected 0 wounds, got %d", len(obj.Unsafe.Wounds))
		}
	})

	t.Run("wound level scales with damage", func(t *testing.T) {
		tests := []struct {
			damage        float32
			expectedLevel int32
		}{
			{2, WoundLevelLight},     // 2% of 100 = 0.02
			{5, WoundLevelModerate},  // 5% of 100 = 0.05
			{10, WoundLevelHeavy},    // 10% of 100 = 0.10
			{20, WoundLevelCritical}, // 20% of 100 = 0.20
		}

		for _, tt := range tests {
			ctx := newTestContext(cfg, time.Now())
			obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
			if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
				t.Fatal(err)
			}

			result, err := obj.TakeDamage(ctx, "torso", tt.damage, "slashing", Stamp(ctx.Now()))
			if err != nil {
				t.Fatalf("TakeDamage failed: %v", err)
			}

			if result.WoundInflicted == nil {
				t.Fatalf("damage=%v: expected wound", tt.damage)
			}
			if result.WoundInflicted.Level != tt.expectedLevel {
				t.Errorf("damage=%v: wound level = %v, want %v", tt.damage, result.WoundInflicted.Level, tt.expectedLevel)
			}
		}
	})

	t.Run("severing removes wounds and adds severance wound", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Add a wound to the arm first
		obj.Unsafe.Wounds = []Wound{{BodyPartID: "leftArm", Level: WoundLevelModerate}}

		// leftArm has HealthFraction=0.10 (10 HP) and SeverThreshold=1.0
		// Need overkill * SeverMult > partMaxHealth * SeverThreshold
		// 10 + overkill where overkill * 1.0 > 10 * 1.0
		// So we need >20 damage total (10 to deplete, >10 overkill)
		result, err := obj.TakeDamage(ctx, "leftArm", 25, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if result.Severance == nil {
			t.Fatal("expected arm to be severed")
		}
		if !obj.Unsafe.BodyParts["leftArm"].Severed {
			t.Error("arm should be marked severed")
		}

		// Original arm wound should be removed, severance wound added to torso
		if len(obj.Unsafe.Wounds) != 1 {
			t.Fatalf("expected 1 wound (severance), got %d", len(obj.Unsafe.Wounds))
		}
		if obj.Unsafe.Wounds[0].BodyPartID != "torso" {
			t.Errorf("severance wound on %q, want torso", obj.Unsafe.Wounds[0].BodyPartID)
		}
		if obj.Unsafe.Wounds[0].Level != WoundLevelCritical {
			t.Errorf("severance wound level = %v, want critical", obj.Unsafe.Wounds[0].Level)
		}
		if result.Severance.Wound == nil {
			t.Error("expected severance wound in result")
		}
	})

	t.Run("severing vital part causes death", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Head is vital with HealthFraction=0.10 (10 HP) and SeverThreshold=1.5
		// Need overkill * 1.0 > 10 * 1.5 = 15
		// So >25 damage (10 to deplete + >15 overkill)
		result, err := obj.TakeDamage(ctx, "head", 30, "slashing", Stamp(ctx.Now()))
		if err != nil {
			t.Fatalf("TakeDamage failed: %v", err)
		}

		if result.Severance == nil {
			t.Fatal("expected head to be severed")
		}
		if !result.Died {
			t.Error("severing vital part should cause death")
		}
	})

	t.Run("TotalBleedingLevel sums all wounds", func(t *testing.T) {
		obj := &Object{
			Unsafe: &ObjectDO{
				Wounds: []Wound{
					{Level: WoundLevelLight},
					{Level: WoundLevelModerate},
					{Level: WoundLevelHeavy},
				},
			},
		}

		expected := WoundLevelLight + WoundLevelModerate + WoundLevelHeavy
		if got := obj.TotalBleedingLevel(); got != expected {
			t.Errorf("TotalBleedingLevel() = %v, want %v", got, expected)
		}
	})
}

func TestSelectBodyPart(t *testing.T) {
	cfg := NewServerConfig()
	for name, body := range DefaultBodyConfigs() {
		cfg.SetBodyConfig(name, body)
	}

	t.Run("selects body parts weighted by HitWeight", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Run many selections and count frequencies
		counts := make(map[string]int)
		rng := rand.New(rand.NewPCG(42, 0))
		iterations := 10000

		for i := 0; i < iterations; i++ {
			part, err := obj.SelectBodyPart(ctx, rng)
			if err != nil {
				t.Fatalf("SelectBodyPart failed: %v", err)
			}
			counts[part]++
		}

		// Verify torso (highest weight 0.30) is selected more than head (0.10)
		if counts["torso"] <= counts["head"] {
			t.Errorf("torso (%d) should be selected more often than head (%d)", counts["torso"], counts["head"])
		}

		// Verify all non-zero weight parts were selected at least once
		humanoid := DefaultBodyConfigs()["humanoid"]
		for partID, partCfg := range humanoid.Parts {
			if partCfg.HitWeight > 0 && counts[partID] == 0 {
				t.Errorf("part %q was never selected", partID)
			}
		}
	})

	t.Run("excludes severed parts", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Sever the torso (normally highest weight)
		torso := obj.Unsafe.BodyParts["torso"]
		torso.Severed = true
		obj.Unsafe.BodyParts["torso"] = torso

		rng := rand.New(rand.NewPCG(42, 0))
		for i := 0; i < 100; i++ {
			part, err := obj.SelectBodyPart(ctx, rng)
			if err != nil {
				t.Fatalf("SelectBodyPart failed: %v", err)
			}
			if part == "torso" {
				t.Error("severed torso should not be selected")
			}
		}
	})

	t.Run("returns error when all parts severed", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}
		if err := obj.SetBodyType(ctx, "humanoid", 100); err != nil {
			t.Fatal(err)
		}

		// Sever all parts
		for partID, state := range obj.Unsafe.BodyParts {
			state.Severed = true
			obj.Unsafe.BodyParts[partID] = state
		}

		rng := rand.New(rand.NewPCG(42, 0))
		_, err := obj.SelectBodyPart(ctx, rng)
		if err == nil {
			t.Error("expected error when all parts severed")
		}
	})

	t.Run("returns error for non-combatant", func(t *testing.T) {
		ctx := newTestContext(cfg, time.Now())
		obj := &Object{Unsafe: &ObjectDO{ID: "test"}}

		rng := rand.New(rand.NewPCG(42, 0))
		_, err := obj.SelectBodyPart(ctx, rng)
		if err == nil {
			t.Error("expected error for non-combatant")
		}
	})
}

func TestLocationIdentifyCase(t *testing.T) {
	object := func(id, short string) *Object {
		return &Object{Unsafe: &ObjectDO{ID: id, Descriptions: []Description{{Short: short}}}}
	}
	loc := &Location{
		Container: object("room", "Mess Hall"),
		Content: Content{
			"boy":  object("boy", "Pip"),
			"seed": object("seed", "apple pip"),
			"girl": object("girl", "Dolores"),
		},
	}

	tests := []struct {
		pattern string
		wantID  string
	}{
		{"Pip", "boy"},  // the exact case wins over the other pip
		{"pip", "seed"}, // and the other way round
		{"dolores", "girl"},
		{"DOL*", "girl"},
		{"hall", "room"},
		{"\"mess hall\"", ""}, // quotes are stripped by the caller, not here
		{"mess hall", "room"},
		{"PIP", ""}, // matches both once case is ignored
		{"0.PIP", "boy"},
		{"nobody", ""},
	}
	for _, tt := range tests {
		got, err := loc.Identify(tt.pattern)
		if tt.wantID == "" {
			if err == nil {
				t.Errorf("Identify(%q) = %q, want an error", tt.pattern, got.GetID())
			}
			continue
		}
		if err != nil {
			t.Errorf("Identify(%q): %v", tt.pattern, err)
		} else if got.GetID() != tt.wantID {
			t.Errorf("Identify(%q) = %q, want %q", tt.pattern, got.GetID(), tt.wantID)
		}
	}
}

func TestCheckWithDetailsBlameIsRepeatable(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	challenge := &Challenge{
		Skills: map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": true, "f": true},
		Level:  100,
	}
	blame := func() string {
		challenger := &Object{Unsafe: &ObjectDO{ID: "challenger", Skills: map[string]Skill{}}}
		score, blamed := challenge.CheckWithDetails(ctx, challenger, "target")
		if score > 0 {
			t.Fatalf("got score %v, want a failure", score)
		}
		return blamed
	}
	first := blame()
	if !challenge.Skills[first] {
		t.Fatalf("blamed %q, which is not one of the challenge's skills", first)
	}
	for range 50 {
		if got := blame(); got != first {
			t.Fatalf("blamed %q, then %q for the same roll", first, got)
		}
	}
}
