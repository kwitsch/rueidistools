// Package redistest provides a Redis stand-in for the unit tests.
package redistest

import (
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/redis/rueidis"
)

const nkeKey = "notify-keyspace-events"

// Server is a miniredis with the command CONFIG for notify-keyspace-events.
// It does not send keyspace notifications on its own, see Notify.
type Server struct {
	*miniredis.Miniredis

	mu        sync.Mutex
	nke       string
	writes    int
	configErr string
}

// Start starts a server that is closed at the end of the test.
func Start(t *testing.T) *Server {
	t.Helper()

	s := &Server{Miniredis: miniredis.RunT(t)}
	s.RegisterConfig(t)

	return s
}

// RegisterConfig adds the command CONFIG. It is needed again after Restart.
func (s *Server) RegisterConfig(t *testing.T) {
	t.Helper()

	if err := s.Server().Register("CONFIG", s.config); err != nil {
		t.Fatal(err)
	}
}

// Client returns a client that is closed at the end of the test.
func (s *Server) Client(t *testing.T) rueidis.Client {
	t.Helper()

	client, err := rueidis.NewClient(rueidis.ClientOption{
		InitAddress: []string{s.Addr()},
		// miniredis does not support CLIENT TRACKING
		DisableCache: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(client.Close)

	return client
}

// SetNKE sets notify-keyspace-events.
func (s *Server) SetNKE(value string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nke = value
}

// NKE returns notify-keyspace-events and how often a client has written it.
func (s *Server) NKE() (value string, writes int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.nke, s.writes
}

// FailConfig lets the command CONFIG fail with the message.
func (s *Server) FailConfig(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.configErr = message
}

// Notify sends a keyspace notification for the key in database 0.
func (s *Server) Notify(key, event string) {
	s.Publish("__keyspace@0__:"+key, event)
}

func (s *Server) config(c *server.Peer, _ string, args []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case s.configErr != "":
		c.WriteError(s.configErr)
	case len(args) == 2 && strings.EqualFold(args[0], "GET") && args[1] == nkeKey:
		c.WriteMapLen(1)
		c.WriteBulk(nkeKey)
		c.WriteBulk(s.nke)
	case len(args) == 3 && strings.EqualFold(args[0], "SET") && args[1] == nkeKey:
		s.nke = args[2]
		s.writes++

		c.WriteOK()
	default:
		c.WriteError("ERR unexpected CONFIG command")
	}
}
