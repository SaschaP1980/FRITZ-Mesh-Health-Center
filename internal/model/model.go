// Package model defines discovery evidence independently of IO and presentation.
package model

import "time"

type Status string

const (
	Unknown      Status = "unknown"
	Advertised   Status = "advertised"
	VerifiedRead Status = "verified_read"
	Unsupported  Status = "unsupported"
	Inaccessible Status = "inaccessible"
	Error        Status = "error"
	NotTested    Status = "not_tested"
)

type InterfaceContext struct {
	ID             string   `json:"id"`
	RadioIDs       []string `json:"radio_ids,omitempty"`
	Mode           string   `json:"mode"`
	Band           string   `json:"band"`
	ChannelContext string   `json:"channel_context"`
}

// AuthDiagnostic holds fixed classifications only, never raw headers or secrets.
type AuthDiagnostic struct {
	Outcome           string `json:"outcome"`
	InitialHTTPStatus int    `json:"initial_http_status,omitempty"`
	FinalHTTPStatus   int    `json:"final_http_status,omitempty"`
	Scheme            string `json:"scheme,omitempty"`
	Algorithm         string `json:"algorithm,omitempty"`
	QOP               string `json:"qop,omitempty"`
	RetryAttempted    bool   `json:"retry_attempted"`
	SOAPFaultCode     int    `json:"soap_fault_code,omitempty"`
}

type Capability struct {
	Service        string            `json:"service"`
	Action         string            `json:"action"`
	Field          string            `json:"field,omitempty"`
	Source         string            `json:"source,omitempty"`
	Instance       string            `json:"instance,omitempty"`
	Text           *string           `json:"text,omitempty"`
	Limits         string            `json:"limits,omitempty"`
	Status         Status            `json:"status"`
	Value          *float64          `json:"value,omitempty"`
	Unit           string            `json:"unit,omitempty"`
	Direction      string            `json:"direction,omitempty"`
	ObservedAt     time.Time         `json:"observed_at"`
	ErrorClass     string            `json:"error_class,omitempty"`
	EvidenceRef    string            `json:"evidence_ref,omitempty"`
	PeerID         string            `json:"peer_id,omitempty"`
	LinkMedium     string            `json:"link_medium,omitempty"`
	Interface      *InterfaceContext `json:"interface,omitempty"`
	Authentication *AuthDiagnostic   `json:"authentication,omitempty"`
}

type Device struct {
	ID             string          `json:"id"`
	Model          string          `json:"model"`
	Firmware       string          `json:"firmware"`
	Role           string          `json:"role"`
	Reachability   Status          `json:"reachability"`
	ParentID       string          `json:"parent_id,omitempty"`
	Uplink         string          `json:"uplink"`
	ParentEvidence string          `json:"parent_evidence"`
	Capabilities   []Capability    `json:"capabilities"`
	AuthPreflight  *AuthDiagnostic `json:"auth_preflight,omitempty"`
}

type Measurement struct {
	DeviceID              string    `json:"device_id"`
	Metric                string    `json:"metric"`
	Unit                  string    `json:"unit"`
	Status                Status    `json:"status"`
	Sent                  int       `json:"sent"`
	Received              int       `json:"received"`
	Timeouts              int       `json:"timeouts"`
	Samples               []float64 `json:"samples"`
	Attempted             int       `json:"attempted"`
	Errors                int       `json:"errors"`
	LossPercent           *float64  `json:"loss_percent,omitempty"`
	MeanRTT               *float64  `json:"mean_rtt_ms,omitempty"`
	MeanAdjacentVariation *float64  `json:"mean_adjacent_variation_ms,omitempty"`
	StartedAt             time.Time `json:"started_at"`
	EndedAt               time.Time `json:"ended_at"`
}

type TargetScope struct {
	Authorization               string `json:"authorization,omitempty"`
	Confirmed                   bool   `json:"confirmed"`
	Requested                   int    `json:"requested"`
	Attempted                   int    `json:"attempted"`
	MeshSnapshotAvailable       bool   `json:"mesh_snapshot_available"`
	MeshMembers                 int    `json:"mesh_members"`
	DirectlyVerifiedMeshMembers int    `json:"directly_verified_mesh_members"`
}

type ProbeParameters struct {
	Enabled      bool `json:"enabled"`
	Count        int  `json:"count"`
	IntervalMS   int  `json:"interval_ms"`
	TimeoutMS    int  `json:"timeout_ms"`
	PayloadBytes int  `json:"payload_bytes"`
}

// TargetAttempt associates an attempt with a snapshot candidate, without
// identifying an unauthenticated endpoint as that physical device.
type TargetAttempt struct {
	Index            int    `json:"index"`
	DeviceID         string `json:"device_id"`
	CandidateID      string `json:"candidate_id,omitempty"`
	IdentityEvidence string `json:"identity_evidence"`
	TR064Status      Status `json:"tr064_status"`
	ErrorClass       string `json:"error_class,omitempty"`
	ProbeStatus      Status `json:"probe_status"`
}

type MeasurementContext struct {
	SourceTarget int    `json:"source_target"`
	Medium       string `json:"medium"`
	Provenance   string `json:"provenance,omitempty"`
}

// ThroughputResult separates socket writes from aggregate device counters.
// Neither is a verified per-flow receiver goodput or a maximum path capacity.
type ThroughputResult struct {
	Outcome                string   `json:"outcome"`
	Port                   int      `json:"port"`
	MaxBytes               uint64   `json:"max_bytes"`
	MaxSeconds             int      `json:"max_seconds"`
	BytesWritten           uint64   `json:"bytes_written"`
	WriteSeconds           float64  `json:"write_seconds,omitempty"`
	SenderKbitS            *float64 `json:"sender_kbit_s,omitempty"`
	ReceiverDeltaBytes     *uint64  `json:"receiver_delta_bytes,omitempty"`
	ReceiverWindowSeconds  float64  `json:"receiver_window_seconds,omitempty"`
	ReceiverAggregateKbitS *float64 `json:"receiver_aggregate_kbit_s,omitempty"`
	ReceiverEvidence       string   `json:"receiver_evidence"`
}

type Report struct {
	SchemaVersion           int                `json:"schema_version"`
	RunID                   string             `json:"run_id"`
	ToolVersion             string             `json:"tool_version"`
	SourceCommit            string             `json:"source_commit"`
	StartedAt               time.Time          `json:"started_at"`
	EndedAt                 time.Time          `json:"ended_at"`
	CompletionStatus        string             `json:"completion_status"`
	Devices                 []Device           `json:"devices"`
	Measurements            []Measurement      `json:"measurements"`
	Limitations             []string           `json:"limitations"`
	MeshSchema              string             `json:"mesh_schema,omitempty"`
	TargetScope             TargetScope        `json:"target_scope"`
	ProbeParameters         ProbeParameters    `json:"probe_parameters"`
	MeshSchemaCompatibility string             `json:"mesh_schema_compatibility,omitempty"`
	TargetAttempts          []TargetAttempt    `json:"target_attempts,omitempty"`
	MeasurementContext      MeasurementContext `json:"measurement_context"`
	RunKind                 string             `json:"run_kind"`
	Throughput              *ThroughputResult  `json:"throughput,omitempty"`
}
