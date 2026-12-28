package time_test

import (
	"context"
	"testing"
	"time"

	"github.com/redis/rueidis"

	"github.com/kwitsch/rueidistools/internal/redistest"
	rtime "github.com/kwitsch/rueidistools/time"
)

const (
	key = "prefix:name"
	// timeout limits waiting for something that has to happen.
	timeout = 10 * time.Second
	// quiet is how long the tests watch for something that must not happen.
	quiet = 100 * time.Millisecond
)

func newTicker(t *testing.T, client rueidis.Client, d time.Duration) rtime.Ticker {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 3*timeout)
	t.Cleanup(cancel)

	ticker, err := rtime.NewTicker(ctx, d, "name", "prefix", client)
	if err != nil {
		t.Fatal(err)
	}

	return ticker
}

// expire lets the key expire like a real server does.
func expire(srv *redistest.Server) {
	srv.FastForward(srv.TTL(key))
	srv.Notify(key, "expired")
}

func wantTick(t *testing.T, ticker rtime.Ticker) {
	t.Helper()

	select {
	case <-ticker.C:
	case <-time.After(timeout):
		t.Fatal("no tick")
	}
}

func wantNoTick(t *testing.T, ticker rtime.Ticker) {
	t.Helper()

	select {
	case <-ticker.C:
		t.Fatal("unexpected tick")
	case <-time.After(quiet):
	}
}

func wantTTL(t *testing.T, srv *redistest.Server, want time.Duration) {
	t.Helper()

	var got time.Duration
	for end := time.Now().Add(timeout); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if got = srv.TTL(key); got == want {
			return
		}
	}

	t.Fatalf("TTL of the key = %v, want %v", got, want)
}

func TestTickerTicksRepeatedly(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	if nke, _ := srv.NKE(); nke != "Kx" {
		t.Errorf("notify-keyspace-events = %q, want Kx", nke)
	}

	for range 3 {
		wantTTL(t, srv, 5*time.Second)
		wantNoTick(t, ticker)
		expire(srv)
		wantTick(t, ticker)
	}

	wantTTL(t, srv, 5*time.Second)
}

func TestTickerAdoptsExistingKey(t *testing.T) {
	t.Parallel()

	tests := map[string]time.Duration{
		"7":    7 * time.Second,
		"text": 5 * time.Second,
		"0":    5 * time.Second,
		"-3":   5 * time.Second,
	}
	for value, want := range tests {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			srv := redistest.Start(t)
			if err := srv.Set(key, value); err != nil {
				t.Fatal(err)
			}

			srv.SetTTL(key, 3*time.Second)

			ticker := newTicker(t, srv.Client(t), 5*time.Second)
			wantTTL(t, srv, 3*time.Second)
			expire(srv)
			wantTick(t, ticker)
			wantTTL(t, srv, want)
		})
	}
}

func TestTickersShareKey(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	first := newTicker(t, srv.Client(t), 5*time.Second)
	second := newTicker(t, srv.Client(t), 9*time.Second)

	for range 2 {
		wantTTL(t, srv, 5*time.Second)
		expire(srv)
		wantTick(t, first)
		wantTick(t, second)
	}
}

func TestTickerIgnoresOtherNotifications(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	srv.Notify(key, "set")
	srv.Notify(key, "expire")
	srv.Notify("other", "expired")
	srv.Notify("other__:"+key, "expired")
	wantNoTick(t, ticker)
}

func TestTickerWithGlobCharacters(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)

	ticker, err := rtime.NewTicker(t.Context(), time.Second, `job[1]*?\`, "prefix", srv.Client(t))
	if err != nil {
		t.Fatal(err)
	}

	srv.Notify("prefix:job1", "expired")
	wantNoTick(t, ticker)
	srv.Notify(`prefix:job[1]*?\`, "expired")
	wantTick(t, ticker)
}

func TestTickerDropsTicksForSlowReceiver(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	// nobody reads the channel; the key has to be set again all the same
	for range 4 {
		wantTTL(t, srv, 5*time.Second)
		expire(srv)
	}

	wantTTL(t, srv, 5*time.Second)
	wantTick(t, ticker)
	wantNoTick(t, ticker)
}

func TestTickerReset(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	if err := ticker.Reset(t.Context(), 8*time.Second); err != nil {
		t.Fatal(err)
	}

	// the new duration also applies to the following intervals
	for range 2 {
		wantTTL(t, srv, 8*time.Second)
		expire(srv)
		wantTick(t, ticker)
	}

	wantTTL(t, srv, 8*time.Second)

	if err := ticker.Reset(t.Context(), 400*time.Millisecond); err == nil {
		t.Error("Reset() accepted a duration below one second")
	}
}

func TestTickerStop(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	// further calls must not block
	for range 3 {
		if err := ticker.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	srv.Notify(key, "expired")
	wantNoTick(t, ticker)

	if srv.Exists(key) {
		t.Error("the key still exists or was set again")
	}

	if err := ticker.Reset(t.Context(), time.Second); err == nil {
		t.Error("Reset() of a stopped ticker succeeded")
	}
}

func TestTickerEndsWithContext(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ctx, cancel := context.WithCancel(t.Context())

	ticker, err := rtime.NewTicker(ctx, time.Second, "name", "prefix", srv.Client(t))
	if err != nil {
		t.Fatal(err)
	}

	cancel()

	if err := ticker.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}

	srv.Notify(key, "expired")
	wantNoTick(t, ticker)
}

func TestTickerRecoversFromServerRestart(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	ticker := newTicker(t, srv.Client(t), 5*time.Second)

	srv.Close()
	srv.FlushAll()
	srv.SetNKE("")

	if err := srv.Restart(); err != nil {
		t.Fatal(err)
	}

	srv.RegisterConfig(t)
	wantTTL(t, srv, 5*time.Second)

	if nke, _ := srv.NKE(); nke != "Kx" {
		t.Errorf("notify-keyspace-events = %q, want Kx", nke)
	}

	expire(srv)
	wantTick(t, ticker)
}

func TestNewTickerFails(t *testing.T) {
	t.Parallel()

	t.Run("duration below one second", func(t *testing.T) {
		t.Parallel()

		client := redistest.Start(t).Client(t)
		for _, d := range []time.Duration{-time.Second, 0, 499 * time.Millisecond} {
			if _, err := rtime.NewTicker(t.Context(), d, "name", "prefix", client); err == nil {
				t.Errorf("NewTicker(%v) succeeded", d)
			}
		}
	})

	t.Run("notifications can't be enabled", func(t *testing.T) {
		t.Parallel()

		srv := redistest.Start(t)
		srv.FailConfig("NOPERM no permission")

		if _, err := rtime.NewTicker(t.Context(), time.Second, "name", "prefix", srv.Client(t)); err == nil {
			t.Error("NewTicker() succeeded")
		}
	})

	t.Run("context is done", func(t *testing.T) {
		t.Parallel()

		client := redistest.Start(t).Client(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		if _, err := rtime.NewTicker(ctx, time.Second, "name", "prefix", client); err == nil {
			t.Error("NewTicker() succeeded")
		}
	})
}
