// Package discovery decodes manufacturer mesh topology into evidence and local candidates.
// Schema reference: https://fritz.support/resources/Mesh-Topology_Schema_v8.7.json
package discovery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

type Candidate struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	Model   string `json:"model"`
}

type Mesh struct {
	LocalEvidence json.RawMessage
	Schema        string
	Compatibility string
	Devices       []model.Device
	Candidates    []Candidate
	Identities    []DeviceIdentity
}

type meshNode struct {
	UID          string          `json:"uid"`
	Model        string          `json:"device_model"`
	Firmware     string          `json:"device_firmware_version"`
	Manufacturer string          `json:"device_manufacturer"`
	MAC          string          `json:"device_mac_address"`
	FriendlyName json.RawMessage `json:"device_friendly_name,omitempty"`
	DeviceName   json.RawMessage `json:"device_name,omitempty"`
	Role         string          `json:"mesh_role"`
	Meshed       *bool           `json:"is_meshed"`
	Addresses    []struct {
		Value      string   `json:"value"`
		Attributes []string `json:"attributes"`
	} `json:"ip_addresses"`
	Interfaces []meshInterface `json:"node_interfaces"`
}

type meshInterface struct {
	UID         string   `json:"uid"`
	Type        string   `json:"type"`
	Upstream    *bool    `json:"is_upstream"`
	Channel     *float64 `json:"current_channel"`
	Utilization *float64 `json:"channel_utilization"`
	Mode        string   `json:"opmode"`
	Radios      radioIDs `json:"radio_id"`
	ChannelInfo struct {
		Frequency *float64 `json:"primary_freq"`
		Width     string   `json:"channel_width"`
	} `json:"current_channel_info"`
	Links []meshLink `json:"node_links"`
}

type meshLink struct {
	UID        string   `json:"uid"`
	Type       string   `json:"type"`
	State      string   `json:"state"`
	Node1      string   `json:"node_1_uid"`
	Node2      string   `json:"node_2_uid"`
	RateRX     *float64 `json:"cur_data_rate_rx"`
	RateTX     *float64 `json:"cur_data_rate_tx"`
	RXRCPI     *float64 `json:"rx_rcpi"`
	TXRCPI     *float64 `json:"tx_rcpi"`
	RXRSNI     *float64 `json:"rx_rsni"`
	TXRSNI     *float64 `json:"tx_rsni"`
	Interface1 string   `json:"node_interface_1_uid"`
	Interface2 string   `json:"node_interface_2_uid"`
}

var versionPattern = regexp.MustCompile("^[0-9]{1,3}([.][0-9]{1,3}){1,3}(-[0-9]{1,8})?$")
var productPattern = regexp.MustCompile(`^FRITZ!?(Box|Repeater|Powerline)( [0-9]{3,4})( (AX|Pro|Cable|Fiber|LTE|5G|International))?$`)

func Product(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimPrefix(s, "AVM ")
	// Only explicit reviewed OEM suffixes; do not strip arbitrary user names.
	s = strings.TrimSuffix(s, " (UI)")
	if productPattern.MatchString(s) {
		return s
	}
	return "unknown"
}
func SchemaCompatibility(version string) string {
	switch version {
	case "8.7":
		return "documented_subset"
	case "9.5":
		return "observed_subset"
	case "9.6":
		// Provisional owner-approved compatibility; full qualification is tracked in #51.
		return "observed_subset"
	default:
		return "unverified_subset"
	}
}

func Firmware(s string) string {
	if versionPattern.MatchString(s) {
		return s
	}
	return "unknown"
}

// Pseudonym uses a locally retained random key, not an unhashed MAC/IP.
func Pseudonym(key []byte, kind, identity string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(kind + "\x00" + identity))
	return "dev-" + hex.EncodeToString(m.Sum(nil)[:12])
}

func privateIP(s string) string {
	if p, e := netip.ParsePrefix(s); e == nil {
		s = p.Addr().String()
	}
	a, e := netip.ParseAddr(s)
	if e != nil || !a.Is4() || !a.IsPrivate() || a.IsLoopback() {
		return ""
	}
	return a.String()
}

