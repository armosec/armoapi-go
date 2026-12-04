package aiproviders

import (
	"regexp"
	"strings"
)

// Policy slugs: the stable llm.provider values a sandbox policy names.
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

// PolicySlug returns the slug of a hosted model provider label.
func PolicySlug(provider string) (slug string, ok bool) {
	slug, ok = policySlugs[provider]
	return slug, ok
}

// sageMakerRuntime is the SageMaker invoke plane, runtime[-fips].sagemaker.<region>.
var sageMakerRuntime = regexp.MustCompile(`^runtime(-fips)?\.sagemaker\.`)

// regionalSlugs serve one endpoint per region.
var regionalSlugs = map[string]bool{SlugBedrock: true, SlugSageMaker: true, SlugGoogle: true, SlugWatsonx: true}

// GatewayEndpoint is what the egress gateway needs to know about a host.
type GatewayEndpoint struct {
	Provider      string // policy slug
	Region        string // the region the host names, empty when none
	Regional      bool   // the provider serves one endpoint per region
	AccountScoped bool   // model ids can name an account, as a Bedrock ARN does
}

// ClassifyGatewayEndpoint names the hosted model provider a host serves inference for.
func ClassifyGatewayEndpoint(host string) (GatewayEndpoint, bool) {
	name, kind, _, ok := ClassifyEndpoint(host)
	if !ok {
		return GatewayEndpoint{}, false
	}
	slug, known := policySlugs[name]
	// Of SageMaker's model-host names only the runtime serves inference; Studio and artifact buckets do not.
	inference := kind == KindInference || (slug == SlugSageMaker && kind == KindModelHost && sageMakerRuntime.MatchString(normalizeHost(host)))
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

// GatewayPathModel returns the path's model: Bedrock, Google, or the Azure OpenAI deployment.
func GatewayPathModel(provider, path string) (model string, ok bool) {
	switch provider {
	case SlugBedrock:
		return pathModel(bedrockModelPath, path)
	case SlugGoogle:
		return pathModel(vertexModelPath, path)
	case SlugAzureOpenAI:
		return AzureDeployment(path)
	}
	return "", false
}

// bedrockAsyncInvokeField is the body field of Bedrock StartAsyncInvoke (POST /async-invoke) that names the model.
const bedrockAsyncInvokeField = "modelId"

// GatewayBodyModelField returns the top-level body field that carries the model on a provider's route.
func GatewayBodyModelField(provider, path string) string {
	if provider == SlugBedrock && cleanPath(path) == "/async-invoke" {
		return bedrockAsyncInvokeField
	}
	return ModelBodyField
}

// datedVersion is a YYYYMMDD snapshot date.
var datedVersion = regexp.MustCompile(`^\d{8}$`)

// GatewayModelSpellings returns the forms a model entry may match and a Bedrock ARN's account.
func GatewayModelSpellings(provider, host, model string) (spellings []string, account string) {
	id, account := BedrockARNModel(model)
	spellings = modelSpellings(id, host)
	// A Bedrock custom model, <base>/<id>, also matches its base model.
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
