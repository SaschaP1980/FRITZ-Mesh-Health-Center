package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// Separate protected file: prior versions can still read their deviation store.
// A period is a sequence of observed samples, not a continuous availability claim.
const watchObservationLimit = 256
const watchObservationMaxAge = 365 * 24 * time.Hour

// Bound new aggregates without rewriting or invalidating legacy periods.
const watchObservationMergeSpan = 5 * time.Minute

type watchObservationPeriod struct {
	Scope         watchHistoryScope `json:"scope"`
	Session       string            `json:"session"`
	Cycle         int               `json:"cycle"`
	First         time.Time         `json:"first"`
	Last          time.Time         `json:"last"`
	Samples       uint64            `json:"samples"`
	Connectivity  string            `json:"connectivity"`
	AP            string            `json:"ap_id,omitempty"`
	Band          string            `json:"band,omitempty"`
	BandMatch     string            `json:"band_match"`
	APMatch       string            `json:"ap_match"`
	ExpectedBands []string          `json:"expected_bands,omitempty"`
	ExpectedAP    string            `json:"expected_ap,omitempty"`
	BandPolicy    string            `json:"band_policy,omitempty"`
	APPolicy      string            `json:"ap_policy,omitempty"`
	Boundary      bool              `json:"boundary,omitempty"`
	SignalSamples uint64            `json:"signal_samples,omitempty"`
	SignalMin     float64           `json:"signal_min,omitempty"`
	SignalMax     float64           `json:"signal_max,omitempty"`
}
type watchObservationBook struct {
	Version int                      `json:"version"`
	Rows    []watchObservationPeriod `json:"rows"`
}

