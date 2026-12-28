// Package time contains a ticker that is driven by Redis.
package time

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/rueidis"

	"github.com/kwitsch/rueidistools/model"
	"github.com/kwitsch/rueidistools/util"
)

const (
	// expiredEvent is the keyspace notification of an expired key.
	expiredEvent = "expired"
	// resubscribeDelay is the pause before a lost subscription is renewed.
	resubscribeDelay = time.Second
)

var (
	errDuration = errors.New("the ticker duration has to be at least one second")
	errStopped  = errors.New("the ticker is stopped")
)

// Ticker is a ticker that uses Redis keyspace notifications to tick.
//
// The interval is the TTL of a key: when the key expires, the ticker ticks and
// sets the key again. Tickers with the same name and prefix share the key and
// therefore tick together, also across processes.
type Ticker struct {
	r *tickerRuntime   // ticker runtime, shared by all copies of the ticker
	C <-chan time.Time // The channel on which the ticks are delivered.
}

// NewTicker creates a new ticker and starts it. The key of the ticker is
// "prefix:name". If the key exists already, the ticker adopts its duration.
//
// The duration is rounded to full seconds. The ticker runs until ctx is done or
// Stop is called. NewTicker enables the required keyspace notifications in the
// configuration of the server.
func NewTicker(ctx context.Context, d time.Duration, name, prefix string, client rueidis.Client) (Ticker, error) {
	duration := util.DurationToTTL(d)
	if duration <= 0 {
		return Ticker{}, errDuration
	}

	ctx, cancel := context.WithCancel(ctx)
	c := make(chan time.Time, 1)
	r := &tickerRuntime{
		key:      model.NewKey(prefix, name),
		duration: duration,
		client:   client,
		cancel:   cancel,
		done:     make(chan struct{}),
		c:        c,
	}

	started := make(chan error, 1)
	go r.run(ctx, started)

	if err := <-started; err != nil {
		return Ticker{}, err
	}

	return Ticker{r: r, C: c}, nil
}

// Reset changes the duration of the ticker and starts a new interval.
// The duration is rounded to full seconds.
func (t *Ticker) Reset(ctx context.Context, d time.Duration) error {
	duration := util.DurationToTTL(d)
	if duration <= 0 {
		return errDuration
	}

	select {
	case <-t.r.done:
		return errStopped
	default:
		return t.r.reset(ctx, duration)
	}
}

// Stop turns off a ticker. After Stop, no more ticks will be sent.
// Stop does not close the channel, to prevent a concurrent goroutine
// reading from the channel from seeing an erroneous "tick".
//
// Stop removes the key of the ticker. Other tickers that share the key do not
// tick anymore until the key is set again, for example by Reset.
func (t *Ticker) Stop(ctx context.Context) error {
	t.r.cancel()

	// a running ticker could set the key again after it was removed
	select {
	case <-t.r.done:
	case <-ctx.Done():
		return ctx.Err()
	}

	return t.r.remove(ctx)
}

// tickerRuntime is the internal runtime of a ticker
type tickerRuntime struct {
	key    model.Key          // ticker key
	client rueidis.Client     // client for the commands and the subscription
	cancel context.CancelFunc // ends run
	done   chan struct{}      // closed when run has ended
	c      chan time.Time     // ticker channel

	mu       sync.Mutex // guards duration and keeps it in step with the key
	duration int64      // ticker duration in seconds
}

// run listens until ctx is done and renews the subscription when it is lost.
// The result of the first attempt is sent to started; its failure ends run.
func (r *tickerRuntime) run(ctx context.Context, started chan<- error) {
	defer close(r.done)
	defer r.cancel()

	var once sync.Once

	for {
		err := r.listen(ctx, func() {
			once.Do(func() { started <- nil })
		})

		failed := false

		once.Do(func() {
			started <- err
			failed = true
		})

		if failed {
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(resubscribeDelay):
		}
	}
}

