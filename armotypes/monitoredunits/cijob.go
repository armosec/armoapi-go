package monitoredunits

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/armosec/armoapi-go/armotypes"
)

// Types for the ci-job unit: one CI job on a runner pod in Kubernetes, such as
// an ARC runner. Wire contract: docs/features/monitored-units.md.

// UnitKindCIJob is one CI job on a runner pod in Kubernetes. Unit.ID is
// "<pod UID>/job/<worker start time>", the start time in decimal nanoseconds
// since boot, so a job keeps its ID across a sensor restart; a consumer stores
// it and does not need to parse it. Unit.StartedAt is when the job started.
// Unit.Attributes is a CIJobAttributes.
//
// A ci-job entry carries no Entry.CI: the job's environment is not trusted, and
// the runner is identified by its pod. A message with a ci-job entry must have
// a ClusterName (see Validate).
const UnitKindCIJob UnitKind = "ci-job"

// CIJobAttributes is Unit.Attributes for UnitKindCIJob.
type CIJobAttributes struct {
	// PodName, Namespace and PodUID name the runner pod of the job.
	PodName   string `json:"podName"`
	Namespace string `json:"namespace"`
	PodUID    string `json:"podUID"`
	// JobState is CIJobStateRunning on a start entry. On a stop entry it is
	// CIJobStateEnded when the sensor saw the job end, otherwise
	// CIJobStateUnknown.
	JobState armotypes.CIJobState `json:"jobState,omitempty"`
}

// CIJobUnitID builds the Unit.ID of a ci-job unit from the runner pod's UID
// and the start time of the job's worker process, in nanoseconds since boot.
func CIJobUnitID(podUID string, workerStartNs uint64) string {
	return fmt.Sprintf("%s/job/%d", podUID, workerStartNs)
}

// NewCIJobUnit builds the unit of a ci-job entry.
func NewCIJobUnit(id string, startedAt time.Time, attrs CIJobAttributes) (Unit, error) {
	raw, err := json.Marshal(attrs)
	if err != nil {
		return Unit{}, fmt.Errorf("encode ci-job attributes: %w", err)
	}
	return Unit{Kind: UnitKindCIJob, ID: id, StartedAt: &startedAt, Attributes: raw}, nil
}

// CIJobAttributes decodes the attributes of a UnitKindCIJob unit. It returns an
// error for another kind, and for a unit with no attributes, also when the
// attributes are a JSON null.
func (u Unit) CIJobAttributes() (*CIJobAttributes, error) {
	if u.Kind != UnitKindCIJob {
		return nil, fmt.Errorf("unit kind is %q, not %q", u.Kind, UnitKindCIJob)
	}
	if len(u.Attributes) == 0 {
		return nil, fmt.Errorf("unit %q has no attributes", u.ID)
	}
	var attrs *CIJobAttributes
	if err := json.Unmarshal(u.Attributes, &attrs); err != nil {
		return nil, fmt.Errorf("decode ci-job attributes: %w", err)
	}
	if attrs == nil {
		return nil, fmt.Errorf("unit %q has no attributes", u.ID)
	}
	return attrs, nil
}

var (
	// ErrCIJobWithoutCluster: a message with a ci-job entry has no ClusterName.
	ErrCIJobWithoutCluster = errors.New("ci-job entry in a message without clusterName")
	// ErrCIJobWithCI: a ci-job entry carries a ci block.
	ErrCIJobWithCI = errors.New("ci-job entry carries a ci block")
)

// Validate checks the rules of the contract that tie fields of a message
// together. Today these are the ci-job rules: a message with a ci-job entry has
// a ClusterName, and a ci-job entry carries no CI. Decoding never rejects a
// message, and a consumer decides what to do with one that fails.
func (m *Message) Validate() error {
	for i, e := range m.Entries {
		if e.Unit.Kind != UnitKindCIJob {
			continue
		}
		if m.ClusterName == "" {
			return fmt.Errorf("entry %d (%s): %w", i, e.Unit.ID, ErrCIJobWithoutCluster)
		}
		if e.CI != nil {
			return fmt.Errorf("entry %d (%s): %w", i, e.Unit.ID, ErrCIJobWithCI)
		}
	}
	return nil
}
