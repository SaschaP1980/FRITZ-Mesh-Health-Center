package discovery

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Extended discovery is evidence only. It never feeds the normalized history
// or health engine. Values are strings to retain exact integer counters.
const extendedLimit = 4096

type ExtendedField struct {
	DeviceID   string    `json:"device_id"`
	Scope      string    `json:"scope"`
	ScopeID    string    `json:"scope_id"`
	PeerID     string    `json:"peer_id,omitempty"`
	Band       string    `json:"band,omitempty"`
	Source     string    `json:"source"`
	Field      string    `json:"field"`
	State      string    `json:"state"`
	Value      string    `json:"value,omitempty"`
	Unit       string    `json:"unit,omitempty"`
	Direction  string    `json:"direction,omitempty"`
	Limit      string    `json:"limit,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
	DurationMS int64     `json:"duration_ms"`
}

type ExtendedName struct {
	DeviceID string `json:"device_id"`
	Field    string `json:"field"`
	Value    string `json:"value"`
}

type ExtendedDevice struct {
	ID       string `json:"id"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
}

type ExtendedReport struct {
	SchemaVersion int              `json:"schema_version"`
	MeshSchema    string           `json:"mesh_schema"`
	MeshState     string           `json:"mesh_state"`
	ObservedAt    time.Time        `json:"observed_at"`
	DurationMS    int64            `json:"duration_ms"`
	Devices       []ExtendedDevice `json:"devices"`
	Fields        []ExtendedField  `json:"fields"`
	Truncated     bool             `json:"truncated"`
	PeerQueries   int              `json:"peer_queries"`
	PrivateNames  []ExtendedName   `json:"-"`
	index         map[string]int
	candidates    []Candidate
	peers         []ExtendedPeer
	queried       map[string]bool
	peerReasons   map[string]string

	peerAuditEnabled           bool
	peerAuditInterfaces        []peerAuditInterface
	peerAuditInventoryLimited  bool
	peerAuditPrefilters        map[string]*PeerPrefilterAudit
	peerAuditPrefiltersLimited bool
	peerListAliasCandidates    []ExtendedPeer
	peerListAliasLimited       bool
	mldResearch                map[string]MLDTopologyContext
	mldResearchEnabled         bool
	mldResearchLimited         bool
}

type ExtendedPeer struct {
	DeviceID, PeerID, LinkID, InterfaceID, Band, MAC, BSSID string
	Channel                                                 string
}

type rawObject map[string]json.RawMessage

func NewExtendedReport() *ExtendedReport {
	return &ExtendedReport{SchemaVersion: 1, MeshState: "not_tested", Fields: []ExtendedField{}, Devices: []ExtendedDevice{}, index: map[string]int{}, queried: map[string]bool{}, peerReasons: map[string]string{}}
}

func rawText(b json.RawMessage) string {
	var s string
	if json.Unmarshal(b, &s) != nil {
		return ""
	}
	return s
}

func rawMap(b json.RawMessage) rawObject {
	var m rawObject
	_ = json.Unmarshal(b, &m)
	return m
}

func rawList(b json.RawMessage) []rawObject {
	var a []rawObject
	if json.Unmarshal(b, &a) != nil {
		return nil
	}
	return a
}

func missing(b json.RawMessage) bool {
	return len(b) == 0 || string(b) == "null"
}

func oneOf(s, choices string) bool {
	for _, choice := range strings.Split(choices, "|") {
		if s == choice {
			return true
		}
	}
	return false
}

func integer(b json.RawMessage, min, max int64) (string, bool) {
	v, err := strconv.ParseInt(string(b), 10, 64)
	return strconv.FormatInt(v, 10), err == nil && v >= min && v <= max
}

func enum(b json.RawMessage, choices string) (string, bool) {
	v := rawText(b)
	return v, v != "" && oneOf(v, choices)
}

