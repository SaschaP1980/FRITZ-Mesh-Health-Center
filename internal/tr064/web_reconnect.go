package tr064

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// These private proofs are scoped to one authenticated Web session. They
// contain private identities in RAM only; never put them into a report.
type reconnectObject map[string]any

type ReconnectProof struct {
	session   *WebSession
	mac       string
	uid       string
	hostUID   string
	ip        netip.Addr
	remote    bool
	settings  [32]byte
	protected [32]byte
	host      reconnectObject
	hosts     []reconnectObject
	device    reconnectObject
}

// Timing is diagnostic only; first observations are not physical outage
// boundaries. Nil means the phase was never observed.
type ReconnectObservationTiming struct {
	DispatchMS          *int64 `json:"dispatch_ms,omitempty"`
	LossObservedMS      *int64 `json:"loss_observed_ms,omitempty"`
	ReturnObservedMS    *int64 `json:"return_observed_ms,omitempty"`
	ObservationWindowMS *int64 `json:"observation_window_ms,omitempty"`
	ProtectedSettingsMS *int64 `json:"protected_settings_ms,omitempty"`
}

func reconnectElapsed(start time.Time) *int64 { v := time.Since(start).Milliseconds(); return &v }

type ReconnectObservation struct {
	Timing            *ReconnectObservationTiming
	Attempted         bool
	HTTPStatus        int
	Loss              bool
	Return            bool
	SettingsUnchanged bool
	SettingsState     string
	DispatchState     string
	IdentityConflict  bool
	OtherMissing      bool
	Incomplete        bool
	Reason            string
	Diagnostic        *StationQualificationError
}

var (
	reconnectHostUID = regexp.MustCompile("^landevice[0-9]{1,12}$")
	reconnectWLANUID = regexp.MustCompile("^wlan(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}(?:-[0-9A-Fa-f]{8})?$")
	reconnectMeshUID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,127}$")
	reconnectProfile = regexp.MustCompile("^filtprof[0-9]+$")
)

// Decode manufacturer JSON strictly enough to reject duplicate object keys,
// incomplete arrays, excessive nesting and trailing objects.
func reconnectJSON(raw []byte) (any, error) {
	if len(raw) == 0 || len(raw) > maxBody {
		return nil, ErrLimit
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	count := 0
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		count++
		if depth > 32 || count > 100000 {
			return nil, ErrLimit
		}
		t, err := d.Token()
		if err != nil {
			return nil, ErrResponse
		}
		switch t {
		case json.Delim('{'):
			m := reconnectObject{}
			for d.More() {
				k, err := d.Token()
				key, ok := k.(string)
				if err != nil || !ok {
					return nil, ErrResponse
				}
				if _, exists := m[key]; exists {
					return nil, preflightReject("json_duplicate_key")
				}
				v, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				m[key] = v
			}
			if end, err := d.Token(); err != nil || end != json.Delim('}') {
				return nil, ErrResponse
			}
			return m, nil
		case json.Delim('['):
			a := []any{}
			for d.More() {
				v, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if end, err := d.Token(); err != nil || end != json.Delim(']') {
				return nil, ErrResponse
			}
			return a, nil
		default:
			return t, nil
		}
	}
	v, err := read(0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, ErrResponse
	}
	return v, nil
}

func reconnectText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return string(x)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return ""
}

func reconnectString(v any) string {
	s, _ := v.(string)
	return s
}

func reconnectFlag(v any, want string) bool {
	s := reconnectText(v)
	return s == want || want == "0" && strings.EqualFold(s, "false") || want == "1" && strings.EqualFold(s, "true")
}

func reconnectMAC(v any) string {
	s := reconnectString(v)
	m, err := net.ParseMAC(s)
	if err != nil || len(m) != 6 || m[0]&1 != 0 || m.String() == "00:00:00:00:00:00" {
		return ""
	}
	return strings.ToLower(m.String())
}

func reconnectPath(v any, path string) any {
	for _, key := range strings.Split(path, ".") {
		m, ok := v.(reconnectObject)
		if !ok {
			return nil
		}
		v = m[key]
	}
	return v
}

// Accept only the observed scalar/list representation; never silently ignore
// a malformed member or a duplicate identifier.
func reconnectIDs(v any, pattern *regexp.Regexp) ([]string, bool) {
	var values []any
	switch x := v.(type) {
	case string:
		values = []any{x}
	case []any:
		values = x
	default:
		return nil, false
	}
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		s, ok := value.(string)
		if !ok {
			return nil, false
		}
		if s == "" {
			if len(values) != 1 {
				return nil, false
			}
			continue
		}
		for _, part := range strings.Split(s, ",") {
			part = strings.TrimSpace(part)
			if !pattern.MatchString(part) || strings.Contains(part, "..") || seen[part] {
				return nil, false
			}
			out = append(out, part)
			seen[part] = true
		}
	}
	return out, true
}

func reconnectRows(raw []byte, key string, item bool) ([]reconnectObject, error) {
	v, err := reconnectJSON(raw)
	if err != nil {
		return nil, err
	}
	if m, ok := v.(reconnectObject); ok {
		if m["error"] != nil || m["errors"] != nil {
			return nil, preflightReject("list_error_envelope")
		}
		if item && m["UID"] != nil {
			v = []any{m}
		} else {
			v = m[key]
		}
	} else if key == "landevice" {
		return nil, preflightReject("list_envelope")
	}
	a, ok := v.([]any)
	if !ok {
		return nil, preflightReject("list_shape")
	}
	if len(a) > 512 || key == "landevice" && len(a) == 0 {
		return nil, preflightReject("list_count")
	}
	out := make([]reconnectObject, 0, len(a))
	seen := map[string]bool{}
	for _, row := range a {
		m, ok := row.(reconnectObject)
		if !ok {
			return nil, preflightReject("list_row_shape")
		}
		uid := reconnectString(m["UID"])
		if key == "landevice" && !reconnectHostUID.MatchString(uid) || key == "wlanlist" && (!reconnectMeshUID.MatchString(uid) || strings.Contains(uid, "..")) {
			return nil, preflightReject("list_uid_format")
		}
		if seen[uid] {
			return nil, preflightReject("list_duplicate_uid")
		}
		seen[uid] = true
		out = append(out, m)
	}
	return out, nil
}

func reconnectContainsMAC(v any, mac string) bool {
	var values []any
	switch x := v.(type) {
	case string:
		values = []any{x}
	case []any:
		values = x
	}
	for _, value := range values {
		for _, part := range strings.FieldsFunc(reconnectString(value), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' }) {
			if reconnectMAC(part) == mac {
				return true
			}
		}
	}
	return false
}

// StationQualificationError contains only bounded, non-identifying classifications.
type StationQualificationError struct {
	Check    string              `json:"check"`
	Expected string              `json:"expected"`
	Actual   string              `json:"actual"`
	Source   string              `json:"source,omitempty"`
	Counts   *StationMatchCounts `json:"counts,omitempty"`
}

