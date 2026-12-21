package js

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"rogchap.com/v8go"
)

// TestGlobalsDoNotLeakBetweenRuns tests that top-level declarations in one
// run are neither visible to nor in conflict with later runs.
func TestGlobalsDoNotLeakBetweenRuns(t *testing.T) {
	ctx := context.Background()
	// Enough runs to visit every pooled isolate more than once.
	for i := 0; i < 64; i++ {
		target := Target{
			Source: `
const topConst = 1;
let topLet = 2;
if (typeof leaked !== 'undefined') { throw new Error('global leaked from an earlier run'); }
var leaked = true;
function alsoDeclared() {}
`,
			Origin: "leak.js",
			State:  "{}",
		}
		if _, err := target.Run(ctx, nil, time.Second); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
}

// TestErrorLineNumbers tests that wrapping the script doesn't shift the line
// numbers reported in errors.
func TestErrorLineNumbers(t *testing.T) {
	target := Target{
		Source: "var a = 1;\nvar b = 2;\nthrow new Error('boom');\n",
		Origin: "lines.js",
		State:  "{}",
	}
	_, err := target.Run(context.Background(), nil, time.Second)
	jsErr := &v8go.JSError{}
	if !errors.As(err, &jsErr) {
		t.Fatalf("got %v, want a JSError", err)
	}
	if !strings.HasPrefix(jsErr.Location, "lines.js:3:") {
		t.Errorf("got location %q, want line 3", jsErr.Location)
	}
}