func extendedMAC(s string) string {
	m, err := net.ParseMAC(s)
	if err != nil || len(m) != 6 || m[0]&1 != 0 || m.String() == "00:00:00:00:00:00" {
		return ""
	}
	return strings.ToLower(m.String())
}

func (r *ExtendedReport) Add(f ExtendedField) {
	k := f.DeviceID + "|" + f.Scope + "|" + f.ScopeID + "|" + f.PeerID + "|" + f.Source + "|" + f.Field + "|" + f.Direction
	if i, ok := r.index[k]; ok {
		old := &r.Fields[i]
		if old.State != f.State || old.Value != f.Value || old.Band != f.Band {
			old.State, old.Value, old.Limit = "conflicting", "", "duplicate_evidence_disagrees"
		}
		return
	}
	if len(r.Fields) >= extendedLimit {
		r.Truncated = true
		return
	}
	r.index[k] = len(r.Fields)
	r.Fields = append(r.Fields, f)
}

func (r *ExtendedReport) addRaw(base ExtendedField, name, unit, direction, limit string, b json.RawMessage, decode func(json.RawMessage) (string, bool)) {
	f := base
	f.Field, f.Unit, f.Direction, f.Limit = name, unit, direction, limit
	f.State = "unknown"
	if !missing(b) {
		if v, ok := decode(b); ok {
			f.State, f.Value = "reported", v
		} else {
			f.Limit = "invalid_or_unknown_value"
		}
	}
	r.Add(f)
}

func intDecoder(min, max int64) func(json.RawMessage) (string, bool) {
	return func(b json.RawMessage) (string, bool) { return integer(b, min, max) }
}

func enumDecoder(choices string) func(json.RawMessage) (string, bool) {
	return func(b json.RawMessage) (string, bool) { return enum(b, choices) }
}

func modes(b json.RawMessage) (string, bool) {
	var list []string
	if json.Unmarshal(b, &list) != nil || len(list) == 0 || len(list) > 8 {
		return "", false
	}
	for _, v := range list {
		if !oneOf(v, "a|b|g|n|ac|ax|be") {
			return "", false
		}
	}
	return strings.Join(list, ", "), true
}

func streams(b json.RawMessage) (string, bool) {
	var list [][]json.RawMessage
	if json.Unmarshal(b, &list) != nil || len(list) == 0 || len(list) > 16 {
		return "", false
	}
	var values []string
	seen := map[string]bool{}
	for _, pair := range list {
		if len(pair) != 2 {
			return "", false
		}
		width := rawText(pair[0])
		n, ok := integer(pair[1], 1, 16)
		if !validWidth(width) || !ok || seen[width] {
			return "", false
		}
		seen[width] = true
		values = append(values, width+": "+n)
	}
	sort.Strings(values)
	return strings.Join(values, "; "), true
}

func (r *ExtendedReport) AddDevice(id, model, firmware string) {
	for i := range r.Devices {
		if r.Devices[i].ID == id {
			if r.Devices[i].Firmware == "unknown" {
				r.Devices[i].Firmware = Firmware(firmware)
			}
			return
		}
	}
	if len(r.Devices) < 48 {
		r.Devices = append(r.Devices, ExtendedDevice{ID: id, Model: Product(model), Firmware: Firmware(firmware)})
	}
}

// BoundDevice is a same-snapshot address/model correlation, not an identity
// migration or authorization to mutate a device.
func (r *ExtendedReport) BoundDevice(address, model string) string {
	var id string
	count := 0
	for _, c := range r.candidates {
		if c.Address == address {
			count++
			if c.Model == model && model != "unknown" {
				id = c.ID
			}
		}
	}
	if count != 1 {
		return ""
	}
	return id
}

