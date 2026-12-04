package aiproviders

import (
	"regexp"
	"strings"
)

// Policy slugs: the llm.provider values a sandbox policy names, one per hosted
// model provider. They are stable wire values.
const (
	SlugAnthropic   = "anthropic"
	SlugOpenAI      = "openai"
	SlugAzureOpenAI = "azure-openai"
	SlugBedrock     = "bedrock"
	SlugSageMaker   = "sagemaker"
	SlugGoogle      = "google"
	SlugMistral     = "mistral"
	SlugCohere      = "cohere"
	SlugAI21        = "ai21"
	SlugXAI         = "xai"
	SlugDeepSeek    = "deepseek"
	SlugGroq        = "groq"
	SlugPerplexity  = "perplexity"
	SlugTogether    = "together"
	SlugFireworks   = "fireworks"
	SlugOpenRouter  = "openrouter"
	SlugAnyscale    = "anyscale"
	SlugVoyage      = "voyage"
	SlugDeepInfra   = "deepinfra"
	SlugHuggingFace = "huggingface"
	SlugReplicate   = "replicate"
	SlugWatsonx     = "watsonx"
)

// policySlugs maps provider labels to policy slugs, for the hosted model providers only.
var policySlugs = map[string]string{
	ProviderAnthropic:    SlugAnthropic,
	ProviderOpenAI:       SlugOpenAI,
	ProviderAzureOpenAI:  SlugAzureOpenAI,
	ProviderAWSBedrock:   SlugBedrock,
	ProviderAWSSageMaker: SlugSageMaker,
	ProviderGoogle:       SlugGoogle,
	ProviderMistralAI:    SlugMistral,
	ProviderCohere:       SlugCohere,
	ProviderAI21Labs:     SlugAI21,
	ProviderXAI:          SlugXAI,
	ProviderDeepSeek:     SlugDeepSeek,
	ProviderGroq:         SlugGroq,
	ProviderPerplexity:   SlugPerplexity,
	ProviderTogetherAI:   SlugTogether,
	ProviderFireworks:    SlugFireworks,
	ProviderOpenRouter:   SlugOpenRouter,
	ProviderAnyscale:     SlugAnyscale,
	ProviderVoyageAI:     SlugVoyage,
	ProviderDeepInfra:    SlugDeepInfra,
	ProviderHuggingFace:  SlugHuggingFace,
	ProviderReplicate:    SlugReplicate,
	ProviderIBMWatsonx:   SlugWatsonx,
}

// PolicySlug returns the policy slug of a provider label; ok is false for a
// provider that is not a hosted model provider.
func PolicySlug(provider string) (slug string, ok bool) {
	slug, ok = policySlugs[provider]
	return slug, ok
}

// regionalSlugs serve one endpoint per region.
var regionalSlugs = map[string]bool{SlugBedrock: true, SlugSageMaker: true, SlugGoogle: true, SlugWatsonx: true}

// GatewayEndpoint is what the egress gateway needs to know about a host.
type GatewayEndpoint struct {
	Provider string // policy slug
	Region   string // the region the host names, empty when none
	Regional bool   // the provider serves one endpoint per region
	// AccountScoped: model ids can name an account, as a Bedrock model ARN does.
	AccountScoped bool
}

// ClassifyGatewayEndpoint names the hosted model provider a host serves
// inference for. Control planes, model hubs and self-hosted gateways are not
// model providers, so ok is false for them.
func ClassifyGatewayEndpoint(host string) (GatewayEndpoint, bool) {
	name, kind, _, ok := ClassifyEndpoint(host)
	if !ok {
		return GatewayEndpoint{}, false
	}
	slug, known := policySlugs[name]
	// The SageMaker runtime classifies as a model host, its control plane as a control plane.
	inference := kind == KindInference || (slug == SlugSageMaker && kind == KindModelHost)
	if !known || !inference {
		return GatewayEndpoint{}, false
	}
	return GatewayEndpoint{
		Provider:      slug,
		Region:        RegionFromHost(host),
		Regional:      regionalSlugs[slug],
		AccountScoped: slug == SlugBedrock,
	}, true
}

// GatewayPathModel returns the model a request path carries for a provider
// that puts it there: the Bedrock model id, the Gemini or Vertex AI model, or
// the Azure OpenAI deployment, which Azure serves whatever the body says.
func GatewayPathModel(provider, path string) (model string, ok bool) {
	switch provider {
	case SlugBedrock, SlugGoogle:
		return ModelFromPath(path)
	case SlugAzureOpenAI:
		return AzureDeployment(path)
	}
	return "", false
}

// datedVersion is a YYYYMMDD snapshot date.
var datedVersion = regexp.MustCompile(`^\d{8}$`)

// GatewayModelSpellings returns the forms of a model id a policy model entry
// may match, and the account a Bedrock model ARN names. For a Bedrock custom
// model (<base>/<id>) the base model's forms are added too.
func GatewayModelSpellings(provider, host, model string) (spellings []string, account string) {
	id, account := BedrockARNModel(model)
	spellings = modelSpellings(id, host)
	if base, _, found := strings.Cut(id, "/"); found && provider == SlugBedrock {
		spellings = append(spellings, modelSpellings(base, host)...)
	}
	return spellings, account
}

// modelSpellings: the id, its normalized identity, that without the vendor, and with the snapshot date.
func modelSpellings(id, host string) []string {
	ident := NormalizeModelIdentity(id, host)
	bare := strings.TrimPrefix(ident.Model, ident.Vendor+".")
	out := []string{id, ident.Model, bare}
	if datedVersion.MatchString(ident.Version) {
		out = append(out, bare+"-"+ident.Version)
	}
	return out
}
