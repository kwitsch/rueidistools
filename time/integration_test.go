package time_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/rueidis"

	rtime "github.com/kwitsch/rueidistools/time"
)

// TestTickerWithRedis checks what miniredis can't show: the notifications of a
// real server. It changes notify-keyspace-events of that server.
func TestTickerWithRedis(t *testing.T) {
	t.Parallel()

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR is not set")
	}

	client, err := rueidis.NewClient(rueidis.ClientOption{
		InitAddress: []string{addr},
		SelectDB:    12, // a database number with two digits
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(client.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	start := time.Now()

	ticker, err := rtime.NewTicker(ctx, time.Second, t.Name(), "rueidistools", client)
	if err != nil {
		t.Fatal(err)
	}

	for range 3 {
		wantTick(t, ticker)
	}

	if elapsed := time.Since(start); elapsed < 2900*time.Millisecond {
		t.Errorf("three ticks after %v, want at least 3s", elapsed)
	}

	start = time.Now()

	if err := ticker.Reset(ctx, 2*time.Second); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		wantTick(t, ticker)
	}

	if elapsed := time.Since(start); elapsed < 3900*time.Millisecond {
		t.Errorf("two ticks after %v, want at least 4s", elapsed)
	}

	if err := ticker.Stop(ctx); err != nil {
		t.Fatal(err)
	}

	n, err := client.Do(ctx, client.B().Exists().Key("rueidistools:"+t.Name()).Build()).AsInt64()
	if err != nil || n != 0 {
		t.Errorf("EXISTS after Stop = %d, %v, want 0", n, err)
	}
}