func ParseMesh(data, key []byte, now time.Time) (Mesh, error) {
	if len(data) > 4<<20 || len(key) < 32 {
		return Mesh{}, errors.New("mesh_input_invalid")
	}
	var raw struct {
		Schema string     `json:"schema_version"`
		Nodes  []meshNode `json:"nodes"`
	}
	if json.Unmarshal(data, &raw) != nil || len(raw.Nodes) == 0 || len(raw.Nodes) > 512 {
		return Mesh{}, errors.New("mesh_schema_invalid")
	}
	if !versionPattern.MatchString(raw.Schema) {
		raw.Schema = "unknown"
	}
	// Names are local presentation evidence only; keep the existing raw
	// diagnostic projection unchanged, including for non-Mesh clients.
	names := takeMeshNames(raw.Nodes)
	local, err := json.Marshal(raw)
	if err != nil {
		return Mesh{}, errors.New("mesh_projection_failed")
	}
	out := Mesh{Schema: raw.Schema, Compatibility: SchemaCompatibility(raw.Schema), LocalEvidence: local}
	nodes := map[string]meshNode{}
	ids := map[string]string{}
	identitySeen := map[string]bool{}
	for _, n := range raw.Nodes {
		if n.UID == "" {
			continue
		}
		if _, ok := nodes[n.UID]; ok {
			return Mesh{}, errors.New("duplicate_node_uid")
		}
		nodes[n.UID] = n
		if n.Role != "master" && n.Role != "slave" {
			continue
		}
		if n.Meshed != nil && !*n.Meshed && n.Role != "master" {
			continue
		}
		id := Pseudonym(key, "mesh_uid", n.UID)
		if mac, e := net.ParseMAC(n.MAC); e == nil {
			id = Pseudonym(key, "mac", strings.ToLower(mac.String()))
		}
		if identitySeen[id] {
			return Mesh{}, errors.New("duplicate_device_identity")
		}
		identitySeen[id] = true
		ids[n.UID] = id
	}
	if len(ids) == 0 || len(ids) > 32 {
		return Mesh{}, errors.New("mesh_roles_missing_or_limit")
	}
	// Only connected, explicitly known endpoints. Parent inference remains distinct from observation.
	neighbors := map[string]map[string]map[string]bool{}
	seenLinks := map[string]meshLink{}
	conflicts := map[string]map[string]bool{}
	nodeOrder := make([]string, 0, len(ids))
	for uid := range ids {
		nodeOrder = append(nodeOrder, uid)
	}
	sort.Strings(nodeOrder)
	for _, uid := range nodeOrder {
		n := nodes[uid]
		for _, i := range n.Interfaces {
			for _, l := range i.Links {
				if l.UID == "" || l.State != "CONNECTED" || ids[l.Node1] == "" || ids[l.Node2] == "" || l.Node1 == l.Node2 {
					continue
				}
				if l.Type != "LAN" && l.Type != "WLAN" && l.Type != "PLC" {
					continue
				}
				if prev, ok := seenLinks[l.UID]; ok {
					if prev.Node1 != l.Node1 || prev.Node2 != l.Node2 || prev.Type != l.Type {
						return Mesh{}, errors.New("conflicting_link_identity")
					}
					if conflicts[l.UID] == nil {
						conflicts[l.UID] = map[string]bool{}
					}
					seenLinks[l.UID] = mergeLink(prev, l, conflicts[l.UID])
					continue
				}
				seenLinks[l.UID] = l
				for _, edge := range [][2]string{{l.Node1, l.Node2}, {l.Node2, l.Node1}} {
					if neighbors[edge[0]] == nil {
						neighbors[edge[0]] = map[string]map[string]bool{}
					}
					if neighbors[edge[0]][edge[1]] == nil {
						neighbors[edge[0]][edge[1]] = map[string]bool{}
					}
					neighbors[edge[0]][edge[1]][l.Type] = true
				}
			}
		}
	}
	master := ""
	for uid := range ids {
		if nodes[uid].Role == "master" {
			if master != "" {
				return Mesh{}, errors.New("multiple_mesh_masters")
			}
			master = uid
		}
	}
	distance := map[string]int{}
	if master != "" {
		distance[master] = 0
		q := []string{master}
		for len(q) > 0 {
			u := q[0]
			q = q[1:]
			for v := range neighbors[u] {
				if _, ok := distance[v]; !ok {
					distance[v] = distance[u] + 1
					q = append(q, v)
				}
			}
		}
	}
	order := make([]string, 0, len(ids))
	for uid := range ids {
		order = append(order, uid)
	}
	sort.Slice(order, func(i, j int) bool { return ids[order[i]] < ids[order[j]] })
	linkOrder := make([]string, 0, len(seenLinks))
	for uid := range seenLinks {
		linkOrder = append(linkOrder, uid)
	}
	sort.Strings(linkOrder)
	for _, uid := range order {
		n := nodes[uid]
		d := model.Device{ID: ids[uid], Model: Product(n.Model), Firmware: Firmware(n.Firmware), Role: n.Role, Reachability: model.Unknown, Uplink: "unknown", ParentEvidence: "unknown"}
		if n.Role == "master" {
			d.ParentEvidence = "mesh_master"
		} else if dist, ok := distance[uid]; ok {
			var parent string
			num := 0
			for p := range neighbors[uid] {
				if pd, exists := distance[p]; exists && pd == dist-1 {
					num++
					parent = p
				}
			}
			if num == 1 {
				d.ParentID = ids[parent]
				d.ParentEvidence = "inferred_unique_shortest_path"
				if len(neighbors[uid][parent]) == 1 {
					for medium := range neighbors[uid][parent] {
						d.Uplink = medium
					}
				}
			} else if num > 1 {
				d.ParentEvidence = "ambiguous"
			}
		}
		add := func(instance, field, unit, dir string, val *float64, limit, peer, medium string, ctx *model.InterfaceContext) {
			c := model.Capability{Service: "MeshTopology", Action: "snapshot", Field: field, Source: "manufacturer_mesh_schema", Instance: instance, ObservedAt: now, Unit: unit, Direction: dir, Status: model.Unknown, Limits: limit, PeerID: peer, LinkMedium: medium, Interface: ctx}
			if val != nil {
				c.Status = model.VerifiedRead
				c.Value = val
			}
			d.Capabilities = append(d.Capabilities, c)
		}
		contexts := map[string]*model.InterfaceContext{}
		duplicates := map[string]bool{}
		for j, i := range n.Interfaces {
			if i.Type != "WLAN" {
				continue
			}
			instance := Pseudonym(key, "interface", uid+"|"+i.UID)
			if i.UID == "" {
				instance = Pseudonym(key, "interface_index", uid+"|"+string(rune(j)))
			}
			ctx := radioContext(key, uid, instance, i)
			if i.UID != "" {
				if _, exists := contexts[i.UID]; exists {
					duplicates[i.UID] = true
				}
				contexts[i.UID] = ctx
			}
			channel, freq, utilization := i.Channel, i.ChannelInfo.Frequency, bounded(i.Utilization, 0, 100)
			limit := ""
			if ctx.ChannelContext != "valid" {
				channel, freq, utilization = nil, nil, nil
				limit = "channel_context_unknown"
			}
			add(instance, "current_channel", "channel", "local", channel, limit, "", "", ctx)
			add(instance, "channel_utilization", "percent", "local", utilization, limit, "", "", ctx)
			add(instance, "primary_freq", "kHz", "local", freq, limit, "", "", ctx)
			width := i.ChannelInfo.Width
			c := model.Capability{Service: "MeshTopology", Action: "snapshot", Field: "channel_width", Source: "manufacturer_mesh_schema", Instance: instance, ObservedAt: now, Status: model.Unknown, Limits: limit, Interface: ctx}
			if ctx.ChannelContext == "valid" && validWidth(width) {
				c.Status = model.VerifiedRead
				c.Text = &width
			}
			d.Capabilities = append(d.Capabilities, c)
		}
		for _, linkUID := range linkOrder {
			l := seenLinks[linkUID]
			if l.Node1 != uid && l.Node2 != uid {
				continue
			}
			inst := Pseudonym(key, "link", l.UID)
			rx, tx, rcpi, rsni := l.RateRX, l.RateTX, l.RXRCPI, l.RXRSNI
			peer, iface := l.Node2, l.Interface1
			if l.Node2 == uid {
				rx, tx, rcpi, rsni = l.RateTX, l.RateRX, l.TXRCPI, l.TXRSNI
				peer, iface = l.Node1, l.Interface2
			}
			var ctx *model.InterfaceContext
			if iface != "" && !duplicates[iface] {
				ctx = contexts[iface]
			}
			limit := "not_goodput"
			if len(conflicts[linkUID]) > 0 {
				limit = "conflicting_link_evidence"
			}
			add(inst, "current_link_rate_rx", "kbit/s", "rx", bounded(rx, 0, 1e9), limit, ids[peer], l.Type, ctx)
			add(inst, "current_link_rate_tx", "kbit/s", "tx", bounded(tx, 0, 1e9), limit, ids[peer], l.Type, ctx)
			if l.Type == "WLAN" {
				add(inst, "rcpi", "dBm", "rx", withoutSentinel(rcpi), limit, ids[peer], l.Type, ctx)
				add(inst, "rsni", "dB", "rx", withoutSentinel(rsni), limit, ids[peer], l.Type, ctx)
			}
		}
		out.Devices = append(out.Devices, d)
		addressSet := map[string]bool{}
		managementSet := map[string]bool{}
		for _, a := range n.Addresses {
			guest, management := false, false
			for _, att := range a.Attributes {
				if att == "GUEST" || att == "UNKNOWN_NETWORK" {
					guest = true
				}
				if att == "MANAGEMENT" {
					management = true
				}
			}
			if v := privateIP(a.Value); v != "" && !guest {
				addressSet[v] = true
				if management {
					managementSet[v] = true
				}
			}
		}
		if len(managementSet) > 0 {
			addressSet = managementSet
		}
		addresses := make([]string, 0, len(addressSet))
		for address := range addressSet {
			addresses = append(addresses, address)
		}
		sort.Strings(addresses)
		if len(addresses) == 1 {
			out.Candidates = append(out.Candidates, Candidate{ID: d.ID, Address: addresses[0], Model: d.Model})
		}
	}
	out.Identities = meshIdentities(raw.Nodes, ids, key, names)
	return out, nil
}