// CaptureMesh must follow successful existing ParseMesh. Only a uniquely
// correlated master supplies evidence or peer candidates.
func (r *ExtendedReport) CaptureMesh(raw []byte, mesh Mesh, key []byte, address, model string, at time.Time, duration time.Duration) {
	r.MeshSchema, r.ObservedAt, r.DurationMS = mesh.Schema, at, duration.Milliseconds()
	r.candidates = mesh.Candidates
	master := r.BoundDevice(address, model)
	valid := false
	for _, d := range mesh.Devices {
		if d.ID == master && d.Role == "master" {
			valid = true
		}
	}
	if !valid || mesh.Compatibility == "unverified_subset" {
		r.MeshState = "unverified"
		r.candidates = nil
		return
	}
	r.MeshState = mesh.Compatibility
	var root struct {
		Nodes []rawObject `json:"nodes"`
	}
	if len(raw) > 4<<20 || json.Unmarshal(raw, &root) != nil || len(root.Nodes) > 512 {
		r.MeshState = "invalid"
		r.candidates = nil
		return
	}
	known := map[string]bool{}
	for _, d := range mesh.Devices {
		known[d.ID] = true
		r.AddDevice(d.ID, d.Model, d.Firmware)
	}
	nodes := map[string]string{}
	type iface struct {
		id, mac, band, node, key, mode, channel, upstream string
		mld                                               peerMLDShape
	}
	interfaces := map[string]iface{}
	interfaceCount := map[string]int{}
	macOwners := map[string][]iface{}
	mldLinkCounts := map[[3]string]int{}
	for _, n := range root.Nodes {
		uid := rawText(n["uid"])
		id := Pseudonym(key, "mesh_uid", uid)
		if m, err := net.ParseMAC(rawText(n["device_mac_address"])); err == nil {
			id = Pseudonym(key, "mac", strings.ToLower(m.String()))
		}
		if uid == "" || !known[id] || !oneOf(rawText(n["mesh_role"]), "master|slave") || (string(n["is_meshed"]) == "false" && rawText(n["mesh_role"]) != "master") {
			continue
		}
		nodes[uid] = id
		base := ExtendedField{DeviceID: id, Scope: "device", ScopeID: id, Source: "mesh_json", ObservedAt: at, DurationMS: duration.Milliseconds()}
		for _, field := range []string{"device_friendly_name", "device_name"} {
			f := base
			f.Field, f.State, f.Limit = field, "unknown", "private_value_withheld"
			name := rawText(n[field])
			if name != "" && len(name) <= 256 && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0 {
				f.State = "reported"
				r.PrivateNames = append(r.PrivateNames, ExtendedName{DeviceID: id, Field: field, Value: name})
			}
			r.Add(f)
		}
		metrics := rawMap(n["metrics"])
		r.captureCandidateShapes(base, "node", n)
		r.captureCandidateShapes(base, "metrics", metrics)
		wan := rawMap(metrics["wan_counters"])
		bytes := rawMap(wan["bytes"])
		r.addRaw(base, "wan_bytes_rx", "bytes", "rx", "wan_only_not_link_traffic", bytes["rx"], intDecoder(0, 1<<63-1))
		r.addRaw(base, "wan_bytes_tx", "bytes", "tx", "wan_only_not_link_traffic", bytes["tx"], intDecoder(0, 1<<63-1))
		r.addRaw(base, "wan_last_update", "unix_ms", "", "manufacturer_timestamp", wan["last_update"], intDecoder(1, 4102444800000))
		lat := rawMap(metrics["latency_measurement"])
		r.addRaw(base, "latency_status", "", "", "manufacturer_path_unknown", lat["status_code"], enumDecoder("SUCCESS|ERROR_TIMEOUT|ERROR_ABORTED|ERROR_UNREACHABLE|ERROR_OTHER"))
		r.addRaw(base, "latency_timestamp", "unix_ms", "", "manufacturer_timestamp", lat["timestamp"], intDecoder(1, 4102444800000))
		var latency json.RawMessage
		if rawText(lat["status_code"]) == "SUCCESS" {
			latency = lat["rt_latency"]
		}
		r.addRaw(base, "latency_rtt", "us", "", "last_reported_only_path_unknown", latency, intDecoder(0, 1<<63-1))
		age := base
		age.Field, age.Unit, age.State, age.Limit = "latency_reported_age", "ms", "unknown", "clock_alignment_unverified"
		if stamp, err := strconv.ParseInt(string(lat["timestamp"]), 10, 64); err == nil && stamp > 0 && stamp <= at.UnixMilli() {
			age.State, age.Value = "reported", strconv.FormatInt(at.UnixMilli()-stamp, 10)
		}
		r.Add(age)
		for _, field := range []string{"peer_traffic_bytes", "peer_traffic_packets", "retransmissions", "transmission_errors", "active_spatial_streams", "qos_wmm", "stbc", "ldpc", "mu_mimo", "pmf", "cpu_load", "memory_load", "temperature", "dfs_events", "bundled_link_rate"} {
			f := base
			f.Source, f.Field, f.State, f.Limit = "candidate_catalog", field, "not_tested", "source_or_semantics_not_verified"
			r.Add(f)
		}
		for _, i := range rawList(n["node_interfaces"]) {
			iuid := rawText(i["uid"])
			if iuid == "" || rawText(i["type"]) != "WLAN" {
				continue
			}
			ik := uid + "|" + iuid
			interfaceCount[ik]++
			imac := extendedMAC(rawText(i["mac_address"]))
			// Count even malformed records, so failed parsing cannot hide an ambiguous MAC.
			if imac != "" {
				macOwners[imac] = append(macOwners[imac], iface{node: uid, key: ik})
			}
			var shape peerMLDShape
			if r.peerAuditEnabled {
				shape = classifyPeerMLDShape(imac, i["mld_mac_address"], i["link_id"])
				if r.mldResearchEnabled && shape.affiliationMAC != "" && shape.linkNumber != "" {
					mldLinkCounts[[3]string{uid, shape.affiliationMAC, shape.linkNumber}]++
				}
			}
			var parsed meshInterface
			encoded, err := json.Marshal(i)
			if err != nil || json.Unmarshal(encoded, &parsed) != nil {
				continue
			}
			iid := Pseudonym(key, "interface", ik)
			ctx := radioContext(key, uid, iid, parsed)
			channelNumber := ""
			if ctx.ChannelContext == "valid" {
				channelNumber, _ = integer(i["current_channel"], 1, 233)
			}
			upstream := "unknown"
			if parsed.Upstream != nil {
				upstream = "reported_false"
				if *parsed.Upstream {
					upstream = "reported_true"
				}
			}
			observed := iface{id: iid, mac: imac, band: ctx.Band, node: uid, key: ik, mode: ctx.Mode, channel: channelNumber, upstream: upstream}
			observed.mld = shape
			interfaces[ik] = observed
			f := ExtendedField{DeviceID: id, Scope: "interface", ScopeID: iid, Band: ctx.Band, Source: "mesh_json", ObservedAt: at, DurationMS: duration.Milliseconds()}
			channel := rawMap(i["current_channel_info"])
			var width, ch, freq json.RawMessage
			if ctx.ChannelContext == "valid" {
				width, ch, freq = channel["channel_width"], i["current_channel"], channel["primary_freq"]
			}
			if len(ctx.RadioIDs) > 0 {
				radio := f
				radio.Field, radio.State, radio.Value, radio.Limit = "radio_ids", "reported", strings.Join(ctx.RadioIDs, "; "), "pseudonymized_radio_association"
				r.Add(radio)
			}
			r.addRaw(f, "radio_channel_width", "", "", "not_peer_width", width, enumDecoder("20 MHz|40 MHz|80 MHz|160 MHz|80+80 MHz|320 MHz"))
			r.addRaw(f, "current_channel", "channel", "", "interface_context", ch, intDecoder(1, 233))
			r.addRaw(f, "primary_freq", "kHz", "", "interface_context", freq, intDecoder(2400000, 7200000))
			r.addRaw(f, "channel_utilization", "%", "", "not_client_load", i["channel_utilization"], intDecoder(0, 100))
			r.addRaw(f, "anpi", "dBm", "local", "noise_and_interference", i["anpi"], intDecoder(-150, 0))
			r.addRaw(f, "phymodes", "", "", "interface_modes_not_negotiated_peer_mode", i["phymodes"], modes)
			r.addRaw(f, "opmode", "", "", "interface_mode", i["opmode"], enumDecoder("AP|AP_GUEST|ATACLIENT|WDS_REPEATER|REPEATER|HS_2.0|AP_OWE|AP_GUEST_OWE|HS_2.0_OWE|STATION|AP_UNSPECIFIED|AP_UNSPECIFIED_MLD|AP_MLD|AP_GUEST_MLD|AP_HOTSPOT_MLD|STATION_MLD|REPEATER_MLD"))
			r.addRaw(f, "security", "", "", "interface_security", i["security"], enumDecoder("NONE|WEP_OPEN|WEP_SHARED|WPAPSK|WPA2PSK|WPA_WPA2_MIXED|WPAENT|WPA2ENT|WPA3PSK|WPA2_WPA3_MIXED|OWE"))
			r.addRaw(f, "supported_streams_tx", "streams", "tx", "supported_not_active", i["supported_streams_tx"], streams)
			r.addRaw(f, "supported_streams_rx", "streams", "rx", "supported_not_active", i["supported_streams_rx"], streams)
			r.captureStreamProfile(f, "tx", i["supported_streams_tx"])
			r.captureStreamProfile(f, "rx", i["supported_streams_rx"])
			r.captureInterfaceProperties(f, i, channel, ctx.ChannelContext == "valid")
			r.captureCandidateShapes(f, "interface", i)
		}
	}
	if r.peerAuditEnabled {
		if len(interfaces) > peerAuditMaxCount {
			r.peerAuditInventoryLimited = true
		} else {
			for k, i := range interfaces {
				if interfaceCount[k] == 1 {
					r.peerAuditInterfaces = append(r.peerAuditInterfaces, peerAuditInterface{deviceID: nodes[i.node], mac: i.mac, channel: i.channel, mode: i.mode, interfaceID: i.id, upstream: i.upstream})
				}
			}
		}
	}
	type edge struct{ a, b, ia, ib, state, medium string }
	edges := map[string]edge{}
	conflicts := map[string]bool{}
	linked := map[string]bool{}
	for _, n := range root.Nodes {
		uid := rawText(n["uid"])
		if nodes[uid] == "" {
			continue
		}
		for _, i := range rawList(n["node_interfaces"]) {
			for _, l := range rawList(i["node_links"]) {
				luid := rawText(l["uid"])
				e := edge{rawText(l["node_1_uid"]), rawText(l["node_2_uid"]), rawText(l["node_interface_1_uid"]), rawText(l["node_interface_2_uid"]), rawText(l["state"]), rawText(l["type"])}
				if luid == "" || nodes[e.a] == "" || nodes[e.b] == "" || e.a == e.b || !oneOf(e.medium, "WLAN|LAN|PLC") || !oneOf(e.state, "CONNECTED|DISCONNECTED") || (uid != e.a && uid != e.b) {
					continue
				}
				linked[e.a+"|"+e.ia], linked[e.b+"|"+e.ib] = true, true
				if old, ok := edges[luid]; ok && old != e {
					conflicts[luid] = true
					continue
				}
				edges[luid] = e
				f := ExtendedField{DeviceID: nodes[e.a], PeerID: nodes[e.b], Scope: "link", ScopeID: Pseudonym(key, "link", luid), Band: interfaces[e.a+"|"+e.ia].band, Source: "mesh_json", ObservedAt: at, DurationMS: duration.Milliseconds()}
				r.addRaw(f, "state", "", "", "manufacturer_link_state", l["state"], enumDecoder("CONNECTED|DISCONNECTED"))
				r.addRaw(f, "last_connected", "unix_s", "", "manufacturer_timestamp", l["last_connected"], intDecoder(1, 4102444800))
				for _, field := range []string{"max_data_rate_tx", "max_data_rate_rx", "cur_data_rate_tx", "cur_data_rate_rx"} {
					dir := "node1_to_node2"
					if strings.HasSuffix(field, "_rx") {
						dir = "node2_to_node1"
					}
					r.addRaw(f, field, "kbit/s", dir, "not_goodput", l[field], intDecoder(0, 1000000000))
				}
				if e.medium == "WLAN" {
					r.captureCandidateShapes(f, "link", l)
					for _, field := range []string{"cur_availability_rx", "cur_availability_tx"} {
						r.addRaw(f, field, "%", "", "manufacturer_label_direction_unverified_not_packet_loss", l[field], intDecoder(0, 100))
					}
					for _, field := range []string{"rx_rcpi", "tx_rcpi", "rx_rsni", "tx_rsni"} {
						endpoint, unit, min, max := "node1_receiver", "dBm", int64(-150), int64(0)
						if strings.HasPrefix(field, "tx") {
							endpoint = "node2_receiver"
						}
						if strings.HasSuffix(field, "rsni") {
							unit, min, max = "dB", 0, 254
						}
						r.addRaw(f, field, unit, endpoint, "255_unknown", l[field], intDecoder(min, max))
					}
				}
			}
		}
	}
	// A local BSSID may also be exposed as an MLD aggregate on the same node.
	// Never use a shared remote MAC, a second concrete interface, an aggregate
	// linked as an endpoint, a duplicate UID or a MAC owned by another node.
	localMACUnique := func(a iface) bool {
		for _, owner := range macOwners[a.mac] {
			if owner.key == a.key {
				continue
			}
			other := interfaces[owner.key]
			if owner.node != a.node || interfaceCount[owner.key] != 1 || linked[owner.key] ||
				other.id == "" || other.band != "unknown" ||
				!oneOf(other.mode, "AP_MLD|AP_UNSPECIFIED_MLD|AP_GUEST_MLD|AP_HOTSPOT_MLD|STATION_MLD|REPEATER_MLD") {
				return false
			}
		}
		return len(macOwners[a.mac]) > 0
	}
	mldEndpoint := func(i iface) MLDTopologyEndpoint {
		x := MLDTopologyEndpoint{
			InterfaceID: i.id, Mode: i.mode, Upstream: i.upstream, Channel: i.channel,
			MACOccurrences: len(macOwners[i.mac]), AggregateCount: len(macOwners[i.mac]) - 1,
			Affiliation: i.mld.affiliation, LinkIDState: i.mld.link,
			LinkOccurrences: mldLinkCounts[[3]string{i.node, i.mld.affiliationMAC, i.mld.linkNumber}],
		}
		if x.AggregateCount < 0 {
			x.AggregateCount = 0
		}
		for _, owner := range macOwners[i.mac] {
			if owner.key == i.key {
				continue
			}
			switch interfaces[owner.key].mode {
			case "AP_MLD", "AP_UNSPECIFIED_MLD", "AP_GUEST_MLD", "AP_HOTSPOT_MLD":
				x.APAggregates++
			case "STATION_MLD", "REPEATER_MLD":
				x.StationAggregates++
			default:
				x.OtherAggregates++
			}
		}
		return x
	}
	for k, e := range edges {
		lid := Pseudonym(key, "link", k)
		if conflicts[k] {
			for i := range r.Fields {
				if r.Fields[i].ScopeID == lid {
					r.Fields[i].State, r.Fields[i].Value, r.Fields[i].Limit = "conflicting", "", "link_identity_conflict"
				}
			}
			continue
		}
		if e.state != "CONNECTED" || e.medium != "WLAN" {
			continue
		}
		a, b := interfaces[e.a+"|"+e.ia], interfaces[e.b+"|"+e.ib]
		for direction, pair := range [][2]iface{{a, b}, {b, a}} {
			local, remote := pair[0], pair[1]
			deviceID, peerID := nodes[e.a], nodes[e.b]
			if direction == 1 {
				deviceID, peerID = peerID, deviceID
			}
			p := ExtendedPeer{DeviceID: deviceID, PeerID: peerID, LinkID: lid, InterfaceID: local.id, Band: local.band, BSSID: local.mac, MAC: remote.mac, Channel: local.channel}
			reason := ""
			mldAlias := false
			switch {
			case local.id == "":
				reason = "local_endpoint_interface_missing"
			case remote.id == "":
				reason = "peer_endpoint_interface_missing"
			case interfaceCount[local.key] != 1 || interfaceCount[remote.key] != 1:
				reason = "duplicate_endpoint_uid"
			case local.mac == "":
				reason = "local_mac_missing_or_invalid"
			case remote.mac == "":
				reason = "peer_mac_missing_or_invalid"
			case local.mac == remote.mac:
				reason = "endpoint_mac_collision"
			case local.band == "" || local.band == "unknown" || local.channel == "":
				reason = "local_channel_context_unknown"
			case remote.band == "" || remote.band == "unknown" || remote.channel == "":
				reason = "peer_channel_context_unknown"
			case local.band != remote.band || local.channel != remote.channel:
				reason = "endpoint_channel_context_disagrees"
			case !localMACUnique(local):
				reason = "local_mac_ambiguous"
			case len(macOwners[remote.mac]) != 1:
				reason = "peer_mac_ambiguous"
				// Classify a same-node, unlinked MLD aggregate as a candidate
				// explanation only. The remote MAC gate remains strict; no read
				// or inferred width is permitted on this evidence alone.
				if localMACUnique(remote) {
					mldAlias = true
					r.Add(ExtendedField{DeviceID: p.DeviceID, PeerID: p.PeerID, Scope: "peer", ScopeID: p.LinkID, Band: p.Band, Source: "mesh_json", Field: "peer_identity_diagnostic", State: "not_tested", Limit: "remote_mld_alias_candidate", ObservedAt: at})
				}
			}
			r.recordPeerAuditSide(p, reason, mldAlias)
			if mldAlias {
				r.recordPeerMLDAliasContext(p, remote.mld, len(macOwners[remote.mac])-1)
				if r.peerAuditEnabled {
					if len(r.peerListAliasCandidates) < extendedLimit {
						r.peerListAliasCandidates = append(r.peerListAliasCandidates, p)
						if r.mldResearchEnabled && !r.mldResearchLimited {
							if r.mldResearch == nil {
								r.mldResearch = map[string]MLDTopologyContext{}
							}
							k := peerKey(p)
							if _, exists := r.mldResearch[k]; exists {
								r.mldResearchLimited = true
							}
							r.mldResearch[k] = MLDTopologyContext{
								State: "snapshot_only", Local: mldEndpoint(local), Peer: mldEndpoint(remote),
								localLink: local.mld.linkNumber, peerLink: remote.mld.linkNumber, scopePeer: p,
							}
						}
					} else {
						r.peerListAliasLimited = true
					}
				}
			}
			if reason != "" {
				r.PeerResult(p, "not_tested", reason, "", at, 0)
				continue
			}
			r.peers = append(r.peers, p)
		}
	}
	sort.Slice(r.peers, func(i, j int) bool {
		a, b := r.peers[i], r.peers[j]
		return a.DeviceID+a.LinkID+a.PeerID < b.DeviceID+b.LinkID+b.PeerID
	})
}