// StationMatchCounts contains no station identities or raw values.
type StationMatchCounts struct {
	Matching     int `json:"matching"`
	Active       int `json:"active"`
	Inactive     int `json:"inactive"`
	OtherState   int `json:"other_state"`
	Local        int `json:"local"`
	Remote       int `json:"remote"`
	UnknownScope int `json:"unknown_scope"`
	Unqualified  int `json:"unqualified"`
}

func (e *StationQualificationError) Error() string { return "reconnect_station_unqualified" }

func stationError(check, expected, actual string) *StationQualificationError {
	return &StationQualificationError{Check: check, Expected: expected, Actual: actual}
}

func stationSource(err error, source string) error {
	var d *StationQualificationError
	if errors.As(err, &d) {
		d.Source = source
	}
	return err
}

func stationFlagClass(v any) string {
	switch {
	case v == nil:
		return "missing"
	case reconnectFlag(v, "0"):
		return "0"
	case reconnectFlag(v, "1"):
		return "1"
	case reconnectText(v) == "":
		return "empty_or_non_scalar"
	default:
		return "other"
	}
}

func stationStateClass(v any) string {
	if v == nil {
		return "missing"
	}
	switch reconnectText(v) {
	case "0", "1", "2", "3", "4", "5", "6":
		return reconnectText(v)
	default:
		return "other"
	}
}

// Only an exact numeric/string zero is qualified as inactive evidence.
func stationInactive(v any) bool {
	switch x := v.(type) {
	case string:
		return x == "0"
	case json.Number:
		return x == "0"
	default:
		return false
	}
}

// A state-0 record can be excluded from remote Master active selection only
// after its identity, role and remaining station predicates are validated.
// Direct/local selection and the one-shot dispatch path stay strict.
func reconnectStation(rows []reconnectObject, mac string, remote bool) (reconnectObject, error) {
	return reconnectStationCounted(rows, mac, remote, &StationMatchCounts{})
}

func reconnectStationCounted(rows []reconnectObject, mac string, remote bool, counts *StationMatchCounts) (reconnectObject, error) {
	return reconnectStationWithHistory(rows, mac, remote, counts, nil)
}

// History references originate only from individually qualified state-0
// stations in the same list. They are never execution candidates.
func reconnectStationWithHistory(rows []reconnectObject, mac string, remote bool, counts *StationMatchCounts, history map[string]bool) (reconnectObject, error) {
	if len(rows) > 512 {
		return nil, ErrResponse
	}
	seen := map[string]bool{}
	var active reconnectObject
	var failure *StationQualificationError
	reject := func(err error) {
		var d *StationQualificationError
		if errors.As(err, &d) {
			counts.Unqualified++
			if failure == nil || d.Check+d.Expected+d.Actual < failure.Check+failure.Expected+failure.Actual {
				failure = d
			}
		}
	}
	for _, r := range rows {
		uid := reconnectString(r["UID"])
		uidMAC := ""
		if reconnectWLANUID.MatchString(uid) {
			uidMAC = reconnectMAC(uid[4:21])
		}
		if reconnectMAC(r["mac"]) != mac && reconnectMAC(r["mld_mac_addr"]) != mac && uidMAC != mac {
			continue
		}
		counts.Matching++
		isActive, isInactive := reconnectText(r["state"]) == "5", stationInactive(r["state"])
		switch {
		case isActive:
			counts.Active++
		case isInactive:
			counts.Inactive++
		default:
			counts.OtherState++
		}
		localRole, remoteRole := reconnectFlag(r["is_remote"], "0"), reconnectFlag(r["is_remote"], "1")
		switch {
		case localRole:
			counts.Local++
		case remoteRole:
			counts.Remote++
		default:
			counts.UnknownScope++
		}
		if seen[uid] {
			reject(stationError("unique_station", "one", "multiple"))
			continue
		}
		seen[uid] = true
		if remote && isInactive {
			if !localRole && !remoteRole {
				reject(stationError("is_remote", "known_scope", stationFlagClass(r["is_remote"])))
				continue
			}
			if !reconnectWLANUID.MatchString(uid) || localRole && len(uid) != 21 || remoteRole && len(uid) != 30 {
				reject(stationError("station_uid", "matching_valid_uid", "scope_conflict"))
				continue
			}
			// Validate historical evidence, but never return it as a candidate.
			_, err := reconnectStationStrict([]reconnectObject{r}, mac, remoteRole, true)
			reject(err)
			if err == nil && history != nil {
				history[uid] = true
			}
			continue
		}
		row, err := reconnectStationStrict([]reconnectObject{r}, mac, remote, false)
		reject(err)
		if err == nil && isActive {
			active = row
		}
	}
	if !remote {
		row, err := reconnectStationStrict(rows, mac, false, false)
		var d *StationQualificationError
		if errors.As(err, &d) {
			d.Counts = counts
		}
		return row, err
	}
	if failure == nil {
		switch {
		case counts.Active > 1:
			failure = stationError("unique_station", "one", "multiple")
		case counts.Active == 0 && counts.Inactive > 0:
			failure = stationError("state", "5", "0")
		case counts.Active != 1 || active == nil:
			failure = stationError("unique_station", "one", "none")
		}
	}
	if failure != nil {
		failure.Counts = counts
		return nil, failure
	}
	return active, nil
}

// historical is used only to validate state-0 evidence in the remote
// Master selector; its returned row is discarded. All execution calls use
// reconnectStation with remote=false.
func reconnectStationStrict(rows []reconnectObject, mac string, remote, historical bool) (reconnectObject, error) {
	var found reconnectObject
	for _, r := range rows {
		m, mld := reconnectMAC(r["mac"]), reconnectMAC(r["mld_mac_addr"])
		uid := reconnectString(r["UID"])
		uidMAC := ""
		if reconnectWLANUID.MatchString(uid) {
			uidMAC = reconnectMAC(uid[4:21])
		}
		if m != mac && mld != mac && uidMAC != mac {
			continue
		}
		if found != nil {
			return nil, stationError("unique_station", "one", "multiple")
		}
		if m != mac {
			return nil, stationError("station_mac", "matching", "missing_or_mismatched")
		}
		if uidMAC != mac {
			actual := "mismatched"
			if uidMAC == "" {
				actual = "missing_or_invalid_format"
			}
			return nil, stationError("station_uid", "matching_valid_uid", actual)
		}
		// #20 native evidence and CP3 diagnostics: the literal zero MAC is
		// a missing optional MLD identity, not proof of an MLO association.
		// All other nonempty representations still fail closed.
		if mld != "" || (r["mld_mac_addr"] != nil && r["mld_mac_addr"] != "" && r["mld_mac_addr"] != "00:00:00:00:00:00") {
			actual := "nonempty_unqualified"
			if mld != "" {
				actual = "valid_mac_present"
			}
			return nil, stationError("mld_mac_addr", "absent_empty_or_zero_mac", actual)
		}
		if !reconnectFlag(r["is_ap"], "0") {
			return nil, stationError("is_ap", "0", stationFlagClass(r["is_ap"]))
		}
		if !reconnectFlag(r["is_repeater"], "0") {
			return nil, stationError("is_repeater", "0", stationFlagClass(r["is_repeater"]))
		}
		if reconnectText(r["state"]) != "5" && !(historical && stationInactive(r["state"])) {
			return nil, stationError("state", "5", stationStateClass(r["state"]))
		}
		if r["mlo_mode"] != nil && !reconnectFlag(r["mlo_mode"], "0") && r["mlo_mode"] != "" {
			return nil, stationError("mlo_mode", "absent_empty_or_0", stationFlagClass(r["mlo_mode"]))
		}
		if remote != reconnectFlag(r["is_remote"], "1") || !remote && !reconnectFlag(r["is_remote"], "0") {
			expected := "0"
			if remote {
				expected = "1"
			}
			return nil, stationError("is_remote", expected, stationFlagClass(r["is_remote"]))
		}
		found = r
	}
	if found == nil {
		return nil, stationError("unique_station", "one", "none")
	}
	return found, nil
}

