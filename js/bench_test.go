package js

import (
	"context"
	"testing"
	"time"
)

func BenchmarkRun(b *testing.B) {
	ctx := context.Background()
	target := Target{
		Source: `
addCallback('created', ['emit'], (msg) => { state.n = 0; });
addCallback('tick', ['emit'], (msg) => { state.n = (state.n || 0) + 1; });
`,
		Origin: "bench.js",
		State:  `{"n": 1}`,
	}
	for i := 0; i < b.N; i++ {
		if _, err := target.Run(ctx, nil, time.Second); err != nil {
			b.Fatal(err)
		}
	}
}
