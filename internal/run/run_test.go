package run

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestParallelOrderAndSummary(t *testing.T) {
	serials := []string{"a", "b", "c", "d", "e"}
	var active, maxActive int32
	results := Parallel(context.Background(), serials, 2, func(ctx context.Context, serial string) (string, error) {
		cur := atomic.AddInt32(&active, 1)
		for {
			m := atomic.LoadInt32(&maxActive)
			if cur <= m || atomic.CompareAndSwapInt32(&maxActive, m, cur) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		if serial == "c" {
			return "", errors.New("boom")
		}
		return "ok-" + serial, nil
	})
	if len(results) != len(serials) {
		t.Fatalf("got %d results", len(results))
	}
	for i, r := range results {
		if r.Serial != serials[i] {
			t.Errorf("result %d serial = %s, want %s", i, r.Serial, serials[i])
		}
	}
	if maxActive > 2 {
		t.Errorf("concurrency exceeded: max %d", maxActive)
	}
	sum := Summarize(results)
	if sum.Total != 5 || sum.OK != 4 || sum.Failed != 1 {
		t.Errorf("summary = %+v", sum)
	}
}
