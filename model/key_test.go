package model_test

import (
	"testing"

	"github.com/kwitsch/rueidistools/model"
)

func TestNewKey(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		parts   []string
		key     string
		pattern string
	}{
		"no part":       {nil, "", "__keyspace@*__:"},
		"one part":      {[]string{"a"}, "a", "__keyspace@*__:a"},
		"several parts": {[]string{"a", "b", "c"}, "a:b:c", "__keyspace@*__:a:b:c"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			key := model.NewKey(tt.parts...)
			if got := key.String(); got != tt.key {
				t.Errorf("String() = %q, want %q", got, tt.key)
			}

			if got := key.KeySpacePattern(); got != tt.pattern {
				t.Errorf("KeySpacePattern() = %q, want %q", got, tt.pattern)
			}
		})
	}
}

func TestNewSubkey(t *testing.T) {
	t.Parallel()

	parent := model.NewKey("a", "b")
	first := parent.NewSubkey("c", "d")
	second := parent.NewSubkey("e")

	if got, want := first.String(), "a:b:c:d"; got != want {
		t.Errorf("first subkey = %q, want %q", got, want)
	}

	if got, want := second.String(), "a:b:e"; got != want {
		t.Errorf("second subkey = %q, want %q", got, want)
	}

	if got, want := parent.String(), "a:b"; got != want {
		t.Errorf("parent = %q, want %q", got, want)
	}
}
