package armotypes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

// The ARC golden files are the examples of the contract's ARC section: one per
// job-running state. Decoding and encoding one, alone and inside an alert, must
// give the same JSON.
func TestCIIdentityARCGoldenRoundTrip(t *testing.T) {
	cases := map[string]CIJobState{
		"ci_identity_arc_before_job.json": CIJobStateBeforeJob,
		"ci_identity_arc_running.json":    CIJobStateRunning,
		"ci_identity_arc_ended.json":      CIJobStateEnded,
		"ci_identity_arc_unknown.json":    CIJobStateUnknown,
	}
	for name, state := range cases {
		t.Run(name, func(t *testing.T) {
			golden, err := os.ReadFile(filepath.Join("testdata", name))
			require.NoError(t, err)

			var ci CIIdentity
			require.NoError(t, json.Unmarshal(golden, &ci))
			assert.Equal(t, state, ci.JobState)
			out, err := json.Marshal(ci)
			require.NoError(t, err)
			assert.JSONEq(t, string(golden), string(out))

			alertJSON := `{"ci":` + string(golden) + `}`
			var alert RuntimeAlert
			require.NoError(t, json.Unmarshal([]byte(alertJSON), &alert))
			require.NotNil(t, alert.CI)
			assert.Equal(t, ci, *alert.CI)
		})
	}
}

// The job-running fields are on ci, next to provider, and not in the GitHub
// block (agreed with the hosted runners' side, 2026-12-06).
func TestCIIdentityJobFieldsAreOnCI(t *testing.T) {
	golden, err := os.ReadFile(filepath.Join("testdata", "ci_identity_arc_ended.json"))
	require.NoError(t, err)

	var top map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(golden, &top))
	for _, key := range []string{"jobState", "jobStartedAt", "jobEndedAt", "hintSource"} {
		assert.Contains(t, top, key)
	}
	var gh map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(top["github"], &gh))
	for _, key := range []string{"jobState", "jobStartedAt", "jobEndedAt", "hintSource"} {
		assert.NotContains(t, gh, key)
	}

	var ci CIIdentity
	require.NoError(t, json.Unmarshal(golden, &ci))
	require.NotNil(t, ci.JobStartedAt)
	require.NotNil(t, ci.JobEndedAt)
	assert.Equal(t, time.Date(2026, 12, 3, 10, 0, 1, 0, time.UTC), *ci.JobStartedAt)
	assert.Equal(t, time.Date(2026, 12, 3, 10, 4, 30, 0, time.UTC), *ci.JobEndedAt)
	assert.Equal(t, CIHintSourceProcess, ci.HintSource)
	require.NotNil(t, ci.GitHub)
	assert.Equal(t, int64(2002), ci.GitHub.OwnerID)
	assert.Equal(t, "example-org", ci.GitHub.Owner)
	assert.Equal(t, "feature-x", ci.GitHub.HeadRef)
	assert.Equal(t, RunnerEnvironmentSelfHosted, ci.GitHub.RunnerEnvironment)
}

// A CIIdentity without the new fields encodes as before, in JSON and BSON.
func TestCIIdentityNewFieldsOmittedWhenEmpty(t *testing.T) {
	ci := CIIdentity{Provider: CIProviderGitHub, GitHub: &GitHubCIIdentity{RunnerName: "r1"}}
	out, err := json.Marshal(ci)
	require.NoError(t, err)
	assert.JSONEq(t, `{"provider":"github","github":{"runnerName":"r1"}}`, string(out))

	raw, err := bson.Marshal(ci)
	require.NoError(t, err)
	var doc bson.M
	require.NoError(t, bson.Unmarshal(raw, &doc))
	assert.Len(t, doc, 2, "only provider and github")
}

// Unknown states and hint sources are kept: they are plain strings.
func TestCIIdentityUnknownValuesSurvive(t *testing.T) {
	var ci CIIdentity
	require.NoError(t, json.Unmarshal([]byte(`{"provider":"github","jobState":"paused","hintSource":"file"}`), &ci))
	assert.Equal(t, CIJobState("paused"), ci.JobState)
	assert.Equal(t, CIHintSource("file"), ci.HintSource)
}
