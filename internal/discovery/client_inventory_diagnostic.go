package discovery

import (
	"net/netip"
	"sort"
	"strings"
)

// Local evidence only. Never used as an identity, network target or action gate.
// The existing bounded acquisition is the sole source; no extra router calls.
type ClientInventoryDiagnostic struct {
	Nodes   []DiagnosticNode `json:"nodes"`
	Links   []DiagnosticLink `json:"links"`
	Limited bool             `json:"limited"`
}

type DiagnosticNode struct {
	UID            string                `json:"uid"`
	APID           string                `json:"ap_id,omitempty"`
	MAC            string                `json:"mac,omitempty"`
	MACOccurrences int                   `json:"mac_occurrences"`
	FriendlyName   string                `json:"friendly_name,omitempty"`
	DeviceName     string                `json:"device_name,omitempty"`
	Role           string                `json:"role"`
	Meshed         *bool                 `json:"meshed"`
	Addresses      []DiagnosticIP        `json:"addresses"`
	Interfaces     []DiagnosticInterface `json:"interfaces"`
}

type DiagnosticIP struct {
	Address         string `json:"address,omitempty"`
	State           string `json:"state"`
	PrivateOwners   int    `json:"private_owners"`
	ExcludedNetwork bool   `json:"excluded_network"`
}

type DiagnosticInterface struct {
	UID            string   `json:"uid"`
	MAC            string   `json:"mac,omitempty"`
	MACOccurrences int      `json:"mac_occurrences"`
	Type           string   `json:"type"`
	Mode           string   `json:"mode"`
	Channel        *float64 `json:"channel"`
}

type DiagnosticLink struct {
	UID        string `json:"uid"`
	Node1      string `json:"node_1_uid"`
	Node2      string `json:"node_2_uid"`
	Interface1 string `json:"interface_1_uid"`
	Interface2 string `json:"interface_2_uid"`
	Type       string `json:"type"`
	State      string `json:"state"`
	Reason     string `json:"qualification"`
}

func diagnosticUID(v string) string {
	if len(v) == 0 || len(v) > 160 {
		return ""
	}
	for _, c := range v {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_:.", c) {
			return ""
		}
	}
	return v
}

func diagnosticEnum(v, allowed string) string {
	if oneOf(v, allowed) {
		return v
	}
	return "unknown"
}

func inventoryDiagnostic(nodes map[string]meshNode, ifaces map[[2]string][]clientInterface, edges map[string]*clientEdge, nodeMACs, interfaceMACs, owners map[string]int, infraID func(string) string) *ClientInventoryDiagnostic {
	out := &ClientInventoryDiagnostic{Nodes: []DiagnosticNode{}, Links: []DiagnosticLink{}}
	keys := make([]string, 0, len(nodes))
	for uid := range nodes {
		keys = append(keys, uid)
	}
	sort.Strings(keys)
	count := 0
	for _, uid := range keys {
		n := nodes[uid]
		mac := aliasMAC(n.MAC)
		d := DiagnosticNode{UID: diagnosticUID(uid), APID: infraID(uid), MAC: mac, MACOccurrences: nodeMACs[mac], FriendlyName: reportedName(n.FriendlyName), DeviceName: reportedName(n.DeviceName), Role: diagnosticEnum(n.Role, "master|slave|client|unknown"), Meshed: n.Meshed, Addresses: []DiagnosticIP{}, Interfaces: []DiagnosticInterface{}}
		for _, a := range n.Addresses {
			if count >= 4096 {
				out.Limited = true
				break
			}
			count++
			ip := DiagnosticIP{State: "invalid_or_missing", PrivateOwners: owners[privateIP(a.Value)]}
			if v, err := netip.ParseAddr(a.Value); err == nil {
				ip.Address, ip.State = v.String(), "reported"
			} else if v, err := netip.ParsePrefix(a.Value); err == nil {
				ip.Address, ip.State = v.String(), "reported"
			}
			for _, attr := range a.Attributes {
				if oneOf(attr, "GUEST|UNKNOWN_NETWORK|MANAGEMENT") {
					ip.ExcludedNetwork = true
				}
			}
			d.Addresses = append(d.Addresses, ip)
		}
		occurrences := map[string]int{}
		for _, i := range n.Interfaces {
			if count >= 4096 {
				out.Limited = true
				break
			}
			count++
			// Duplicate interface UIDs are intentional diagnostic evidence.
			vs := ifaces[[2]string{uid, i.UID}]
			index := occurrences[i.UID]
			occurrences[i.UID]++
			if index < len(vs) {
				v := vs[index]
				d.Interfaces = append(d.Interfaces, DiagnosticInterface{UID: diagnosticUID(i.UID), MAC: v.mac, MACOccurrences: interfaceMACs[v.mac], Type: diagnosticEnum(i.Type, "LAN|WLAN|PLC"), Mode: diagnosticEnum(i.Mode, "AP|AP_GUEST|ATACLIENT|WDS_REPEATER|REPEATER|HS_2.0|AP_OWE|AP_GUEST_OWE|HS_2.0_OWE|STATION|AP_UNSPECIFIED|AP_UNSPECIFIED_MLD|AP_MLD|AP_GUEST_MLD|AP_HOTSPOT_MLD|STATION_MLD|REPEATER_MLD"), Channel: i.Channel})
			}
		}
		out.Nodes = append(out.Nodes, d)
	}
	keys = keys[:0]
	for uid := range edges {
		keys = append(keys, uid)
	}
	sort.Strings(keys)
	for _, uid := range keys {
		if len(out.Links) >= 4096 {
			out.Limited = true
			break
		}
		e := edges[uid]
		l := e.link
		reason := "candidate"
		switch {
		case e.bad:
			reason = "conflicting_link_records"
		case l.State != "CONNECTED":
			reason = "not_connected"
		case !oneOf(l.Type, "LAN|WLAN|PLC"):
			reason = "medium_unqualified"
		case l.Node1 == l.Node2:
			reason = "same_node"
		case infraID(l.Node1) == "" && infraID(l.Node2) == "":
			reason = "infrastructure_identity_unqualified"
		}
		out.Links = append(out.Links, describeDiagnosticLink(l, reason))
	}
	return out
}

func diagnosticCheck(name string, ok bool, reason string) ClientCheck {
	if ok {
		return ClientCheck{Check: name, State: "pass"}
	}
	return ClientCheck{Check: name, State: "blocked", Reason: reason}
}

func describeDiagnosticLink(l meshLink, reason string) DiagnosticLink {
	return DiagnosticLink{UID: diagnosticUID(l.UID), Node1: diagnosticUID(l.Node1), Node2: diagnosticUID(l.Node2), Interface1: diagnosticUID(l.Interface1), Interface2: diagnosticUID(l.Interface2), Type: diagnosticEnum(l.Type, "LAN|WLAN|PLC"), State: diagnosticEnum(l.State, "CONNECTED|DISCONNECTED"), Reason: reason}
}