// A retained inactive host may share a DHCP address with its new owner.
// Only discard an IP-only historical claim when independent fresh WLAN
// evidence establishes that all of its station references are inactive.
// The actual target is still selected and qualified by reconnectHost.
func reconnectHistoricalIPHosts(hosts, stations []reconnectObject, mac, uid string, ip netip.Addr, history map[string]bool) ([]reconnectObject, int) {
	var owner reconnectObject
	for _, h := range hosts {
		if reconnectMAC(h["mac"]) == mac && reconnectFlag(h["active"], "1") {
			if owner != nil {
				return hosts, 0
			}
			owner = h
		}
	}
	if owner == nil {
		return hosts, 0
	}
	address, err := netip.ParseAddr(reconnectString(owner["ip"]))
	if err != nil || !address.Is4() || !localAddress(address) || ip.IsValid() && address != ip {
		return hosts, 0
	}
	filtered := make([]reconnectObject, 0, len(hosts))
	for _, h := range hosts {
		if reconnectString(h["ip"]) == address.String() && reconnectInactiveIPHost(h, stations, mac, uid, history) {
			continue
		}
		filtered = append(filtered, h)
	}
	return filtered, len(hosts) - len(filtered)
}

func reconnectInactiveIPHost(h reconnectObject, stations []reconnectObject, mac, uid string, history map[string]bool) bool {
	other := reconnectMAC(h["mac"])
	if other == "" || other == mac || !stationInactive(h["active"]) {
		return false
	}
	match, state := parentMACList(h["maclist"], map[string]bool{mac: true})
	if match || state != "valid" {
		return false
	}
	ids, valid := reconnectIDs(h["wlan_UIDs"], reconnectWLANUID)
	if !valid || len(ids) == 0 || len(ids) > 512 {
		return false
	}
	refs := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == uid || history[id] || reconnectMAC(id[4:21]) == mac {
			return false
		}
		refs[id] = false
	}
	for _, station := range stations {
		id, smac := reconnectString(station["UID"]), reconnectMAC(station["mac"])
		_, linked := refs[id]
		if !linked && smac != other && !reconnectContainsMAC(h["maclist"], smac) &&
			!reconnectContainsMAC(h["maclist"], reconnectMAC(station["mld_mac_addr"])) {
			continue
		}
		if smac == "" || smac == mac || !stationInactive(station["state"]) {
			return false
		}
		if _, err := reconnectStationStrict([]reconnectObject{station}, smac, false, true); err != nil {
			return false
		}
		if linked {
			if refs[id] {
				return false
			}
			refs[id] = true
		}
	}
	for _, seen := range refs {
		if !seen {
			return false
		}
	}
	return true
}

func reconnectHost(rows []reconnectObject, mac, uid string, ip netip.Addr, strict bool) (reconnectObject, error) {
	return reconnectHostWithHistory(rows, mac, uid, ip, strict, nil, nil)
}

// A nil history retains the original direct/local single-reference gate.
// Only remote qualification supplies the validated same-snapshot history.
func reconnectHostWithHistory(rows []reconnectObject, mac, uid string, ip netip.Addr, strict bool, history map[string]bool, stats *HostUIDCounts) (reconnectObject, error) {
	var found reconnectObject
	for _, r := range rows {
		ids, valid := reconnectIDs(r["wlan_UIDs"], reconnectWLANUID)
		linked := false
		for _, id := range ids {
			linked = linked || id == uid || history[id]
		}
		if reconnectMAC(r["mac"]) != mac && !reconnectContainsMAC(r["maclist"], mac) && !linked && (!ip.IsValid() || reconnectString(r["ip"]) != ip.String()) {
			continue
		}
		// Record only bounded counts, and only for the first relevant host
		// with exact MAC/IP and syntactically valid reference evidence.
		if stats != nil && !stats.available && valid && len(ids) <= 512 && reconnectMAC(r["mac"]) == mac && (!ip.IsValid() || reconnectString(r["ip"]) == ip.String()) {
			stats.available = true
			stats.Total = len(ids)
			for _, id := range ids {
				switch {
				case id == uid:
					stats.Active++
				case history[id]:
					stats.Inactive++
				default:
					stats.Unknown++
				}
			}
			stats.ActivePresent = stats.Active == 1
		}
		switch {
		case found != nil:
			return nil, preflightReject("host_ambiguous")
		case reconnectMAC(r["mac"]) != mac:
			return nil, preflightReject("host_mac_mismatch")
		case ip.IsValid() && reconnectString(r["ip"]) != ip.String():
			return nil, preflightReject("host_ipv4_mismatch")
		case !valid:
			return nil, preflightReject("host_wlan_uid_format")
		case len(ids) == 0 || len(ids) > 512 || history == nil && len(ids) != 1:
			return nil, preflightReject("host_wlan_uid_count")
		case !containsActiveUID(ids, uid):
			return nil, preflightReject("host_wlan_uid_mismatch")
		case !qualifiedHostUIDs(ids, uid, history):
			return nil, preflightReject("host_wlan_uid_unknown")
		case reconnectText(r["active"]) != "1":
			return nil, preflightReject("host_inactive")
		case reconnectString(r["wlan_station_type"]) != "default":
			return nil, preflightReject("host_station_type")
		}
		if v, present := r["static_dhcp"]; present && v == nil {
			return nil, preflightReject("reconnect_dhcp_evidence_invalid")
		}
		if r["static_dhcp"] == nil {
			if strict {
				return nil, preflightReject("reconnect_dhcp_evidence_missing")
			}
		} else if !reconnectFlag(r["static_dhcp"], "0") && !reconnectFlag(r["static_dhcp"], "1") {
			return nil, preflightReject("reconnect_dhcp_evidence_invalid")
		}
		for _, key := range []string{"blocked"} {
			if (strict || r[key] != nil) && !reconnectFlag(r[key], "0") {
				return nil, &preflightError{reason: "host_" + key + "_blocked", cause: errors.New("reconnect_host_settings_blocked")}
			}
		}
		for _, key := range []string{"forwardrules_UIDs", "ipv6firewallrules_UIDs"} {
			if r[key] == nil && !strict {
				continue
			}
			refs, ok := reconnectIDs(r[key], reconnectMeshUID)
			if !ok || len(refs) != 0 {
				return nil, &preflightError{reason: "host_" + key + "_blocked", cause: errors.New("reconnect_host_settings_blocked")}
			}
		}
		found = r
	}
	if found == nil {
		return nil, preflightReject("host_not_found")
	}
	// If Mesh did not supply an address, validate any address reported by
	// the uniquely correlated host, and reject competing claims as before.
	if !ip.IsValid() {
		if raw := reconnectString(found["ip"]); raw != "" {
			observed, err := netip.ParseAddr(raw)
			if err != nil || !observed.Is4() || !localAddress(observed) {
				return nil, preflightReject("host_ipv4_mismatch")
			}
			for _, other := range rows {
				if reconnectString(other["UID"]) != reconnectString(found["UID"]) && reconnectString(other["ip"]) == raw {
					return nil, preflightReject("host_ambiguous")
				}
			}
		} else if found["ip"] != nil && found["ip"] != "" || reconnectFlag(found["static_dhcp"], "1") {
			return nil, preflightReject("host_ipv4_mismatch")
		}
	}
	return found, nil
}