// Optional radio association is not a physical-radio count. Unknown shapes
// in newer schemas are discarded rather than blocking the known topology.
type radioIDs []int64

func (r *radioIDs) UnmarshalJSON(data []byte) error {
	var ids []int64
	*r = nil
	if json.Unmarshal(data, &ids) == nil && len(ids) <= 32 {
		*r = ids
	}
	return nil
}

func validWidth(s string) bool {
	switch s {
	case "20 MHz", "40 MHz", "80 MHz", "160 MHz", "80+80 MHz", "320 MHz":
		return true
	default:
		return false
	}
}

func bounded(v *float64, min, max float64) *float64 {
	if v == nil || *v < min || *v > max {
		return nil
	}
	return v
}

func withoutSentinel(v *float64) *float64 {
	if v == nil || *v == 255 {
		return nil
	}
	return v
}

func radioContext(key []byte, uid, instance string, i meshInterface) *model.InterfaceContext {
	c := &model.InterfaceContext{ID: instance, Mode: "unknown", Band: "unknown", ChannelContext: "unknown"}
	switch i.Mode {
	case "AP", "AP_GUEST", "ATACLIENT", "WDS_REPEATER", "REPEATER", "HS_2.0", "AP_OWE", "AP_GUEST_OWE", "HS_2.0_OWE", "STATION", "AP_UNSPECIFIED", "AP_UNSPECIFIED_MLD", "AP_MLD", "AP_GUEST_MLD", "AP_HOTSPOT_MLD", "STATION_MLD", "REPEATER_MLD":
		c.Mode = i.Mode
	}
	seen := map[string]bool{}
	for _, radio := range i.Radios {
		if radio < 0 {
			continue
		}
		id := Pseudonym(key, "radio", uid+"|"+strconv.FormatInt(radio, 10))
		if !seen[id] {
			c.RadioIDs = append(c.RadioIDs, id)
			seen[id] = true
		}
	}
	sort.Strings(c.RadioIDs)
	if i.Channel == nil || *i.Channel < 1 || *i.Channel > 233 || i.ChannelInfo.Frequency == nil {
		return c
	}
	ch, freq := *i.Channel, *i.ChannelInfo.Frequency
	switch {
	case (ch >= 1 && ch <= 13 && freq == 2407000+5000*ch) || (ch == 14 && freq == 2484000):
		c.Band = "2.4 GHz"
	case freq >= 4900000 && freq < 5925000 && (freq == 5000000+5000*ch || freq == 4000000+5000*ch):
		c.Band = "5 GHz"
	case (freq >= 5955000 && freq <= 7115000 && freq == 5950000+5000*ch) || (ch == 2 && freq == 5935000):
		c.Band = "6 GHz"
	default:
		return c
	}
	c.ChannelContext = "valid"
	return c
}

