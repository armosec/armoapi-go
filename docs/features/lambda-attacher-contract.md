---
type: feature
status: active
owner: "@armosec/backend"
scope: repo
related_code:
  - armotypes/lambdaprotection/report.go
  - armotypes/lambdaprotection/manifest.go
---

# Lambda attacher contract (`armotypes/lambdaprotection`)

The wire types between the Lambda attacher, which runs in the customer's AWS
account as part of the CADR stack, and ARMO. Phase 1 of Lambda runtime
detection (epic SUB-10640, contract in SUB-10642). Both endpoints sit behind
careportsreceiver, so the customer's account talks to one ARMO endpoint with
the existing `customerGUID` query parameter and `X-API-KEY` header.

| Endpoint | Body | Producer → consumer |
|---|---|---|
| `POST /cloud/v1/lambda/attacher/report` | `AttacherReport` | attacher → careportsreceiver → backend storage (SUB-10654) |
| `GET /cloud/v1/lambda/manifest` | `Manifest` | cadashboardbe → careportsreceiver → attacher |

The agent heartbeat is a separate endpoint (SUB-10661) and not in this package.

Design: `projects/epics/lambda-runtime-detection/connect-flow.md` §6.1 in
shared-designs-and-docs, with example payloads. This package is the spec;
there is no separate OpenAPI file.

## Attacher report

One run (`runId`) sends one or more batches. The header repeats on every batch;
`batch.index` counts from 0 and `batch.last` marks the final one, because a
checkpointed full pass does not know its batch count in advance.

- `runType`: `full` (every function in every region; once every batch has
  arrived, functions it did not name are gone, except in regions whose
  `regions[].error` is set), `check` (periodic, updates only what it names),
  `event` (one EventBridge event: `CreateFunction`,
  `UpdateFunctionConfiguration`, `UpdateFunctionCode`, `TagResource` or
  `UntagResource`). An `UpdateFunctionCode` event only reports the function
  with its new `codeSha256` and `lastModified`; it never attaches or detaches.
- `regions[]`: per-region counts, on the last batch of a `full` or `check` run.
  `Validate` rejects negative counts and counts that don't add up to `total`.
  `counts.total` is the number of distinct function ARNs the run reported in
  that region across all its batches (a function listed twice after a resumed
  pass counts once): the backend marks a region's missing functions as
  gone only when it holds that many rows from the run, so a lost batch never
  deletes anything.
- `functions[]`: one row per function, `$LATEST` only, keyed by the
  unqualified ARN. ARN, name, region, runtime, architecture, memory, package
  type, tags, status, `codeSha256` and `lastModified` (the function's
  `CodeSha256` and `LastModified` from the same `GetFunctionConfiguration`
  read). Never env var values, except the other wrapper's path in the
  `message` of `conflict`.
- `codeSha256` and `lastModified` are the `$LATEST` profile reset signal: when
  `codeSha256` changes, new code was deployed and the backend starts a new
  profile for the function; `lastModified` says when the code changed. They
  are report fields, not env vars, because a code deploy doesn't touch the
  configuration and an env var would go stale (connect-flow §9 Q13). A deploy
  shows in the `UpdateFunctionCode` event report, and at the latest in the
  next check run.

`AttachStatus` is the inventory status column. There is no failed state:

| Status | Needs |
|---|---|
| `not_tagged` | nothing; the inventory shows the Add button |
| `pending` | optional `Reason`: `in_progress`, `layer_not_available`, `attach_error`, `detach_error` |
| `protected` | `layerArn`; `agentVersion` from the manifest; `disabled` while the kill switch is on |
| `not_supported` | a skip `Reason` (connect-flow §3.3): `unsupported_runtime`, `container_image`, `layer_limit`, `conflict`, … |

