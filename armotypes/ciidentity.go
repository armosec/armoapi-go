package armotypes

// CIProvider names the CI system that a CIIdentity describes.
type CIProvider string

const (
	CIProviderGitHub CIProvider = "github"
)

// CIIdentity is the CI identity that a sensor reports about itself: which CI
// system runs the workload, and the keys of the run in that system. It is
// optional enrichment, next to the Kubernetes and ECS details of an alert, and
// on an entry of a monitored units message.
//
// A sensor sets it only when it knows its own CI identity (for example a sensor
// on a VM runner). A sensor that reports Kubernetes pods does not set it: the
// consumer derives the identity from the pod and workload labels.
//
// The values are keys for a lookup in the CI system, not facts. The reporting
// workload may run untrusted code, so a consumer must confirm them with the CI
// system before it shows them as verified.
//
// Each provider has its own block, because the keys of a run differ between CI
// systems. Exactly one block matches Provider. A consumer that does not know a
// provider still gets Provider, and ignores the block.
//
// Wire contract: docs/features/monitored-units.md
type CIIdentity struct {
	Provider CIProvider        `json:"provider" bson:"provider"`
	GitHub   *GitHubCIIdentity `json:"github,omitempty" bson:"github,omitempty"`
}

// GitHubRunnerEnvironment is the RUNNER_ENVIRONMENT value of a GitHub Actions
// runner. A plain string: a consumer keeps a value it does not know.
type GitHubRunnerEnvironment string

const (
	RunnerEnvironmentGitHubHosted GitHubRunnerEnvironment = "github-hosted"
	RunnerEnvironmentSelfHosted   GitHubRunnerEnvironment = "self-hosted"
)

// GitHubCIIdentity holds the keys of a GitHub Actions job run. Every field is
// optional: a sensor sends what it knows.
//
// The key of a job run on a GitHub-hosted runner is (RepositoryID, RunID,
// Attempt, RunnerName), or CheckRunID when it is set. The other fields are for
// a check against the stored GitHub data, or for display.
type GitHubCIIdentity struct {
	// RunnerName is the name of the runner as registered in GitHub
	// (RUNNER_NAME). On a GitHub-hosted runner it is not unique across runs.
	RunnerName string `json:"runnerName,omitempty" bson:"runnerName,omitempty"`
	// RunID is the ID of the workflow run (GITHUB_RUN_ID).
	RunID int64 `json:"runId,omitempty" bson:"runId,omitempty"`
	// Attempt is the run attempt, starting at 1 (GITHUB_RUN_ATTEMPT).
	Attempt int `json:"attempt,omitempty" bson:"attempt,omitempty"`
	// Job is the job key of the workflow file (GITHUB_JOB). It repeats in a
	// matrix and differs from a job's display name. Display only: never a join
	// key.
	Job string `json:"job,omitempty" bson:"job,omitempty"`
	// RepositoryID is the ID of the repository (GITHUB_REPOSITORY_ID).
	RepositoryID int64 `json:"repositoryId,omitempty" bson:"repositoryId,omitempty"`
	// CheckRunID is the ID of the job (the job.check_run_id expression), the
	// same ID as in the GitHub jobs API. When set, it is the key of the job run.
	CheckRunID int64 `json:"checkRunId,omitempty" bson:"checkRunId,omitempty"`
	// Repository is owner/name (GITHUB_REPOSITORY). For a check only.
	Repository string `json:"repository,omitempty" bson:"repository,omitempty"`
	// WorkflowRef is the workflow file path and ref (GITHUB_WORKFLOW_REF). For
	// display only.
	WorkflowRef string `json:"workflowRef,omitempty" bson:"workflowRef,omitempty"`
	// EventName is the event that started the run (GITHUB_EVENT_NAME). For a
	// check only.
	EventName string `json:"eventName,omitempty" bson:"eventName,omitempty"`
	// Ref is GITHUB_REF. On a pull request it is the merge ref. For display only.
	Ref string `json:"ref,omitempty" bson:"ref,omitempty"`
	// SHA is GITHUB_SHA. On a pull request it is the merge commit. For display
	// only.
	SHA string `json:"sha,omitempty" bson:"sha,omitempty"`
	// ActorID is the ID of the user who started the run (GITHUB_ACTOR_ID). For a
	// check only: the login comes from GitHub.
	ActorID int64 `json:"actorId,omitempty" bson:"actorId,omitempty"`
	// RunnerEnvironment is github-hosted or self-hosted (RUNNER_ENVIRONMENT).
	RunnerEnvironment GitHubRunnerEnvironment `json:"runnerEnvironment,omitempty" bson:"runnerEnvironment,omitempty"`
}
