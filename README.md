# rueidistools

[![CI](https://github.com/kwitsch/rueidistools/actions/workflows/ci.yml/badge.svg)](https://github.com/kwitsch/rueidistools/actions/workflows/ci.yml)

Small additions to the Redis client [rueidis](https://github.com/redis/rueidis) for Go:

| Package | Content                                                                           |
| ------- | --------------------------------------------------------------------------------- |
| `time`  | `Ticker`, a ticker whose interval is the TTL of a Redis key                       |
| `util`  | enables keyspace notifications for expired keys; converts durations to TTL values |
| `model` | `Key`, a key made of parts separated by colons, and its keyspace pattern          |

## Usage

```bash
go get github.com/kwitsch/rueidistools
```

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"
	"time"

	rtime "github.com/kwitsch/rueidistools/time"
	"github.com/redis/rueidis"
)

func main() {
	client, err := rueidis.NewClient(rueidis.ClientOption{InitAddress: []string{"localhost:6379"}})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ticker, err := rtime.NewTicker(ctx, 10*time.Second, "cleanup", "myapp", client)
	if err != nil {
		log.Fatal(err)
	}

	for {
		select {
		case tick := <-ticker.C:
			fmt.Println("tick", tick)
		case <-ctx.Done():
			return
		}
	}
}
```

## How the ticker works

The ticker sets the key `<prefix>:<name>` with the interval as value and TTL. When the key expires, Redis sends a keyspace notification: the ticker ticks and sets the key again.

- Tickers with the same prefix and name share the key and tick together, also across processes. A new ticker adopts the interval of an existing key.
- `Stop` removes the key. Other tickers that share it do not tick anymore until the key is set again, for example by `Reset`.
- Durations are rounded to full seconds; the minimum is one second.
- A tick is dropped if the receiver is too slow, as with `time.Ticker`.
- After a lost connection the ticker subscribes again every second until it succeeds. A key that expires in the meantime does not cause a tick.
- The channel is not closed when the ticker ends.
- A key of the same name that expires in another database of the server also causes a tick.

## Requirements

- The ticker sets `notify-keyspace-events` with `CONFIG SET`, so the user of the client needs the permission for `CONFIG`. Classes that are already enabled stay enabled.
- Redis Cluster is not supported: a node only sends the notifications of its own keys.

## Development

Requires the Go version from `go.mod`.

```bash
go test ./...
REDIS_ADDR=localhost:6379 go test ./time   # also against a real Redis; changes its notify-keyspace-events
golangci-lint run
```

[AGENTS.md](AGENTS.md) describes the structure and the rules of the repository.

## License

[MIT](LICENSE)
