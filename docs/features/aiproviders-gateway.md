---
type: feature
status: active
owner: ai-sandbox
scope: repo
---

# AI provider registry for the egress gateway (`armotypes/aiproviders`)

## Purpose

`armotypes/aiproviders` names AI providers from a host (`ClassifyEndpoint`), lists the
inference routes (`MatchInferenceRoute`) and normalizes model ids
(`NormalizeModelIdentity`). The egress gateway's processor (`kubescape/sandbox-gateway`) uses it to classify
each decrypted request before it judges the request against the pod's policy, and takes the
provider-shaped deny and stream-error answers from it. It cannot import the backend's copy,
which lives in a module that resolves only inside the backend monorepo, so the package lives
here again.

## What the gateway adds

| Function | Answers |
|---|---|
| `ModelLocation(path)` | where a request carries its model: `ModelInPath` for the Bedrock runtime and the Gemini and Vertex AI model routes, `ModelInBody` (the top-level `ModelBodyField`, `model`) otherwise |
| `ModelFromPath(path)` | the model a path-addressed route names. Bedrock: `invoke`, `invoke-with-response-stream`, `converse`, `converse-stream`, `count-tokens`, with the id decoded (it may be an ARN with slashes). Gemini and Vertex AI: `.../models/<id>:` followed by `generateContent`, `streamGenerateContent`, `rawPredict`, `streamRawPredict` (publisher models such as Claude on Vertex), `embedContent`, `batchEmbedContents` or `countTokens` |
| `AzureDeployment(path)` | the deployment of an Azure OpenAI path, `/openai/deployments/<id>/...`. A deployment is a name the customer chose, not a model id; Azure SDKs often send no `model` in the body |
| `BedrockARNModel(model)` | the resource id and account of a Bedrock model ARN: everything after the resource type's `/`, so `custom-model/<base>/<id>` keeps `<base>/<id>`. A plain id, or an ARN with no resource id, comes back unchanged with no account |
| `RegionFromHost(host)` | the region of a regional endpoint: AWS (`amazonaws.com`, `api.aws`), Vertex AI (`<region>-aiplatform.googleapis.com`, including the `us` and `eu` multi-regions) and watsonx (`[private.]<region>.ml.cloud.ibm.com`); empty otherwise |

A request with no model (a model listing, a file upload) has neither a path model nor a
`model` body field. The gateway then judges it on provider and region only.

## The gateway's provider registry

The gateway's rule evaluator (`kubescape/sandbox-gateway`, `pkg/evaluator`) adapts these
functions to its `Registry` interface. They speak policy slugs (`llm.provider` values), not
provider labels.

| Function | Answers |
|---|---|
| `PolicySlug(provider)` | the slug of a hosted model provider label (`Anthropic` gives `anthropic`, `AWS Bedrock` gives `bedrock`). The 22 slugs are the backend catalog's model provider values |
| `ClassifyGatewayEndpoint(host)` | the slug, the host's region, whether the provider is regional (Bedrock, SageMaker, Google, watsonx) and whether its model ids can name an account (Bedrock). Only inference hosts count, plus the SageMaker runtime (`runtime[-fips].sagemaker.<region>`); control planes, SageMaker Studio and artifact buckets, self-hosted gateways and LLMOps tools are not model providers |
| `GatewayPathModel(provider, path)` | the model in the path, each provider reading only its own route form: the Bedrock model id, the Gemini or Vertex AI model, and the Azure OpenAI deployment, which Azure serves whatever the body says |
| `GatewayBodyModelField(provider, path)` | the top-level body field that names the model: `modelId` on Bedrock `POST /async-invoke` (StartAsyncInvoke), `model` everywhere else |
| `GatewayModelSpellings(provider, host, model)` | the forms a policy model entry may match: the id (an ARN's resource id), its normalized identity, that without the vendor, and with the snapshot date; for a Bedrock custom model (`<base>/<id>`) the base model's forms too. Also the account a model ARN names |

## Deny and stream-error shapes

When the gateway blocks a request, or cuts a stream, it answers in the provider's own error
shape, so the provider's SDK raises its usual error and does not retry.

| Provider | `GatewayDenyResponse` (403) | `GatewayStreamError` |
|---|---|---|
| `anthropic` | `{"type":"error","error":{"type":"permission_error",...}}`, `x-should-retry: false` | SSE `event: error` with an `api_error` |
| `openai`, `azure-openai` and the OpenAI-compatible APIs (`xai`, `deepseek`, `groq`, `perplexity`, `together`, `fireworks`, `openrouter`, `anyscale`, `deepinfra`) | `{"error":{"type":"permission_denied","code":"sandbox_policy_denied",...}}`, `x-should-retry: false` | SSE `data:` line with an `error` object, code `sandbox_gateway_stream_ended` |
| `bedrock`, `sagemaker` | `x-amzn-ErrorType: AccessDeniedException`, `{"message":...}` | event-stream message with `:message-type: exception` and `:exception-type: internalServerException` |

Any other provider gets `ok == false`, and the gateway falls back to its generic 403. The
message is the caller's. The gateway's processor doc records what each SDK does with these
shapes.

## Overload shape

When the gateway sheds a request because it is overloaded, `GatewayOverloadResponse` gives the
provider's own overload error. Unlike a deny, the SDK is meant to retry it.

| Provider | `GatewayOverloadResponse` |
|---|---|
| `anthropic` | 529, `{"type":"error","error":{"type":"overloaded_error",...}}`, `x-should-retry: true` |
| `openai`, `azure-openai` and the OpenAI-compatible APIs | 503, `{"error":{"type":"server_error","code":"sandbox_gateway_overloaded",...}}`, `x-should-retry: true` |
| `bedrock` | 503, `x-amzn-ErrorType: ServiceUnavailableException`, `{"message":...}` |
| `sagemaker` | 503, `x-amzn-ErrorType: ServiceUnavailable`, `{"Message":...}`: the SageMaker runtime's own modeled 503 |

Every overload answer carries `Retry-After: 2`; Anthropic's and OpenAI's also carry
`retry-after-ms: 2000`, which their SDKs read first (`GatewayOverloadRetryAfter`). The Anthropic,
OpenAI and Node AWS SDKs wait that long before each retry; boto3 and aws-sdk-go-v2 ignore it and
use their own backoff.

Any other provider gets `ok == false`, and the gateway falls back to a generic 503.

`RegionFromHost` returns the same region as `ClassifyEndpoint` for every AWS host. For Vertex
AI and watsonx, `ClassifyEndpoint` (and so `NormalizeModelIdentity`) returns no region and is
left that way: the Models rollups key on that value, so widening it would change them.

## Copies

This is meant to be the only copy. Until the backend's services import it, the backend
still has its own under `internal/armosec-infra/apitypes/aiproviders`: the two were identical
when this package came back, the gateway functions on this page exist only here, and a change to the
shared part must be made to both.
