package discovery

import (
	"errors"
	"strings"
	"time"
)

// WatchIdentity identifies a previously opted-in client in exactly one mesh.
// Never interpret the observed IP, device name, AP or band as its identity.
type WatchIdentity struct {
	MasterID string `json:"master_id"`
	ClientID string `json:"client_id"`
}

const MaxWatchProfiles = 64

func validWatchID(v string) bool {
	if len(v) != 28 || !strings.HasPrefix(v, "dev-") {
		return false
	}
	for _, c := range v[4:] {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func (v WatchIdentity) Valid() bool {
	return validWatchID(v.MasterID) && validWatchID(v.ClientID) && v.MasterID != v.ClientID
}

func ValidWatchScope(ids []WatchIdentity) bool {
	if len(ids) > MaxWatchProfiles {
		return false
	}
	seen := map[WatchIdentity]bool{}
	for _, id := range ids {
		if !id.Valid() || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// WatchSnapshot is a bounded transient projection, never history evidence.
// Absent/ambiguous associations are unknown, not offline or unhealthy.
type WatchSnapshot struct {
	MasterID   string             `json:"master_id"`
	AcquiredAt time.Time          `json:"acquired_at"`
	Rows       []WatchObservation `json:"rows"`
}

type WatchObservation struct {
	ClientID           string        `json:"client_id"`
	State              string        `json:"state"`
	Connectivity       string        `json:"connectivity"`
	ConnectivityReason string        `json:"connectivity_reason"`
	APID               string        `json:"ap_id,omitempty"`
	Medium             string        `json:"medium,omitempty"`
	Band               string        `json:"band,omitempty"`
	AssociationID      string        `json:"-"`
	IPv4               string        `json:"-"`
	Fields             []ClientField `json:"fields,omitempty"`
}

// ParseWatchedClients uses only the existing authenticated master acquisition.
// It cannot call a device. Qualified IPv4 is transient local UI evidence only.
func ParseWatchedClients(data, key []byte, mesh Mesh, master string, at time.Time, scope []WatchIdentity) (*WatchSnapshot, error) {
	if !ValidWatchScope(scope) {
		return nil, errors.New("client_watch_scope_invalid")
	}
	selected := map[string]bool{}
	for _, id := range scope {
		if id.MasterID == master {
			selected[id.ClientID] = true
		}
	}
	if len(selected) == 0 {
		return nil, nil
	}
	snap, err := parseClients(data, key, mesh, master, at, selected)
	if err != nil {
		return nil, err
	}
	return WatchFromClients(snap, scope)
}

// WatchFromClients projects only selected identities from an already parsed
// inventory. It neither expands the persisted scope nor performs device IO.
func WatchFromClients(snap *ClientSnapshot, scope []WatchIdentity) (*WatchSnapshot, error) {
	if snap == nil || snap.State != "ready" || !ValidWatchScope(scope) {
		return nil, errors.New("client_watch_scope_invalid")
	}
	master, at := snap.MasterID, snap.AcquiredAt
	selected := map[string]bool{}
	for _, id := range scope {
		if id.MasterID == master {
			selected[id.ClientID] = true
		}
	}
	if len(selected) == 0 {
		return nil, nil
	}
	out := &WatchSnapshot{MasterID: master, AcquiredAt: at, Rows: []WatchObservation{}}
	for _, id := range scope {
		if !selected[id.ClientID] || id.MasterID != master {
			continue
		}
		row := WatchObservation{ClientID: id.ClientID, State: "unknown", Connectivity: "unknown", ConnectivityReason: "no_current_identity_or_association"}
		for _, r := range snap.Rows {
			if r.ID != id.ClientID {
				continue
			}
			if r.Connectivity == "offline" || r.Connectivity == "online" {
				row.Connectivity, row.ConnectivityReason = r.Connectivity, r.ConnectivityReason
			}
			if !r.WatchEligible {
				continue
			}
			row.State, row.APID, row.Medium, row.Band = "observed", r.APID, r.Medium, r.Band
			row.Connectivity, row.ConnectivityReason = "online", "qualified_connected_association"
			row.AssociationID = r.AssociationID
			if r.DiagnosticAddress.Is4() {
				row.IPv4 = r.DiagnosticAddress.String()
			}
			for _, f := range r.Fields {
				if f.State != "reported" || f.Source != "mesh_json" || f.Value == "" {
					continue
				}
				switch f.Field {
				case "cur_data_rate_tx", "cur_data_rate_rx", "max_data_rate_tx", "max_data_rate_rx":
					row.Fields = append(row.Fields, f)
				case "tx_rcpi", "rx_rcpi", "tx_rsni", "rx_rsni":
					if r.Medium == "WLAN" {
						row.Fields = append(row.Fields, f)
					}
				}
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