func containsActiveUID(ids []string, uid string) bool {
	for _, id := range ids {
		if id == uid {
			return true
		}
	}
	return false
}

func qualifiedHostUIDs(ids []string, uid string, history map[string]bool) bool {
	for _, id := range ids {
		if id != uid && !history[id] {
			return false
		}
	}
	return true
}

// Fixed Web read paths and one exact consumed local station token. No
// arbitrary path/method is exposed through a browser-facing or public API.
func (s *WebSession) reconnectRequest(ctx context.Context, action, uid string) (data []byte, status int, failure error) {
	started := time.Now()
	defer func() { traceReconnectHTTP(ctx, "http_"+action, failure, status, started) }()
	if s == nil || s.client == nil || !validWebSID(s.sid) || ctx.Err() != nil {
		return nil, 0, ErrTarget
	}
	method, path := http.MethodGet, ""
	form := url.Values{}
	switch action {
	case "item", "disconnect":
		if !reconnectWLANUID.MatchString(uid) || action == "disconnect" && (!s.reconnectUsed || len(uid) != 21) {
			return nil, 0, ErrDenied
		}
		path = webWLANList + "/" + uid
		if action == "disconnect" {
			method = http.MethodDelete
		}
	case "edit_device", "wSet":
		method, path = http.MethodPost, "/data.lua"
		form = url.Values{"xhr": {"1"}, "xhrId": {"all"}, "lang": {"de"}, "page": {action}, "sid": {s.sid}}
		if action == "edit_device" {
			if !reconnectHostUID.MatchString(uid) {
				return nil, 0, ErrDenied
			}
			form.Set("dev", uid)
		} else {
			if uid != "" {
				return nil, 0, ErrDenied
			}
			form.Set("xhrId", "wlanDevices")
			form.Set("initial", "")
			form.Set("useajax", "1")
		}
	default:
		return nil, 0, ErrDenied
	}
	u, err := s.client.resolve(path)
	if err != nil || u.Scheme != "https" || u.Port() != "443" || u.RawQuery != "" {
		return nil, 0, ErrTarget
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, 0, ErrTarget
	}
	req.Close = true
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req.Header.Set("Authorization", "AVM-SID "+s.sid)
	}
	res, err := s.client.do(req)
	if err != nil {
		return nil, 0, TransportClass(err)
	}
	defer res.Body.Close()
	if method == http.MethodDelete {
		// HTTP status is NOT proof that the station was disconnected.
		return nil, res.StatusCode, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode, ErrResponse
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		clear(raw)
		return nil, res.StatusCode, ErrResponse
	}
	return raw, res.StatusCode, nil
}

func (s *WebSession) reconnectPage(ctx context.Context, page, uid string) (result reconnectObject, failure error) {
	defer func() { TraceReconnect(ctx, "page_"+page, failure) }()
	raw, _, err := s.reconnectRequest(ctx, page, uid)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	v, err := reconnectJSON(raw)
	if err != nil {
		return nil, err
	}
	m, ok := v.(reconnectObject)
	if !ok || m["error"] != nil || m["errors"] != nil {
		return nil, preflightReject("page_shape_or_error")
	}
	if m["pid"] != page && !(page == "edit_device" && m["pid"] == "edit_device2") {
		return nil, preflightReject("page_pid_mismatch")
	}
	return m, nil
}

