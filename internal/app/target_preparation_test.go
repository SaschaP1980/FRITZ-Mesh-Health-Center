package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestTargetPreparationBeforeTransport(t *testing.T) {
	calls := 0
	pin := strings.Repeat("c", 64)
	e := &Engine{Factory: func(_ context.Context, target Target) (Transport, error) {
		calls++
		if target.Fingerprint != pin || target.Preparation != nil {
			t.Fatal("transport created without prepared pin")
		}
		return nil, tr064.ErrPinMismatch
	}}
	target := Target{Endpoint: "https://10.123.0.1:49443", Username: "fixture", Password: "fixture", Preparation: &TargetPreparation{Pin: func(context.Context) (string, error) {
		return "", tr064.ErrTrustStore
	}}}
	if _, err := e.connect(context.Background(), target); !errors.Is(err, tr064.ErrTrustStore) || calls != 0 {
		t.Fatal("transport called after failed persistence")
	}
	target.Preparation.Pin = func(context.Context) (string, error) { return pin, nil }
	if _, err := e.connect(context.Background(), target); !errors.Is(err, tr064.ErrPinMismatch) || calls != 1 {
		t.Fatal("certificate change retried or bypassed")
	}
}
