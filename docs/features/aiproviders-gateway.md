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
(`NormalizeModelIdentity`). The private-node-agent gateway processor uses it to classify
each decrypted request before it judges the request against the pod's policy. It cannot
import the backend's copy, which lives in a module that resolves only inside the backend
monorepo, so the package lives here again.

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

`RegionFromHost` returns the same region as `ClassifyEndpoint` for every AWS host. For Vertex
AI and watsonx, `ClassifyEndpoint` (and so `NormalizeModelIdentity`) returns no region and is
left that way: the Models rollups key on that value, so widening it would change them.

## Copies

This is meant to be the only copy. Until the backend's services import it, the backend
still has its own under `internal/armosec-infra/apitypes/aiproviders`: the two were identical
when this package came back, the gateway functions above exist only here, and a change to the
shared part must be made to both.
