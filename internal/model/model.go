// Package model defines discovery evidence independently of IO and presentation.
package model

import "time"

type Status string

const (
	Unknown Status = "unknown"
	Advertised Status = "advertised"
	VerifiedRead Status = "verified_read"
	Unsupported Status = "unsupported"
	Inaccessible Status = "inaccessible"
	Error Status = "error"
	NotTested Status = "not_tested"
)

type Capability struct {
	Service string `json:"service"`
	Action string `json:"action"`
	Field string `json:"field,omitempty"`
	Status Status `json:"status"`
	Value *float64 `json:"value,omitempty"`
	Unit string `json:"unit,omitempty"`
	Direction string `json:"direction,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
	ErrorClass string `json:"error_class,omitempty"`
}

type Device struct {
	ID string `json:"id"`
	Model string `json:"model"`
	Firmware string `json:"firmware"`
	Role string `json:"role"`
	Reachability Status `json:"reachability"`
	ParentID string `json:"parent_id,omitempty"`
	Uplink string `json:"uplink"`
	Capabilities []Capability `json:"capabilities"`
}

type Measurement struct {
	DeviceID string `json:"device_id"`
	Metric string `json:"metric"`
	Unit string `json:"unit"`
	Status Status `json:"status"`
	Sent int `json:"sent"`
	Received int `json:"received"`
	Timeouts int `json:"timeouts"`
	Samples []float64 `json:"samples"`
	StartedAt time.Time `json:"started_at"`
	EndedAt time.Time `json:"ended_at"`
}

type Report struct {
	SchemaVersion int `json:"schema_version"`
	RunID string `json:"run_id"`
	ToolVersion string `json:"tool_version"`
	SourceCommit string `json:"source_commit"`
	StartedAt time.Time `json:"started_at"`
	EndedAt time.Time `json:"ended_at"`
	CompletionStatus string `json:"completion_status"`
	Devices []Device `json:"devices"`
	Measurements []Measurement `json:"measurements"`
	Limitations []string `json:"limitations"`
}
