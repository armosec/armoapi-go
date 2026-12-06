package monitoredunits

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/armosec/armoapi-go/armotypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The ci-job golden files are the examples of the ci-job part of the contract's
// ARC section.
func TestCIJobGoldenRoundTrip(t *testing.T) {
	for _, name := range []string{"ci_job_start.json", "ci_job_stop.json"} {
		t.Run(name, func(t *testing.T) {
			golden := readGolden(t, name)
			var msg Message
			require.NoError(t, json.Unmarshal(golden, &msg))
			require.NoError(t, msg.Validate())
			out, err := json.Marshal(msg)
			require.NoError(t, err)
			assert.JSONEq(t, string(golden), string(out))
		})
	}
}

func TestDecodeCIJobStartAndStop(t *testing.T) {
	var start Message
	require.NoError(t, json.Unmarshal(readGolden(t, "ci_job_start.json"), &start))
	require.Len(t, start.Entries, 1)
	e := start.Entries[0]
	assert.Equal(t, EntryTypeStart, e.Type)
	assert.Equal(t, ReasonUnitStarted, e.Reason)
	assert.Equal(t, UnitKindCIJob, e.Unit.Kind)
	assert.Equal(t, "7f3e9c1a-5a0e-4c52-9d0b-1f2a3b4c5d6e/job/912345678901234", e.Unit.ID)
	require.NotNil(t, e.Unit.StartedAt)
	assert.Equal(t, time.Date(2026, 12, 3, 10, 0, 1, 0, time.UTC), *e.Unit.StartedAt)
	assert.Nil(t, e.CI, "a ci-job entry carries no ci block")
	attrs, err := e.Unit.CIJobAttributes()
	require.NoError(t, err)
	assert.Equal(t, CIJobAttributes{
		PodName:   "arc-k8s-test-runner-6qn6k",
		Namespace: "arc-runners",
		PodUID:    "7f3e9c1a-5a0e-4c52-9d0b-1f2a3b4c5d6e",
		JobState:  armotypes.CIJobStateRunning,
	}, *attrs)
	_, err = e.Unit.K8sPodAttributes()
	assert.Error(t, err, "a ci-job unit is not a k8s-pod unit")

	var stop Message
	require.NoError(t, json.Unmarshal(readGolden(t, "ci_job_stop.json"), &stop))
	e = stop.Entries[0]
	assert.Equal(t, EntryTypeStop, e.Type)
	assert.Equal(t, ReasonUnitEnded, e.Reason)
	require.NotNil(t, e.MonitoredUntil)
	attrs, err = e.Unit.CIJobAttributes()
	require.NoError(t, err)
	assert.Equal(t, armotypes.CIJobStateEnded, attrs.JobState)
}

func TestNewCIJobUnit(t *testing.T) {
	id := CIJobUnitID("pod-uid-1", 912345678901234)
	assert.Equal(t, "pod-uid-1/job/912345678901234", id)

	started := time.Date(2026, 12, 3, 10, 0, 1, 0, time.UTC)
	u, err := NewCIJobUnit(id, started, CIJobAttributes{PodName: "p", Namespace: "n", PodUID: "pod-uid-1", JobState: armotypes.CIJobStateUnknown})
	require.NoError(t, err)
	assert.Equal(t, UnitKindCIJob, u.Kind)
	assert.Equal(t, id, u.ID)
	require.NotNil(t, u.StartedAt)
	assert.Equal(t, started, *u.StartedAt)
	assert.JSONEq(t, `{"podName":"p","namespace":"n","podUID":"pod-uid-1","jobState":"unknown"}`, string(u.Attributes))
}

func TestCIJobAttributesErrors(t *testing.T) {
	pod := Unit{Kind: UnitKindK8sPod, ID: "p", Attributes: json.RawMessage(`{}`)}
	_, err := pod.CIJobAttributes()
	assert.Error(t, err)

	empty := Unit{Kind: UnitKindCIJob, ID: "j"}
	_, err = empty.CIJobAttributes()
	assert.Error(t, err)

	null := Unit{Kind: UnitKindCIJob, ID: "j", Attributes: json.RawMessage(`null`)}
	_, err = null.CIJobAttributes()
	assert.Error(t, err)
}

func TestValidateCIJob(t *testing.T) {
	ciJob := Entry{Type: EntryTypeStart, Reason: ReasonUnitStarted, Unit: Unit{Kind: UnitKindCIJob, ID: "u/job/1"}}

	t.Run("ci-job without clusterName is rejected", func(t *testing.T) {
		msg := Message{Entries: []Entry{ciJob}}
		assert.ErrorIs(t, msg.Validate(), ErrCIJobWithoutCluster)
	})

	t.Run("ci-job golden file without clusterName is rejected", func(t *testing.T) {
		var msg Message
		require.NoError(t, json.Unmarshal(readGolden(t, "ci_job_start.json"), &msg))
		msg.ClusterName = ""
		assert.ErrorIs(t, msg.Validate(), ErrCIJobWithoutCluster)
	})

	t.Run("ci-job with a ci block is rejected", func(t *testing.T) {
		withCI := ciJob
		withCI.CI = &armotypes.CIIdentity{Provider: armotypes.CIProviderGitHub}
		msg := Message{ClusterName: "c", Entries: []Entry{withCI}}
		assert.ErrorIs(t, msg.Validate(), ErrCIJobWithCI)
	})

	t.Run("other kinds keep their rules", func(t *testing.T) {
		// A host-job message has no cluster and carries ci; validation leaves it alone.
		for _, name := range []string{"host_job_launch.json", "host_job_start.json", "host_job_report.json", "start_entry.json", "periodic_list_with_stop.json", "periodic_list_only.json"} {
			var msg Message
			require.NoError(t, json.Unmarshal(readGolden(t, name), &msg))
			assert.NoError(t, msg.Validate(), name)
		}
	})
}
