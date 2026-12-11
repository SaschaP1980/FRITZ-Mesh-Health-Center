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
	Devices       []model.Device
	Candidates    []Candidate
}

type meshNode struct {
	UID          string `json:"uid"`
	Model        string `json:"device_model"`
	Firmware     string `json:"device_firmware_version"`
	Manufacturer string `json:"device_manufacturer"`
	MAC          string `json:"device_mac_address"`
	Role         string `json:"mesh_role"`
	Meshed       *bool  `json:"is_meshed"`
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
	ChannelInfo struct {
		Frequency *float64 `json:"primary_freq"`
		Width     string   `json:"channel_width"`
	} `json:"current_channel_info"`
	Links []meshLink `json:"node_links"`
}

type meshLink struct {
	UID    string   `json:"uid"`
	Type   string   `json:"type"`
	State  string   `json:"state"`
	Node1  string   `json:"node_1_uid"`
	Node2  string   `json:"node_2_uid"`
	RateRX *float64 `json:"cur_data_rate_rx"`
	RateTX *float64 `json:"cur_data_rate_tx"`
	RXRCPI *float64 `json:"rx_rcpi"`
	TXRCPI *float64 `json:"tx_rcpi"`
	RXRSNI *float64 `json:"rx_rsni"`
	TXRSNI *float64 `json:"tx_rsni"`
}

var versionPattern = regexp.MustCompile("^[0-9]{1,3}([.][0-9]{1,3}){1,3}(-[0-9]{1,8})?$")
var productPattern = regexp.MustCompile(`^FRITZ!?(Box|Repeater|Powerline)( [0-9]{3,4})( (AX|Pro|Cable|Fiber|LTE|5G|International))?$`)

func Product(s string) string {
	s = strings.TrimSpace(s)
	if productPattern.MatchString(s) {
		return s
	}
	return "unknown"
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
	local, err := json.Marshal(raw)
	if err != nil {
		return Mesh{}, errors.New("mesh_projection_failed")
	}
	out := Mesh{Schema: raw.Schema, LocalEvidence: local}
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
	for uid := range ids {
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
		add := func(instance, field, unit, dir string, val *float64, sentinel bool) {
			c := model.Capability{Service: "MeshTopology", Action: "snapshot", Field: field, Source: "manufacturer_mesh_schema", Instance: instance, ObservedAt: now, Unit: unit, Direction: dir, Status: model.Unknown}
			if val != nil && (!sentinel || *val != 255) {
				c.Status = model.VerifiedRead
				c.Value = val
			}
			d.Capabilities = append(d.Capabilities, c)
		}
		for j, i := range n.Interfaces {
			if i.Type != "WLAN" {
				continue
			}
			instance := Pseudonym(key, "interface", uid+"|"+i.UID)
			if i.UID == "" {
				instance = Pseudonym(key, "interface_index", uid+"|"+string(rune(j)))
			}
			add(instance, "current_channel", "channel", "local", i.Channel, false)
			add(instance, "channel_utilization", "percent", "local", i.Utilization, true)
			add(instance, "primary_freq", "kHz", "local", i.ChannelInfo.Frequency, false)
			if strings.Contains("|20 MHz|40 MHz|80 MHz|160 MHz|80+80 MHz|320 MHz|", "|"+i.ChannelInfo.Width+"|") {
				v := i.ChannelInfo.Width
				d.Capabilities = append(d.Capabilities, model.Capability{Service: "MeshTopology", Action: "snapshot", Field: "channel_width", Source: "manufacturer_mesh_schema", Instance: instance, ObservedAt: now, Status: model.VerifiedRead, Text: &v})
			}
		}
		for _, l := range seenLinks {
			if l.Node1 != uid && l.Node2 != uid {
				continue
			}
			inst := Pseudonym(key, "link", l.UID)
			rx, tx, rcpi, rsni := l.RateRX, l.RateTX, l.RXRCPI, l.RXRSNI
			if l.Node2 == uid {
				rx, tx, rcpi, rsni = l.RateTX, l.RateRX, l.TXRCPI, l.TXRSNI
			}
			add(inst, "current_link_rate_rx", "kbit/s", "rx", rx, false)
			add(inst, "current_link_rate_tx", "kbit/s", "tx", tx, false)
			if l.Type == "WLAN" {
				add(inst, "rcpi", "dBm", "rx", rcpi, true)
				add(inst, "rsni", "dB", "rx", rsni, true)
			}
		}
		out.Devices = append(out.Devices, d)
		var addresses []string
		for _, a := range n.Addresses {
			guest := false
			for _, att := range a.Attributes {
				if att == "GUEST" || att == "UNKNOWN_NETWORK" {
					guest = true
				}
			}
			if v := privateIP(a.Value); v != "" && !guest {
				addresses = append(addresses, v)
			}
		}
		sort.Strings(addresses)
		if len(addresses) == 1 {
			out.Candidates = append(out.Candidates, Candidate{ID: d.ID, Address: addresses[0], Model: d.Model})
		}
	}
	return out, nil
}