func (s *WebSession) reconnectSettings(ctx context.Context, host reconnectObject, mac string, strict bool, protection ...*[32]byte) (result reconnectObject, digest [32]byte, failure error) {
	defer func() { TraceReconnect(ctx, "settings", failure) }()
	var zero [32]byte
	uid := reconnectString(host["UID"])
	edit, err := s.reconnectPage(ctx, "edit_device", uid)
	if err != nil {
		return nil, zero, err
	}
	dev, ok := reconnectPath(edit, "data.vars.dev").(reconnectObject)
	if !ok {
		dev, ok = reconnectPath(edit, "data.dev").(reconnectObject)
	}
	reason := ""
	switch {
	case !ok:
		reason = "settings_device_shape"
	case reconnectString(dev["UID"]) != uid:
		reason = "settings_uid_mismatch"
	case reconnectMAC(dev["mac"]) != mac:
		reason = "settings_mac_mismatch"
	case !reconnectFlag(reconnectPath(dev, "page.own"), "0"):
		reason = "settings_own_unqualified"
	case !reconnectFlag(dev["isGuest"], "0"):
		reason = "settings_guest_unqualified"
	case reconnectString(dev["devType"]) != "wlan":
		reason = "settings_device_type"
	}
	if reason != "" {
		TraceReconnect(ctx, "settings_identity", preflightReject(reason))
		return nil, zero, errors.New("reconnect_ui_identity_blocked")
	}
	TraceReconnect(ctx, "settings_identity", nil)
	w, err := s.reconnectPage(ctx, "wSet", "")
	if err != nil {
		return nil, zero, err
	}
	filter := reconnectPath(w, "data.wlanSettings.MACFilter")
	if !reconnectFlag(filter, "0") {
		return nil, zero, errors.New("reconnect_mac_filter_blocked")
	}
	TraceReconnect(ctx, "settings_mac_filter", nil)
	fields := reconnectObject{"UID": uid, "mac": mac, "filter": filter, "own": reconnectPath(dev, "page.own"), "guest": dev["isGuest"], "type": dev["devType"]}
	dhcp := reconnectPath(dev, "ipv4.dhcp.alwaysSameIp")
	hostDHCP, hostDHCPPresent := host["static_dhcp"]
	var dhcpErr error
	switch {
	case dhcp == nil:
		dhcpErr = preflightReject("reconnect_dhcp_evidence_missing")
	case !reconnectFlag(dhcp, "0") && !reconnectFlag(dhcp, "1"):
		dhcpErr = preflightReject("reconnect_dhcp_evidence_invalid")
	case hostDHCPPresent && hostDHCP == nil:
		dhcpErr = preflightReject("reconnect_dhcp_evidence_invalid")
	case hostDHCP == nil:
		if strict || !reconnectFlag(dhcp, "0") {
			dhcpErr = preflightReject("reconnect_dhcp_evidence_missing")
		}
	case !reconnectFlag(hostDHCP, "0") && !reconnectFlag(hostDHCP, "1"):
		dhcpErr = preflightReject("reconnect_dhcp_evidence_invalid")
	case reconnectFlag(hostDHCP, "1") != reconnectFlag(dhcp, "1"):
		dhcpErr = preflightReject("reconnect_dhcp_evidence_conflicting")
	}
	TraceReconnect(ctx, "setting_ipv4.dhcp.alwaysSameIp", dhcpErr)
	if dhcpErr != nil {
		return nil, zero, dhcpErr
	}
	fields["ipv4.dhcp.alwaysSameIp"] = dhcp
	for _, key := range []string{"netAccess.kisi.isDeviceBlocked", "netAccess.portRules.ipv4.exposedHost", "netAccess.portRules.ipv6.exposedHost"} {
		v := reconnectPath(dev, key)
		if key != "netAccess.portRules.ipv6.exposedHost" || v != nil {
			if !reconnectFlag(v, "0") {
				TraceReconnect(ctx, "setting_"+key, preflightReject("setting_not_zero"))
				return nil, zero, errors.New("reconnect_ui_settings_blocked")
			}
		}
		if v != nil || key != "netAccess.portRules.ipv6.exposedHost" {
			TraceReconnect(ctx, "setting_"+key, nil)
		}
		fields[key] = v
	}
	for _, key := range []string{"netAccess.portRules.ipv4.rules", "netAccess.portRules.ipv6.rules", "netAccess.portRules.ipv4.igd"} {
		v, ok := reconnectPath(dev, key).([]any)
		if !ok || len(v) != 0 {
			TraceReconnect(ctx, "setting_"+key, preflightReject("rules_not_empty_or_unknown"))
			return nil, zero, errors.New("reconnect_ui_rules_blocked")
		}
		TraceReconnect(ctx, "setting_"+key, nil)
		fields[key] = v
	}
	profile := reconnectPath(dev, "netAccess.kisi.profiles.selected")
	if strict && !reconnectProfile.MatchString(reconnectString(profile)) {
		TraceReconnect(ctx, "settings_profile", preflightReject("profile_unqualified"))
		return nil, zero, errors.New("reconnect_ui_settings_blocked")
	}
	if strict {
		TraceReconnect(ctx, "settings_profile", nil)
	}
	fields["profile"] = profile
	for _, key := range []string{"friendly_name", "name", "ip", "static_dhcp", "blocked", "wlan_UIDs", "forwardrules_UIDs", "ipv6firewallrules_UIDs", "dhcp", "allow_pcp_and_upnp", "auto_wakeup", "wlan_station_type"} {
		fields["host."+key] = host[key]
	}
	for _, key := range []string{"name.displayName", "name.dnsName", "ipv4.portForwarding.allowForwarding", "netAccess.connectionAssignment.use"} {
		fields[key] = reconnectPath(dev, key)
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, zero, ErrResponse
	}
	defer clear(raw)
	full := sha256.Sum256(raw)
	// WLAN station references and dynamically leased addresses describe
	// the current association, not the configuration being protected.
	if len(protection) == 1 && protection[0] != nil {
		delete(fields, "host.wlan_UIDs")
		delete(fields, "host.wlan_station_type")
		if reconnectFlag(dhcp, "0") {
			delete(fields, "host.ip")
		}
		config, err := json.Marshal(fields)
		if err != nil {
			return nil, zero, ErrResponse
		}
		*protection[0] = sha256.Sum256(config)
		clear(config)
	}
	return dev, full, nil
}

