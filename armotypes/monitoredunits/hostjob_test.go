package monitoredunits

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/armosec/armoapi-go/armotypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The host-job golden files are based on the examples of section 16 of the wire
// contract, with other values (a degraded signal, an exited sensor) for coverage.
func TestHostJobGoldenRoundTrip(t *testing.T) {
	for _, name := range []string{"host_job_launch.json", "host_job_start.json", "host_job_report.json"} {
		t.Run(name, func(t *testing.T) {
			golden := readGolden(t, name)
			var msg Message
			require.NoError(t, json.Unmarshal(golden, &msg))
			out, err := json.Marshal(msg)
			require.NoError(t, err)
			assert.JSONEq(t, string(golden), string(out))
		})
	}
}

func TestDecodeHostJobLaunch(t *testing.T) {
	var msg Message
	require.NoError(t, json.Unmarshal(readGolden(t, "host_job_launch.json"), &msg))

	assert.Equal(t, SenderAction, msg.Sender)
	assert.Empty(t, msg.ClusterName)
	require.Len(t, msg.Entries, 1)
	e := msg.Entries[0]
	assert.Equal(t, EntryTypeLaunch, e.Type)
	assert.Equal(t, ReasonStarting, e.Reason)
	assert.Equal(t, UnitKindHostJob, e.Unit.Kind)
	require.NotNil(t, e.LaunchedAt)
	assert.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), *e.LaunchedAt)
	require.NotNil(t, e.Action)
	assert.Equal(t, "v1.0.0", e.Action.Version)
	assert.Equal(t, "0123456789abcdef0123456789abcdef01234567", e.Action.Ref)
	assert.Nil(t, e.Sensor)

	require.NotNil(t, e.CI)
	assert.Equal(t, armotypes.CIProviderGitHub, e.CI.Provider)
	gh := e.CI.GitHub
	require.NotNil(t, gh)
	assert.Equal(t, int64(123456), gh.RepositoryID)
	assert.Equal(t, int64(9912), gh.RunID)
	assert.Equal(t, 1, gh.Attempt)
	assert.Equal(t, "GitHub Actions 1000000001", gh.RunnerName)
	assert.Equal(t, int64(55501), gh.CheckRunID)
	assert.Equal(t, "build", gh.Job)
	assert.Equal(t, "example-org/example-repo", gh.Repository)
	assert.Equal(t, "example-org/example-repo/.github/workflows/ci.yml@refs/heads/main", gh.WorkflowRef)
	assert.Equal(t, "push", gh.EventName)
	assert.Equal(t, "refs/heads/main", gh.Ref)
	assert.Equal(t, "89abcdef0123456789abcdef0123456789abcdef", gh.SHA)
	assert.Equal(t, int64(1001), gh.ActorID)
	assert.Equal(t, armotypes.RunnerEnvironmentGitHubHosted, gh.RunnerEnvironment)
}

func TestDecodeHostJobStartAttributes(t *testing.T) {
	var msg Message
	require.NoError(t, json.Unmarshal(readGolden(t, "host_job_start.json"), &msg))

	assert.Equal(t, SenderAgent, msg.Sender)
	assert.Equal(t, int64(1), msg.Sequence)
	require.Len(t, msg.Entries, 1)
	e := msg.Entries[0]
	assert.Equal(t, EntryTypeStart, e.Type)

	attrs, err := e.Unit.HostJobAttributes()
	require.NoError(t, err)
	assert.Equal(t, "6.8.0-1017-azure", attrs.KernelRelease)
	assert.Equal(t, "ubuntu", attrs.OSID)
	assert.Equal(t, "22.04", attrs.OSVersion)
	assert.Equal(t, ArchX64, attrs.Arch)
	assert.Equal(t, "ubuntu22", attrs.ImageOS)
	assert.Equal(t, "20261124.1", attrs.ImageVersion)
	assert.Equal(t, DeliveryModeBinary, attrs.DeliveryMode)
	assert.Equal(t, SignalOK, attrs.Signals[SignalExec])
	assert.Equal(t, SignalOK, attrs.Signals[SignalOpen])
	assert.Equal(t, SignalOK, attrs.Signals[SignalConnect])
	assert.Equal(t, SignalDegraded, attrs.Signals[SignalDNS])
	require.NotNil(t, attrs.SignalsCheckedAt)

	_, err = e.Unit.K8sPodAttributes()
	assert.Error(t, err, "a host-job unit is not a k8s-pod unit")
}

