---
type: feature
status: active
owner: "@armosec/runtime"
scope: repo
related_code:
  - armotypes/monitoredunits/monitoredunits.go
  - armotypes/monitoredunits/hostjob.go
  - armotypes/ciidentity.go
  - armotypes/runtimeincidents.go
---

# Monitored units message, `workloadLabels` and CI identity

Wire types that a sensor and the backend share, so that the backend can tell which units a
sensor monitored and when, and can link an alert to the CI job that ran in the unit.

Design and rules of the contract:
`shared-designs-and-docs/projects/epics/github-runners-protection/sensor-backend-contract.md`.
This doc describes the types. The contract doc is the source of truth for the behavior of both
sides.

| Type | Package | Sent by | Read by |
|------|---------|---------|---------|
| `Message`, `Entry`, `Unit`, `K8sPodAttributes` | `armotypes/monitoredunits` | private-node-agent | event-ingester-service |
| `HostJobAttributes`, `ActionInfo`, `SensorReport` | `armotypes/monitoredunits` | private-node-agent (runner mode), the sensor GitHub Action | event-ingester-service |
| `RuntimeAlertK8sDetails.WorkloadLabels` | `armotypes` | node-agent | event-ingester-service |
| `CIIdentity`, `GitHubCIIdentity` | `armotypes` | private-node-agent (runner mode) | event-ingester-service |

## Monitored units message (`armotypes/monitoredunits`)

A sensor reports the units it monitors. A unit is a pod today (`UnitKindK8sPod`), and can be
another kind later. The sensor sends a `Message`:

- when monitoring of a unit starts or stops: an `Entry` of type `start` or `stop`;
- periodically, with the IDs of all units it monitors now (`MonitoredUnitIDs`).

The message is JSON. The package has no `bson` tags: how a consumer stores the data is its own
design.

### `Message`

| Field | JSON | Meaning |
|-------|------|---------|
| `SchemaVersion` | `schemaVersion` | `SchemaVersion` (1). Raised only by a change that breaks an existing field |
| `AgentVersion` | `agentVersion` | Version of the sensor |
| `AgentStartedAt` | `agentStartedAt` | When the sensor process started. It identifies the sensor run |
| `ClusterName` | `clusterName` | The Kubernetes cluster of the sensor. Required from a sensor in a cluster. Absent outside a cluster |
| `Node` | `node` | Node name in a cluster, host name elsewhere |
| `CloudMetadata` | `cloudMetadata` | The machine of the sensor: provider, account, region, instance. Optional. The existing `armotypes.CloudMetadata`, so its fields are snake_case as on other messages |
| `SentAt` | `sentAt` | When the message was sent |
| `IntervalSeconds` | `intervalSeconds` | Interval of the periodic list on this sensor |
| `Entries` | `entries` | Start and stop entries. May be empty |
| `MonitoredUnitIDs` | `monitoredUnitIds` | Only in a periodic list. See below |

The message carries the cluster and the machine itself. A consumer behind a queue does not
depend on the HTTP query parameters of the request that delivered the message. `ClusterName` in
the body is the only cluster identity that the consumer uses: a `k8s-pod` entry of a message
without it is dropped, and the receiver rejects a request whose `clusterName` query parameter
differs from it.

**Absent list and empty list are different.** `MonitoredUnitIDs` is a slice with the JSON tag
`omitzero`:

- a nil slice (the field is absent): the message is not a periodic list;
- a non-nil empty slice (`[]`): the sensor is alive and monitors nothing.

`Entries` is always sent as a list. `Message` has a `MarshalJSON` that encodes a nil `Entries`
as `[]`, so a periodic list with no entries does not send `null`.

Use `SetMonitoredUnitIDs` to build a periodic list and `IsPeriodicList` to test for one.

### `Entry` and `Unit`

| Field | In | Meaning |
|-------|----|---------|
| `Type` | both | `EntryTypeStart` or `EntryTypeStop` |
| `Reason` | both | See the reasons below |
| `Unit.Kind`, `Unit.ID` | both | The kind and the ID of the unit. For a pod the ID is the pod UID |
| `Unit.StartedAt` | start | When the unit started |
| `Unit.Attributes` | start | Raw JSON whose shape depends on the kind. For a pod: `K8sPodAttributes` |
| `MonitoredFrom` | start | When the sensor started to monitor the unit |
| `MonitoredUntil` | stop | When the sensor stopped monitoring the unit |
| `CI` | both, optional | See "CI identity" |

