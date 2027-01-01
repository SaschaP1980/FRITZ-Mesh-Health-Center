//go:build linux

package webui

import "testing"

func TestUpdateReadinessRequiresProtectedClientStores(t *testing.T) {
	s := &Server{watchState: "ready", watchHistoryState: "ready", watchObservationState: "ready"}
	if !s.updateClientStoresReadyLocked() {
		t.Fatal("healthy empty or populated store rejected")
	}
	for _, field := range []*string{&s.watchState, &s.watchHistoryState, &s.watchObservationState} {
		for _, state := range []string{"", "unavailable", "blocked"} {
			*field = state
			if s.updateClientStoresReadyLocked() {
				t.Fatalf("unusable client store accepted: %s", state)
			}
		}
		*field = "ready"
	}
	s.reconnectBlocked = true
	if s.updateClientStoresReadyLocked() {
		t.Fatal("blocked reconnect journal accepted")
	}
}
