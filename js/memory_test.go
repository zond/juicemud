package js

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
	"rogchap.com/v8go"
)

// useSingleMachine replaces the pool with one new machine for the duration of
// the test, so that every run is known to use it.
func useSingleMachine(t *testing.T) *machine {
	t.Helper()
	m, err := newMachine()
	if err != nil {
		t.Fatal(err)
	}
	pool := machines
	machines = make(chan *machine, 1)
	machines <- m
	t.Cleanup(func() {
		machines = pool
		m.vctx.Close()
		m.iso.Dispose()
	})
	return m
}

// TestRunsDoNotAccumulateMemory tests that runs leave nothing behind in the
// reused context, where it would add up until the server ran out of memory.
func TestRunsDoNotAccumulateMemory(t *testing.T) {
	m := useSingleMachine(t)
	target := Target{
		Source: `
addCallback('test', ['tag'], (msg) => { state.got = echo(msg); });
try { fail(); } catch (e) {}
`,
		Origin:    "accumulate.js",
		State:     fmt.Sprintf(`{"pad":%q}`, strings.Repeat("x", 10000)),
		Callbacks: Callbacks{},
	}
	target.Callbacks["echo"] = func(rc *RunContext, info *v8go.FunctionCallbackInfo) *v8go.Value {
		var arg any
		if err := rc.Copy(&arg, info.Args()[0]); err != nil {
			return rc.Throw("%v", err)
		}
		res, err := rc.JSFromGo(arg)
		if err != nil {
			return rc.Throw("%v", err)
		}
		return res
	}
	target.Callbacks["fail"] = func(rc *RunContext, info *v8go.FunctionCallbackInfo) *v8go.Value {
		return rc.Throw("failed")
	}
	run := func() {
		t.Helper()
		if _, err := target.Run(context.Background(), &structs.Call{Name: "test", Tag: "tag", Message: `{"a":1}`}, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	run()
	values, functions := m.vctx.RetainedValueCount(), len(m.functions)
	for i := 0; i < 100; i++ {
		run()
	}
	if got := m.vctx.RetainedValueCount(); got != values {
		t.Errorf("got %d retained values after 100 more runs, want %d", got, values)
	}
	if got := len(m.functions); got != functions {
		t.Errorf("got %d functions after 100 more runs, want %d", got, functions)
	}
}

// TestTimeoutReleasesMachine tests that a timed out run leaves its machine
// ready for the next one.
func TestTimeoutReleasesMachine(t *testing.T) {
	useSingleMachine(t)
	for i := 0; i < 10; i++ {
		if _, err := (Target{Source: `for (;;) {}`, Origin: "loop.js"}).Run(context.Background(), nil, 5*time.Millisecond); !errors.Is(err, ErrTimeout) {
			t.Fatalf("got %v, want ErrTimeout", err)
		}
		if _, err := (Target{Source: `state.n = 1;`, Origin: "normal.js"}).Run(context.Background(), nil, time.Second); err != nil {
			t.Fatal(err)
		}
	}
}

// TestUnavailableFunction tests that a Go function from an earlier run can't
// be called by a run that wasn't given it.
func TestUnavailableFunction(t *testing.T) {
	useSingleMachine(t)
	called := 0
	target := Target{
		Source: `secret();`,
		Origin: "secret.js",
		Callbacks: Callbacks{"secret": func(rc *RunContext, info *v8go.FunctionCallbackInfo) *v8go.Value {
			called++
			return nil
		}},
	}
	if _, err := target.Run(context.Background(), nil, time.Second); err != nil {
		t.Fatal(err)
	}
	target.Callbacks = nil
	if _, err := target.Run(context.Background(), nil, time.Second); err == nil {
		t.Error("got no error calling a function the run wasn't given")
	}
	if called != 1 {
		t.Errorf("got %d calls, want 1", called)
	}
}

// TestUnserializableState tests that a state that can't be saved is an error,
// rather than erasing the saved state.
func TestUnserializableState(t *testing.T) {
	target := Target{Source: `state.self = state;`, Origin: "circular.js", State: `{"n":1}`}
	if _, err := target.Run(context.Background(), nil, time.Second); !errors.Is(err, ErrStateNotSerializable) {
		t.Errorf("got %v, want ErrStateNotSerializable", err)
	}
}