// QualifyReconnectClient is read-only. strict is true on the Master. The
// AP-specific optional fields may be absent as documented in #20; known
// nonzero flags and visible forwarding rules still block. The user must
// explicitly accept this residual risk before any operation is requested.
func (s *WebSession) QualifyReconnectClient(ctx context.Context, mac string, ip netip.Addr, remote, strict bool) (proof *ReconnectProof, failure error) {
	defer func() { TraceReconnect(ctx, "qualification", failure) }()
	if reconnectMAC(mac) != mac || ip.IsValid() && (!ip.Is4() || !localAddress(ip)) {
		return nil, ErrTarget
	}
	raw, err := s.ReadLANDevices(ctx)
	if err != nil {
		return nil, err
	}
	hosts, err := reconnectRows(raw, "landevice", false)
	clear(raw)
	hostCount := len(hosts)
	traceReconnect(ctx, "lan_parse", err, 0, &hostCount, nil)
	if err != nil {
		return nil, err
	}
	raw, err = s.ReadWLANStations(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := reconnectRows(raw, "wlanlist", false)
	clear(raw)
	rowCount := len(rows)
	traceReconnect(ctx, "wlan_parse", err, 0, &rowCount, nil)
	if err != nil {
		return nil, err
	}
	counts := &StationMatchCounts{}
	var history map[string]bool
	if remote {
		history = make(map[string]bool)
	}
	station, err := reconnectStationWithHistory(rows, mac, remote, counts, history)
	traceReconnect(ctx, "station_selection", err, 0, nil, counts)
	if err != nil {
		return nil, stationSource(err, "wlan_list")
	}
	uid := reconnectString(station["UID"])
	if !remote && len(uid) != 21 {
		return nil, stationSource(stationError("local_uid", "local_without_suffix", "remote_suffix"), "wlan_list")
	}
	uidCounts := &HostUIDCounts{}
	candidates, historical := reconnectHistoricalIPHosts(hosts, rows, mac, uid, ip, history)
	if historical > 0 {
		traceReconnect(ctx, "host_inactive_ip_history", nil, 0, &historical, nil)
	}
	host, err := reconnectHostWithHistory(candidates, mac, uid, ip, strict, history, uidCounts)
	traceHostUIDs(ctx, err, uidCounts)
	if err != nil {
		return nil, err
	}
	raw, _, err = s.reconnectRequest(ctx, "item", uid)
	if err != nil {
		return nil, err
	}
	items, err := reconnectRows(raw, "wlanlist", true)
	clear(raw)
	if err == nil && len(items) != 1 {
		err = preflightReject("item_count")
	}
	itemCount := len(items)
	traceReconnect(ctx, "item_parse", err, 0, &itemCount, nil)
	if err != nil {
		return nil, err
	}
	itemCounts := &StationMatchCounts{}
	item, err := reconnectStationCounted(items, mac, remote, itemCounts)
	traceReconnect(ctx, "item_selection", err, 0, nil, itemCounts)
	if err != nil {
		return nil, stationSource(err, "wlan_item")
	}
	if reconnectString(item["UID"]) != uid {
		err := stationSource(stationError("item_uid", "matching", "mismatched"), "wlan_item")
		TraceReconnect(ctx, "item_uid_match", err)
		return nil, err
	}
	TraceReconnect(ctx, "item_uid_match", nil)
	var protected [32]byte
	dev, digest, err := s.reconnectSettings(ctx, host, mac, strict, &protected)
	if err != nil {
		return nil, err
	}
	// Keep the observed address in the proof if available so a later
	// recheck cannot silently switch addresses or lose known evidence.
	if !ip.IsValid() {
		ip, _ = netip.ParseAddr(reconnectString(host["ip"]))
	}
	return &ReconnectProof{session: s, mac: mac, uid: uid, hostUID: reconnectString(host["UID"]), ip: ip, remote: remote, settings: digest, protected: protected, host: host, hosts: hosts, device: dev}, nil
}

// VerifyParent requires agreement between fresh Master LAN mesh-link
// references, edit_device topology.path and the already qualified topology
// identity/address supplied by the app. No name-based routing.
func (p *ReconnectProof) VerifyParent(ap netip.Addr, matches func(string) bool) bool {
	return p.verifyParent(ap, matches, &ParentCorrelationCounts{}, nil) == ""
}

// VerifyParentTraced evaluates exactly the same predicate once, retaining
// only its first rejection and bounded non-identifying observed counts.
func (p *ReconnectProof) VerifyParentTraced(ctx context.Context, ap netip.Addr, matches func(string) bool) bool {
	counts := &ParentCorrelationCounts{}
	reason := p.verifyParent(ap, matches, counts, nil)
	var err error
	if reason != "" {
		err = preflightReject(reason)
	}
	traceParentCounts(ctx, err, counts)
	return reason == ""
}

// VerifyParentMACsTraced accepts only the caller's current, independently
// qualified mesh-node MAC set. The canonical callback is classification,
// not a fallback. A foreign-owner conflict blocks before any host match.
// The original IP, active, mesh UID, link and path predicates remain.
func (p *ReconnectProof) VerifyParentMACsTraced(ctx context.Context, ap netip.Addr, macs map[string]bool, conflicts int, canonical func(string) bool) bool {
	counts := &ParentCorrelationCounts{}
	if conflicts >= 0 {
		counts.MeshMACConflicts = parentCount(conflicts)
	}
	reason := "parent_mesh_mac_set_unqualified"
	if conflicts > 0 {
		reason = "parent_mesh_mac_conflict"
	} else if conflicts == 0 && len(macs) > 0 && len(macs) <= 512 && canonical != nil {
		valid, primary := true, 0
		for mac, included := range macs {
			if !included || reconnectMAC(mac) != mac || mac == "" {
				valid = false
			}
			if canonical(mac) {
				primary++
			}
		}
		if valid && primary == 1 {
			counts.MeshMACCount = parentCount(len(macs))
			evidence := &parentMACEvidence{macs: macs, canonical: canonical}
			reason = p.verifyParent(ap, func(mac string) bool { return macs[mac] }, counts, evidence)
		}
	}
	var err error
	if reason != "" {
		err = preflightReject(reason)
	}
	traceParentCounts(ctx, err, counts)
	return reason == ""
}

type parentMACEvidence struct {
	macs      map[string]bool
	canonical func(string) bool
}

// A host maclist is diagnostic/collision evidence only. Even a matching
// list cannot substitute for a valid primary host MAC in the mesh set.
// Parse the same scalar/list and separator forms as reconnectContainsMAC.
func parentMACList(v any, macs map[string]bool) (match bool, state string) {
	var values []any
	switch x := v.(type) {
	case nil:
		return false, "missing"
	case string:
		values = []any{x}
	case []any:
		values = x
	default:
		return false, "invalid"
	}
	// Qualification already bounds the full authenticated JSON response.
	// An oversized list is invalid for diagnostics, but may still contain
	// an explicit competing claim. Do not silently hide that claim.
	valid, count := len(values) <= 512, 0
	for _, value := range values {
		s, ok := value.(string)
		if !ok {
			valid = false
			continue
		}
		for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' }) {
			count++
			mac := reconnectMAC(part)
			if mac == "" {
				valid = false
			}
			match = match || macs[mac]
		}
	}
	if !valid || count > 512 {
		return match, "invalid"
	}
	if count == 0 {
		return false, "missing"
	}
	return match, "valid"
}

