package game

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zond/juicemud/structs"
)

func TestParseShellTokens(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		n          int
		wantTokens []string
		wantRest   string
	}{
		{
			name:       "empty input",
			input:      "",
			n:          0,
			wantTokens: nil,
			wantRest:   "",
		},
		{
			name:       "single token",
			input:      "hello",
			n:          0,
			wantTokens: []string{"hello"},
			wantRest:   "",
		},
		{
			name:       "multiple tokens",
			input:      "hello world foo",
			n:          0,
			wantTokens: []string{"hello", "world", "foo"},
			wantRest:   "",
		},
		{
			name:       "limit tokens",
			input:      "hello world foo bar",
			n:          2,
			wantTokens: []string{"hello", "world"},
			wantRest:   "foo bar",
		},
		{
			name:       "single quotes",
			input:      "'hello world'",
			n:          0,
			wantTokens: []string{"hello world"},
			wantRest:   "",
		},
		{
			name:       "double quotes",
			input:      `"hello world"`,
			n:          0,
			wantTokens: []string{"hello world"},
			wantRest:   "",
		},
		{
			name:       "mixed quotes",
			input:      `'hello' "world"`,
			n:          0,
			wantTokens: []string{"hello", "world"},
			wantRest:   "",
		},
		{
			name:       "backslash escape outside quotes",
			input:      `hello\ world`,
			n:          0,
			wantTokens: []string{"hello world"},
			wantRest:   "",
		},
		{
			name:       "backslash escape inside double quotes",
			input:      `"hello\"world"`,
			n:          0,
			wantTokens: []string{`hello"world`},
			wantRest:   "",
		},
		{
			name:       "limit with quotes preserves rest",
			input:      `#objectID Spawn.Container "some value"`,
			n:          2,
			wantTokens: []string{"#objectID", "Spawn.Container"},
			wantRest:   `"some value"`,
		},
		{
			name:       "whitespace handling",
			input:      "  hello   world  ",
			n:          0,
			wantTokens: []string{"hello", "world"},
			wantRest:   "",
		},
		{
			name:       "tabs as whitespace",
			input:      "hello\tworld",
			n:          0,
			wantTokens: []string{"hello", "world"},
			wantRest:   "",
		},
		{
			name:       "limit one returns rest",
			input:      "first second third",
			n:          1,
			wantTokens: []string{"first"},
			wantRest:   "second third",
		},
		{
			name:       "adjacent quotes",
			input:      `"hello"'world'`,
			n:          0,
			wantTokens: []string{"helloworld"},
			wantRest:   "",
		},
		{
			name:       "quote in middle of token",
			input:      `foo"bar baz"qux`,
			n:          0,
			wantTokens: []string{"foobar bazqux"},
			wantRest:   "",
		},
		{
			name:       "unclosed single quote",
			input:      "'hello",
			n:          0,
			wantTokens: []string{"hello"},
			wantRest:   "",
		},
		{
			name:       "unclosed double quote",
			input:      `"hello`,
			n:          0,
			wantTokens: []string{"hello"},
			wantRest:   "",
		},
		{
			name:       "trailing backslash",
			input:      `hello\`,
			n:          0,
			wantTokens: []string{"hello"},
			wantRest:   "",
		},
		{
			name:       "setstate typical usage",
			input:      "/setstate Spawn.Container genesis",
			n:          2,
			wantTokens: []string{"/setstate", "Spawn.Container"},
			wantRest:   "genesis",
		},
		{
			name:       "json value preserved",
			input:      `/setstate Foo {"nested": "value"}`,
			n:          2,
			wantTokens: []string{"/setstate", "Foo"},
			wantRest:   `{"nested": "value"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotTokens, gotRest := parseShellTokens(tt.input, tt.n)
			if !reflect.DeepEqual(gotTokens, tt.wantTokens) {
				t.Errorf("parseShellTokens(%q, %d) tokens = %v, want %v", tt.input, tt.n, gotTokens, tt.wantTokens)
			}
			if gotRest != tt.wantRest {
				t.Errorf("parseShellTokens(%q, %d) rest = %q, want %q", tt.input, tt.n, gotRest, tt.wantRest)
			}
		})
	}
}

