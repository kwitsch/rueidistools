// Package util contains helpers for TTL values and for the keyspace
// notifications of Redis.
package util

import (
	"context"
	"strings"

	"github.com/redis/rueidis"
)

const (
	nkeKey = "notify-keyspace-events"
)

// EnableExpiredNKE enables the keyspace notifications for expired keys in the
// configuration of the server. Notifications that are already enabled stay
// enabled. Nothing is written if the setting is already sufficient.
func EnableExpiredNKE(ctx context.Context, rc rueidis.Client) error {
	current, err := GetNKE(ctx, rc)
	if err != nil {
		return err
	}

	nke := current
	if !strings.Contains(nke, "K") {
		nke = "K" + nke
	}

	// A is an alias for all event classes, including x
	if !strings.ContainsAny(nke, "xA") {
		nke += "x"
	}

	if nke == current {
		return nil
	}

	return rc.Do(ctx, rc.B().
		ConfigSet().
		ParameterValue().
		ParameterValue(nkeKey, nke).
		Build()).Error()
}

// GetNKE reads the setting notify-keyspace-events of the server.
func GetNKE(ctx context.Context, rc rueidis.Client) (string, error) {
	res, err := rc.Do(ctx, rc.B().ConfigGet().Parameter(nkeKey).Build()).AsStrMap()
	if err != nil {
		return "", err
	}

	return res[nkeKey], nil
}