func TestDecodeHostJobReport(t *testing.T) {
	var msg Message
	require.NoError(t, json.Unmarshal(readGolden(t, "host_job_report.json"), &msg))

	e := msg.Entries[0]
	assert.Equal(t, EntryTypeReport, e.Type)
	assert.Equal(t, ReasonJobEnd, e.Reason)
	require.NotNil(t, e.ReportedAt)
	require.NotNil(t, e.Sensor)
	assert.Equal(t, SensorStateExited, e.Sensor.State)
	require.NotNil(t, e.Sensor.ExitCode, "exit code 0 must survive: it is a pointer")
	assert.Equal(t, 0, *e.Sensor.ExitCode)
	assert.Equal(t, SensorReasonExited, e.Sensor.Reason)
	require.NotNil(t, e.Sensor.LastStatusAt)
}

func TestNewHostJobUnit(t *testing.T) {
	started := time.Date(2026, 12, 1, 9, 59, 58, 0, time.UTC)
	u, err := NewHostJobUnit("github:1:2:1:r:00", started, HostJobAttributes{KernelRelease: "7.0.0-1020-azure", Arch: ArchArm64})
	require.NoError(t, err)
	assert.Equal(t, UnitKindHostJob, u.Kind)
	assert.Equal(t, "github:1:2:1:r:00", u.ID)
	require.NotNil(t, u.StartedAt)
	assert.Equal(t, started, *u.StartedAt)

	attrs, err := u.HostJobAttributes()
	require.NoError(t, err)
	assert.Equal(t, "7.0.0-1020-azure", attrs.KernelRelease)
	assert.Equal(t, ArchArm64, attrs.Arch)
	// Optional fields are not sent when empty.
	assert.JSONEq(t, `{"kernelRelease":"7.0.0-1020-azure","arch":"arm64"}`, string(u.Attributes))
}

func TestHostJobAttributesErrors(t *testing.T) {
	pod := Unit{Kind: UnitKindK8sPod, ID: "p", Attributes: json.RawMessage(`{}`)}
	_, err := pod.HostJobAttributes()
	assert.Error(t, err)

	stop := Unit{Kind: UnitKindHostJob, ID: "j"}
	_, err = stop.HostJobAttributes()
	assert.Error(t, err)

	null := Unit{Kind: UnitKindHostJob, ID: "j", Attributes: json.RawMessage(`null`)}
	_, err = null.HostJobAttributes()
	assert.Error(t, err)
}

// Unknown signal keys and values, and unknown sensor states, are kept: a new
// signal is a new key (contract 16.3), and the consumer stores what it does not know.
func TestHostJobUnknownValuesSurvive(t *testing.T) {
	raw := `{"kernelRelease":"x","signals":{"exec":"ok","ptrace":"partial"}}`
	u := Unit{Kind: UnitKindHostJob, ID: "j", Attributes: json.RawMessage(raw)}
	attrs, err := u.HostJobAttributes()
	require.NoError(t, err)
	assert.Equal(t, SignalState("partial"), attrs.Signals["ptrace"])

	var e Entry
	require.NoError(t, json.Unmarshal([]byte(`{"type":"report","reason":"job-end","unit":{"kind":"host-job","id":"j"},"sensor":{"state":"paused"}}`), &e))
	assert.Equal(t, SensorState("paused"), e.Sensor.State)
}

// Messages of phase 1 (no sender, no host-job fields) decode and encode as before.
func TestOldMessagesHaveNoNewFields(t *testing.T) {
	for _, name := range []string{"start_entry.json", "periodic_list_with_stop.json", "periodic_list_only.json"} {
		var msg Message
		require.NoError(t, json.Unmarshal(readGolden(t, name), &msg))
		assert.Empty(t, msg.Sender)
		assert.Zero(t, msg.Sequence)
		assert.Zero(t, msg.EventsDropped)
		out, err := json.Marshal(msg)
		require.NoError(t, err)
		for _, key := range []string{`"sender"`, `"sequence"`, `"eventsDropped"`, `"launchedAt"`, `"reportedAt"`, `"action"`, `"sensor"`, `"error"`} {
			assert.NotContains(t, string(out), key, name)
		}
	}
}

// The old GitHub CI block (four fields) still decodes, and the new fields stay empty.
func TestOldGitHubCIIdentityDecodes(t *testing.T) {
	var ci armotypes.CIIdentity
	require.NoError(t, json.Unmarshal([]byte(`{"provider":"github","github":{"runnerName":"r1","runId":5,"attempt":2,"job":"build"}}`), &ci))
	require.NotNil(t, ci.GitHub)
	assert.Equal(t, "r1", ci.GitHub.RunnerName)
	assert.Zero(t, ci.GitHub.RepositoryID)
	assert.Zero(t, ci.GitHub.CheckRunID)
	assert.Empty(t, ci.GitHub.RunnerEnvironment)
	out, err := json.Marshal(ci)
	require.NoError(t, err)
	assert.JSONEq(t, `{"provider":"github","github":{"runnerName":"r1","runId":5,"attempt":2,"job":"build"}}`, string(out))
}