func TestNavigatePath(t *testing.T) {
	data := map[string]any{
		"simple": "value",
		"nested": map[string]any{
			"level1": map[string]any{
				"level2": "deep value",
			},
		},
		"array":  []any{"a", "b", "c"},
		"number": 42,
	}

	tests := []struct {
		name string
		path string
		want any
	}{
		{
			name: "empty path returns whole map",
			path: "",
			want: data,
		},
		{
			name: "dot returns whole map",
			path: ".",
			want: data,
		},
		{
			name: "simple key",
			path: "simple",
			want: "value",
		},
		{
			name: "nested path",
			path: "nested.level1.level2",
			want: "deep value",
		},
		{
			name: "nested map",
			path: "nested.level1",
			want: map[string]any{"level2": "deep value"},
		},
		{
			name: "array value",
			path: "array",
			want: []any{"a", "b", "c"},
		},
		{
			name: "number value",
			path: "number",
			want: 42,
		},
		{
			name: "non-existent key",
			path: "missing",
			want: nil,
		},
		{
			name: "non-existent nested key",
			path: "nested.missing.key",
			want: nil,
		},
		{
			name: "path through non-map",
			path: "simple.key",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := navigatePath(data, tt.path)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("navigatePath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestSetPath(t *testing.T) {
	tests := []struct {
		name    string
		initial map[string]any
		path    string
		value   any
		wantErr bool
		wantMap map[string]any
	}{
		{
			name:    "set simple key",
			initial: map[string]any{},
			path:    "key",
			value:   "value",
			wantMap: map[string]any{"key": "value"},
		},
		{
			name:    "set nested key creates intermediates",
			initial: map[string]any{},
			path:    "a.b.c",
			value:   "deep",
			wantMap: map[string]any{
				"a": map[string]any{
					"b": map[string]any{
						"c": "deep",
					},
				},
			},
		},
		{
			name:    "update existing key",
			initial: map[string]any{"key": "old"},
			path:    "key",
			value:   "new",
			wantMap: map[string]any{"key": "new"},
		},
		{
			name: "update nested key",
			initial: map[string]any{
				"parent": map[string]any{
					"child": "old",
				},
			},
			path:  "parent.child",
			value: "new",
			wantMap: map[string]any{
				"parent": map[string]any{
					"child": "new",
				},
			},
		},
		{
			name:    "set numeric value",
			initial: map[string]any{},
			path:    "count",
			value:   42,
			wantMap: map[string]any{"count": 42},
		},
		{
			name:    "set object value",
			initial: map[string]any{},
			path:    "config",
			value:   map[string]any{"nested": "value"},
			wantMap: map[string]any{"config": map[string]any{"nested": "value"}},
		},
		{
			name:    "error when path through non-map",
			initial: map[string]any{"str": "value"},
			path:    "str.key",
			value:   "new",
			wantErr: true,
		},
		{
			name:    "error on empty path",
			initial: map[string]any{},
			path:    "",
			value:   "value",
			wantErr: true,
		},
		{
			name:    "error on dot path",
			initial: map[string]any{},
			path:    ".",
			value:   "value",
			wantErr: true,
		},
		{
			name:    "error on path too deep",
			initial: map[string]any{},
			path:    "a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r.s.t.u", // 21 levels > maxPathDepth
			value:   "deep",
			wantErr: true,
		},
		{
			name:    "max depth allowed",
			initial: map[string]any{},
			path:    "a.b.c.d.e.f.g.h.i.j.k.l.m.n.o.p.q.r.s.t", // 20 levels = maxPathDepth
			value:   "deep",
			wantErr: false,
			wantMap: map[string]any{
				"a": map[string]any{
					"b": map[string]any{
						"c": map[string]any{
							"d": map[string]any{
								"e": map[string]any{
									"f": map[string]any{
										"g": map[string]any{
											"h": map[string]any{
												"i": map[string]any{
													"j": map[string]any{
														"k": map[string]any{
															"l": map[string]any{
																"m": map[string]any{
																	"n": map[string]any{
																		"o": map[string]any{
																			"p": map[string]any{
																				"q": map[string]any{
																					"r": map[string]any{
																						"s": map[string]any{
																							"t": "deep",
																						},
																					},
																				},
																			},
																		},
																	},
																},
															},
														},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := copyMap(tt.initial)
			err := setPath(data, tt.path, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("setPath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !reflect.DeepEqual(data, tt.wantMap) {
				t.Errorf("setPath() result = %v, want %v", data, tt.wantMap)
			}
		})
	}
}

// copyMap creates a deep copy of a map[string]any.
func copyMap(m map[string]any) map[string]any {
	result := make(map[string]any)
	for k, v := range m {
		if nested, ok := v.(map[string]any); ok {
			result[k] = copyMap(nested)
		} else {
			result[k] = v
		}
	}
	return result
}

func TestFindExit(t *testing.T) {
	exit := func(name string) structs.Exit {
		return structs.Exit{Descriptions: []structs.Description{{Short: name}}}
	}
	exits := []structs.Exit{exit("north"), exit("heavy door"), exit("door")}

	tests := []struct {
		line string
		want string // name of the expected exit, "" for none
	}{
		{"north", "north"},
		{"n", "north"},
		{"north quickly", "north"},
		{"heavy door", "heavy door"},
		{"  heavy   door ", "heavy door"},
		{"door", "door"},
		{"heavy", ""},
		{"heavy door now", ""},
		{"south", ""},
	}
	for _, tt := range tests {
		words := strings.Fields(tt.line)
		got := findExit(exits, words[0], tt.line)
		if tt.want == "" {
			if got != nil {
				t.Errorf("findExit(%q) = %q, want none", tt.line, got.Name())
			}
		} else if got == nil || got.Name() != tt.want {
			t.Errorf("findExit(%q) = %v, want %q", tt.line, got, tt.want)
		}
	}
}

func TestIdentifyTargets(t *testing.T) {
	object := func(id string, short string) *structs.Object {
		return &structs.Object{Unsafe: &structs.ObjectDO{
			ID:           id,
			Descriptions: []structs.Description{{Short: short}},
		}}
	}
	// Matches are numbered in order of ID, so 0.door is the iron door.
	loc := &structs.Location{
		Container: object("room", "stone hall"),
		Content: structs.Content{
			"me":   object("me", "alice"),
			"oak":  object("oak", "oak door"),
			"iron": object("iron", "iron door"),
			"key":  object("key", "brass key"),
		},
	}

	tests := []struct {
		line string
		want []string
	}{
		{"open", nil},
		{"open nothing", nil},
		{"open door", nil}, // two doors and no pick
		{"open 0.door", []string{"iron"}},
		{"open 1.door", []string{"oak"}},
		{"open oak", []string{"oak"}},
		{"open \"oak door\"", []string{"oak"}},
		{"open oak with key", []string{"oak", "key"}},
		{"open oak oak", []string{"oak"}},
		{"poke alice", nil}, // never the player's own object
		{"shake hall", []string{"room"}},
		{"say don't open oak", []string{"oak"}},
	}
	for _, tt := range tests {
		if got := identifyTargets(loc, "me", tt.line); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("identifyTargets(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}
