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
	// geminiModelPath is a Gemini or Vertex AI generate call: .../models/<id>:<verb>.
	geminiModelPath = regexp.MustCompile(`(?i)/models/([^/:]+):(?:stream)?generatecontent$`)
)

// ModelLocation says where a request to path carries its model: ModelInPath for
// the Bedrock runtime and Gemini generate routes, ModelInBody otherwise. A body
// without ModelBodyField carries no model.
func ModelLocation(path string) string {
	if _, ok := ModelFromPath(path); ok {
		return ModelInPath
	}
	return ModelInBody
}

// ModelFromPath returns the model a path-addressed route names: the Bedrock model
// id (decoded, possibly an ARN) or the Gemini model id. ok is false for any other
// path.
func ModelFromPath(path string) (model string, ok bool) {
	if q := strings.IndexByte(path, '?'); q >= 0 {
		path = path[:q]
	}
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	if m := bedrockModelPath.FindStringSubmatch(path); m != nil {
		return m[1], true
	}
	if m := geminiModelPath.FindStringSubmatch(path); m != nil {
		return m[1], true
	}
	return "", false
}

// BedrockARNModel returns the resource id of a Bedrock model ARN
// (arn:aws:bedrock:<region>:<account>:foundation-model/<id> gives <id>) and the
// account in it. A model id that is not an ARN comes back unchanged.
func BedrockARNModel(model string) (id, account string) {
	if !strings.HasPrefix(model, "arn:") {
		return model, ""
	}
	parts := strings.SplitN(model, ":", 6)
	if len(parts) < 6 {
		return model, ""
	}
	res := parts[5]
	if i := strings.LastIndexByte(res, '/'); i >= 0 {
		res = res[i+1:]
	}
	return res, parts[4]
}

var (
	vertexRegion  = regexp.MustCompile(`^([a-z]+-[a-z]+\d+)-aiplatform\.googleapis\.com$`)
	watsonxRegion = regexp.MustCompile(`^([a-z]+-[a-z]+)\.ml\.cloud\.ibm\.com$`)
)

// RegionFromHost returns the region a regional endpoint serves: the AWS region of
// an amazonaws.com or api.aws host, the Vertex AI region of
// <region>-aiplatform.googleapis.com, or the watsonx region of
// <region>.ml.cloud.ibm.com. It is empty for a host that encodes none.
func RegionFromHost(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	h := normalizeHost(host)
	if m := awsRegionFromHost.FindStringSubmatch(h); m != nil && onAWSDomain(h) {
		return m[1]
	}
	if m := vertexRegion.FindStringSubmatch(h); m != nil {
		return m[1]
	}
	if m := watsonxRegion.FindStringSubmatch(h); m != nil {
		return m[1]
	}
	return ""
}
