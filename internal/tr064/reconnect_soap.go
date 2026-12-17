package tr064

import (
	"context"
	"strconv"
)

// ReconnectFirmware is read independently on the current authenticated
// target. Only the exact research-qualified versions are admitted by the app.
func (c *Client) ReconnectFirmware(ctx context.Context, d DeviceDescription, model, firmware string) bool {
	var service Service
	count := 0
	for _, s := range d.AllServices() {
		if s.Type == "urn:dslforum-org:service:DeviceInfo:1" {
			service = s
			count++
		}
	}
	if count != 1 || d.UDN == "" {
		return false
	}
	actions, _, err := c.DescribeService(ctx, service)
	if err != nil {
		return false
	}
	service.Actions = actions
	v, _, err := c.Read(ctx, service, "GetInfo")
	return err == nil && v["NewModelName"] == model && v["NewSoftwareVersion"] == firmware
}

// The separate recovery-only association contract covers every advertised
// WLAN service of a research-qualified device, including service type 4.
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
