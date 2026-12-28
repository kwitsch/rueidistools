// Package model contains the types that are shared by the other packages.
package model

import (
	"strings"
)

// Key is a Redis key that consists of parts separated by colons.
type Key struct {
	key          string
	spacePattern string
}

// NewKey joins the parts to a key.
func NewKey(parts ...string) Key {
	key := strings.Join(parts, ":")

	return Key{
		key:          key,
		spacePattern: "__keyspace@*__:" + key,
	}
}

// String returns the key as it is stored in Redis.
func (k *Key) String() string {
	return k.key
}

// KeySpacePattern returns the pattern for PSUBSCRIBE that matches the keyspace
// notifications of the key in every database. Glob characters in the key keep
// their special meaning.
func (k *Key) KeySpacePattern() string {
	return k.spacePattern
}

// NewSubkey returns a new key that consists of this key followed by the parts.
func (k *Key) NewSubkey(parts ...string) Key {
	return NewKey(append([]string{k.key}, parts...)...)
}
