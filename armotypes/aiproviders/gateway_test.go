package aiproviders

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestModelFromPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path, model string
		ok          bool
	}{
		{"/model/anthropic.claude-3-haiku-20240307-v1:0/invoke", "anthropic.claude-3-haiku-20240307-v1:0", true},
		{"/model/us.anthropic.claude-sonnet-4-5-20250929-v1%3A0/invoke-with-response-stream", "us.anthropic.claude-sonnet-4-5-20250929-v1:0", true},
		{"/model/arn%3Aaws%3Abedrock%3Aus-east-1%3A123456789012%3Ainference-profile%2Fus.anthropic.claude-3-haiku-20240307-v1%3A0/converse", "arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-3-haiku-20240307-v1:0", true},
		{"/model/amazon.nova-pro-v1:0/converse-stream", "amazon.nova-pro-v1:0", true},
		{"/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse", "gemini-2.5-pro", true},
		{"/v1/projects/p/locations/us-central1/publishers/google/models/gemini-2.0-flash:generateContent", "gemini-2.0-flash", true},
		{"/v1/messages", "", false},
		{"/v1/chat/completions", "", false},
		{"/v1/models", "", false},
		{"/model/x/unknown-op", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		m, ok := ModelFromPath(tt.path)
		assert.Equal(t, tt.ok, ok, tt.path)
		assert.Equal(t, tt.model, m, tt.path)
	}
}

func TestModelLocation(t *testing.T) {
	t.Parallel()
	assert.Equal(t, ModelInPath, ModelLocation("/model/anthropic.claude-v2/invoke"))
	assert.Equal(t, ModelInPath, ModelLocation("/v1beta/models/gemini-pro:generateContent"))
	assert.Equal(t, ModelInBody, ModelLocation("/v1/messages"))
	assert.Equal(t, ModelInBody, ModelLocation("/openai/deployments/d/chat/completions"))
}

func TestBedrockARNModel(t *testing.T) {
	t.Parallel()
	id, acct := BedrockARNModel("arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-3-haiku-20240307-v1:0")
	assert.Equal(t, "us.anthropic.claude-3-haiku-20240307-v1:0", id)
	assert.Equal(t, "123456789012", acct)
	id, acct = BedrockARNModel("arn:aws:bedrock:us-east-1::foundation-model/anthropic.claude-v2")
	assert.Equal(t, "anthropic.claude-v2", id)
	assert.Empty(t, acct)
	id, acct = BedrockARNModel("anthropic.claude-v2")
	assert.Equal(t, "anthropic.claude-v2", id)
	assert.Empty(t, acct)
}

func TestRegionFromHost(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"bedrock-runtime.us-east-1.amazonaws.com":      "us-east-1",
		"bedrock-runtime.eu-central-1.amazonaws.com.":  "eu-central-1",
		"bedrock-runtime.us-gov-west-1.amazonaws.com":  "us-gov-west-1",
		"bedrock-mantle.us-west-2.api.aws:443":         "us-west-2",
		"runtime.sagemaker.ap-south-1.amazonaws.com":   "ap-south-1",
		"us-central1-aiplatform.googleapis.com":        "us-central1",
		"eu-de.ml.cloud.ibm.com":                       "eu-de",
		"api.anthropic.com":                            "",
		"aiplatform.googleapis.com":                    "",
		"bedrock-runtime.us-east-1.amazonaws.com.evil": "",
	}
	for host, want := range tests {
		assert.Equal(t, want, RegionFromHost(host), host)
	}
}