// listen subscribes to the notifications of the ticker key and handles them
// until ctx is done, the subscription is lost or the key can't be set.
// It calls ready once it is subscribed and the key is set. The error is never nil.
func (r *tickerRuntime) listen(ctx context.Context, ready func()) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var setup sync.WaitGroup

	// the subscription ends with the dedicated connection
	client, release := r.client.Dedicate()
	defer release()

	// The key must not be set before the subscription is confirmed: it could
	// expire unnoticed. The hook itself must not block.
	subscribed := rueidis.WithOnSubscriptionHook(ctx, func(s rueidis.PubSubSubscription) {
		if s.Kind != "psubscribe" {
			return
		}

		setup.Go(func() {
			if err := r.setUp(ctx); err != nil {
				cancel(err)

				return
			}

			ready()
		})
	})

	err := client.Receive(subscribed,
		client.B().Psubscribe().Pattern(r.pattern()).Build(),
		func(m rueidis.PubSubMessage) {
			if m.Message != expiredEvent || !r.isOwnChannel(m.Channel) {
				return
			}

			r.tick()

			if err := r.ensure(ctx); err != nil {
				cancel(err)
			}
		})

	if err == nil {
		err = errors.New("the subscription of the ticker has ended")
	}

	// has no effect if ctx is done already: the first cause is kept
	cancel(err)
	setup.Wait()

	return context.Cause(ctx)
}

// setUp enables the notifications and sets the ticker key. It runs after every
// subscription, because a restarted server has lost both.
func (r *tickerRuntime) setUp(ctx context.Context) error {
	if err := util.EnableExpiredNKE(ctx, r.client); err != nil {
		return err
	}

	return r.ensure(ctx)
}

// pattern returns the subscription pattern with the glob characters of the key escaped.
func (r *tickerRuntime) pattern() string {
	escaped := model.NewKey(strings.NewReplacer(
		`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`,
	).Replace(r.key.String()))

	return escaped.KeySpacePattern()
}

// isOwnChannel reports whether the channel belongs to the ticker key.
// The pattern also matches a key that ends with "__:" and the ticker key.
func (r *tickerRuntime) isOwnChannel(channel string) bool {
	_, key, _ := strings.Cut(channel, "__:")

	return key == r.key.String()
}

// tick sends the current time. Like time.Ticker it drops the tick if the
// receiver is too slow.
func (r *tickerRuntime) tick() {
	select {
	case r.c <- time.Now():
	default:
	}
}

// ensure sets the ticker key with the duration as value and TTL if it does not exist.
// If it exists, the duration stored in it is adopted.
func (r *tickerRuntime) ensure(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.client.Do(ctx, r.client.B().Set().
		Key(r.key.String()).
		Value(strconv.FormatInt(r.duration, 10)).
		Nx().
		ExSeconds(r.duration).
		Build()).Error()
	if !rueidis.IsRedisNil(err) {
		return err
	}

	stored, err := r.client.Do(ctx, r.client.B().Get().Key(r.key.String()).Build()).ToString()
	if rueidis.IsRedisNil(err) {
		// expired in the meantime, the notification follows
		return nil
	}

	if err != nil {
		return err
	}

	if val, err := strconv.ParseInt(stored, 10, 64); err == nil && val > 0 {
		r.duration = val
	}

	return nil
}

// reset sets the ticker key to the new duration, whether it exists or not.
func (r *tickerRuntime) reset(ctx context.Context, duration int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.client.Do(ctx, r.client.B().Set().
		Key(r.key.String()).
		Value(strconv.FormatInt(duration, 10)).
		ExSeconds(duration).
		Build()).Error()
	if err != nil {
		return err
	}

	r.duration = duration

	return nil
}

// remove removes the ticker key.
func (r *tickerRuntime) remove(ctx context.Context) error {
	return r.client.Do(ctx, r.client.B().Del().Key(r.key.String()).Build()).Error()
}