// Merge duplicate link records without choosing conflicting observations.
func mergeLink(a, b meshLink, conflict map[string]bool) meshLink {
	merge := func(field string, x, y *float64) *float64 {
		if conflict[field] {
			return nil
		}
		if x == nil {
			return y
		}
		if y == nil || *x == *y {
			return x
		}
		conflict[field] = true
		return nil
	}
	mergeID := func(field, x, y string) string {
		if conflict[field] {
			return ""
		}
		if x == "" {
			return y
		}
		if y == "" || x == y {
			return x
		}
		conflict[field] = true
		return ""
	}
	a.RateRX = merge("rx", a.RateRX, b.RateRX)
	a.RateTX = merge("tx", a.RateTX, b.RateTX)
	a.RXRCPI = merge("rx_rcpi", a.RXRCPI, b.RXRCPI)
	a.TXRCPI = merge("tx_rcpi", a.TXRCPI, b.TXRCPI)
	a.RXRSNI = merge("rx_rsni", a.RXRSNI, b.RXRSNI)
	a.TXRSNI = merge("tx_rsni", a.TXRSNI, b.TXRSNI)
	a.Interface1 = mergeID("interface1", a.Interface1, b.Interface1)
	a.Interface2 = mergeID("interface2", a.Interface2, b.Interface2)
	return a
}