func (p *ReconnectProof) verifyParent(ap netip.Addr, matches func(string) bool, counts *ParentCorrelationCounts, evidence *parentMACEvidence) string {
	if p == nil || !p.remote || matches == nil || !ap.Is4() || !localAddress(ap) {
		return "parent_input_unqualified"
	}
	var parent reconnectObject
	candidates, macMatches, ipMatches, active := 0, 0, 0, 0
	primaryMatches, interfaceMatches, missingMAC, invalidMAC, unmatchedMAC := 0, 0, 0, 0, 0
	listMatches, listMissing, listInvalid, listValid := 0, 0, 0, 0
	defer func() {
		counts.HostCandidatesSeen = parentCount(candidates)
		counts.HostMACMatchesSeen = parentCount(macMatches)
		counts.HostIPMatchesSeen = parentCount(ipMatches)
		counts.HostActiveSeen = parentCount(active)
		if evidence != nil {
			counts.HostPrimaryMACMatchesSeen = parentCount(primaryMatches)
			counts.HostInterfaceMACMatchesSeen = parentCount(interfaceMatches)
			counts.HostMissingMACSeen = parentCount(missingMAC)
			counts.HostInvalidMACSeen = parentCount(invalidMAC)
			counts.HostUnmatchedMACSeen = parentCount(unmatchedMAC)
			counts.HostMACListMatchesSeen = parentCount(listMatches)
			counts.HostMACListMissingSeen = parentCount(listMissing)
			counts.HostMACListInvalidSeen = parentCount(listInvalid)
			counts.HostMACListValidSeen = parentCount(listValid)
		}
	}()
	for _, h := range p.hosts {
		mac := reconnectMAC(h["mac"])
		match := mac != "" && matches(mac)
		address := reconnectString(h["ip"]) == ap.String()
		listMatch, listState := false, ""
		if evidence != nil {
			listMatch, listState = parentMACList(h["maclist"], evidence.macs)
		}
		if match || address || listMatch {
			candidates++
			if evidence != nil {
				switch {
				case match && evidence.canonical(mac):
					primaryMatches++
				case match:
					interfaceMatches++
				case h["mac"] == nil || h["mac"] == "":
					missingMAC++
				case mac == "":
					invalidMAC++
				default:
					unmatchedMAC++
				}
				if listMatch {
					listMatches++
				}
				switch listState {
				case "missing":
					listMissing++
				case "invalid":
					listInvalid++
				case "valid":
					listValid++
				}
			}
			if match {
				macMatches++
			}
			if address {
				ipMatches++
			}
			isActive := reconnectText(h["active"]) == "1"
			if isActive {
				active++
			}
			if listMatch && !match && !address {
				return "parent_maclist_conflict"
			}
			if parent != nil {
				return "parent_host_ambiguous"
			}
			if !match || !address {
				return "parent_identity_mismatch"
			}
			if !isActive {
				return "parent_host_inactive"
			}
			parent = h
		}
	}
	if parent == nil {
		return "parent_host_not_found"
	}
	parentUID := reconnectString(parent["UID"])
	meshUIDs, ok := reconnectIDs(parent["mesh_UIDs"], reconnectMeshUID)
	if !ok {
		return "parent_mesh_uids_invalid"
	}
	counts.MeshUIDs = parentCount(len(meshUIDs))
	if len(meshUIDs) == 0 {
		return "parent_mesh_uids_empty"
	}
	contains := func(a []string, v string) bool {
		for _, s := range a {
			if s == v {
				return true
			}
		}
		return false
	}
	containers := reconnectObjects(p.host["link_list"])
	if containers != nil {
		counts.LinkContainers = parentCount(len(containers))
	}
	if len(containers) == 0 {
		return "parent_link_list_invalid"
	}
	connected, connectedSeen := 0, 0
	defer func() { counts.ConnectedWLANSeen = parentCount(connectedSeen) }()
	for _, c := range containers {
		entries := reconnectObjects(c["entry"])
		if len(entries) == 0 {
			return "parent_link_entry_invalid"
		}
		for _, link := range entries {
			if !reconnectFlag(link["is_connected"], "1") || reconnectString(link["media_type"]) != "wlan" {
				continue
			}
			connectedSeen++
			ids, ok := reconnectIDs(link["remote_dev_mesh_uid"], reconnectMeshUID)
			if !ok {
				return "parent_remote_uid_invalid"
			}
			if len(ids) != 1 {
				return "parent_remote_uid_count"
			}
			if !contains(meshUIDs, ids[0]) {
				return "parent_remote_uid_mismatch"
			}
			for _, h := range p.hosts {
				if h["UID"] == parentUID {
					continue
				}
				other, _ := reconnectIDs(h["mesh_UIDs"], reconnectMeshUID)
				if contains(other, ids[0]) {
					return "parent_remote_uid_conflict"
				}
			}
			connected++
		}
	}
	if connected != 1 {
		return "parent_connected_link_count"
	}
	if reconnectPath(p.device, "topology.path.uid") != p.hostUID {
		return "parent_topology_path_uid_mismatch"
	}
	steps := reconnectObjects(reconnectPath(p.device, "topology.path.path"))
	if len(steps) == 0 {
		return "parent_topology_path_shape"
	}
	self, peer := 0, 0
	defer func() {
		counts.TopologySelfSeen = parentCount(self)
		counts.TopologyPeerSeen = parentCount(peer)
	}()
	for _, step := range steps {
		d, ok := step["device"].(reconnectObject)
		if !ok {
			return "parent_topology_step_shape"
		}
		if d["UID"] == p.hostUID {
			self++
			if d["parentuid"] != parentUID {
				return "parent_topology_parent_uid_mismatch"
			}
		}
		if d["UID"] == parentUID {
			peer++
			if reconnectString(d["ip"]) != ap.String() {
				return "parent_topology_ap_ip_mismatch"
			}
		}
	}
	if self != 1 {
		return "parent_topology_self_count"
	}
	if peer != 1 {
		return "parent_topology_peer_count"
	}
	return ""
}

func reconnectObjects(v any) []reconnectObject {
	switch x := v.(type) {
	case reconnectObject:
		return []reconnectObject{x}
	case []any:
		out := make([]reconnectObject, 0, len(x))
		for _, v := range x {
			m, ok := v.(reconnectObject)
			if !ok {
				return nil
			}
			out = append(out, m)
		}
		return out
	}
	return nil
}

// MatchesDHCP compares qualified Master and local AP DHCP evidence.
func (p *ReconnectProof) MatchesDHCP(q *ReconnectProof) bool {
	if p == nil || q == nil || p.mac != q.mac || p.ip != q.ip {
		return false
	}
	a := reconnectPath(p.device, "ipv4.dhcp.alwaysSameIp")
	b := reconnectPath(q.device, "ipv4.dhcp.alwaysSameIp")
	if reconnectFlag(a, "0") && reconnectFlag(b, "0") {
		apDHCP, present := q.host["static_dhcp"]
		return reconnectFlag(p.host["static_dhcp"], "0") &&
			(!present || reconnectFlag(apDHCP, "0"))
	}
	return reconnectFlag(a, "1") && reconnectFlag(b, "1") &&
		reconnectFlag(p.host["static_dhcp"], "1") && reconnectFlag(q.host["static_dhcp"], "1")
}

// AddressCompatible rejects conflicting known addresses, but neither a
// Master nor a local AP has to provide an address for station dispatch.
func (p *ReconnectProof) AddressCompatible(q *ReconnectProof) bool {
	return p != nil && q != nil && p.mac == q.mac && (!p.ip.IsValid() || !q.ip.IsValid() || p.ip == q.ip)
}

func (p *ReconnectProof) Matches(q *ReconnectProof) bool {
	return p != nil && q != nil && p.session == q.session && p.mac == q.mac && p.uid == q.uid && p.hostUID == q.hostUID && p.ip == q.ip && p.remote == q.remote && p.settings == q.settings
}

// VerifyProtectedSettings compares the same authenticated host record
// independently of its current WLAN station, band, AP or dynamic lease.
// Missing, conflicting or unreadable records never prove preservation.
func (s *WebSession) VerifyProtectedSettings(ctx context.Context, before *ReconnectProof, strict bool) string {
	if before == nil || before.session != s || before.protected == ([32]byte{}) {
		return "unverified"
	}
	raw, err := s.ReadLANDevices(ctx)
	if err != nil {
		return "unverified"
	}
	hosts, err := reconnectRows(raw, "landevice", false)
	clear(raw)
	if err != nil {
		return "unverified"
	}
	var host reconnectObject
	for _, r := range hosts {
		if reconnectString(r["UID"]) != before.hostUID && reconnectMAC(r["mac"]) != before.mac && !reconnectContainsMAC(r["maclist"], before.mac) {
			continue
		}
		if host != nil || reconnectString(r["UID"]) != before.hostUID || reconnectMAC(r["mac"]) != before.mac {
			return "unverified"
		}
		host = r
	}
	if host == nil {
		return "unverified"
	}
	// Loss of previously available configuration fields is not evidence
	// that the configuration itself changed.
	for _, key := range []string{"friendly_name", "name", "static_dhcp", "blocked", "forwardrules_UIDs", "ipv6firewallrules_UIDs", "dhcp", "allow_pcp_and_upnp", "auto_wakeup"} {
		if before.host[key] != nil && host[key] == nil {
			return "unverified"
		}
	}
	if reconnectFlag(before.host["static_dhcp"], "1") && host["ip"] == nil {
		return "unverified"
	}
	var protected [32]byte
	dev, _, err := s.reconnectSettings(ctx, host, before.mac, strict, &protected)
	if err != nil {
		return "unverified"
	}
	for _, key := range []string{"name.displayName", "name.dnsName", "ipv4.portForwarding.allowForwarding", "netAccess.connectionAssignment.use", "netAccess.kisi.profiles.selected", "netAccess.portRules.ipv6.exposedHost"} {
		if reconnectPath(before.device, key) != nil && reconnectPath(dev, key) == nil {
			return "unverified"
		}
	}
	if protected != before.protected {
		return "changed"
	}
	return "unchanged"
}