A stop entry carries only `Unit.Kind` and `Unit.ID`, except a `ci-job` stop entry (below).

Reasons:

| Constant | Value | Entry | Set by |
|----------|-------|-------|--------|
| `ReasonUnitStarted` | `unit-started` | start | sensor |
| `ReasonAgentStarted` | `agent-started` | start | sensor |
| `ReasonUnitEnded` | `unit-ended` | stop | sensor |
| `ReasonAgentStopping` | `agent-stopping` | stop | sensor |
| `ReasonTimeout` | `timeout` | stop | consumer only. A sensor never sends it |

`K8sPodAttributes` fields:

| Field | JSON | Meaning |
|-------|------|---------|
| `PodName`, `Namespace` | `podName`, `namespace` | The pod |
| `Labels` | `labels` | The pod labels |
| `WorkloadKind`, `WorkloadName` | `workloadKind`, `workloadName` | The owner workload, as the sensor resolves it |
| `WorkloadLabels` | `workloadLabels` | The owner workload labels. See "`workloadLabels` on the alert" |
| `ContainerNames` | `containerNames`, optional, `omitzero` | Names of `spec.containers`, in spec order |
| `InitContainerNames` | `initContainerNames`, optional, `omitzero` | Names of `spec.initContainers`, in spec order, native sidecars (`restartPolicy: Always`) included |

The two name lists are absent (nil, JSON tag `omitzero`) when the sensor does not know the pod
spec, or predates the fields. A known spec sends both lists, an empty one as `[]` (a pod with no
init container sends `"initContainerNames": []`). A consumer reads absent as "not known" and `[]`
as "none". They let the consumer
tell how a pod runs without a call to the cluster: an ARC runner pod in dind mode has a `dind`
container, a regular container in older ARC charts and a native sidecar in recent ones (seen on ARC 0.15.1),
so the consumer looks in both lists.

`NewK8sPodUnit` builds the unit of a start entry. `Unit.K8sPodAttributes()` decodes the
attributes, and returns an error for another kind or for a unit with no attributes (absent, or a
JSON `null`).

### Compatibility rules

- `EntryType`, `Reason` and `UnitKind` are plain strings. Decoding does not reject a value that
  has no constant. A consumer keeps what it does not know.
- `Unit.Attributes` is raw JSON for the same reason: the attributes of an unknown kind pass
  through unchanged.
- A new optional field does not raise `SchemaVersion`.
- Decoding never rejects a message. `Message.Validate()` checks only the rules that tie fields
  together, today the `ci-job` rules (see below). What a consumer does with a message that fails
  is its own decision.

The examples of the contract are the golden files in `armotypes/monitoredunits/testdata/`. The
tests decode and encode them and compare the JSON.

### The `host-job` unit (GitHub-hosted runners)

`UnitKindHostJob` (`host-job`) is one CI job on a host outside Kubernetes, such as a
GitHub-hosted runner. Contract: section 16 of the contract doc. The types are in
`armotypes/monitoredunits/hostjob.go`.

- `Unit.ID` is an opaque string, unique per job run. A consumer never parses it.
- `Unit.Attributes` is a `HostJobAttributes`: `kernelRelease`, `osId`, `osVersion`, `arch`
  (`x64`, `arm64`), `imageOs`, `imageVersion`, `deliveryMode` (`binary`: the only delivery way in
  phase 3a; `image` is reserved for later and not sent), `sensorRef` (the SHA-256 checksum of the
  sensor package),
  `signals` (one key per signal: `exec`, `open`, `connect`, `dns`; value `ok`, `missing` or
  `degraded`) and `signalsCheckedAt`. All optional. `NewHostJobUnit` builds the unit and
  `Unit.HostJobAttributes()` decodes it, with the same errors as `K8sPodAttributes()`.
- Two senders use the same message. `Message.Sender` (`sender`) is `agent` (or absent) or
  `action`, the CI step that starts the sensor.
