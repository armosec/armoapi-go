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
		{"/model/anthropic.claude-sonnet-4-5-20250929-v1:0/count-tokens", "anthropic.claude-sonnet-4-5-20250929-v1:0", true},
		{"/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse", "gemini-2.5-pro", true},
		{"/v1/projects/p/locations/us-central1/publishers/google/models/gemini-2.0-flash:generateContent", "gemini-2.0-flash", true},
		{"/v1/projects/p/locations/us-east5/publishers/anthropic/models/claude-sonnet-4-5:rawPredict", "claude-sonnet-4-5", true},
		{"/v1/projects/p/locations/us-east5/publishers/anthropic/models/claude-sonnet-4-5@20250929:streamRawPredict", "claude-sonnet-4-5@20250929", true},
		{"/v1beta/models/text-embedding-004:embedContent", "text-embedding-004", true},
		{"/v1beta/models/text-embedding-004:batchEmbedContents", "text-embedding-004", true},
		{"/v1beta/models/gemini-2.5-pro:countTokens", "gemini-2.5-pro", true},
		{"/v1/messages", "", false},
		{"/v1/chat/completions", "", false},
		{"/openai/deployments/d/chat/completions", "", false},
		{"/v1/models", "", false},
		{"/v1beta/models/gemini-2.5-pro", "", false},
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
	assert.Equal(t, ModelInPath, ModelLocation("/v1/projects/p/locations/l/publishers/anthropic/models/claude-x:rawPredict"))
	assert.Equal(t, ModelInBody, ModelLocation("/v1/messages"))
	assert.Equal(t, ModelInBody, ModelLocation("/openai/deployments/d/chat/completions"))
}

func TestAzureDeployment(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path, deployment string
		ok               bool
	}{
		{"/openai/deployments/gpt-4o-prod/chat/completions?api-version=2024-10-21", "gpt-4o-prod", true},
		{"/openai/deployments/my%20dep/embeddings", "my dep", true},
		{"/OpenAI/Deployments/d/completions", "d", true},
		{"/openai/deployments/", "", false},
		{"/openai/v1/chat/completions", "", false},
		{"/v1/chat/completions", "", false},
	}
	for _, tt := range tests {
		d, ok := AzureDeployment(tt.path)
		assert.Equal(t, tt.ok, ok, tt.path)
		assert.Equal(t, tt.deployment, d, tt.path)
	}
}

func TestBedrockARNModel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		model, id, account string
	}{
		{"arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-3-haiku-20240307-v1:0",
			"us.anthropic.claude-3-haiku-20240307-v1:0", "123456789012"},
		{"arn:aws:bedrock:us-east-1::foundation-model/anthropic.claude-v2", "anthropic.claude-v2", ""},
		{"arn:aws:bedrock:us-east-1:123456789012:custom-model/anthropic.claude-v2:1:200k/abcd1234",
			"anthropic.claude-v2:1:200k/abcd1234", "123456789012"},
		{"anthropic.claude-v2", "anthropic.claude-v2", ""},
		{"arn:aws:bedrock:us-east-1", "arn:aws:bedrock:us-east-1", ""},                                                               // fewer than 6 parts
		{"arn:aws:bedrock:us-east-1:123456789012:foundation-model/", "arn:aws:bedrock:us-east-1:123456789012:foundation-model/", ""}, // trailing slash
		{"arn:aws:bedrock:us-east-1:123456789012:foundation-model", "arn:aws:bedrock:us-east-1:123456789012:foundation-model", ""},   // no resource id
	}
	for _, tt := range tests {
		id, account := BedrockARNModel(tt.model)
		assert.Equal(t, tt.id, id, tt.model)
		assert.Equal(t, tt.account, account, tt.model)
	}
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
		"us-aiplatform.googleapis.com":                 "us",
		"eu-aiplatform.googleapis.com":                 "eu",
		"eu-de.ml.cloud.ibm.com":                       "eu-de",
		"private.us-south.ml.cloud.ibm.com":            "us-south",
		"api.anthropic.com":                            "",
		"aiplatform.googleapis.com":                    "",
		"bedrock-runtime.us-east-1.amazonaws.com.evil": "",
		"evil.private.us-south.ml.cloud.ibm.com":       "",
	}
	for host, want := range tests {
		assert.Equal(t, want, RegionFromHost(host), host)
	}
}

// RegionFromHost is a superset of ClassifyEndpoint's region: equal wherever ClassifyEndpoint has one.
func TestRegionFromHostAgreesWithClassifyEndpoint(t *testing.T) {
	t.Parallel()
	for _, host := range []string{
		"bedrock-runtime.us-east-1.amazonaws.com", "bedrock-mantle.us-west-2.api.aws", "bedrock.eu-west-1.amazonaws.com",
		"api.sagemaker.ap-south-1.amazonaws.com", "runtime.sagemaker.us-gov-west-1.amazonaws.com",
		"us-central1-aiplatform.googleapis.com", "eu-de.ml.cloud.ibm.com", "api.openai.com",
	} {
		_, _, region, ok := ClassifyEndpoint(host)
		assert.True(t, ok, host)
		if region != "" {
			assert.Equal(t, region, RegionFromHost(host), host)
		}
	}
}
