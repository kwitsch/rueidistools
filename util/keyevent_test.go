package util_test

import (
	"testing"

	"github.com/kwitsch/rueidistools/internal/redistest"
	"github.com/kwitsch/rueidistools/util"
)

func TestEnableExpiredNKE(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		before, after string
		writes        int
	}{
		"disabled":             {"", "Kx", 1},
		"expired only":         {"x", "Kx", 1},
		"keyspace only":        {"K", "Kx", 1},
		"keeps other classes":  {"g$E", "Kg$Ex", 1},
		"already enabled":      {"xK", "xK", 0},
		"all classes":          {"AK", "AK", 0},
		"all without keyspace": {"AE", "KAE", 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := redistest.Start(t)
			srv.SetNKE(tt.before)

			client := srv.Client(t)
			if err := util.EnableExpiredNKE(t.Context(), client); err != nil {
				t.Fatal(err)
			}

			got, writes := srv.NKE()
			if got != tt.after || writes != tt.writes {
				t.Errorf("setting = %q after %d writes, want %q after %d", got, writes, tt.after, tt.writes)
			}

			read, err := util.GetNKE(t.Context(), client)
			if err != nil || read != tt.after {
				t.Errorf("GetNKE() = %q, %v, want %q", read, err, tt.after)
			}
		})
	}
}

func TestEnableExpiredNKEFails(t *testing.T) {
	t.Parallel()

	srv := redistest.Start(t)
	srv.FailConfig("NOPERM no permission")

	client := srv.Client(t)
	if err := util.EnableExpiredNKE(t.Context(), client); err == nil {
		t.Error("EnableExpiredNKE() succeeded, want the error of the server")
	}

	if _, err := util.GetNKE(t.Context(), client); err == nil {
		t.Error("GetNKE() succeeded, want the error of the server")
	}
}
