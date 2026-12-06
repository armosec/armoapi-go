package monitoredunits

import (
	"encoding/json"
	"fmt"
	"time"
)

// Types for the host-job unit: one CI job on a host outside Kubernetes, such as
// a GitHub-hosted runner. Wire contract: docs/features/monitored-units.md.

// UnitKindHostJob is one CI job on a host outside Kubernetes. Unit.ID is an
// opaque string, unique per job run; a consumer never parses it. Unit.Attributes
// is a HostJobAttributes. Every host-job entry carries Entry.CI.
const UnitKindHostJob UnitKind = "host-job"

// Sender says who sent a message. Empty means the agent.
type Sender string

const (
	SenderAgent Sender = "agent"
	// SenderAction is the CI step that starts the sensor. Its messages are never
	// an agent run: they only add launch and report facts to a unit.
	SenderAction Sender = "action"
)

const (
	// EntryTypeLaunch: the action is about to start the sensor, or skipped it.
	// Sent by the action only.
	EntryTypeLaunch EntryType = "launch"
	// EntryTypeReport: the action's end-of-job report on the sensor. Sent by the
	// action only.
	EntryTypeReport EntryType = "report"
)

const (
	// Launch reasons, set by the action.

	// ReasonStarting: the action starts the sensor now.
	ReasonStarting Reason = "starting"
	// ReasonSkippedUnsupported: the runner is not supported.
	ReasonSkippedUnsupported Reason = "skipped-unsupported"
	// ReasonSkippedDisabled: the workflow turned the sensor off.
	ReasonSkippedDisabled Reason = "skipped-disabled"

	// Report reason, set by the action.

	// ReasonJobEnd: the report at the end of the job.
	ReasonJobEnd Reason = "job-end"

	// Stop reason, set by the sensor.

	// ReasonSensorError: a fatal error inside the sensor, or its probes were
	// detached. Entry.Error carries a short code.
	ReasonSensorError Reason = "sensor-error"
)

// Arch is the CPU type of the host, normalised by the sensor.
type Arch string

const (
	ArchX64   Arch = "x64"
	ArchArm64 Arch = "arm64"
)

// DeliveryMode is how the action started the sensor. A plain string: a consumer
// keeps a value it does not know.
type DeliveryMode string

const (
	// DeliveryModeBinary: the sensor binary, started with sudo, or through the
	// Docker socket launcher in a container: job. The only delivery way in
	// phase 3a.
	DeliveryModeBinary DeliveryMode = "binary"
	// DeliveryModeImage is reserved for a later image delivery. Not sent in
	// phase 3a.
	DeliveryModeImage DeliveryMode = "image"
)

// SignalState is the result of the sensor's self-test for one required signal.
type SignalState string

const (
	// SignalOK: the sensor saw its own marker event of that kind.
	SignalOK SignalState = "ok"
	// SignalMissing: it did not.
	SignalMissing SignalState = "missing"
	// SignalDegraded: the probe loaded, but the sensor knows of a loss.
	SignalDegraded SignalState = "degraded"
)

// The default required signals. A new signal is a new key; which signals are
// required is consumer configuration, not part of the wire format.
const (
	SignalExec    = "exec"
	SignalOpen    = "open"
	SignalConnect = "connect"
	SignalDNS     = "dns"
)

// HostJobAttributes is Unit.Attributes for UnitKindHostJob. Every field is
// optional: a sensor sends what it knows.
type HostJobAttributes struct {
	// KernelRelease is uname -r.
	KernelRelease string `json:"kernelRelease,omitempty"`
	// OSID and OSVersion are ID and VERSION_ID of /etc/os-release.
	OSID      string `json:"osId,omitempty"`
	OSVersion string `json:"osVersion,omitempty"`
	Arch      Arch   `json:"arch,omitempty"`
	// ImageOS and ImageVersion are the ImageOS and ImageVersion variables of the
	// job environment, set by GitHub's runner images.
	ImageOS      string `json:"imageOs,omitempty"`
	ImageVersion string `json:"imageVersion,omitempty"`
	// DeliveryMode and SensorRef come from the action: how the sensor started,
	// and the SHA-256 checksum of the sensor package that was started.
	DeliveryMode DeliveryMode `json:"deliveryMode,omitempty"`
	SensorRef    string       `json:"sensorRef,omitempty"`
	// Signals holds one key per signal of the self-test. A consumer treats an
	// absent required key as SignalMissing.
	Signals map[string]SignalState `json:"signals,omitempty"`
	// SignalsCheckedAt is when the self-test ended.
	SignalsCheckedAt *time.Time `json:"signalsCheckedAt,omitempty"`
}

// ActionInfo identifies the action that sent a launch or report entry.
type ActionInfo struct {
	Version string `json:"version,omitempty"`
	// Ref is the commit SHA of the action that ran, when known.
	Ref string `json:"ref,omitempty"`
}

// SensorState is the state of the sensor in the action's end-of-job report.
type SensorState string

const (
	SensorStateRunning      SensorState = "running"
	SensorStateExited       SensorState = "exited"
	SensorStateNeverStarted SensorState = "never-started"
	SensorStateNotLaunched  SensorState = "not-launched"
)

// Short codes for SensorReport.Reason. A plain string: a consumer keeps a code
// it does not know.
const (
	SensorReasonDockerMissing = "docker-missing"
	// SensorReasonImagePullFailed is reserved for an image delivery. Not sent in
	// phase 3a.
	SensorReasonImagePullFailed      = "image-pull-failed"
	SensorReasonBinaryDownloadFailed = "binary-download-failed"
	SensorReasonStartTimeout         = "start-timeout"
	SensorReasonProbesFailed         = "probes-failed"
	SensorReasonExited               = "sensor-exited"
	SensorReasonNoCredential         = "no-credential"
	SensorReasonUnknown              = "unknown"
)

// SensorReport is the action's end-of-job view of the sensor.
type SensorReport struct {
	State SensorState `json:"state,omitempty"`
	// ExitCode is set for SensorStateExited. A pointer, so that 0 is sent.
	ExitCode *int `json:"exitCode,omitempty"`
	// Reason is a short code for why the sensor is not running.
	Reason string `json:"reason,omitempty"`
	// LastStatusAt is the last time the sensor wrote its status file.
	LastStatusAt *time.Time `json:"lastStatusAt,omitempty"`
}

// NewHostJobUnit builds the unit of a start entry for a CI job on a host.
func NewHostJobUnit(id string, startedAt time.Time, attrs HostJobAttributes) (Unit, error) {
	raw, err := json.Marshal(attrs)
	if err != nil {
		return Unit{}, fmt.Errorf("encode host-job attributes: %w", err)
	}
	return Unit{Kind: UnitKindHostJob, ID: id, StartedAt: &startedAt, Attributes: raw}, nil
}

// HostJobAttributes decodes the attributes of a UnitKindHostJob unit. It
// returns an error for another kind, and for a unit with no attributes, also
// when the attributes are a JSON null.
func (u Unit) HostJobAttributes() (*HostJobAttributes, error) {
	if u.Kind != UnitKindHostJob {
		return nil, fmt.Errorf("unit kind is %q, not %q", u.Kind, UnitKindHostJob)
	}
	if len(u.Attributes) == 0 {
		return nil, fmt.Errorf("unit %q has no attributes", u.ID)
	}
	var attrs *HostJobAttributes
	if err := json.Unmarshal(u.Attributes, &attrs); err != nil {
		return nil, fmt.Errorf("decode host-job attributes: %w", err)
	}
	if attrs == nil {
		return nil, fmt.Errorf("unit %q has no attributes", u.ID)
	}
	return attrs, nil
}
