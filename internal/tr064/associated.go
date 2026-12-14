package tr064

import (
	"context"
	"net"
	"strings"
)

// SpecificAssociatedAllowed is deliberately separate from ReadAllowed: only
// the fixed documented single-MAC input is permitted, never arbitrary XML.
func SpecificAssociatedAllowed(s Service) bool {
	if !strings.HasPrefix(s.Type, "urn:dslforum-org:service:WLANConfiguration:") || !controlAllowed(s.Type, s.ControlURL) {
		return false
	}
	count := 0
	for _, a := range s.Actions {
		if a.Name != "GetSpecificAssociatedDeviceInfo" {
			continue
		}
		count++
		inputs := 0
		for _, arg := range a.Arguments {
			if arg.Direction == "in" && arg.Name == "NewAssociatedDeviceMACAddress" {
				inputs++
			} else if arg.Direction != "out" {
				return false
			}
		}
		if inputs != 1 {
			return false
		}
	}
	return count == 1
}

func (c *Client) ReadSpecificAssociated(ctx context.Context, s Service, peerMAC string) (map[string]string, error) {
	c.lastAuth = nil
	const action = "GetSpecificAssociatedDeviceInfo"
	if !SpecificAssociatedAllowed(s) || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		return nil, ErrDenied
	}
	mac, err := net.ParseMAC(peerMAC)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return nil, ErrDenied
	}
	u, err := c.resolve(s.ControlURL)
	if err != nil || u.RawQuery != "" || !controlAllowed(s.Type, u.Path) {
		return nil, ErrDenied
	}
	payload := []byte(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + s.Type + `"><NewAssociatedDeviceMACAddress>` + mac.String() + `</NewAssociatedDeviceMACAddress></u:` + action + `></s:Body></s:Envelope>`)
	data, err := c.request(ctx, "POST", s.ControlURL, "\""+s.Type+"#"+action+"\"", payload, true)
	if err != nil {
		return nil, err
	}
	if err = c.classifySOAPFault(data); err != nil {
		return nil, err
	}
	return parseResponse(data, s.Type, action)
}
