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
| `ModelLocation(path)` | where a request carries its model: `ModelInPath` for the Bedrock runtime and Gemini generate routes, `ModelInBody` (the top-level `ModelBodyField`, `model`) otherwise |
| `ModelFromPath(path)` | the model a path-addressed route names. Bedrock's id is decoded and may be an ARN with slashes; the Bedrock routes are `invoke`, `invoke-with-response-stream`, `converse`, `converse-stream` and `count-tokens` |
| `BedrockARNModel(model)` | the resource id and account of a Bedrock model ARN; a plain id comes back unchanged |
| `RegionFromHost(host)` | the region of a regional endpoint: AWS (`amazonaws.com`, `api.aws`), Vertex AI (`<region>-aiplatform.googleapis.com`) and watsonx (`<region>.ml.cloud.ibm.com`); empty otherwise |

A request with no model (a model listing, a file upload) has neither a path model nor a
`model` body field. The gateway then judges it on provider and region only.

## Copies

The backend keeps its own copy under `internal/armosec-infra/apitypes/aiproviders`. The
two were identical when this package came back; the gateway functions above exist only
here.
