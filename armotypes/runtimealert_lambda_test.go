package armotypes

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

const testLambdaFunctionARN = "arn:aws:lambda:us-east-1:123456789012:function:orders"

func fullLambdaDetails() RuntimeAlertLambdaDetails {
	return RuntimeAlertLambdaDetails{
		FunctionARN:            testLambdaFunctionARN,
		FunctionName:           "orders",
		FunctionVersion:        "7",
		MemorySizeMB:           512,
		Architecture:           "arm64",
		ExecutionEnvironmentID: "env-0b1c2d3e",
		InvokedFunctionARN:     testLambdaFunctionARN + ":prod",
		RequestID:              "c0ffee00-1111-2222-3333-444455556666",
	}
}

// The JSON keys are the wire contract with the Lambda agent
// (agent-design §3.8 in the lambda-runtime-detection epic).
func TestRuntimeAlertLambdaDetailsJSONRoundTrip(t *testing.T) {
	in := fullLambdaDetails()

	out, err := json.Marshal(in)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"functionArn": "arn:aws:lambda:us-east-1:123456789012:function:orders",
		"functionName": "orders",
		"functionVersion": "7",
		"memorySizeMB": 512,
		"architecture": "arm64",
		"executionEnvironmentId": "env-0b1c2d3e",
		"invokedFunctionArn": "arn:aws:lambda:us-east-1:123456789012:function:orders:prod",
		"requestId": "c0ffee00-1111-2222-3333-444455556666"
	}`, string(out))

	var decoded RuntimeAlertLambdaDetails
	require.NoError(t, json.Unmarshal(out, &decoded))
	assert.Equal(t, in, decoded)
}

func TestRuntimeAlertLambdaDetailsOmitEmpty(t *testing.T) {
	out, err := json.Marshal(RuntimeAlertLambdaDetails{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(out))

	// Outside an invocation the agent leaves invokedFunctionArn and requestId empty.
	d := fullLambdaDetails()
	d.InvokedFunctionARN = ""
	d.RequestID = ""
	out, err = json.Marshal(d)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "invokedFunctionArn")
	assert.NotContains(t, string(out), "requestId")
	assert.Contains(t, string(out), `"functionArn"`)

	// A non-Lambda alert carries none of the Lambda keys.
	out, err = json.Marshal(RuntimeAlert{AlertSourcePlatform: AlertSourcePlatformK8sAgent})
	require.NoError(t, err)
	for _, key := range lambdaJSONKeys {
		assert.NotContains(t, string(out), `"`+key+`"`)
	}
}

var lambdaJSONKeys = []string{
	"functionArn", "functionName", "functionVersion", "memorySizeMB",
	"architecture", "executionEnvironmentId", "invokedFunctionArn", "requestId",
}

// The block is inlined at the top level of RuntimeAlert, like the ECS block.
// encoding/json silently drops a key that two embedded structs share at the
// same depth, so every key must survive the round trip through RuntimeAlert.
func TestRuntimeAlertEmbedsLambdaDetails(t *testing.T) {
	alert := RuntimeAlert{
		AlertSourcePlatform:       AlertSourcePlatformLambdaAgent,
		RuntimeAlertLambdaDetails: fullLambdaDetails(),
	}
	// Promoted fields are reachable on the alert itself.
	assert.Equal(t, testLambdaFunctionARN, alert.FunctionARN)
	assert.Equal(t, "7", alert.FunctionVersion)

	out, err := json.Marshal(alert)
	require.NoError(t, err)

	var top map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(out, &top))
	for _, key := range lambdaJSONKeys {
		assert.Contains(t, top, key, "key %q must be at the top level of the alert", key)
	}

	var decoded RuntimeAlert
	require.NoError(t, json.Unmarshal(out, &decoded))
	assert.Equal(t, alert.RuntimeAlertLambdaDetails, decoded.RuntimeAlertLambdaDetails)
	assert.Equal(t, AlertSourcePlatformLambdaAgent, decoded.GetAlertSourcePlatform())
}

// TestRuntimeAlertLambdaDetailsBSON pins the stored keys: the block is flat at
// the top level of the stored alert, under the same keys as JSON, and survives
// a round trip. A renamed bson tag orphans values already written to MongoDB.
func TestRuntimeAlertLambdaDetailsBSON(t *testing.T) {
	alert := RuntimeAlert{
		AlertSourcePlatform:       AlertSourcePlatformLambdaAgent,
		RuntimeAlertLambdaDetails: fullLambdaDetails(),
	}

	data, err := bson.Marshal(alert)
	require.NoError(t, err)

	for _, key := range lambdaJSONKeys {
		_, err := bson.Raw(data).LookupErr(key)
		assert.NoError(t, err, "key %q must be at the top level of the stored alert", key)
	}
	_, err = bson.Raw(data).LookupErr("inline")
	assert.Error(t, err, "the embed must not nest under an \"inline\" subdocument")

	var decoded RuntimeAlert
	require.NoError(t, bson.Unmarshal(data, &decoded))
	assert.Equal(t, alert.RuntimeAlertLambdaDetails, decoded.RuntimeAlertLambdaDetails)

	// omitempty: an alert without the block stores none of its keys.
	data, err = bson.Marshal(RuntimeAlert{})
	require.NoError(t, err)
	for _, key := range lambdaJSONKeys {
		_, err := bson.Raw(data).LookupErr(key)
		assert.Error(t, err, "empty key %q must be omitted", key)
	}
}

func TestValidateProfileScopeLambda(t *testing.T) {
	valid := ProfileScope{
		HostType:               HostTypeLambda,
		HostID:                 testLambdaFunctionARN,
		CloudAccountIdentifier: "123456789012",
		Region:                 "us-east-1",
	}

	tests := []struct {
		name    string
		mutate  func(*ProfileScope)
		wantErr string
	}{
		{name: "valid", mutate: func(*ProfileScope) {}},
		{name: "missing hostID", mutate: func(s *ProfileScope) { s.HostID = "" }, wantErr: "host_id"},
		{name: "missing account", mutate: func(s *ProfileScope) { s.CloudAccountIdentifier = "" }, wantErr: "cloud_account_identifier"},
		{name: "missing region", mutate: func(s *ProfileScope) { s.Region = "" }, wantErr: "region"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scope := valid
			tt.mutate(&scope)
			err := ValidateProfileScope(scope)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Contains(t, err.Error(), string(HostTypeLambda))
		})
	}
}

// Other standalone host types still need only hostID.
func TestValidateProfileScopeStandaloneUnchanged(t *testing.T) {
	assert.NoError(t, ValidateProfileScope(ProfileScope{HostType: HostTypeEc2, HostID: "i-0abc"}))
	assert.Error(t, ValidateProfileScope(ProfileScope{HostType: HostTypeEc2}))
}
