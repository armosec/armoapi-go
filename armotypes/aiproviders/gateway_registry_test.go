package aiproviders

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPolicySlug(t *testing.T) {
	t.Parallel()
	// The backend catalog's model provider values, in its order.
	want := []string{
		"anthropic", "openai", "azure-openai", "bedrock", "sagemaker", "google", "mistral", "cohere", "ai21", "xai",
		"deepseek", "groq", "perplexity", "together", "fireworks", "openrouter", "anyscale", "voyage", "deepinfra",
		"huggingface", "replicate", "watsonx",
	}
	got := map[string]bool{}
	for label := range policySlugs {
		slug, ok := PolicySlug(label)
		assert.True(t, ok, label)
		got[slug] = true
	}
	assert.Len(t, got, len(want))
	for _, s := range want {
		assert.True(t, got[s], s)
	}
	for _, label := range []string{ProviderLiteLLM, ProviderGitHubCopilot, ProviderLangSmith, "nope"} {
		_, ok := PolicySlug(label)
		assert.False(t, ok, label)
	}
}

func TestClassifyGatewayEndpoint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		host string
		want GatewayEndpoint
		ok   bool
	}{
		{"api.anthropic.com", GatewayEndpoint{Provider: SlugAnthropic}, true},
		{"API.OpenAI.com:443", GatewayEndpoint{Provider: SlugOpenAI}, true},
		{"myres.openai.azure.com", GatewayEndpoint{Provider: SlugAzureOpenAI}, true},
		{"bedrock-runtime.us-east-1.amazonaws.com", GatewayEndpoint{Provider: SlugBedrock, Region: "us-east-1", Regional: true, AccountScoped: true}, true},
		{"runtime.sagemaker.eu-west-1.amazonaws.com", GatewayEndpoint{Provider: SlugSageMaker, Region: "eu-west-1", Regional: true}, true},
		{"us-central1-aiplatform.googleapis.com", GatewayEndpoint{Provider: SlugGoogle, Region: "us-central1", Regional: true}, true},
		{"generativelanguage.googleapis.com", GatewayEndpoint{Provider: SlugGoogle, Regional: true}, true},
		{"api.groq.com", GatewayEndpoint{Provider: SlugGroq}, true},
		// Control planes, gateways and non-providers are not model providers.
		{"runtime-fips.sagemaker.us-east-1.amazonaws.com:443", GatewayEndpoint{Provider: SlugSageMaker, Region: "us-east-1", Regional: true}, true},
		{"bedrock.us-east-1.amazonaws.com", GatewayEndpoint{}, false},
		// SageMaker Studio and artifact buckets classify as model hosts but serve no inference.
		{"sagemaker-studio-111122223333-abc.s3.us-east-2.amazonaws.com", GatewayEndpoint{}, false},
		{"team-sagemaker.s3.eu-central-1.amazonaws.com", GatewayEndpoint{}, false},
		{"api.sagemaker.eu-west-1.amazonaws.com", GatewayEndpoint{}, false},
		{"api.githubcopilot.com", GatewayEndpoint{}, false},
		{"example.com", GatewayEndpoint{}, false},
		{"", GatewayEndpoint{}, false},
	}
	for _, tt := range tests {
		got, ok := ClassifyGatewayEndpoint(tt.host)
		assert.Equal(t, tt.ok, ok, tt.host)
		assert.Equal(t, tt.want, got, tt.host)
	}
}

func TestGatewayPathModel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		provider, path, model string
		ok                    bool
	}{
		{SlugBedrock, "/model/anthropic.claude-3-haiku-20240307-v1%3A0/invoke", "anthropic.claude-3-haiku-20240307-v1:0", true},
		{SlugGoogle, "/v1beta/models/gemini-2.5-pro:generateContent", "gemini-2.5-pro", true},
		{SlugAzureOpenAI, "/openai/deployments/team-chat/chat/completions?api-version=2024-10-21", "team-chat", true},
		{SlugBedrock, "/foundation-models", "", false},
		{SlugAnthropic, "/v1/messages", "", false},
		// A path form counts only on the provider that serves it.
		{SlugOpenAI, "/openai/deployments/d/chat/completions", "", false},
		{SlugAnthropic, "/model/anthropic.claude-v2/invoke", "", false},
		{SlugGoogle, "/model/anthropic.claude-v2/invoke", "", false},
		{SlugBedrock, "/v1beta/models/gemini-2.5-pro:generateContent", "", false},
	}
	for _, tt := range tests {
		m, ok := GatewayPathModel(tt.provider, tt.path)
		assert.Equal(t, tt.ok, ok, tt.path)
		assert.Equal(t, tt.model, m, tt.path)
	}
}

func TestGatewayBodyModelField(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "modelId", GatewayBodyModelField(SlugBedrock, "/async-invoke"))
	assert.Equal(t, "modelId", GatewayBodyModelField(SlugBedrock, "/async-invoke?x=1"))
	assert.Equal(t, "model", GatewayBodyModelField(SlugBedrock, "/async-invoke/arn%3Ax"))
	assert.Equal(t, "model", GatewayBodyModelField(SlugAnthropic, "/async-invoke"))
	assert.Equal(t, "model", GatewayBodyModelField(SlugOpenAI, "/v1/chat/completions"))
}

func TestGatewayModelSpellings(t *testing.T) {
	t.Parallel()
	host := "bedrock-runtime.us-east-1.amazonaws.com"

	s, account := GatewayModelSpellings(SlugBedrock, host, "arn:aws:bedrock:us-east-1:111122223333:inference-profile/us.anthropic.claude-sonnet-4-5-20250929-v1:0")
	assert.Equal(t, "111122223333", account)
	assert.Contains(t, s, "us.anthropic.claude-sonnet-4-5-20250929-v1:0")
	assert.Contains(t, s, "anthropic.claude-sonnet-4-5")
	assert.Contains(t, s, "claude-sonnet-4-5")
	assert.Contains(t, s, "claude-sonnet-4-5-20250929")

	s, account = GatewayModelSpellings(SlugBedrock, host, "arn:aws:bedrock:us-east-1:111122223333:custom-model/anthropic.claude-3-haiku-20240307-v1:0/abc123")
	assert.Equal(t, "111122223333", account)
	assert.Contains(t, s, "claude-3-haiku", "a custom model matches its base model")

	s, account = GatewayModelSpellings(SlugOpenRouter, "openrouter.ai", "anthropic/claude-sonnet-4-5")
	assert.Empty(t, account)
	assert.NotContains(t, s, "anthropic", "an org prefix off Bedrock is not a base model")

	s, _ = GatewayModelSpellings(SlugAnthropic, "api.anthropic.com", "claude-opus-4-1-20250805")
	assert.Contains(t, s, "claude-opus-4-1")
	assert.Contains(t, s, "claude-opus-4-1-20250805")
}
