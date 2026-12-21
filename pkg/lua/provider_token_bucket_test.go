package lua

import (
	"context"
	"testing"
)

func TestProviderTokenBucket_ScriptEmbedded(t *testing.T) {
	sr := NewScriptRepository(nil)
	content, err := sr.loadScript(ScriptProviderTokenBucket)
	if err != nil {
		t.Fatalf("failed to load %s: %v", ScriptProviderTokenBucket, err)
	}
	if len(content) == 0 {
		t.Fatalf("%s is empty", ScriptProviderTokenBucket)
	}
}

func TestProviderTokenBucket_Sub1RPSAndAtomicMultiBucket(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	ctx := context.Background()

	keys := []string{
		"ratelimit:tb:act:tb",
		"ratelimit:tb:act:hour:2026121400",
		"ratelimit:tb:act:day:20261214",
		"ratelimit:tb:act:sliding",
		"ratelimit:tb:act:max",
		"ratelimit:tb:prov:tb",
		"ratelimit:tb:prov:hour:2026121400",
		"ratelimit:tb:prov:day:20261214",
		"ratelimit:tb:prov:sliding",
		"ratelimit:tb:prov:max",
	}

	// Bucket 0 allows, Bucket 1 denies (minute_limit=0? use 1 and pre-fill or 0.2 RPS on bucket 1 after 1 call).
	// Call 1 at t=1000ms: both buckets allow.
	res, err := sr.EvalWithAutoReload(ctx, ScriptProviderTokenBucket, keys, []interface{}{
		int64(1000), int64(3600000), int64(86400000), int64(-59), "req-1",
		10.0, 10.0, 10, 100, 1000, 0, 0,
		0.2, 1.0, 10, 100, 1000, 1, 0,
	})
	if err != nil {
		t.Fatalf("Eval 1 failed: %v", err)
	}
	vals := res.([]interface{})
	if vals[0].(int64) != 1 {
		t.Fatalf("expected 1st call allowed, got %v", vals)
	}

	// Call 2 at t=2000ms: Bucket 0 would allow, but Bucket 1 (0.2 RPS) denies -> Bucket 0 must NOT leak!
	res, err = sr.EvalWithAutoReload(ctx, ScriptProviderTokenBucket, keys, []interface{}{
		int64(2000), int64(3600000), int64(86400000), int64(-58), "req-2",
		10.0, 10.0, 10, 100, 1000, 0, 0,
		0.2, 1.0, 10, 100, 1000, 1, 0,
	})
	if err != nil {
		t.Fatalf("Eval 2 failed: %v", err)
	}
	vals = res.([]interface{})
	if vals[0].(int64) != 0 || vals[2].(string) != "rps_bucket" {
		t.Fatalf("expected rps_bucket denial, got %v", vals)
	}

	// Verify Bucket 0 hour/day counters remain at 1 (no leak when Bucket 1 denied).
	if h, _ := c.Get(ctx, keys[1]).Int(); h != 1 {
		t.Fatalf("expected bucket 0 hour counter=1, got %d", h)
	}
	if d, _ := c.Get(ctx, keys[2]).Int(); d != 1 {
		t.Fatalf("expected bucket 0 day counter=1, got %d", d)
	}
}

func TestProviderTokenBucket_ModeGrowCeiling(t *testing.T) {
	c := plrClient(t)
	sr := NewScriptRepository(c)
	ctx := context.Background()

	keys := []string{
		"ratelimit:grow:prov:tb",
		"ratelimit:grow:prov:hour:2026121400",
		"ratelimit:grow:prov:day:20261214",
		"ratelimit:grow:prov:sliding",
		"ratelimit:grow:prov:max",
	}

	// Action A presents minute_limit=5 with mode=1 (grow).
	res, err := sr.EvalWithAutoReload(ctx, ScriptProviderTokenBucket, keys, []interface{}{
		int64(10000), int64(3600000), int64(86400000), int64(-50), "g-1",
		0.0, 1.0, 5, 0, 0, 1, 0,
	})
	if err != nil || res.([]interface{})[0].(int64) != 1 {
		t.Fatalf("expected g-1 allowed, got %v, err=%v", res, err)
	}
	// Action B presents minute_limit=1 with mode=1 (grow): ceiling stays 5, so 2nd call is allowed!
	res, err = sr.EvalWithAutoReload(ctx, ScriptProviderTokenBucket, keys, []interface{}{
		int64(11000), int64(3600000), int64(86400000), int64(-49), "g-2",
		0.0, 1.0, 1, 0, 0, 1, 0,
	})
	if err != nil || res.([]interface{})[0].(int64) != 1 {
		t.Fatalf("expected g-2 allowed under modeGrow ceiling=5, got %v, err=%v", res, err)
	}
}
