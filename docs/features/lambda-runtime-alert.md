---
type: reality
status: active
owner: "@armosec/runtime"
scope: repo
origin_project: shared-designs-and-docs/projects/epics/lambda-runtime-detection/agent-design.md
related_code:
  - armotypes/runtimeincidents.go
  - armotypes/storage_objects.go
---

# Lambda runtime alerts and profile scope

Wire types for the Lambda agent: the extension that runs in an AWS Lambda execution
environment and sends runtime alerts as `AlertSourcePlatformLambdaAgent`.

Design: `shared-designs-and-docs/projects/epics/lambda-runtime-detection/`,
agent-design §3.8 (what the agent puts on every alert) and profile-design §3.2
(profile key) and §3.3 (alert format). Those docs decide the behavior; this doc
describes the types.

## `RuntimeAlertLambdaDetails`

Embedded in `RuntimeAlert` the same way as `RuntimeAlertECSDetails`
(`json:",inline"`), so its keys sit at the top level of the alert. All are
`omitempty`.

| JSON key | Go field | Value |
|---|---|---|
| `functionArn` | `FunctionARN` | unqualified function ARN, `arn:aws:lambda:<region>:<account>:function:<name>` |
| `functionName` | `FunctionName` | function name |
| `functionVersion` | `FunctionVersion` | e.g. `7` or `$LATEST` |
| `memorySizeMB` | `MemorySizeMB` | configured memory, an int |
| `architecture` | `Architecture` | `x86_64` or `arm64` |
| `executionEnvironmentId` | `ExecutionEnvironmentID` | the agent's random environment ID, also the profile series ID |
| `invokedFunctionArn` | `InvokedFunctionARN` | qualified ARN of the invocation (shows the alias) |
| `requestId` | `RequestID` | the invocation's request ID |

`invokedFunctionArn` and `requestId` are empty for an alert raised outside an
invocation (init, or after the response).

**Key collisions.** `encoding/json` silently drops a key that two embedded
structs of `RuntimeAlert` share at the same depth. A new inlined field must not
reuse one of these keys; `TestRuntimeAlertEmbedsLambdaDetails` checks that every
Lambda key survives a marshal of `RuntimeAlert`. In BSON the keys are the same
and also flat at the top level of the stored alert
(`TestRuntimeAlertLambdaDetailsBSON`).

**Not validated yet.** `RuntimeAlert.Validate` does not require any Lambda field.
Per the design it will require `functionArn` and `functionVersion` for this
platform only once every released layer sends them, so an older layer's alerts
are not rejected.

## Profile scope for `HostTypeLambda`

`ValidateProfileScope` has a `lambda` case: `hostID` (the unqualified function
ARN), `cloudAccountIdentifier` and `region` are all required. `cluster` and
`namespace` are not checked. Other standalone host types still need only
`hostID`.
