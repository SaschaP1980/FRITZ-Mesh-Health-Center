package tr064

import "context"

// ReconnectDHCPRole requires explicit server and relay evidence on the
// already authenticated target. Missing service or fields never qualify.
func (c *Client) ReconnectDHCPRole(ctx context.Context, d DeviceDescription, wantServer bool) error {
	const serviceType = "urn:dslforum-org:service:LANHostConfigManagement:1"
	if c == nil || c.base == nil || c.base.Scheme != "https" || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") || d.UDN == "" {
		return ErrDenied
	}
	var service Service
	count := 0
	for _, s := range d.AllServices() {
		if s.Type == serviceType {
			service = s
			count++
		}
	}
	if count != 1 || !controlAllowed(serviceType, service.ControlURL) {
		return ErrDenied
	}
	actions, _, err := c.DescribeService(ctx, service)
	if err != nil {
		return err
	}
	count = 0
	for _, a := range actions {
		if a.Name != "GetInfo" {
			continue
		}
		count++
		fields := map[string]bool{}
		for _, arg := range a.Arguments {
			if arg.Direction != "out" || fields[arg.Name] {
				return ErrDenied
			}
			fields[arg.Name] = true
		}
		if !fields["NewDHCPServerEnable"] || !fields["NewDHCPRelay"] {
			return ErrDenied
		}
	}
	if count != 1 {
		return ErrDenied
	}
	service.Actions = actions
	v, _, err := c.Read(ctx, service, "GetInfo")
	if err != nil {
		return err
	}
	want := "0"
	if wantServer {
		want = "1"
	}
	if !reconnectFlag(v["NewDHCPServerEnable"], want) || !reconnectFlag(v["NewDHCPRelay"], "0") {
		return ErrResponse
	}
	return nil
}

// DHCPRoleCandidate identifies only the observed asymmetric evidence pattern.
// It grants no dispatch permission and does not change MatchesDHCP.
func (p *ReconnectProof) DHCPRoleCandidate(q *ReconnectProof) bool {
	if p == nil || q == nil || !p.remote || q.remote || p.mac == "" || reconnectMAC(p.mac) != p.mac || p.mac != q.mac || !p.ip.IsValid() || p.ip != q.ip {
		return false
	}
	_, present := q.host["static_dhcp"]
	return !present && reconnectFlag(p.host["static_dhcp"], "1") &&
		reconnectFlag(reconnectPath(p.device, "ipv4.dhcp.alwaysSameIp"), "1") &&
		reconnectFlag(reconnectPath(q.device, "ipv4.dhcp.alwaysSameIp"), "0")
}
