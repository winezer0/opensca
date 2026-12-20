package logs

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

func TestConcurrentContextSinksDoNotCrossRoute(t *testing.T) {
	const tasks = 8
	var wg sync.WaitGroup
	for i := 0; i < tasks; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			want := fmt.Sprintf("task-%d", id)
			ctx := WithSink(context.Background(), func(_ Level, f string, args ...any) {
				if got := fmt.Sprintf(f, args...); got != want {
					t.Errorf("cross-task log: %q, want %q", got, want)
				}
			})
			for j := 0; j < 50; j++ {
				From(context.WithValue(ctx, struct{}{}, id)).Info(want)
			}
		}(i)
	}
	wg.Wait()
}
