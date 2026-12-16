package tr064

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Dedicated Q5 transport: neither a general SOAP escape hatch nor a generic
// server-supplied URL fetch. See WLANConfiguration section 2.23.
const wlanListAction = "X_AVM-DE_GetWLANDeviceListPath"
const wlanListOutput = "NewX_AVM-DE_WLANDeviceListPath"

var wlanListSID = regexp.MustCompile("^[A-Za-z0-9]{1,128}$")

func WLANDeviceListAllowed(s Service) bool {
	if !controlAllowed(s.Type, s.ControlURL) || !strings.HasPrefix(s.Type, "urn:dslforum-org:service:WLANConfiguration:") {
		return false
	}
	count := 0
	for _, action := range s.Actions {
		if action.Name != wlanListAction {
			continue
		}
		count++
		if len(action.Arguments) != 1 || action.Arguments[0].Name != wlanListOutput || action.Arguments[0].Direction != "out" {
			return false
		}
	}
	return count == 1
}

func (c *Client) wlanListPath(p string) bool {
	if len(p) > 256 || !strings.HasPrefix(p, "/wlandevicelist.lua") {
		return false
	}
	u, err := c.resolve(p)
	if err != nil || u.Path != "/wlandevicelist.lua" || p != u.RequestURI() {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	if u.RawQuery == "" {
		return !u.ForceQuery
	}
	return len(q) == 1 && len(q["sid"]) == 1 && wlanListSID.MatchString(q["sid"][0]) && u.RawQuery == "sid="+q["sid"][0]
}

// ReadWLANDeviceList returns the actual number of logical attempts (0..2).
// The caller must reserve room for both before dispatch. The GET is only the
// exact approved path obtained in this call; it never retries authentication.
func (c *Client) ReadWLANDeviceList(ctx context.Context, s Service) ([]byte, int, error) {
	return c.ReadWLANDeviceListTimed(ctx, s, nil)
}

// WLANListTiming contains only durations and a fixed stage, never response
// content, URLs, credentials or session tokens. -1 means not attempted.
type WLANListTiming struct {
	Stage          string `json:"stage"`
	SOAPElapsedMS  int64  `json:"soap_elapsed_ms"`
	DownloadMS     int64  `json:"download_elapsed_ms"`
	ResponseBytes  int    `json:"response_bytes"`
}

func (c *Client) ReadWLANDeviceListTimed(ctx context.Context, s Service, timing *WLANListTiming) ([]byte, int, error) {
	if timing == nil {
		timing = &WLANListTiming{}
	}
	*timing = WLANListTiming{Stage: "preflight", SOAPElapsedMS: -1, DownloadMS: -1}
	if !WLANDeviceListAllowed(s) || c.base == nil || c.base.Scheme != "https" ||
		(c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		return nil, 0, ErrDenied
	}
	if c.authBlocked {
		return nil, 0, ErrAuthSuppressed
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	u, err := c.resolve(s.ControlURL)
	if err != nil || u.RawQuery != "" || !controlAllowed(s.Type, u.Path) {
		return nil, 0, ErrDenied
	}
	payload := []byte(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + wlanListAction + ` xmlns:u="` + s.Type + `"></u:` + wlanListAction + `></s:Body></s:Envelope>`)
	timing.Stage = "soap"
	start := time.Now()
	data, err := c.request(ctx, "POST", s.ControlURL, "\""+s.Type+"#"+wlanListAction+"\"", payload, true)
	timing.SOAPElapsedMS = time.Since(start).Milliseconds()
	if err != nil {
		return nil, 1, err
	}
	if err = c.classifySOAPFault(data); err != nil {
		return nil, 1, err
	}
	values, err := parseResponse(data, s.Type, wlanListAction)
	if err != nil {
		return nil, 1, err
	}
	p := values[wlanListOutput]
	if p == "" {
		return nil, 1, ErrResponse
	}
	if !c.wlanListPath(p) {
		return nil, 1, ErrTarget
	}
	if err = ctx.Err(); err != nil {
		return nil, 1, err
	}
	timing.Stage = "download"
	start = time.Now()
	data, err = c.request(ctx, "GET", p, "", nil, false)
	timing.DownloadMS = time.Since(start).Milliseconds()
	if err == nil {
		timing.Stage = "complete"
		timing.ResponseBytes = len(data)
	}
	return data, 2, err
}