func (r *ExtendedReport) PeerTargets(address, model, bssid, channel string) []ExtendedPeer {
	id, mac := r.BoundDevice(address, model), extendedMAC(bssid)
	if id == "" || mac == "" {
		return nil
	}
	var out []ExtendedPeer
	for _, p := range r.peers {
		if p.DeviceID != id || p.BSSID != mac {
			continue
		}
		if channel != p.Channel {
			r.peerReasons[peerKey(p)] = "service_channel_missing_or_mismatch"
			continue
		}
		out = append(out, p)
	}
	return out
}

func peerKey(p ExtendedPeer) string {
	return p.DeviceID + "|" + p.LinkID + "|" + p.InterfaceID
}

func (r *ExtendedReport) BeginPeer(p ExtendedPeer) bool {
	k := peerKey(p)
	if r.queried[k] {
		return false
	}
	if r.PeerQueries >= 64 {
		r.peerReasons[k] = "peer_query_budget_exhausted"
		return false
	}
	r.queried[k] = true
	r.PeerQueries++
	return true
}

func (r *ExtendedReport) PeerResult(p ExtendedPeer, state, reason, width string, at time.Time, d time.Duration) {
	f := ExtendedField{DeviceID: p.DeviceID, PeerID: p.PeerID, Scope: "peer", ScopeID: p.LinkID, Band: p.Band, Source: "tr064/GetSpecificAssociatedDeviceInfo", Field: "peer_channel_width", State: state, Unit: "MHz", Limit: reason, ObservedAt: at, DurationMS: d.Milliseconds()}
	if state == "verified_read" {
		if oneOf(width, "20|40|80|160|320") {
			f.Value = width
		} else {
			f.State, f.Limit = "unknown", "zero_missing_or_invalid"
		}
	}
	r.Add(f)
	if state != "verified_read" {
		for _, name := range []string{"peer_speed_raw", "peer_signal_strength_raw"} {
			extra := f
			extra.Field, extra.Unit, extra.Value, extra.State, extra.Limit = name, "", "", state, reason
			r.Add(extra)
		}
	}
}

