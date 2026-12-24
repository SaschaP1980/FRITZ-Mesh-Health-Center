package discovery

import (
	"encoding/json"
	"errors"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ClientSnapshot is a transient, explicitly requested local view. It is not
// part of Mesh, report.Report, either history store, or infrastructure health.
type ClientSnapshot struct {
	SchemaVersion int                        `json:"schema_version"`
	State         string                     `json:"state"`
	MasterID      string                     `json:"master_id"`
	Schema        string                     `json:"mesh_schema"`
	AcquiredAt    time.Time                  `json:"acquired_at"`
	Rows          []ClientRow                `json:"rows"`
	SelectedState string                     `json:"selected_state"`
	Operations    int                        `json:"operations"`
	SelectedScope *ClientSelection           `json:"selected_scope,omitempty"`
	SelectedRoute string                     `json:"selected_route,omitempty"`
	BindingState  string                     `json:"binding_state,omitempty"`
	ReadSteps     []ClientReadStep           `json:"read_steps,omitempty"`
	Timing        *ClientTiming              `json:"client_timing,omitempty"`
	Diagnostic    *ClientInventoryDiagnostic `json:"-"`
}

// ClientTiming describes local acquisition latency, not manufacturer measurement age.
// All elapsed values use the local monotonic clock and microseconds.
// SelectedReadDurationUS is absent for list-only reads.
type ClientTiming struct {
	EngineStartedAt          time.Time `json:"engine_started_at"`
	MasterReadStartedAt      time.Time `json:"master_read_started_at"`
	MasterReadDurationUS     int64     `json:"master_read_duration_us"`
	MasterAcquiredElapsedUS  int64     `json:"master_acquired_elapsed_us"`
	ProjectionReadyElapsedUS int64     `json:"projection_ready_elapsed_us"`
	SelectedReadDurationUS   *int64    `json:"selected_read_duration_us,omitempty"`
	EngineElapsedUS          int64     `json:"engine_elapsed_us"`
}

type ClientRow struct {
	ID                        string        `json:"id"`
	Name                      string        `json:"name,omitempty"`
	APID                      string        `json:"ap_id,omitempty"`
	APModel                   string        `json:"ap_model,omitempty"`
	InterfaceID               string        `json:"interface_id,omitempty"`
	AssociationID             string        `json:"association_id,omitempty"`
	LinkID                    string        `json:"link_id,omitempty"`
	Medium                    string        `json:"medium"`
	Band                      string        `json:"band"`
	State                     string        `json:"state"`
	Connectivity              string        `json:"connectivity"`
	ConnectivityReason        string        `json:"connectivity_reason"`
	Fields                    []ClientField `json:"fields"`
	QueryReady                bool          `json:"query_ready"`
	Readiness                 string        `json:"readiness,omitempty"`
	Query                     ClientQuery   `json:"-"`
	DiagnosticAddress         netip.Addr    `json:"-"`
	TestReady                 bool          `json:"test_ready,omitempty"`
	AssociationChecks         []ClientCheck `json:"association_checks,omitempty"`
	WatchEligible             bool          `json:"watch_eligible,omitempty"`
	ReconnectEligible         bool          `json:"-"`
	DiagnosticNodeUID         string        `json:"-"`
	DiagnosticWatchChecks     []ClientCheck `json:"-"`
	DiagnosticReconnectChecks []ClientCheck `json:"-"`
}

// Fixed vocabularies only: never copy MACs, raw errors or manufacturer objects.
type ClientCheck struct {
	Check  string `json:"check"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type ClientReadStep struct {
	Stage      string `json:"stage"`
	State      string `json:"state"`
	Code       string `json:"code,omitempty"`
	Operations int    `json:"operations"`
	ElapsedUS  int64  `json:"elapsed_us"`
}

func (r *ClientRow) check(name string, ok bool, reason string) bool {
	state := "pass"
	if ok {
		reason = ""
	} else {
		state = "blocked"
	}
	r.AssociationChecks = append(r.AssociationChecks, ClientCheck{Check: name, State: state, Reason: reason})
	return ok
}

type ClientQuery struct {
	MAC     string
	BSSID   string
	Channel string
}

// Selection is the previous observed client scope, not an address or a
// credential. Re-identify against a fresh master snapshot before any read.
type ClientSelection struct {
	ID            string `json:"id"`
	MasterID      string `json:"master_id"`
	APID          string `json:"ap_id"`
	Band          string `json:"band"`
	AssociationID string `json:"association_id"`
}

type ClientField struct {
	Field     string    `json:"field"`
	Value     string    `json:"value,omitempty"`
	Unit      string    `json:"unit,omitempty"`
	Direction string    `json:"direction,omitempty"`
	State     string    `json:"state"`
	Source    string    `json:"source"`
	Limit     string    `json:"limit"`
	At        time.Time `json:"acquired_at"`
}

func (s ClientSelection) Valid() bool {
	id := func(v string) bool {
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
	return id(s.ID) && id(s.MasterID) && id(s.APID) && id(s.AssociationID) && oneOf(s.Band, "2.4 GHz|5 GHz|6 GHz")
}

func (r *ClientRow) field(field, value, unit, direction, state, source, limit string, at time.Time) {
	r.Fields = append(r.Fields, ClientField{Field: field, Value: value, Unit: unit, Direction: direction, State: state, Source: source, Limit: limit, At: at})
}

type clientInterface struct {
	node string
	raw  rawObject
	info meshInterface
	mac  string
}

type clientEdge struct {
	link      meshLink
	raw       rawObject
	bad       bool
	conflicts map[string]bool
}

// ParseClients uses the original authenticated master payload. The caller
// must first correlate the master as in runMeshTelemetry. No UID is treated
// as an immutable client identity; only unique node MACs can be reselected.
func ParseClients(data, key []byte, mesh Mesh, master string, at time.Time) (*ClientSnapshot, error) {
	return parseClients(data, key, mesh, master, at, nil)
}

// A non-nil selection is a passive allowlist. Check it before projecting
// names, associations, fields or diagnostic addresses for any client.
func parseClients(data, key []byte, mesh Mesh, master string, at time.Time, selected map[string]bool) (*ClientSnapshot, error) {
	if len(data) > 4<<20 || len(key) < 32 || mesh.Compatibility == "unverified_subset" || master == "" {
		return nil, errors.New("client_snapshot_unqualified")
	}
	var root struct {
		Nodes []rawObject `json:"nodes"`
	}
	if json.Unmarshal(data, &root) != nil || len(root.Nodes) == 0 || len(root.Nodes) > 512 {
		return nil, errors.New("client_snapshot_invalid")
	}
	s := &ClientSnapshot{SchemaVersion: 1, State: "ready", MasterID: master, Schema: mesh.Schema, AcquiredAt: at, Rows: []ClientRow{}, SelectedState: "not_requested"}
	stable, members := map[string]bool{}, map[string]string{}
	for _, x := range mesh.Identities {
		stable[x.ID] = true
	}
	for _, x := range mesh.Devices {
		members[x.ID] = x.Model
	}
	if !stable[master] {
		return nil, errors.New("client_master_unqualified")
	}
	nodes, typed := map[string]rawObject{}, map[string]meshNode{}
	nodeMACs, interfaceMACs := map[string]int{}, map[string]int{}
	ifaces := map[[2]string][]clientInterface{}
	edges := map[string]*clientEdge{}
	rejectedLinks := []DiagnosticLink{}
	rejectedLinkLimit := false
	rejectedNodes := map[string]bool{}
	recordRejected := func(l meshLink, reason string) {
		rejectedNodes[l.Node1], rejectedNodes[l.Node2] = true, true
		if selected != nil {
			return
		}
		if len(rejectedLinks) >= 4096 {
			rejectedLinkLimit = true
			return
		}
		rejectedLinks = append(rejectedLinks, describeDiagnosticLink(l, reason))
	}
	for _, n := range root.Nodes {
		var d meshNode
		b, err := json.Marshal(n)
		if err != nil || json.Unmarshal(b, &d) != nil || d.UID == "" {
			return nil, errors.New("client_node_invalid")
		}
		if nodes[d.UID] != nil {
			return nil, errors.New("client_duplicate_node")
		}
		nodes[d.UID], typed[d.UID] = n, d
		if m := aliasMAC(d.MAC); m != "" {
			nodeMACs[m]++
		}
		for _, i := range rawList(n["node_interfaces"]) {
			var v meshInterface
			b, err := json.Marshal(i)
			if err != nil || json.Unmarshal(b, &v) != nil {
				continue
			}
			m := aliasMAC(rawText(i["mac_address"]))
			if m != "" {
				interfaceMACs[m]++
			}
			k := [2]string{d.UID, v.UID}
			ifaces[k] = append(ifaces[k], clientInterface{node: d.UID, raw: i, info: v, mac: m})
			for _, obj := range rawList(i["node_links"]) {
				var l meshLink
				b, err := json.Marshal(obj)
				if err != nil || json.Unmarshal(b, &l) != nil || l.UID == "" {
					recordRejected(l, "invalid_link_or_missing_uid")
					continue
				}
				// Accept only a record actually contained by one of its endpoints.
				owner := (l.Node1 == d.UID && l.Interface1 == v.UID) || (l.Node2 == d.UID && l.Interface2 == v.UID)
				if !owner || v.UID == "" {
					recordRejected(l, "link_record_not_owned_by_endpoint")
					continue
				}
				if old := edges[l.UID]; old != nil {
					if old.link.Node1 != l.Node1 || old.link.Node2 != l.Node2 || old.link.Interface1 != l.Interface1 || old.link.Interface2 != l.Interface2 || old.link.Type != l.Type || old.link.State != l.State {
						old.bad = true
					}
					// Merge only the fixed evidence fields; conflicting values
					// are invalidated, not selected by input order.
					for _, f := range clientLinkFields {
						x, y := old.raw[f], obj[f]
						if old.conflicts[f] || missing(y) {
							continue
						}
						if missing(x) {
							old.raw[f] = y
						} else if string(y) != string(x) {
							old.raw[f] = nil
							old.conflicts[f] = true
						}
					}
				} else {
					edges[l.UID] = &clientEdge{link: l, raw: obj, conflicts: map[string]bool{}}
				}
			}
		}
	}
	// Count private addresses across all nodes, including unqualified and
	// guest nodes. No arbitrary choice when another node claims the address.
	owners := map[string]int{}
	for _, n := range typed {
		seen := map[string]bool{}
		for _, a := range n.Addresses {
			if ip := privateIP(a.Value); ip != "" && !seen[ip] {
				owners[ip]++
				seen[ip] = true
			}
		}
	}
	infraID := func(uid string) string {
		n := typed[uid]
		m := aliasMAC(n.MAC)
		if (n.Role != "master" && n.Role != "slave") || m == "" || nodeMACs[m] != 1 {
			return ""
		}
		id := Pseudonym(key, "mac", m)
		if stable[id] && members[id] != "" {
			return id
		}
		return ""
	}
	if selected == nil {
		s.Diagnostic = inventoryDiagnostic(typed, ifaces, edges, nodeMACs, interfaceMACs, owners, infraID)
		room := 4096 - len(s.Diagnostic.Links)
		if len(rejectedLinks) > room {
			rejectedLinks = rejectedLinks[:room]
			rejectedLinkLimit = true
		}
		s.Diagnostic.Links = append(s.Diagnostic.Links, rejectedLinks...)
		s.Diagnostic.Limited = s.Diagnostic.Limited || rejectedLinkLimit
	}
	for uid, n := range typed {
		// v8.7 defines only unknown/master/slave and makes mesh_role
		// optional. "client" is an unverified extension; never treat an
		// explicitly meshed unknown-role node as a qualified end device.
		if (n.Role != "" && n.Role != "unknown" && n.Role != "client") || (n.Meshed != nil && *n.Meshed) {
			continue
		}
		mac := aliasMAC(n.MAC)
		unique := mac != "" && nodeMACs[mac] == 1
		id := Pseudonym(key, "client_observation", uid+"|"+at.Format(time.RFC3339Nano))
		if unique {
			id = Pseudonym(key, "client_mac", mac)
		}
		if selected != nil && (!unique || !selected[id]) {
			continue
		}
		name := reportedName(n.FriendlyName)
		if name == "" {
			name = reportedName(n.DeviceName)
		}
		var rows []ClientRow
		guestOrUnknown := false
		for _, address := range n.Addresses {
			for _, attr := range address.Attributes {
				if attr == "GUEST" || attr == "UNKNOWN_NETWORK" {
					guestOrUnknown = true
				}
			}
		}
		associationCount := 0
		for _, e := range edges {
			l := e.link
			if (l.Node1 == uid || l.Node2 == uid) && (e.bad || l.State == "CONNECTED") {
				associationCount++
			}
			if e.bad || l.State != "CONNECTED" || !oneOf(l.Type, "LAN|WLAN|PLC") || l.Node1 == l.Node2 {
				continue
			}
			ap, ci, ai := l.Node1, l.Interface2, l.Interface1
			clientFirst := l.Node1 == uid
			if clientFirst {
				ap, ci, ai = l.Node2, l.Interface1, l.Interface2
			} else if l.Node2 != uid {
				continue
			}
			apid := infraID(ap)
			if apid == "" {
				continue
			}
			r := ClientRow{ID: id, Name: name, APID: apid, APModel: members[apid], LinkID: Pseudonym(key, "client_link", l.UID), Medium: l.Type, Band: "unknown", State: "observed", Fields: []ClientField{}}
			aps, clients := ifaces[[2]string{ap, ai}], ifaces[[2]string{uid, ci}]
			if len(aps) != 1 || ai == "" || len(clients) != 1 || ci == "" || aps[0].info.Type != l.Type || clients[0].info.Type != l.Type {
				r.State = "interface_unqualified"
				if l.Type == "WLAN" {
					r.check("link_interfaces", false, "link_interfaces_unqualified")
				}
				rows = append(rows, r)
				continue
			}
			a, c := aps[0], clients[0]
			if l.Type == "LAN" {
				r.WatchEligible = a.mac != "" && c.mac != "" && a.mac != c.mac && interfaceMACs[a.mac] == 1 && interfaceMACs[c.mac] == 1
			}
			r.InterfaceID = Pseudonym(key, "interface", ap+"|"+ai)
			if l.Type == "WLAN" {
				ac, cc := radioContext(key, ap, r.InterfaceID, a.info), radioContext(key, uid, "", c.info)
				if ac.ChannelContext == "valid" && (cc.ChannelContext != "valid" || cc.Band == ac.Band && *c.info.Channel == *a.info.Channel) {
					r.Band = ac.Band
				}
				r.check("link_interfaces", true, "")
				qualified := true
				// Evaluate every original predicate independently, including
				// failures hidden by the previous short-circuit expression.
				checks := []struct {
					name   string
					ok     bool
					reason string
				}{
					{"channel_context", r.Band != "unknown", "channel_context_unqualified"},
					{"client_node_identity", unique, "client_node_mac_missing_or_duplicate"},
					{"network_context", !guestOrUnknown, "guest_or_unknown_network"},
					{"ap_interface_identity", a.mac != "" && interfaceMACs[a.mac] == 1, "ap_interface_mac_missing_or_duplicate"},
					{"client_interface_identity", c.mac != "" && interfaceMACs[c.mac] == 1, "client_interface_mac_missing_or_duplicate"},
					{"distinct_interface_identity", a.mac != c.mac, "same_interface_mac"},
					{"ap_mode", oneOf(ac.Mode, "AP|AP_UNSPECIFIED|AP_OWE"), "ap_mode_unqualified"},
					{"client_mode", cc.Mode == "STATION" || cc.Mode == "unknown", "client_mode_unqualified"},
					{"mlo_scope", rawText(a.raw["mld_mac_address"]) == "" && rawText(c.raw["mld_mac_address"]) == "" && missing(a.raw["link_id"]) && missing(c.raw["link_id"]), "mlo_scope_unqualified"},
				}
				// Separate presence and multiplicity from the combined guard.
				// These are diagnostic flags, not new authorization paths.
				for i := range checks {
					switch checks[i].name {
					case "ap_interface_identity":
						if a.mac == "" {
							checks[i].reason = "ap_interface_mac_absent"
						} else if interfaceMACs[a.mac] != 1 {
							checks[i].reason = "ap_interface_mac_duplicate"
						}
					case "client_interface_identity":
						if c.mac == "" {
							checks[i].reason = "client_interface_mac_absent"
						} else if interfaceMACs[c.mac] != 1 {
							checks[i].reason = "client_interface_mac_duplicate"
						}
					}
				}
				for _, flag := range []struct {
					name    string
					present bool
				}{
					{"ap_mld", rawText(a.raw["mld_mac_address"]) != ""},
					{"client_mld", rawText(c.raw["mld_mac_address"]) != ""},
					{"ap_link_id", !missing(a.raw["link_id"])},
					{"client_link_id", !missing(c.raw["link_id"])},
				} {
					code := flag.name + "_absent"
					if flag.present {
						code = flag.name + "_present"
					}
					r.AssociationChecks = append(r.AssociationChecks, ClientCheck{Check: flag.name, State: "observed", Reason: code})
				}
				for _, c := range checks {
					if !r.check(c.name, c.ok, c.reason) {
						qualified = false
					}
				}
				// For passive monitoring only, a regular AP may have one explicitly
				// affiliated same-node aggregate duplicating its MAC. Never use
				// that exception for station queries or reconnect.
				mldWatch := false
				if !qualified && a.mac != "" && interfaceMACs[a.mac] == 2 &&
					ac.Mode == "AP" && cc.Mode == "STATION" && cc.ChannelContext == "valid" &&
					aliasMAC(rawText(a.raw["mld_mac_address"])) == a.mac &&
					rawText(c.raw["mld_mac_address"]) == "" && missing(c.raw["link_id"]) {
					_, linkIDOK := integer(a.raw["link_id"], 0, 15)
					siblingOK := false
					if linkIDOK {
						for key, candidates := range ifaces {
							if key[0] == ap && key[1] != ai && key[1] != "" && len(candidates) == 1 &&
								candidates[0].mac == a.mac && candidates[0].info.Type == "WLAN" &&
								candidates[0].info.Mode == "AP_MLD" {
								siblingOK = true
							}
						}
					}
					mldWatch = siblingOK
					for _, check := range checks {
						if check.name != "ap_interface_identity" && check.name != "mlo_scope" && !check.ok {
							mldWatch = false
						}
					}
				}
				if mldWatch {
					r.WatchEligible = true
					r.AssociationChecks = append(r.AssociationChecks, ClientCheck{Check: "mlo_passive_monitoring", State: "pass", Reason: "explicit_same_node_mld_affiliation"})
				}
				if r.Band != "unknown" {
					channel := strconv.FormatFloat(*a.info.Channel, 'f', 0, 64)
					r.field("channel", channel, "channel", "ap_interface", "reported", "mesh_json", "ap_interface_not_peer", at)
					if validWidth(a.info.ChannelInfo.Width) {
						r.field("radio_width", a.info.ChannelInfo.Width, "", "ap_interface", "reported", "mesh_json", "not_peer_width", at)
					}
					if qualified {
						r.AssociationID = Pseudonym(key, "client_association", master+"|"+apid+"|"+id+"|"+a.mac+"|"+c.mac)
						r.QueryReady = true
						r.Query = ClientQuery{MAC: c.mac, BSSID: a.mac, Channel: channel}
					}
				}
				for _, field := range []string{"11k_friendly", "11v_friendly", "rrm_compliant"} {
					v, ok := boolDecoder(c.raw[field])
					state := "unknown"
					if ok {
						state = "reported"
					} else {
						v = ""
					}
					r.field(field, v, "", "client_interface", state, "mesh_json", "interface_capability_not_steering_event", at)
				}
				for _, dir := range []string{"tx", "rx"} {
					var streams [][]json.RawMessage
					if json.Unmarshal(c.raw["supported_streams_"+dir], &streams) == nil && len(streams) <= 16 {
						seen := map[string]bool{}
						valid := true
						for _, pair := range streams {
							if len(pair) != 2 || !validWidth(rawText(pair[0])) || seen[rawText(pair[0])] {
								valid = false
								break
							}
							seen[rawText(pair[0])] = true
							if _, ok := integer(pair[1], 0, 16); !ok {
								valid = false
								break
							}
						}
						if valid {
							for _, pair := range streams {
								if v, ok := integer(pair[1], 1, 16); ok {
									r.field("supported_streams_"+dir, v, "streams", "client_"+dir, "reported", "mesh_json", "supported_at_"+rawText(pair[0])+"_not_active", at)
								}
							}
						}
					}
				}
				if v, ok := modes(c.raw["phymodes"]); ok {
					r.field("interface_phy_modes", v, "", "client_interface", "reported", "mesh_json", "not_negotiated_standard", at)
				}
				if v, ok := enum(c.raw["security"], "NONE|WEP_OPEN|WEP_SHARED|WPAPSK|WPA2PSK|WPA_WPA2_MIXED|WPAENT|WPA2ENT|WPA3PSK|WPA2_WPA3_MIXED|OWE"); ok {
					r.field("interface_security", v, "", "client_interface", "reported", "mesh_json", "interface_property_not_peer_negotiation", at)
				}
				if cc.ChannelContext == "valid" && validWidth(c.info.ChannelInfo.Width) {
					r.field("client_interface_width", c.info.ChannelInfo.Width, "", "client_interface", "reported", "mesh_json", "interface_width_not_tr064_peer_width", at)
				}
			}
			for _, f := range clientLinkFields {
				if l.Type != "WLAN" && strings.Contains(f, "rcpi") || l.Type != "WLAN" && strings.Contains(f, "rsni") {
					continue
				}
				tx := strings.HasSuffix(f, "_tx") || strings.HasPrefix(f, "tx_")
				direction := "ap_to_client"
				if tx == clientFirst {
					direction = "client_to_ap"
				}
				unit, min, max := "kbit/s", int64(0), int64(1000000000)
				if strings.HasSuffix(f, "rcpi") {
					unit, min, max = "dBm", -150, 0
				}
				if strings.HasSuffix(f, "rsni") {
					unit, min, max = "dB", 0, 254
				}
				value, ok := integer(e.raw[f], min, max)
				state := "unknown"
				if ok {
					state = "reported"
				} else {
					value = ""
					if e.conflicts[f] {
						state = "conflicting"
					}
				}
				limit := "manufacturer_value_not_goodput"
				if unit == "dBm" || unit == "dB" {
					limit = "receiver_at_direction_destination"
				}
				// Native repeater snapshots consistently report zero uplink
				// current PHY with unknown RSNI. Preserve the raw zero, but
				// do not present it as qualified capacity or a failure.
				if l.Type == "WLAN" && apid != master && direction == "client_to_ap" && strings.HasPrefix(f, "cur_data_rate_") && state == "reported" && value == "0" {
					state, limit = "reported_unqualified", "repeater_uplink_zero_semantics_unqualified"
				}
				r.field(f, value, unit, direction, state, "mesh_json", limit, at)
			}
			if l.Type == "WLAN" {
				for _, f := range []string{"peer_channel_width", "peer_speed_raw", "peer_signal_strength_raw", "negotiated_standard", "active_streams_tx", "active_streams_rx", "wds", "stbc", "ldpc", "pmf", "mu_mimo", "dualband", "wmm", "peer_encryption", "retransmissions"} {
					r.field(f, "", "", "", "not_tested", "capability_pending", "source_or_semantics_not_qualified", at)
				}
			}
			for _, f := range []string{"peer_traffic_bytes", "peer_traffic_packets", "transmission_errors"} {
				r.field(f, "", "", "", "not_tested", "capability_pending", "source_or_semantics_not_qualified", at)
			}
			rows = append(rows, r)
		}
		if len(rows) == 0 {
			state := "association_unqualified"
			if associationCount == 0 {
				state = "association_missing"
			}
			r := ClientRow{ID: id, Name: name, Medium: "unknown", Band: "unknown", State: state, Fields: []ClientField{}}
			r.check("connected_link", false, state)
			rows = append(rows, r)
		}
		// Only explicit disconnected links covering every client network interface
		// qualify offline. Absence, conflict or incomplete evidence stays unknown.
		offline := unique && !guestOrUnknown && !rejectedNodes[uid] && len(n.Interfaces) > 0
		covered := map[string]bool{}
		if offline {
			for _, edge := range edges {
				l := edge.link
				if l.Node1 != uid && l.Node2 != uid {
					continue
				}
				ap, ci, ai := l.Node1, l.Interface2, l.Interface1
				if l.Node1 == uid {
					ap, ci, ai = l.Node2, l.Interface1, l.Interface2
				}
				aps, clients := ifaces[[2]string{ap, ai}], ifaces[[2]string{uid, ci}]
				if edge.bad || l.State != "DISCONNECTED" || !oneOf(l.Type, "LAN|WLAN|PLC") || ap == uid || infraID(ap) == "" || ci == "" || ai == "" || len(aps) != 1 || len(clients) != 1 || aps[0].info.Type != l.Type || clients[0].info.Type != l.Type {
					offline = false
					break
				}
				covered[ci] = true
			}
			for _, iface := range n.Interfaces {
				if !covered[iface.UID] {
					offline = false
					break
				}
			}
		}
		for i := range rows {
			rows[i].Connectivity, rows[i].ConnectivityReason = "unknown", "association_evidence_incomplete"
			if offline {
				rows[i].Connectivity, rows[i].ConnectivityReason = "offline", "all_client_interfaces_explicitly_disconnected"
			}
			rows[i].DiagnosticNodeUID = diagnosticUID(uid)
			if rows[i].Medium == "WLAN" {
				rows[i].check("single_association", len(rows) == 1 && associationCount == 1, "multiple_or_unqualified_associations")
			}
			if len(rows) != 1 || associationCount > 1 || !unique {
				rows[i].QueryReady, rows[i].Query, rows[i].AssociationID = false, ClientQuery{}, ""
				rows[i].State = "association_ambiguous"
			}
			passiveQualified := rows[i].WatchEligible
			rows[i].WatchEligible = unique && !guestOrUnknown && len(rows) == 1 && associationCount == 1 && rows[i].State == "observed" && (rows[i].Medium == "WLAN" && (rows[i].QueryReady || passiveQualified) || rows[i].Medium == "LAN" && passiveQualified)
			// An explicit, unique connected edge proves presence independently of query permission.
			if unique && !guestOrUnknown && len(rows) == 1 && associationCount == 1 && rows[i].State == "observed" {
				rows[i].Connectivity, rows[i].ConnectivityReason = "online", "connected_mesh_edge"
			}
			if rows[i].WatchEligible {
				rows[i].Connectivity, rows[i].ConnectivityReason = "online", "qualified_connected_association"
			}
			if rows[i].WatchEligible || selected == nil && rows[i].QueryReady && rows[i].Medium == "WLAN" {
				rows[i].DiagnosticAddress = diagnosticClientAddress(n, owners)
			}
			// Reconnect is MAC/association scoped, not a ping or watch operation.
			// A genuinely absent IPv4 is acceptable; conflicting or excluded
			// address evidence must not be reinterpreted as absence.
			rows[i].ReconnectEligible = unique && !guestOrUnknown && len(rows) == 1 && associationCount == 1 &&
				rows[i].State == "observed" && rows[i].Medium == "WLAN" && rows[i].QueryReady && rows[i].Query.MAC == mac &&
				(rows[i].DiagnosticAddress.IsValid() || reconnectIPv4Absent(n))
			if selected == nil && rows[i].QueryReady && rows[i].Medium == "WLAN" {
				rows[i].TestReady = rows[i].DiagnosticAddress.IsValid()
			}
			if selected == nil {
				r := &rows[i]
				base := []ClientCheck{
					diagnosticCheck("unique_node_mac", unique, "client_node_mac_missing_or_duplicate"),
					diagnosticCheck("network_context", !guestOrUnknown, "guest_or_unknown_network"),
					diagnosticCheck("single_row", len(rows) == 1, "multiple_association_rows"),
					diagnosticCheck("single_association", associationCount == 1, "missing_or_multiple_connected_associations"),
					diagnosticCheck("observed_state", r.State == "observed", "association_not_observed"),
				}
				r.DiagnosticWatchChecks = append(append([]ClientCheck{}, base...), diagnosticCheck("medium_qualification", r.Medium == "WLAN" && (r.QueryReady || passiveQualified) || r.Medium == "LAN" && passiveQualified, "wlan_query_or_lan_identity_unqualified"))
				r.DiagnosticReconnectChecks = append(append([]ClientCheck{}, base...),
					diagnosticCheck("wlan_medium", r.Medium == "WLAN", "wlan_required"),
					diagnosticCheck("query_ready", r.QueryReady, "query_unqualified"),
					diagnosticCheck("node_station_mac_match", r.Query.MAC != "" && r.Query.MAC == mac, "node_station_mac_mismatch"),
					diagnosticCheck("address", r.DiagnosticAddress.IsValid() || reconnectIPv4Absent(n), "client_address_unqualified"))
			}
		}
		s.Rows = append(s.Rows, rows...)
		if len(s.Rows) > 512 {
			return nil, errors.New("client_row_limit")
		}
	}
	sort.Slice(s.Rows, func(i, j int) bool {
		a, b := s.Rows[i], s.Rows[j]
		return strings.Join([]string{a.APID, a.Band, a.Name, a.ID, a.LinkID}, "\x00") < strings.Join([]string{b.APID, b.Band, b.Name, b.ID, b.LinkID}, "\x00")
	})
	return s, nil
}

var clientLinkFields = []string{"cur_data_rate_tx", "cur_data_rate_rx", "max_data_rate_tx", "max_data_rate_rx", "tx_rcpi", "rx_rcpi", "tx_rsni", "rx_rsni"}

func (s *ClientSnapshot) Selected(q ClientSelection) *ClientRow {
	if s == nil || !q.Valid() || s.MasterID != q.MasterID {
		return nil
	}
	var out *ClientRow
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.ID == q.ID {
			if out != nil || !r.QueryReady || r.APID != q.APID || r.Band != q.Band || r.AssociationID != q.AssociationID {
				return nil
			}
			out = r
		}
	}
	return out
}

func (r *ClientRow) ObserveAssociation(values map[string]string, at time.Time) bool {
	if values["NewAssociatedDeviceAuthState"] != "1" && values["NewAssociatedDeviceAuthState"] != "true" {
		return false
	}
	for _, f := range []struct {
		field string
		key   string
		unit  string
		limit string
		bits  int
	}{
		{"peer_channel_width", "NewX_AVM-DE_ChannelWidth", "MHz", "associated_peer_not_radio", 16},
		{"peer_speed_raw", "NewX_AVM-DE_Speed", "", "manufacturer_ui2_direction_unit_unqualified", 16},
		{"peer_signal_strength_raw", "NewX_AVM-DE_SignalStrength", "", "manufacturer_ui1_scale_unqualified", 8},
	} {
		v := values[f.key]
		n, err := strconv.ParseUint(v, 10, f.bits)
		state := "unknown"
		if err == nil && n > 0 && (f.field != "peer_channel_width" || oneOf(v, "20|40|80|160|320")) {
			state = "verified_read"
		} else {
			v = ""
		}
		for i := range r.Fields {
			if r.Fields[i].Field == f.field {
				r.Fields[i] = ClientField{Field: f.field, Value: v, Unit: f.unit, State: state, Source: "tr064/GetSpecificAssociatedDeviceInfo", Limit: f.limit, At: at}
			}
		}
	}
	return true
}

// diagnosticClientAddress is a local-only address binding, never an exported
// target or a substitute for re-identification on every active sample.
func diagnosticClientAddress(n meshNode, owners map[string]int) netip.Addr {
	addresses := map[string]bool{}
	for _, a := range n.Addresses {
		for _, attr := range a.Attributes {
			if attr == "GUEST" || attr == "UNKNOWN_NETWORK" || attr == "MANAGEMENT" {
				return netip.Addr{}
			}
		}
		if ip := privateIP(a.Value); ip != "" {
			addresses[ip] = true
		}
	}
	if len(addresses) != 1 {
		return netip.Addr{}
	}
	for ip := range addresses {
		a, err := netip.ParseAddr(ip)
		if err != nil || owners[ip] != 1 || !a.Is4() || !a.IsPrivate() {
			return netip.Addr{}
		}
		// Avoid uncertain network/broadcast-like addresses when the actual
		// host prefix is not qualified. This is intentionally conservative.
		b := a.As4()
		if b[3] == 0 || b[3] == 255 {
			return netip.Addr{}
		}
		return a
	}
	return netip.Addr{}
}

// Only absence (including IPv6-only) permits address-independent reconnect.
// An unqualified supplied IPv4 or an excluded network remains a blocker.
func reconnectIPv4Absent(n meshNode) bool {
	for _, a := range n.Addresses {
		for _, attr := range a.Attributes {
			if attr == "GUEST" || attr == "UNKNOWN_NETWORK" || attr == "MANAGEMENT" {
				return false
			}
		}
		if a.Value == "" {
			continue
		}
		ip, err := netip.ParseAddr(a.Value)
		if prefix, prefixErr := netip.ParsePrefix(a.Value); prefixErr == nil {
			ip, err = prefix.Addr(), nil
		}
		if err != nil || !ip.Is6() || ip.Is4In6() {
			return false
		}
	}
	return true
}