`AttacherReport.Validate` and `FunctionReport.Validate` enforce this table.
They also check that each `arn` is an unqualified function ARN (no version
or alias: rows are `$LATEST` only) in the row's `region` and the report's
`awsAccountId`, and that `startedAt` and each row's `observedAt` are set,
since the backend's gone sweep and stale-row guard compare them.
`unsupported_architecture` and `low_timeout` come from the manifest's
`architectures` and `minTimeoutSeconds` rules. The `minTimeoutSeconds` value
is set from the agent's overhead measurements (SUB-10663).
`conflict` means another tool keeps replacing ARMO's exec wrapper with its own,
so the attacher stopped putting ARMO's back (connect-flow §4.3). It is
`not_supported`, not `pending`, because the attacher does not try again until
the customer restarts it; `message` names the other wrapper.
`low_memory` stays reserved: phase 1 has no memory floor (the agent is
slimmed instead), so no manifest rule produces it.

## Manifest

Served per customer, so a release can go to a canary ring first.

- `releases[]` is the agent-to-layer version map: each agent release with its
  layer version ARN per region and architecture (version numbers differ per
  region) and its `contract`.
- `desiredAgentVersion` is the release tagged functions should carry. Rollback
  points it at an older release and sets `rollback`, which skips the
  per-account upgrade rate limit.
- `disable` is the kill switch: the layer stays and the attacher sets the
  release's `contract.env.disable` variable to `"true"`. Lambda still starts
  the agent extension; with the variable set the wrapper skips the shim and
  the agent stays idle. Wrapper and agent both treat the variable as on when
  it is set, whatever its value.
- `contract` carries the wrapper path, the env var names by role (exec
  wrapper, chained wrapper, customer GUID, API URL, storage URL, API key
  secret ARN, HTTPS proxy, disable, shim debug, wrapper conflicts, plus `remove`
  for names older releases used) and the supported-function rules (runtimes,
  architectures, package types, minimum timeout, layer, size and env size
  limits; no memory floor in phase 1). Agent-side changes
  ship as a new release in the manifest, not as an attacher release.
- `minAttacherVersion`: an older attacher changes no function.

Default env var names are exported constants (`EnvExecWrapper` =
`AWS_LAMBDA_EXEC_WRAPPER`, `EnvChainedWrapper` = `ARMO_CHAINED_WRAPPER`,
`EnvCustomerGUID`, `EnvAPIURL`, `EnvStorageURL` = `ARMO_STORAGE_URL` (value in the service discovery form `grpcs://<host>:443`),
`EnvAPIKeyRef` = `ARMO_API_KEY_REF`,
`EnvHTTPSProxy`, `EnvDisable` = `ARMO_DISABLE`, `EnvShimDebug` =
`ARMO_SHIM_DEBUG`, `EnvWrapperConflicts` = `ARMO_WRAPPER_CONFLICTS`, the
attacher's own record of wrapper fights, which the wrapper and the agent
ignore) and `DefaultWrapperPath` =
`/opt/armo/wrapper`. `DefaultEnvVarNames` builds the full set. A release's
`contract.env` is the per-release source: a role it names wins, and
`EnvVarNames.WithDefaults` fills the roles it leaves empty, so `env: {}`
means "all defaults". `EnvVarNames.All` lists what detach removes.

`Manifest.Validate` is for both sides: cadashboardbe must not serve an invalid
manifest, and the attacher keeps its cached manifest when a fetched one is
invalid. It checks each layer ARN is a full layer version ARN in the entry's
region, and that no layer ARN is in two releases (each maps to one agent
release). The manifest types carry `bson` tags equal to their `json` keys,
since config-service stores the manifest in Mongo. Lookups: `Desired`, `Release`, `ReleaseForLayerARN` (which agent a
function carries), `IsArmoLayer` (ours, any version), `Release.Layer`.

## Compatibility

`reportVersion` and `manifestVersion` start at 1. Adding optional fields is
compatible; renaming or removing one, or changing a status or reason code, is
not: the UI and the inventory query match on the codes. A new reason code is
safe only in this order: `Validate` rejects the whole report batch on a code it
doesn't know, so careportsreceiver and event-ingester-service must run a version
that knows it before any attacher sends it.

The examples in `armotypes/lambdaprotection/testdata` are decoded with unknown
fields disallowed and round-tripped in the tests, so they always match the
types.