func (p watchObservationPeriod) valid() bool {
	if !p.Scope.valid() || !managedIDValid(p.Session) || p.Cycle < 1 || p.First.IsZero() || p.Last.Before(p.First) || p.Last.Sub(p.First) > watchObservationMaxAge || p.Samples == 0 || (p.Samples == 1) != p.First.Equal(p.Last) || !watchStateValid(p.BandMatch) || !watchStateValid(p.APMatch) {
		return false
	}
	if p.Connectivity != "online" && p.Connectivity != "offline" && p.Connectivity != "unknown" {
		return false
	}
	if p.AP != "" && (p.Connectivity != "online" || !aliasID.MatchString(p.AP)) {
		return false
	}
	if p.ExpectedAP != "" && !aliasID.MatchString(p.ExpectedAP) {
		return false
	}
	if len(p.ExpectedBands) > 4 {
		return false
	}
	seen := map[string]bool{}
	for _, band := range p.ExpectedBands {
		if !slices.Contains([]string{"2.4 GHz", "5 GHz", "6 GHz", "LAN"}, band) || seen[band] {
			return false
		}
		seen[band] = true
	}
	if (p.BandPolicy != "" && p.BandPolicy != "preferred" && p.BandPolicy != "required") || (p.APPolicy != "" && p.APPolicy != "preferred" && p.APPolicy != "required") {
		return false
	}
	switch p.Band {
	case "", "2.4 GHz", "5 GHz", "6 GHz", "LAN":
	default:
		return false
	}
	if p.SignalSamples > p.Samples || p.SignalSamples > 0 && (p.AP == "" || p.Connectivity != "online" || math.IsNaN(p.SignalMin) || math.IsNaN(p.SignalMax) || p.SignalMin < -120 || p.SignalMax > 0 || p.SignalMin > p.SignalMax) || p.SignalSamples == 0 && (p.SignalMin != 0 || p.SignalMax != 0) {
		return false
	}
	return p.Band == "" || p.Connectivity == "online" && p.AP != ""
}
func (b watchObservationBook) valid() bool {
	if b.Version != 1 || len(b.Rows) > watchObservationLimit {
		return false
	}
	for _, p := range b.Rows {
		if !p.valid() {
			return false
		}
	}
	return true
}
func (b *watchObservationBook) add(p watchObservationPeriod, gap time.Duration) {
	for i := len(b.Rows) - 1; i >= 0; i-- {
		old := b.Rows[i]
		if old.Scope.WatchIdentity != p.Scope.WatchIdentity {
			continue
		}
		if !old.Boundary && old.Scope == p.Scope && old.Session == p.Session && old.Cycle+1 == p.Cycle && p.First.After(old.Last) && p.First.Sub(old.Last) <= gap && p.Last.Sub(old.First) <= watchObservationMergeSpan && old.Connectivity == p.Connectivity && old.AP == p.AP && old.Band == p.Band && old.BandMatch == p.BandMatch && old.APMatch == p.APMatch && slices.Equal(old.ExpectedBands, p.ExpectedBands) && old.ExpectedAP == p.ExpectedAP && old.BandPolicy == p.BandPolicy && old.APPolicy == p.APPolicy {
			p.First = old.First
			p.Samples += old.Samples
			if old.SignalSamples > 0 {
				if p.SignalSamples == 0 {
					p.SignalMin, p.SignalMax = old.SignalMin, old.SignalMax
				} else {
					p.SignalMin = min(p.SignalMin, old.SignalMin)
					p.SignalMax = max(p.SignalMax, old.SignalMax)
				}
				p.SignalSamples += old.SignalSamples
			}
			b.Rows = append(b.Rows[:i], b.Rows[i+1:]...)
		}
		break
	}
	b.Rows = append(b.Rows, p)
}
func (b *watchObservationBook) retain(profiles []watchProfile, now time.Time) {
	allowed := map[discovery.WatchIdentity]string{}
	for _, p := range profiles {
		allowed[p.WatchIdentity] = p.TargetID
	}
	out := b.Rows[:0]
	for _, p := range b.Rows {
		if allowed[p.Scope.WatchIdentity] == p.Scope.TargetID && !p.Last.After(now) && now.Sub(p.Last) <= watchObservationMaxAge {
			out = append(out, p)
		}
	}
	b.Rows = out
}
func (s *Server) watchObservationStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "client-observations-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}
func readWatchObservations(st *profileStore) (watchObservationBook, error) {
	if st == nil {
		return watchObservationBook{}, errors.New("observation_unavailable")
	}
	info, err := os.Lstat(st.path)
	if os.IsNotExist(err) {
		return watchObservationBook{Version: 1, Rows: []watchObservationPeriod{}}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return watchObservationBook{}, errors.New("observation_file_invalid")
	}
	raw, err := st.readProtected()
	if err != nil {
		return watchObservationBook{}, err
	}
	defer clear(raw)
	var b watchObservationBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > watchHistoryMaxBytes || d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !b.valid() {
		return watchObservationBook{}, errors.New("observation_invalid")
	}
	return b, nil
}
func (s *Server) initWatchObservationsLocked() {
	s.watchObservations, s.watchObservationState = watchObservationBook{}, "unavailable"
	// This independent protected observation store can record qualified
	// durable cycles during V1 validation. It does not authorize actions or
	// initialize the separate deviation-duration engine.
	if !s.historyCollectLocked() || s.watchState != "ready" {
		return
	}
	b, err := readWatchObservations(s.watchObservationStore())
	if err != nil {
		s.watchObservationState = "blocked"
		return
	}
	s.watchObservations, s.watchObservationState = b, "ready"
}
func (s *Server) saveWatchObservationsLocked(b watchObservationBook) {
	st := s.watchObservationStore()
	if st == nil || b.Version != 1 {
		s.watchObservationState = "blocked"
		return
	}
	raw, err := json.Marshal(b)
	for err == nil && (len(raw) > watchHistoryMaxBytes || len(b.Rows) > watchObservationLimit) {
		clear(raw)
		if e := s.spillWatchObservations(&b); e != nil {
			s.watchObservationState = "blocked"
			return
		}
		raw, err = json.Marshal(b)
	}
	defer clear(raw)
	if err != nil || !b.valid() || st.writeProtected(raw) != nil {
		s.watchObservationState = "blocked"
		return
	}
	check, err := readWatchObservations(st)
	verified, e := json.Marshal(check)
	defer clear(verified)
	if err != nil || e != nil || !bytes.Equal(verified, raw) {
		s.watchObservationState = "blocked"
		return
	}
	s.watchObservations = check
}
func (s *Server) recordWatchObservationsLocked(v monitorStatus, at time.Time, rows []watchRow) {
	if s.watchObservationState != "ready" {
		return
	}
	b := s.watchObservations
	b.Rows = append([]watchObservationPeriod{}, b.Rows...)
	b.retain(s.watchBook.Entries, at)
	changed := false
	for _, r := range rows {
		if r.Observation == nil || r.RunID != v.LastRunID || r.AcquiredAt == nil || !r.AcquiredAt.Equal(at) {
			continue
		}
		o := r.Observation
		p := watchObservationPeriod{Scope: watchHistoryScope{r.Profile.WatchIdentity, r.Profile.TargetID, watchRuleRevision(r.Profile, s.watchBook.Revision)}, Session: v.SessionID, Cycle: v.Cycles, First: at, Last: at, Samples: 1, Connectivity: o.Connectivity, BandMatch: r.BandMatch, APMatch: r.APMatch}
		p.ExpectedBands = append([]string(nil), r.Profile.Bands...)
		p.ExpectedAP = r.Profile.PreferredAP
		p.BandPolicy = r.Profile.BandPolicy
		p.APPolicy = r.Profile.APPolicy
		if p.Connectivity == "online" && o.State == "observed" && aliasID.MatchString(o.APID) {
			p.AP = o.APID
			switch o.Band {
			case "2.4 GHz", "5 GHz", "6 GHz", "LAN":
				p.Band = o.Band
			}
			if o.Medium == "LAN" {
				p.Band = "LAN"
			}
		}
		if p.AP != "" && o.Medium == "WLAN" {
			var count int
			var val float64
			for _, f := range o.Fields {
				if (f.Field == "tx_rcpi" || f.Field == "rx_rcpi") && f.Direction == "client_to_ap" && f.Unit == "dBm" && f.Source == "mesh_json" && f.State == "reported" && f.At.Equal(at) {
					count++
					n, err := strconv.ParseFloat(f.Value, 64)
					if err != nil || math.IsNaN(n) || n < -120 || n > 0 {
						count++
						continue
					}
					val = n
				}
			}
			if count == 1 {
				p.SignalSamples, p.SignalMin, p.SignalMax = 1, val, val
			}
		}
		if !p.valid() {
			continue
		}
		b.add(p, time.Duration(v.IntervalSeconds+75)*time.Second)
		changed = true
	}
	if changed {
		s.saveWatchObservationsLocked(b)
	}
}

func (s *Server) interruptWatchObservationsLocked(identity discovery.WatchIdentity, target string) {
	if s.watchObservationState != "ready" {
		return
	}
	b := s.watchObservations
	b.Rows = append([]watchObservationPeriod{}, b.Rows...)
	for i := len(b.Rows) - 1; i >= 0; i-- {
		p := &b.Rows[i]
		if p.Scope.WatchIdentity == identity && p.Scope.TargetID == target {
			p.Boundary = true
			s.saveWatchObservationsLocked(b)
			return
		}
	}
}