- The action sends two new entry types: `launch` (`EntryTypeLaunch`, reasons `starting`,
  `skipped-unsupported`, `skipped-disabled`, with `launchedAt` and `action`) and `report`
  (`EntryTypeReport`, reason `job-end`, with `reportedAt`, `action` and `sensor`).
- `sensor` is a `SensorReport`: `state` (`running`, `exited`, `never-started`, `not-launched`),
  `exitCode` (a pointer, so that `0` is sent), `reason` (a short code such as
  `binary-download-failed`; `image-pull-failed` is reserved for an image delivery and not sent in
  phase 3a) and `lastStatusAt`.
- A new stop reason `sensor-error` (`ReasonSensorError`) carries a short code in `Entry.Error`.
- `Message.Sequence` (`sequence`) and `Message.EventsDropped` (`eventsDropped`) are reserved for
  gap detection. Zero means not sent.

Every new field is optional and has `omitempty`, so a phase 1 message encodes to the same JSON as
before. Golden files: `host_job_launch.json`, `host_job_start.json`, `host_job_report.json`.

### The `ci-job` unit (ARC runner pods)

`UnitKindCIJob` (`ci-job`) is one CI job on a runner pod in Kubernetes, such as an ARC runner.
Contract: the ARC section of the contract doc, next to section 16. The types are in
`armotypes/monitoredunits/cijob.go`.

- `Unit.ID` is `<pod UID>/job/<worker start time>`, the start time of the job's worker process
  (`Runner.Worker` on GitHub) in decimal nanoseconds since boot, so the same job keeps its ID
  across a sensor restart. `CIJobUnitID` builds it. A consumer stores it and does not need to
  parse it.
- `Unit.StartedAt` is the worker's start in wall-clock time, the same value as
  `ci.jobStartedAt` on the job's alerts.
- `Unit.Attributes` is a `CIJobAttributes`: `podName`, `namespace`, `podUID` and `jobState`.
  `jobState` is `running` on the start entry; on the stop entry `ended` when the sensor saw the
  worker exit, otherwise `unknown`. Unlike a `k8s-pod` stop entry, a `ci-job` stop entry carries
  the attributes. `NewCIJobUnit` builds the unit and `Unit.CIJobAttributes()` decodes it, with
  the same errors as `K8sPodAttributes()`.
