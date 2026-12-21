package tr064

import (
	"context"
	"strconv"
	"strings"
)

// ReconnectDeviceInfo independently reads DeviceInfo on the current target.
// The returned model must agree with the live description; firmware is
// diagnostic evidence only and never a version gate.
func (c *Client) ReconnectDeviceInfo(ctx context.Context, d DeviceDescription) (model, firmware string, err error) {
	var service Service
	count := 0
	for _, s := range d.AllServices() {
		if s.Type == "urn:dslforum-org:service:DeviceInfo:1" {
			service = s
			count++
		}
	}
	if count != 1 || d.UDN == "" || reconnectModelIdentity(d.Model) == "" {
		return "", "", ErrResponse
	}
	actions, _, err := c.DescribeService(ctx, service)
	if err != nil {
		return "", "", err
	}
	service.Actions = actions
	v, _, err := c.Read(ctx, service, "GetInfo")
	if err != nil {
		return "", "", err
	}
	model, firmware = v["NewModelName"], v["NewSoftwareVersion"]
	if reconnectModelIdentity(model) != reconnectModelIdentity(d.Model) {
		return model, firmware, ErrResponse
	}
	return model, firmware, nil
}

// Normalize only the same presentation variants accepted in discovery.
// This compares two live identities, not an allowlist of products.
func reconnectModelIdentity(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimPrefix(s, "AVM ")
	return strings.TrimSuffix(s, " (UI)")
}

// The separate recovery-only association contract covers every advertised
// WLAN service of the current device, including service type 4.
// It does not change ReadAllowed, controlAllowed or the peer collector.
func reconnectWLANService(s Service) bool {
	switch s.Type {
	case "urn:dslforum-org:service:WLANConfiguration:1", "urn:dslforum-org:service:WLANConfiguration:2", "urn:dslforum-org:service:WLANConfiguration:3", "urn:dslforum-org:service:WLANConfiguration:4":
		return wlanControlPath.MatchString(s.ControlURL)
	}
	return false
}

func reconnectSOAPAllowed(s Service, action string) bool {
	if !reconnectWLANService(s) {
		return false
	}
	count := 0
	for _, a := range s.Actions {
		if a.Name != action {
			continue
		}
		count++
		inputs := 0
		for _, arg := range a.Arguments {
			if arg.Direction == "in" && action == "GetGenericAssociatedDeviceInfo" && arg.Name == "NewAssociatedDeviceIndex" {
				inputs++
			} else if arg.Direction != "out" {
				return false
			}
		}
		if action == "GetTotalAssociations" && inputs != 0 || action == "GetGenericAssociatedDeviceInfo" && inputs != 1 {
			return false
		}
	}
	return count == 1 && (action == "GetTotalAssociations" || action == "GetGenericAssociatedDeviceInfo")
}

func (c *Client) reconnectSOAP(ctx context.Context, s Service, action string, index int) (map[string]string, error) {
	if !reconnectSOAPAllowed(s, action) || index < 0 || index >= 100 || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		return nil, ErrDenied
	}
	u, err := c.resolve(s.ControlURL)
	if err != nil || u.RawQuery != "" || !wlanControlPath.MatchString(u.Path) {
		return nil, ErrDenied
	}
	arg := ""
	if action == "GetGenericAssociatedDeviceInfo" {
		arg = "<NewAssociatedDeviceIndex>" + strconv.Itoa(index) + "</NewAssociatedDeviceIndex>"
	}
	payload := []byte(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + s.Type + `">` + arg + `</u:` + action + `></s:Body></s:Envelope>`)
	data, err := c.request(ctx, "POST", s.ControlURL, "\""+s.Type+"#"+action+"\"", payload, true)
	if err != nil {
		return nil, err
	}
	if err = c.classifySOAPFault(data); err != nil {
		return nil, err
	}
	return parseResponse(data, s.Type, action)
}

// Exactly one authenticated matching MAC across a complete bounded read.
// Any unsupported service, count, malformed row or failed read blocks.
func (c *Client) ReconnectAssociationCoverage(ctx context.Context, d DeviceDescription, mac string) bool {
	if reconnectMAC(mac) != mac || mac == "" {
		return false
	}
	services := []Service{}
	seen := map[string]bool{}
	for _, s := range d.AllServices() {
		if len(s.Type) < len("urn:dslforum-org:service:WLANConfiguration:") || s.Type[:len("urn:dslforum-org:service:WLANConfiguration:")] != "urn:dslforum-org:service:WLANConfiguration:" {
			continue
		}
		if !reconnectWLANService(s) || seen[s.ControlURL] {
			return false
		}
		services = append(services, s)
		seen[s.ControlURL] = true
	}
	if len(services) < 1 || len(services) > 8 {
		return false
	}
	matches, total := 0, 0
	for _, s := range services {
		actions, _, err := c.DescribeService(ctx, s)
		if err != nil {
			return false
		}
		s.Actions = actions
		v, err := c.reconnectSOAP(ctx, s, "GetTotalAssociations", 0)
		if err != nil {
			return false
		}
		n, err := strconv.Atoi(v["NewTotalAssociations"])
		if err != nil || n < 0 || n > 100 || total+n > 128 {
			return false
		}
		total += n
		for i := 0; i < n; i++ {
			v, err := c.reconnectSOAP(ctx, s, "GetGenericAssociatedDeviceInfo", i)
			if err != nil {
				return false
			}
			m := reconnectMAC(v["NewAssociatedDeviceMACAddress"])
			if m == "" {
				return false
			}
			if m == mac {
				if !reconnectFlag(v["NewAssociatedDeviceAuthState"], "1") {
					return false
				}
				matches++
			}
		}
	}
	return matches == 1
}
