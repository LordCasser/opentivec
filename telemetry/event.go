// Package telemetry defines the privacy-preserving event contract shared between
// online visitor identification and offline model training.
package telemetry

import (
	"time"

	"github.com/yaklang/opentivec/fingerprint"
)

// CurrentVersion is the current schema version for telemetry Event records.
const CurrentVersion = 1

// EventKind identifies the lifecycle event recorded in an Event envelope.
type EventKind string

const (
	KindFinger    EventKind = "finger"
	KindRecover   EventKind = "recover"
	KindTwinSplit EventKind = "twin_split"
	KindDecision  EventKind = "decision"
	KindBan       EventKind = "ban"
	KindLift      EventKind = "lift"
)

// IsFeedbackKind reports whether kind carries supervision feedback (recover, twin_split, ban, lift)
// that must be prioritized over high-volume background observations.
func IsFeedbackKind(kind EventKind) bool {
	switch kind {
	case KindRecover, KindTwinSplit, KindBan, KindLift:
		return true
	default:
		return false
	}
}

// Event is a single JSONL-serializable lifecycle record emitted by the online engine.
// Raw tokens, cookies, IPs, and raw user identifiers are never stored in Event payloads.
type Event struct {
	Version int       `json:"version"`
	ID      string    `json:"id,omitempty"`
	Kind    EventKind `json:"kind"`
	Time    time.Time `json:"time"`
	Owner   string    `json:"owner"`

	Finger    *FingerEvent    `json:"finger,omitempty"`
	Recover   *RecoverEvent   `json:"recover,omitempty"`
	TwinSplit *TwinSplitEvent `json:"twin_split,omitempty"`
	Decision  *DecisionEvent  `json:"decision,omitempty"`
	Ban       *BanEvent       `json:"ban,omitempty"`
	Lift      *LiftEvent      `json:"lift,omitempty"`
}

// DigestRef identifies a digested visitor attribute without display labels or raw PII/IP strings.
type DigestRef struct {
	Kind   string `json:"kind"`
	Digest string `json:"digest"`
	Linked bool   `json:"linked,omitempty"`
}

// RiskFeatures captures the 13 point-in-time entity risk primitives observed at decision or ban time.
type RiskFeatures struct {
	ChurnCount          int     `json:"churn_count,omitempty"`
	CanvasNoise         bool    `json:"canvas_noise,omitempty"`
	EnvMismatch         bool    `json:"env_mismatch,omitempty"`
	FeatureMissingRate  float64 `json:"feature_missing_rate,omitempty"`
	LinkedAccounts      int     `json:"linked_accounts,omitempty"`
	LinkedIPs           int     `json:"linked_ips,omitempty"`
	NewIdentityOnBusyIP bool    `json:"new_identity_on_busy_ip,omitempty"`
	PriorBans           int     `json:"prior_bans,omitempty"`
	WorkerMismatch      bool    `json:"worker_mismatch,omitempty"`
	ProtoTamper         bool    `json:"proto_tamper,omitempty"`
	HeaderMismatch      bool    `json:"header_mismatch,omitempty"`
	TLSMismatch         bool    `json:"tls_mismatch,omitempty"`
	BotCadence          bool    `json:"bot_cadence,omitempty"`
}

// FingerEvent records one scoped fingerprint observation bound to a device and credential instance.
type FingerEvent struct {
	DeviceDigest string               `json:"device_digest"`
	TokenDigest  string               `json:"token_digest,omitempty"`
	Source       string               `json:"source,omitempty"`
	Probation    bool                 `json:"probation,omitempty"`
	Features     fingerprint.Features `json:"features"`
	Churn        int                  `json:"churn,omitempty"`
}

// RecoverEvent records the baseline Candidate fingerprint and incoming Current fingerprint
// matched during a fingerprint-based device recovery, keyed by the newly issued TokenDigest.
type RecoverEvent struct {
	DeviceDigest string               `json:"device_digest"`
	TokenDigest  string               `json:"token_digest"`
	Candidate    fingerprint.Features `json:"candidate"`
	Current      fingerprint.Features `json:"current"`
	Account      bool                 `json:"account,omitempty"`
}

// TwinSplitEvent records that a previously issued credential (OldDeviceDigest, OldTokenDigest)
// conflicted with an established or earlier credential and was split into (NewDeviceDigest, NewTokenDigest).
type TwinSplitEvent struct {
	OldDeviceDigest string `json:"old_device_digest"`
	OldTokenDigest  string `json:"old_token_digest,omitempty"`
	NewDeviceDigest string `json:"new_device_digest"`
	NewTokenDigest  string `json:"new_token_digest"`
}

// DecisionEvent records an evaluated request's digested identifiers and point-in-time risk primitives.
type DecisionEvent struct {
	DeviceDigest string       `json:"device_digest,omitempty"`
	TokenDigest  string       `json:"token_digest,omitempty"`
	Identifiers  []DigestRef  `json:"identifiers,omitempty"`
	Allowed      bool         `json:"allowed"`
	Exempt       bool         `json:"exempt,omitempty"`
	SharedNet    bool         `json:"shared_net,omitempty"`
	BusyEgress   bool         `json:"busy_egress,omitempty"`
	Signals      []string     `json:"signals,omitempty"`
	Risk         RiskFeatures `json:"risk"`
	RiskScore    float64      `json:"risk_score,omitempty"`
}

// BanEvent records an enforced ban entity, its digested identifiers, and optional point-in-time trigger features.
type BanEvent struct {
	Scope       string        `json:"scope"`
	EntityID    string        `json:"entity_id"`
	Source      string        `json:"source,omitempty"`
	Reason      string        `json:"reason,omitempty"`
	Identifiers []DigestRef   `json:"identifiers,omitempty"`
	Trigger     *RiskFeatures `json:"trigger,omitempty"`
}

// LiftEvent records an administrative or operational ban lift, explicitly distinguishing
// confirmed false positives from routine policy or expiry adjustments.
type LiftEvent struct {
	Scope         string `json:"scope"`
	EntityID      string `json:"entity_id"`
	Reason        string `json:"reason,omitempty"`
	FalsePositive bool   `json:"false_positive,omitempty"`
}