- Reasons are the existing ones: start with `unit-started` (the worker's exec), or
  `agent-started` (a sensor restart found the worker running); stop with `unit-ended` (the worker
  exited, or the pod went first), `agent-stopping` or `timeout` (consumer only).
- **A `ci-job` entry carries no `ci` block.** The job's environment is not trusted, and a run ID
  stored in coverage would be read as a fact. The runner is named by its pod.
- **`clusterName` is required** in a message with a `ci-job` entry. `Message.Validate()` returns
  `ErrCIJobWithoutCluster` for one without it, and `ErrCIJobWithCI` for a `ci-job` entry with a
  `ci` block.

Golden files: `ci_job_start.json`, `ci_job_stop.json`.

## `workloadLabels` on the alert

`RuntimeAlertK8sDetails.WorkloadLabels` holds the labels of the pod's owner workload, the one
named in `WorkloadKind` and `WorkloadName`. It is needed when a label that identifies the
workload is on the owner and not on the pod, as for a pod that a Job creates.

| Case | Value | JSON |
|------|-------|------|
| The workload is the pod itself | nil | field absent |
| The owner has labels | the labels | `"workloadLabels": {"k": "v"}` |
| The owner has no labels | empty map | `"workloadLabels": {}` |

The JSON tag is `omitzero`, not `omitempty`, so that the empty map is sent. A consumer uses
this to recognize an old sender with no version check: a workload kind that is not `Pod`, with
no `workloadLabels` field, means that the sender predates the field. A sender must therefore set
a non-nil map whenever the workload is not the pod.

Limits:

- `omitzero` needs Go 1.24 and `encoding/json`. A service that encodes the alert again with
  another JSON library must check that the library keeps the empty map.
- The `bson` tag keeps `omitempty`, so the difference between absent and empty is lost in
  storage. A consumer that needs it reads it from the JSON at ingest.

`K8sPodAttributes.WorkloadLabels` follows the same rule.

## CI identity

`CIIdentity` is the CI identity that a sensor reports about itself. It is optional enrichment:
`RuntimeAlert.CI` (JSON `ci`), next to the Kubernetes and ECS details, and `Entry.CI`.

```json
"ci": { "provider": "github", "github": { "runnerName": "vm-runner-7", "runId": 9912, "attempt": 2, "job": "build" } }
```

- **Each provider has its own block.** The keys of a run differ between CI systems, so the
  fields are not generalized. A new provider adds a `CIProvider` constant and a block next to
  `GitHub`. A consumer that does not know a provider still reads `provider` and ignores the block.
- **Every field of a block is optional.** A sensor sends what it knows.
- **The values are keys for a lookup, not facts.** The reporting workload may run untrusted
  code. A consumer confirms the values with the CI system before it shows them as verified.
- **Who sends it.** A sensor with no pod labels, such as the host agent on a GitHub-hosted
  runner, sends it on every `host-job` entry and every alert. A Kubernetes sensor sends it on
  alerts from CI runner pods (ARC), from the job's environment; for other pods it leaves it nil,
  and the consumer derives the identity from the pod labels and `workloadLabels`. It is never on a
  `ci-job` entry.

What the sensor observed itself sits on `ci`, next to `provider`, not in a provider block:

| JSON | Meaning |
|------|---------|
| `jobState` | The job-running state of the runner when the alert was stamped: `before-job` (no job started, and no event lost since the runner started), `running`, `ended` (the alert belongs to the job that ended), `unknown` |
| `jobStartedAt` | When the sensor saw the job start (on ARC, the `Runner.Worker` exec) |
| `jobEndedAt` | When the sensor saw the job end. With `ended` |
| `hintSource` | Where the provider block was read: `process` (the alerting process's environment), `ancestor` (an ancestor's), `none` (no CI environment found; no provider block) |

```json
"ci": { "provider": "github", "jobState": "running", "jobStartedAt": "2026-12-03T10:00:01Z", "hintSource": "ancestor",
        "github": { "runnerName": "arc-k8s-test-runner-6qn6k", "runnerEnvironment": "self-hosted", "runId": 46582544654, "attempt": 1 } }
```

All four are optional and plain strings or times. Golden files: `armotypes/testdata/ci_identity_arc_*.json`,
one per state.

`GitHubCIIdentity` fields, each with its source on the runner:

| JSON | Source | Role |
|------|--------|------|
| `repositoryId` | `GITHUB_REPOSITORY_ID` | Key |
| `runId` | `GITHUB_RUN_ID` | Key |
| `attempt` | `GITHUB_RUN_ATTEMPT` | Key |
| `runnerName` | `RUNNER_NAME` | Key. Not unique across runs on a hosted runner |
| `checkRunId` | the `job.check_run_id` expression | Key, used first when set. The job ID of the GitHub jobs API |
| `job` | `GITHUB_JOB` | Display only, never a join key: the job key of the workflow file, which repeats in a matrix |
| `repository`, `eventName`, `actorId` | `GITHUB_REPOSITORY`, `GITHUB_EVENT_NAME`, `GITHUB_ACTOR_ID` | Check against the stored GitHub data |
| `workflowRef`, `ref`, `sha` | `GITHUB_WORKFLOW_REF`, `GITHUB_REF`, `GITHUB_SHA` | Display only |
| `runnerEnvironment` | `RUNNER_ENVIRONMENT` (`github-hosted`, `self-hosted`) | Selects the hosted-runner rules. ARC sends `self-hosted` |
| `ownerId` | `GITHUB_REPOSITORY_OWNER_ID` | Check against the stored GitHub data |
| `owner` | `GITHUB_REPOSITORY_OWNER` | Display only |
| `headRef` | `GITHUB_HEAD_REF` (pull requests only) | Display only |

The key of a hosted job run is (`repositoryId`, `runId`, `attempt`, `runnerName`), or
`checkRunId` when it is set.

## Consumers

- private-node-agent builds and sends the monitored units message.
- node-agent fills `WorkloadLabels` on the alert.
- event-ingester-service (armosec/backend) reads all three.
