package app

import (
	"context"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type associatedReader interface {
	ReadSpecificAssociated(context.Context, tr064.Service, string) (map[string]string, error)
}

// Only known safe fields from already allowed reads. No arbitrary SOAP values,
// credentials, SSIDs, URLs or identifiers are copied to the extended export.
func extendedDirect(ext *discovery.ExtendedReport, d model.Device, address string) {
	id := ext.BoundDevice(address, d.Model)
	if id == "" {
		id = d.ID
	}
	ext.AddDevice(id, d.Model, d.Firmware)
	for _, c := range d.Capabilities {
		switch c.Field {
		case "uptime", "channel", "total_associations", "total_packets_sent", "total_packets_received", "total_bytes_sent", "total_bytes_received", "device_log_lines":
		default:
			continue
		}
		if c.Source != "tr064_soap" {
			continue
		}
		f := discovery.ExtendedField{DeviceID: id, Scope: "service", ScopeID: c.Instance, Source: "tr064/" + c.Service + "/" + c.Action, Field: c.Field, State: string(c.Status), Unit: c.Unit, Direction: c.Direction, ObservedAt: c.ObservedAt, Limit: c.Limits}
		if c.Status == model.VerifiedRead && c.Value != nil {
			if *c.Value > 1<<53 {
				f.State, f.Limit = "unknown", "legacy_numeric_precision_limit"
			} else {
				f.Value = strconv.FormatFloat(*c.Value, 'f', -1, 64)
			}
		}
		ext.Add(f)
	}
}

func extendedPeers(ctx context.Context, ext *discovery.ExtendedReport, c Transport, s tr064.Service, model, bssid, channel string) error {
	if ext == nil || !tr064.SpecificAssociatedAllowed(s) || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		return nil
	}
	reader, ok := c.(associatedReader)
	if !ok {
		return nil
	}
	for _, p := range ext.PeerTargets(c.Address().String(), model, bssid, channel) {
		if ctx.Err() != nil {
			return nil
		}
		if !ext.BeginPeer(p) {
			continue
		}
		start := time.Now()
		v, err := reader.ReadSpecificAssociated(ctx, s, p.MAC)
		at := time.Now()
		if err != nil {
			state := "error"
			if tr064.AccessError(err) {
				state = "inaccessible"
			}
			ext.PeerResult(p, state, tr064.Code(err), "", at.UTC(), at.Sub(start))
			if tr064.AuthTerminal(err) || tr064.Code(err) == "http_service_unavailable" {
				return err
			}
			continue
		}
		if v["NewAssociatedDeviceAuthState"] != "1" && v["NewAssociatedDeviceAuthState"] != "true" {
			ext.PeerResult(p, "unknown", "association_not_authenticated", "", at.UTC(), at.Sub(start))
			continue
		}
		ext.PeerResult(p, "verified_read", "associated_peer_not_radio", v["NewX_AVM-DE_ChannelWidth"], at.UTC(), at.Sub(start))
	}
	return nil
}