// ExecuteReconnect requires a fresh local proof and a durable reservation.
// It cannot dispatch a remote UID, constructed UID, or second attempt.
// A reservation failure always blocks before the only DELETE call.
func (s *WebSession) finalReconnectPreflight(ctx context.Context, before *ReconnectProof, strict bool) (others map[string]bool, out ReconnectObservation, ready bool) {
	out.Reason = "reconnect_preflight_changed"
	if before == nil || before.session != s || before.remote || s.reconnectUsed || ctx.Err() != nil {
		return
	}
	fresh, err := s.QualifyReconnectClient(ctx, before.mac, before.ip, false, strict)
	TraceReconnectCheck(ctx, "local_proof_match", err == nil && before.Matches(fresh))
	if err != nil || !before.Matches(fresh) {
		errors.As(err, &out.Diagnostic)
		return
	}
	raw, err := s.ReadWLANStations(ctx)
	if err != nil {
		return
	}
	rows, err := reconnectRows(raw, "wlanlist", false)
	clear(raw)
	rowCount := len(rows)
	traceReconnect(ctx, "final_wlan_parse", err, 0, &rowCount, nil)
	if err != nil {
		return
	}
	row, err := reconnectStation(rows, before.mac, false)
	TraceReconnectCheck(ctx, "final_station_match", err == nil && row["UID"] == before.uid)
	if err != nil || row["UID"] != before.uid {
		errors.As(stationSource(err, "wlan_list"), &out.Diagnostic)
		return
	}
	others = map[string]bool{}
	for _, r := range rows {
		mac := reconnectMAC(r["mac"])
		if mac != "" && mac != before.mac && reconnectText(r["state"]) == "5" {
			others[mac] = true
		}
	}
	raw, _, err = s.reconnectRequest(ctx, "item", before.uid)
	if err != nil {
		return
	}
	items, err := reconnectRows(raw, "wlanlist", true)
	clear(raw)
	if err == nil && len(items) != 1 {
		err = preflightReject("item_count")
	}
	itemCount := len(items)
	traceReconnect(ctx, "final_item_parse", err, 0, &itemCount, nil)
	if err != nil {
		return
	}
	item, err := reconnectStation(items, before.mac, false)
	TraceReconnectCheck(ctx, "final_item_match", err == nil && item["UID"] == before.uid && ctx.Err() == nil)
	if err != nil || item["UID"] != before.uid || ctx.Err() != nil {
		errors.As(stationSource(err, "wlan_item"), &out.Diagnostic)
		return
	}
	ready = true
	return
}

// CheckReconnect performs the identical final local read-only checks, but
// has no reservation callback or mutation path.
func (s *WebSession) CheckReconnect(ctx context.Context, before *ReconnectProof, strict bool) (out ReconnectObservation) {
	_, out, ready := s.finalReconnectPreflight(ctx, before, strict)
	if ready {
		out.Reason = "reconnect_diagnostic_ready"
	}
	TraceReconnectCheck(ctx, "final_preflight", ready)
	return out
}

func (s *WebSession) ExecuteReconnect(ctx context.Context, before *ReconnectProof, strict bool, reserve func() bool) (out ReconnectObservation) {
	out.Reason = "reconnect_preflight_changed"
	if reserve == nil {
		return
	}
	others, out, ready := s.finalReconnectPreflight(ctx, before, strict)
	TraceReconnectCheck(ctx, "final_preflight", ready)
	if !ready {
		return
	}
	if !reserve() {
		out.Reason = "reconnect_audit_blocked"
		return
	}
	s.reconnectUsed = true
	out.Attempted, out.Reason = true, "reconnect_unverified"
	timing := &ReconnectObservationTiming{}
	out.Timing = timing
	dispatch := time.Now()
	var err error
	_, out.HTTPStatus, err = s.reconnectRequest(ctx, "disconnect", before.uid)
	timing.DispatchMS = reconnectElapsed(dispatch)
	out.DispatchState = "unknown"
	if err == nil && out.HTTPStatus == http.StatusOK {
		out.DispatchState = "accepted"
	} else if err == nil && (out.HTTPStatus == http.StatusUnauthorized || out.HTTPStatus == http.StatusForbidden || out.HTTPStatus == http.StatusNotFound || out.HTTPStatus == http.StatusBadRequest || out.HTTPStatus == http.StatusMethodNotAllowed) {
		out.DispatchState = "rejected"
	}
	out.SettingsState = "unverified"
	if out.DispatchState == "rejected" {
		return out
	}
	ctx = WithReconnectTrace(ctx, nil, "")
	observing := time.Now()
	deadline := observing.Add(60 * time.Second)
	defer func() {
		if timing.ObservationWindowMS == nil {
			timing.ObservationWindowMS = reconnectElapsed(observing)
		}
	}()
	for ctx.Err() == nil && time.Now().Before(deadline) {
		raw, err := s.ReadWLANStations(ctx)
		if err != nil {
			out.Incomplete = true
		} else {
			rows, err := reconnectRows(raw, "wlanlist", false)
			clear(raw)
			if err != nil {
				out.Incomplete = true
			} else {
				active := map[string]bool{}
				targetRows, inactive := 0, true
				for _, row := range rows {
					mac := reconnectMAC(row["mac"])
					if reconnectText(row["state"]) == "5" && mac != "" {
						active[mac] = true
					}
					if row["UID"] == before.uid || mac == before.mac || reconnectMAC(row["mld_mac_addr"]) == before.mac {
						if row["UID"] == before.uid && mac != before.mac {
							out.Incomplete = true
							out.IdentityConflict = true
							return out
						}
						targetRows++
						inactive = inactive && reconnectText(row["state"]) == "0"
					}
				}
				for mac := range others {
					if !active[mac] {
						out.OtherMissing = true
					}
				}
				if row, err := reconnectStation(rows, before.mac, false); err == nil && row["UID"] == before.uid {
					if out.Loss {
						if !out.Return {
							timing.ReturnObservedMS = reconnectElapsed(dispatch)
						}
						out.Return = true
					}
				} else if targetRows == 0 || inactive {
					if !out.Loss {
						timing.LossObservedMS = reconnectElapsed(dispatch)
					}
					out.Loss = true
				}
				// An active target on another station is not a failure.
				// The Master snapshot will resolve its fresh association.
			}
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	timing.ObservationWindowMS = reconnectElapsed(observing)
	if ctx.Err() == nil {
		settingsStart := time.Now()
		out.SettingsState = s.VerifyProtectedSettings(ctx, before, strict)
		timing.ProtectedSettingsMS = reconnectElapsed(settingsStart)
		out.SettingsUnchanged = out.SettingsState == "unchanged"
	}
	if out.Loss && out.Return && out.SettingsUnchanged && !out.Incomplete && !out.OtherMissing {
		out.Reason = "reconnect_loss_return_observed"
	}
	return
}
