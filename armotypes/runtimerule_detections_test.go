package armotypes

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"gopkg.in/yaml.v3"
)

func TestRuntimeRuleDetectionRoundTrip(t *testing.T) {
	const input = `
id: writes
detections:
  - name: paths
    type: distinct
    eventType: open
    scope: container
    groupBy: event.pid
    distinctBy: event.path
    threshold: 100
    window: 1m
    when:
      - {field: event.flags, op: in, value: [O_WRONLY, O_RDWR]}
      - {field: event.path, op: prefix, value: "/home/"}
  - name: commands
    type: threshold
    eventType: exec
    scope: pod
    groupBy: event.comm
    threshold: 5
    window: 30s
    when:
      - {field: event.hasTty, op: "==", value: false}
      - {field: event.tty, op: "!=", value: 0}
      - {field: event.pid, op: in, value: [1, 4294967295]}
      - {field: event.comm, op: "!=", value: "22"}
`
	var fromYAML RuntimeRule
	require.NoError(t, yaml.Unmarshal([]byte(input), &fromYAML))
	require.Len(t, fromYAML.Detections, 2)
	paths, commands := fromYAML.Detections[0], fromYAML.Detections[1]
	require.Equal(t, "paths", paths.Name)
	require.Equal(t, DetectionDistinct, paths.Type)
	require.Equal(t, EventTypeOpen, paths.EventType)
	require.Equal(t, StateScopeContainer, paths.Scope)
	require.Equal(t, "event.pid", paths.GroupBy)
	require.Equal(t, "event.path", paths.DistinctBy)
	require.Equal(t, 100, paths.Threshold)
	require.Equal(t, "1m", paths.Window)
	require.Len(t, paths.When, 2)
	require.Equal(t, DetectionCondition{Field: "event.flags", Op: "in", Value: []any{"O_WRONLY", "O_RDWR"}}, paths.When[0])
	require.Equal(t, DetectionThreshold, commands.Type)
	require.Empty(t, commands.DistinctBy)

	data, err := json.Marshal(fromYAML)
	require.NoError(t, err)
	var fromJSON RuntimeRule
	require.NoError(t, json.Unmarshal(data, &fromJSON))
	require.Len(t, fromJSON.Detections, 2)
	require.Equal(t, paths, fromJSON.Detections[0])
	conditions := fromJSON.Detections[1].When
	require.Len(t, conditions, 4)
	require.Equal(t, false, conditions[0].Value)
	require.Equal(t, int64(0), conditions[1].Value)
	require.Equal(t, []any{int64(1), int64(4294967295)}, conditions[2].Value)
	require.Equal(t, "22", conditions[3].Value)

	// A stored rule must produce the same JSON that goes to the cluster.
	stored, err := bson.Marshal(fromJSON)
	require.NoError(t, err)
	raw := bson.Raw(stored)
	require.Equal(t, "event.path", raw.Lookup("detections", "0", "distinctBy").StringValue())
	require.Equal(t, "exec", raw.Lookup("detections", "1", "eventType").StringValue())
	require.Equal(t, bson.TypeInt64, raw.Lookup("detections", "1", "when", "1", "value").Type)
	require.Zero(t, raw.Lookup("detections", "1", "distinctBy").Type)
	var fromBSON RuntimeRule
	require.NoError(t, bson.Unmarshal(stored, &fromBSON))
	require.Equal(t, bson.A{int64(1), int64(4294967295)}, fromBSON.Detections[1].When[2].Value)
	want, err := json.Marshal(fromYAML.Detections)
	require.NoError(t, err)
	got, err := json.Marshal(fromBSON.Detections)
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got))

	rendered, err := yaml.Marshal(fromBSON)
	require.NoError(t, err)
	var again RuntimeRule
	require.NoError(t, yaml.Unmarshal(rendered, &again))
	require.Equal(t, fromYAML.Detections, again.Detections)
}

func TestRuntimeRuleDetectionsOmitEmpty(t *testing.T) {
	for _, ds := range [][]Detection{nil, {}} {
		rule := RuntimeRule{ID: "legacy", Detections: ds}
		data, err := json.Marshal(rule)
		require.NoError(t, err)
		require.NotContains(t, string(data), `"detections"`)
		data, err = yaml.Marshal(rule)
		require.NoError(t, err)
		require.NotContains(t, string(data), "detections:")
		data, err = bson.Marshal(rule)
		require.NoError(t, err)
		require.Zero(t, bson.Raw(data).Lookup("detections").Type)
	}
}

func TestDetectionConditionKeepsFractionalJSONNumbers(t *testing.T) {
	// The agent must be able to reject a fractional literal for an integer field.
	var c DetectionCondition
	require.NoError(t, json.Unmarshal([]byte(`{"field":"event.pid","op":"==","value":1.5}`), &c))
	require.Equal(t, float64(1.5), c.Value)
}

func TestDetectionOmitsEmptyWhen(t *testing.T) {
	for _, conditions := range [][]DetectionCondition{nil, {}} {
		d := Detection{Name: "opens", When: conditions}
		data, err := json.Marshal(d)
		require.NoError(t, err)
		require.NotContains(t, string(data), `"when"`)
		data, err = yaml.Marshal(d)
		require.NoError(t, err)
		require.NotContains(t, string(data), "when:")
		data, err = bson.Marshal(d)
		require.NoError(t, err)
		require.Zero(t, bson.Raw(data).Lookup("when").Type)
	}
}
