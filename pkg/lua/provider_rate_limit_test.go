package lua

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"
)

var reqSeq atomic.Int64

func plrClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6393"
	}
	c := redis.NewClient(&redis.Options{Addr: addr})
	if err := c.Ping(context.Background()).Err(); err != nil {
		t.Skipf("redis not available at %s", addr)
	}
	c.FlushDB(context.Background())
	t.Cleanup(func() { c.FlushDB(context.Background()); c.Close() })
	return c
}

// plr calls the script. buckets are {minLimit, dayLimit, mode, ref}; keys are derived from names.
func plr(t *testing.T, sr *ScriptRepository, names []string, buckets [][4]int) []interface{} {
	t.Helper()
	return plrAt(t, sr, 1000, names, buckets)
}

// plrAt is plr with an explicit clock (unix seconds).
func plrAt(t *testing.T, sr *ScriptRepository, now int, names []string, buckets [][4]int) []interface{} {
	t.Helper()
	keys := []string{}
	args := []interface{}{now, now - 60, fmt.Sprint(reqSeq.Add(1)), 90000}
	for i, n := range names {
		keys = append(keys, n+":s", n+":d", n+":m")
		args = append(args, buckets[i][0], buckets[i][1], buckets[i][2], buckets[i][3])
	}
	res, err := sr.EvalWithAutoReload(context.Background(), ScriptProviderRateLimit, keys, args)
	if err != nil {
		t.Fatal(err)
	}
	return res.([]interface{})
}

func TestProviderRateLimitEmbedded(t *testing.T) {
	if s, err := NewScriptRepository(nil).loadScript(ScriptProviderRateLimit); err != nil || s == "" {
		t.Fatalf("embedded script missing: %v", err)
	}
}

func TestProviderRateLimitAtomicAcrossBuckets(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	ctx := context.Background()
	// bucket B (limit 1) is full after one call; A must not be charged by the denied second call.
	plr(t, sr, []string{"A", "B"}, [][4]int{{5, 0, 0, 0}, {1, 0, 0, 0}})
	res := plr(t, sr, []string{"A", "B"}, [][4]int{{5, 0, 0, 0}, {1, 0, 0, 0}})
	if res[0].(int64) != 0 {
		t.Fatalf("expected denial, got %v", res)
	}
	if n, _ := c.ZCard(ctx, "A:s").Result(); n != 1 {
		t.Fatalf("A recorded %d entries, want 1 (denied call must record nothing)", n)
	}
}

func TestProviderRateLimitSoftBucketOnlyWhenContended(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	// G is the gate (limit 10); W is soft (limit 2, gated by bucket 1 = G).
	call := func() int64 {
		return plr(t, sr, []string{"G", "W"}, [][4]int{{10, 0, 1, 0}, {2, 0, 2, 1}})[0].(int64)
	}
	for i := 0; i < 6; i++ { // until G is above 50% of its limit: W's cap of 2 not enforced
		if call() != 1 {
			t.Fatalf("call %d denied while uncontended", i)
		}
	}
	if call() != 0 { // G now > 50% used and W has 6 > 2
		t.Fatal("expected soft bucket to deny once G is contended")
	}
}

func TestProviderRateLimitGrowKeepsLargestLimit(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	plr(t, sr, []string{"P"}, [][4]int{{10, 0, 1, 0}})
	for i := 0; i < 3; i++ {
		plr(t, sr, []string{"P"}, [][4]int{{3, 0, 1, 0}}) // low-limit caller uses the 10 ceiling
	}
	if res := plr(t, sr, []string{"P"}, [][4]int{{3, 0, 1, 0}}); res[0].(int64) != 1 {
		t.Fatalf("low-limit caller denied below the shared ceiling: %v", res)
	}
}

func TestProviderRateLimitGrowCeilingAgesOutLoweredLimit(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	plrAt(t, sr, 1000, []string{"P"}, [][4]int{{10, 0, 1, 0}}) // high action seen once
	// Only the low-limit action keeps calling (traffic never stops), so the key never idles.
	for now := 1000; now < 1000+3600; now += 600 {
		if res := plrAt(t, sr, now, []string{"P"}, [][4]int{{2, 0, 1, 0}}); res[0].(int64) != 1 && now < 1060 {
			t.Fatalf("unexpected denial at %d: %v", now, res)
		}
	}
	// Within the hour the 10 ceiling still holds: 5 calls inside one window are allowed.
	for i := 0; i < 5; i++ {
		if res := plrAt(t, sr, 2000, []string{"P"}, [][4]int{{2, 0, 1, 0}}); res[0].(int64) != 1 {
			t.Fatalf("ceiling should still be 10 at t=2000, call %d: %v", i, res)
		}
	}
	// After the hour the stale 10 is dropped and the ceiling falls to 2, even though the key was busy.
	later := 1000 + 3601 + 60
	plrAt(t, sr, later, []string{"P"}, [][4]int{{2, 0, 1, 0}})
	plrAt(t, sr, later, []string{"P"}, [][4]int{{2, 0, 1, 0}})
	if res := plrAt(t, sr, later, []string{"P"}, [][4]int{{2, 0, 1, 0}}); res[0].(int64) != 0 {
		t.Fatalf("lowered limit not enforced after ageing out: %v", res)
	}
}
