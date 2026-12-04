package aiproviders

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// What the L7 egress gateway needs beyond host classification: where a request
// carries its model, and the region a regional endpoint serves.

// ModelBodyField is the top-level JSON field that carries the model on every
// body-addressed inference wire (Anthropic Messages, OpenAI Chat Completions and
// Responses, embeddings, and the OpenAI-compatible providers).
const ModelBodyField = "model"

// Where a request carries its model.
const (
	ModelInBody = "body"
	ModelInPath = "path"
)

var (
	// bedrockModelPath is a Bedrock runtime call. The id may be a percent-encoded ARN
	// with slashes, so it is matched after decoding and as `.+`.
	bedrockModelPath = regexp.MustCompile(`(?i)^/model/(.+)/(?:invoke|invoke-with-response-stream|converse|converse-stream|count-tokens)$`)
	// vertexModelPath is a Gemini or Vertex AI call on a model: .../models/<id>:<verb>.
	// rawPredict and streamRawPredict serve publisher models such as Claude on Vertex.
	vertexModelPath = regexp.MustCompile(`(?i)/models/([^/:]+):(?:(?:stream)?generatecontent|(?:stream)?rawpredict|embedcontent|batchembedcontents|counttokens)$`)
	// azureDeploymentPath is an Azure OpenAI call on a deployment: /openai/deployments/<id>/...
	azureDeploymentPath = regexp.MustCompile(`(?i)^/openai/deployments/([^/]+)/`)
)

// ModelLocation says where a request to path carries its model: ModelInPath for
// the Bedrock runtime and the Gemini and Vertex AI model routes, ModelInBody
// otherwise. A body without ModelBodyField carries no model; on Azure OpenAI the
// deployment (AzureDeployment) stands in for it.
func ModelLocation(path string) string {
	if _, ok := ModelFromPath(path); ok {
		return ModelInPath
	}
	return ModelInBody
}

// ModelFromPath returns the model a path-addressed route names: the Bedrock model
// id (decoded, possibly an ARN) or the Gemini or Vertex AI model id. ok is false
// for any other path.
func ModelFromPath(path string) (model string, ok bool) {
	if m, ok := pathModel(bedrockModelPath, path); ok {
		return m, true
	}
	return pathModel(vertexModelPath, path)
}

// pathModel returns the model re's first group captures from the cleaned path.
func pathModel(re *regexp.Regexp, path string) (string, bool) {
	if m := re.FindStringSubmatch(cleanPath(path)); m != nil {
		return m[1], true
	}
	return "", false
}

// AzureDeployment returns the deployment an Azure OpenAI path names. A
// deployment is a name the customer chose, not a model id; Azure SDKs often send
// no model in the body because the deployment selects it.
func AzureDeployment(path string) (deployment string, ok bool) {
	if m := azureDeploymentPath.FindStringSubmatch(cleanPath(path)); m != nil {
		return m[1], true
	}
	return "", false
}

// cleanPath drops the query and percent-decodes the path.
func cleanPath(path string) string {
	path, _, _ = strings.Cut(path, "?")
	if decoded, err := url.PathUnescape(path); err == nil {
		return decoded
	}
	return path
}

// BedrockARNModel returns the resource id of a Bedrock model ARN and the account
// in it: arn:aws:bedrock:<region>:<account>:<type>/<id> gives <id>, which keeps
// every segment after the type (custom-model/<base>/<id> gives <base>/<id>). A
// model id that is not an ARN, or an ARN with no resource id, comes back
// unchanged with no account.
func BedrockARNModel(model string) (id, account string) {
	if !strings.HasPrefix(model, "arn:") {
		return model, ""
	}
	parts := strings.SplitN(model, ":", 6)
	if len(parts) < 6 {
		return model, ""
	}
	_, res, found := strings.Cut(parts[5], "/")
	if !found || res == "" {
		return model, ""
	}
	return res, parts[4]
}

var (
	// vertexRegion is <region>-aiplatform.googleapis.com: a region (us-central1) or a multi-region (us, eu).
	vertexRegion = regexp.MustCompile(`^([a-z]+(?:-[a-z]+\d+)?)-aiplatform\.googleapis\.com$`)
	// watsonxRegion is <region>.ml.cloud.ibm.com, or its private endpoint private.<region>.ml.cloud.ibm.com.
	watsonxRegion = regexp.MustCompile(`^(?:private\.)?([a-z]+-[a-z]+)\.ml\.cloud\.ibm\.com$`)
)

// RegionFromHost returns the region a regional endpoint serves: the AWS region of
// an amazonaws.com or api.aws host, the Vertex AI region or multi-region of
// <region>-aiplatform.googleapis.com, or the watsonx region of
// [private.]<region>.ml.cloud.ibm.com. It is empty for a host that encodes none.
//
// It agrees with ClassifyEndpoint on AWS hosts. ClassifyEndpoint returns no
// region for Vertex AI or watsonx, and stays that way because the Models
// rollups and NormalizeModelIdentity key on its region; the gateway needs the
// wider answer.
func RegionFromHost(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	h := normalizeHost(host)
	for _, re := range []*regexp.Regexp{awsRegionFromHost, vertexRegion, watsonxRegion} {
		if m := re.FindStringSubmatch(h); m != nil {
			return m[1]
		}
	}
	return ""
}