func (r *ExtendedReport) Finalize() {
	for _, p := range r.peers {
		k := peerKey(p)
		if !r.queried[k] {
			reason := r.peerReasons[k]
			if reason == "" {
				reason = "no_verified_eligible_service_match"
			}
			r.PeerResult(p, "not_tested", reason, "", r.ObservedAt, 0)
		}
	}
	sort.SliceStable(r.Fields, func(i, j int) bool {
		a, b := r.Fields[i], r.Fields[j]
		return fmt.Sprint(a.DeviceID, a.Scope, a.ScopeID, a.Source, a.Field, a.Direction) < fmt.Sprint(b.DeviceID, b.Scope, b.ScopeID, b.Source, b.Field, b.Direction)
	})
}

// HasCollectorPeer uses only the already verified per-snapshot candidate
// gates. The caller additionally requires MAC-based identity of both devices.
func (r *ExtendedReport) HasCollectorPeer(id string, stable map[string]bool) bool {
	for _, p := range r.peers {
		if p.DeviceID == id && stable[p.DeviceID] && stable[p.PeerID] {
			return true
		}
	}
	return false
}

// SkipCollectorPeer annotates an unqueried candidate without inventing a read.
func (r *ExtendedReport) SkipCollectorPeer(p ExtendedPeer, reason string) {
	r.peerReasons[peerKey(p)] = reason
}

// CompletedServiceScanNoMatch is transient diagnostic evidence, not a new
// persisted reason or permission to query a different peer or service.
const CompletedServiceScanNoMatch = "completed_service_scan_no_match"

// MarkCollectorServiceScanComplete preserves a negative result only for
// stable, unmatched candidates on this fully examined device.
func (r *ExtendedReport) MarkCollectorServiceScanComplete(id string, stable map[string]bool, matched []ExtendedPeer) {
	if !stable[id] {
		return
	}
	seen := map[string]bool{}
	for _, p := range matched {
		seen[peerKey(p)] = true
	}
	for _, p := range r.peers {
		k := peerKey(p)
		if p.DeviceID == id && stable[p.PeerID] && !seen[k] && !r.queried[k] && r.peerReasons[k] == "" {
			r.peerReasons[k] = CompletedServiceScanNoMatch
		}
	}
}
