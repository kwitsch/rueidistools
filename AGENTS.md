# Repository instructions

## Language

Keep this repository entirely in English: all text, code, identifiers, comments, log messages, documentation, commit messages, branch names, pull request titles and descriptions, issues, and review comments. This applies even when the conversation with the user is in another language.

## Project

A Go library with additions to the Redis client `rueidis`. `README.md` describes the behavior.

| Path                  | Content                                                              |
| --------------------- | -------------------------------------------------------------------- |
| `model/`              | `Key`: key made of parts, keyspace pattern                           |
| `util/`               | `notify-keyspace-events`, conversion of durations to TTL values      |
| `time/`               | `Ticker`, driven by the notification of an expired key               |
| `internal/redistest/` | Redis stand-in for the unit tests: miniredis with the command CONFIG |

## Commands

```bash
go test ./...                                 # unit tests
REDIS_ADDR=localhost:6379 go test ./time      # with the integration test
go test -race ./...                           # as in CI
golangci-lint run                             # linters and format check
golangci-lint fmt                             # format
go mod tidy -diff                             # go.mod and go.sum are tidy
actionlint                                    # workflows
```

The race detector needs a 48-bit address space on arm64. On a Raspberry Pi it fails with `unsupported VMA range`; run the tests without `-race` there and leave the race check to CI.

## Go

- `rueidis` is the only dependency of the library, `miniredis` is only used by tests. A new dependency needs a reason.
- Fix a linter finding instead of silencing it. A `//nolint` names its linter and gives the reason.

## Behavior to preserve

- The module path, the exported identifiers and the key `<prefix>:<name>` of the ticker are the public interface. Do not change them without need, and name a change in the pull request.
- `Receive` of rueidis blocks, and its subscription hook must not run commands: the ticker sets the key in a goroutine of its own.
- The key is only set after the subscription is confirmed. Otherwise it can expire unnoticed and the ticker never ticks.
- Every new subscription enables the notifications and sets the key again: a restarted server has lost both.
- Only the event `expired` causes a tick. Other notifications can be enabled on the server, and setting the key sends one of them.
- Classes that are enabled in `notify-keyspace-events` are never removed.

## Tests

- Write the test before the logic wherever possible. A bug fix starts with a regression test that fails without the fix.
- Unit tests do not depend on an external network. miniredis has no `CONFIG`, no keyspace notifications and no client-side caching: `redistest` adds `CONFIG`, the tests send the notifications themselves with `Notify`, and the client runs with `DisableCache`.
- What depends on a real server belongs in `time/integration_test.go`. It is skipped without `REDIS_ADDR`; CI sets it.

## CI and releases

- `ci.yml` runs on every pull request and on `main`: linters, tests with the race detector and a Redis service container. It needs no secrets. Nothing is published; users get the module from the repository.
- Actions are pinned to a commit with the version as a comment; Dependabot updates them. The versions of `golangci-lint`, `actionlint` and the Redis image in `ci.yml` are raised by hand.

## Commits and pull requests

- Do not commit to `main`. Work on a branch and open a pull request.
- State in the description what was tried and what it showed.
- Do not add a `Co-authored-by:` trailer or a `Generated with` footer.
