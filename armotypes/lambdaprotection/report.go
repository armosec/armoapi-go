// Package lambdaprotection holds the wire types between the Lambda attacher in
// the customer's AWS account and ARMO (SUB-10642). Both endpoints sit behind
// careportsreceiver:
//
//   - the attacher report (POST): what the attacher found and did, one row per
//     function. It is the only source of the Lambda rows in the workload
//     inventory and of their protection status.
//   - the layer manifest (GET): which ARMO layer each region and architecture
//     should carry, and the contract the attacher writes onto a function.
//
// The attacher (cdr-agents) produces the report and consumes the manifest; the
// backend consumes the report and produces the manifest. Defining both here
// keeps the two sides from drifting.
package lambdaprotection

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// CurrentReportVersion is the AttacherReport.ReportVersion this package writes.
const CurrentReportVersion = 1

// RunType says what kind of attacher run produced a report.
type RunType string

const (
	// RunTypeFull is the full pass (every ~6 h): every function in every
	// enabled region. Once every batch of a full run has arrived, the backend
	// marks the account's functions the run did not name as gone.
	RunTypeFull RunType = "full"
	// RunTypeCheck is the periodic check (~10 min). It names the functions it
	// looked at; functions it did not name are left as they are.
	RunTypeCheck RunType = "check"
	// RunTypeEvent is one EventBridge event (CreateFunction,
	// UpdateFunctionConfiguration, UpdateFunctionCode, TagResource,
	// UntagResource) in the home region. It names only the functions the
	// event touched. An UpdateFunctionCode event only reports the function
	// (its new CodeSha256 and LastModified); it never attaches or detaches.
	RunTypeEvent RunType = "event"
)

// AttachStatus is a function's protection status. It is the inventory's
// status column; there is no failed state, a retryable error stays pending.
type AttachStatus string

const (
	// StatusNotTagged: the function does not carry the opt-in tag and has no
	// ARMO layer. The inventory shows an empty status and the Add button.
	StatusNotTagged AttachStatus = "not_tagged"
	// StatusPending: tagged but not attached yet, or the last attach or
	// detach hit a retryable error (Reason says which). Retried on the next run.
	StatusPending AttachStatus = "pending"
	// StatusProtected: the ARMO layer and env vars are on $LATEST.
	// LayerARN and AgentVersion say which release.
	StatusProtected AttachStatus = "protected"
	// StatusNotSupported: tagged, but the function can't take the agent.
	// Reason says why.
	StatusNotSupported AttachStatus = "not_supported"
)

// Reason explains a pending or not-supported status. The codes are stable:
// the UI maps them to text, and Message carries the details.
type Reason string

// Reasons for StatusNotSupported (connect-flow.md §3.3, safety skips).
const (
	ReasonUnsupportedRuntime      Reason = "unsupported_runtime"
	ReasonUnsupportedArchitecture Reason = "unsupported_architecture"
	ReasonContainerImage          Reason = "container_image"
	// ReasonLowMemory is reserved: phase 1 has no memory floor (the agent is
	// slimmed instead), so no rule produces it yet.
	ReasonLowMemory          Reason = "low_memory"
	ReasonLowTimeout         Reason = "low_timeout"
	ReasonLayerLimit         Reason = "layer_limit"
	ReasonSizeLimit          Reason = "size_limit"
	ReasonEnvSizeLimit       Reason = "env_size_limit"
	ReasonWrapperUnchainable Reason = "wrapper_unchainable"
	ReasonCMKNoAccess        Reason = "cmk_env_no_access"
	ReasonSnapStart          Reason = "snapstart"
	ReasonManagedInstances   Reason = "managed_instances"
	ReasonEdge               Reason = "edge"
	ReasonArmoOwned          Reason = "armo_owned"
	// ReasonConflict: another tool keeps replacing ARMO's exec wrapper with its
	// own, so the attacher stopped putting ARMO's back (connect-flow.md §4.3).
	// Message names the other wrapper. The customer restarts it by removing the
	// opt-in tag and adding it back.
	ReasonConflict Reason = "conflict"
)

// Reasons for StatusPending.
const (
	// ReasonInProgress: the function is being updated (State != Active or
	// LastUpdateStatus == InProgress).
	ReasonInProgress Reason = "in_progress"
	// ReasonLayerNotAvailable: the manifest has no layer for the function's
	// region and architecture yet.
	ReasonLayerNotAvailable Reason = "layer_not_available"
	// ReasonAttachError: UpdateFunctionConfiguration failed on attach.
	ReasonAttachError Reason = "attach_error"
	// ReasonDetachError: the tag was removed but the detach failed, so the
	// ARMO layer is still on the function.
	ReasonDetachError Reason = "detach_error"
)

// notSupportedReasons and pendingReasons are the reasons each status accepts.
var (
	notSupportedReasons = map[Reason]bool{
		ReasonUnsupportedRuntime: true, ReasonUnsupportedArchitecture: true,
		ReasonContainerImage: true, ReasonLowMemory: true, ReasonLowTimeout: true,
		ReasonLayerLimit: true, ReasonSizeLimit: true, ReasonEnvSizeLimit: true,
		ReasonWrapperUnchainable: true, ReasonCMKNoAccess: true, ReasonSnapStart: true,
		ReasonManagedInstances: true, ReasonEdge: true, ReasonArmoOwned: true,
		ReasonConflict: true,
	}
	pendingReasons = map[Reason]bool{
		ReasonInProgress: true, ReasonLayerNotAvailable: true,
		ReasonAttachError: true, ReasonDetachError: true,
	}
)

// AttacherReport is the body of the attacher report (POST
// /cloud/v1/lambda/attacher/report?customerGUID=<guid>, X-API-KEY header).
// One run sends one or more reports: the header fields repeat on every batch,
// Functions holds the batch's rows.
type AttacherReport struct {
	ReportVersion int `json:"reportVersion"`
	// MessageID is unique per POST (UUID), for tracing and dedupe of retries.
	MessageID string `json:"messageId"`
	// RunID is shared by every batch of one run (UUID).
	RunID   string  `json:"runId"`
	RunType RunType `json:"runType"`
	// Batch places this report within its run.
	Batch Batch `json:"batch"`
	// AttacherVersion is the attacher's release (semver).
	AttacherVersion string `json:"attacherVersion"`
	AWSAccountID    string `json:"awsAccountId"`
	// HomeRegion is the region of the CADR stack the attacher runs in.
	HomeRegion string    `json:"homeRegion"`
	StartedAt  time.Time `json:"startedAt"`
	// ManifestRevision is the Manifest.Revision the run applied, or empty if
	// the attacher could not fetch a manifest.
	ManifestRevision string `json:"manifestRevision,omitempty"`
	// Regions is set on the last batch of a full or check run: one entry per
	// region the run covered, with its counts.
	Regions   []RegionSummary  `json:"regions,omitempty"`
	Functions []FunctionReport `json:"functions"`
}

// Batch places a report within its run. The attacher does not know the
// number of batches in advance (a full pass may be checkpointed across
// invocations), so the last batch says so instead.
type Batch struct {
	// Index is 0-based and increases by one per batch of the run.
	Index int `json:"index"`
	// Last is true on the final batch of the run.
	Last bool `json:"last"`
}

// RegionSummary is one region's outcome in a run.
type RegionSummary struct {
	Region string `json:"region"`
	// Error is set when the attacher could not list the region; its counts
	// are then incomplete and a full run must not mark its functions as gone.
	Error  string       `json:"error,omitempty"`
	Counts StatusCounts `json:"counts"`
}

// StatusCounts counts functions by status.
type StatusCounts struct {
	// Total is the number of distinct function ARNs the run reported in the
	// region, across all its batches: a function listed twice (a resumed
	// pass) counts once. The backend compares it with the distinct rows it
	// stored for the run to know every batch arrived before it marks
	// functions as gone.
	Total        int `json:"total"`
	NotTagged    int `json:"notTagged"`
	Pending      int `json:"pending"`
	Protected    int `json:"protected"`
	NotSupported int `json:"notSupported"`
}

// validate checks the counts are not negative and add up to Total: the
// backend sweeps a region only when it stored Total rows from the run.
func (c StatusCounts) validate() error {
	if c.Total < 0 || c.NotTagged < 0 || c.Pending < 0 || c.Protected < 0 || c.NotSupported < 0 {
		return errors.New("counts must not be negative")
	}
	if sum := c.NotTagged + c.Pending + c.Protected + c.NotSupported; sum != c.Total {
		return fmt.Errorf("counts add up to %d, not total %d", sum, c.Total)
	}
	return nil
}

// FunctionReport is one function: the inventory row and its status. It names
// $LATEST only. It never carries env var values, except the path of the other
// wrapper in the Message of ReasonConflict.
type FunctionReport struct {
	// ARN is the unqualified function ARN (no version or alias); it keys the
	// row together with the customer.
	ARN    string `json:"arn"`
	Name   string `json:"name"`
	Region string `json:"region"`
	// Runtime is Lambda's runtime ID (e.g. "python3.12"); empty for container
	// images. The agent can't read it, so the inventory gets it from here.
	Runtime string `json:"runtime,omitempty"`
	// Architecture is "x86_64" or "arm64".
	Architecture string `json:"architecture"`
	MemoryMB     int32  `json:"memoryMB"`
	// PackageType is "Zip" or "Image".
	PackageType string            `json:"packageType,omitempty"`
	Tags        map[string]string `json:"tags,omitempty"`

	Status AttachStatus `json:"status"`
	// Reason is required for not_supported and optional for pending.
	Reason Reason `json:"reason,omitempty"`
	// Message is the human-readable detail of Reason (e.g. the AWS error).
	Message string `json:"message,omitempty"`
	// LayerARN and AgentVersion are set for protected: the ARMO layer version
	// on the function and the agent release it maps to in the manifest.
	LayerARN     string `json:"layerArn,omitempty"`
	AgentVersion string `json:"agentVersion,omitempty"`
	// Disabled is true when a protected function has the kill switch set.
	Disabled bool `json:"disabled,omitempty"`

	// CodeSha256 and LastModified come from the same GetFunctionConfiguration
	// read of $LATEST. Together they are the profile reset signal: when
	// CodeSha256 changes, new code was deployed and the backend starts a new
	// profile for the function; LastModified says when that happened.
	CodeSha256 string `json:"codeSha256,omitempty"`
	// LastModified is the function's LastModified: when its code or
	// configuration last changed.
	LastModified *time.Time `json:"lastModified,omitempty"`
	ObservedAt   time.Time  `json:"observedAt"`

	// What $LATEST is configured to use, for the function's graph. All are
	// optional: a function may have none, and an older attacher sends none.

	// RoleARN is the function's execution role.
	RoleARN string `json:"roleArn,omitempty"`
	// Layers are the customer's layer version ARNs; ARMO's layer is left out.
	Layers []string `json:"layers,omitempty"`
	// VPC is set when the function is attached to a VPC.
	VPC *VPCConfig `json:"vpc,omitempty"`
	// DeadLetterTargetARN is the SQS queue or SNS topic that receives the
	// asynchronous events the function failed to process.
	DeadLetterTargetARN string `json:"deadLetterTargetArn,omitempty"`
	// FileSystems are the file systems mounted into the function.
	FileSystems []FileSystem `json:"fileSystems,omitempty"`
}

// VPCConfig is the VPC a function is attached to.
type VPCConfig struct {
	VPCID            string   `json:"vpcId"`
	SubnetIDs        []string `json:"subnetIds,omitempty"`
	SecurityGroupIDs []string `json:"securityGroupIds,omitempty"`
}

// FileSystem is one file system mounted into a function.
type FileSystem struct {
	// ARN is the access point's ARN.
	ARN            string `json:"arn"`
	LocalMountPath string `json:"localMountPath,omitempty"`
}

// Validate checks what careportsreceiver can reject before the report goes on.
func (r *AttacherReport) Validate() error {
	var errs []error
	if r.ReportVersion < 1 {
		errs = append(errs, errors.New("reportVersion is required"))
	}
	if r.MessageID == "" {
		errs = append(errs, errors.New("messageId is required"))
	}
	if r.RunID == "" {
		errs = append(errs, errors.New("runId is required"))
	}
	switch r.RunType {
	case RunTypeFull, RunTypeCheck, RunTypeEvent:
	default:
		errs = append(errs, fmt.Errorf("unknown runType %q", r.RunType))
	}
	if r.Batch.Index < 0 {
		errs = append(errs, errors.New("batch.index must not be negative"))
	}
	if r.AWSAccountID == "" {
		errs = append(errs, errors.New("awsAccountId is required"))
	}
	if r.AttacherVersion == "" {
		errs = append(errs, errors.New("attacherVersion is required"))
	}
	for i, rs := range r.Regions {
		if err := rs.Counts.validate(); err != nil {
			errs = append(errs, fmt.Errorf("regions[%d] (%s): %w", i, rs.Region, err))
		}
	}
	if r.StartedAt.IsZero() {
		errs = append(errs, errors.New("startedAt is required"))
	}
	for i := range r.Functions {
		if err := r.Functions[i].Validate(); err != nil {
			errs = append(errs, fmt.Errorf("functions[%d]: %w", i, err))
		} else if acct := strings.Split(r.Functions[i].ARN, ":")[4]; r.AWSAccountID != "" && acct != r.AWSAccountID {
			errs = append(errs, fmt.Errorf("functions[%d]: arn is in account %s, not %s", i, acct, r.AWSAccountID))
		}
	}
	return errors.Join(errs...)
}

// Validate checks one function row.
func (f *FunctionReport) Validate() error {
	var errs []error
	if f.ARN == "" {
		errs = append(errs, errors.New("arn is required"))
	} else if region, ok := unqualifiedFunctionARNRegion(f.ARN); !ok {
		errs = append(errs, fmt.Errorf("arn %q is not an unqualified Lambda function ARN ($LATEST only, no version or alias)", f.ARN))
	} else if f.Region != "" && region != f.Region {
		errs = append(errs, fmt.Errorf("arn is in region %s, not %s", region, f.Region))
	}
	if f.Region == "" {
		errs = append(errs, errors.New("region is required"))
	}
	if f.ObservedAt.IsZero() {
		errs = append(errs, errors.New("observedAt is required"))
	}
	switch f.Status {
	case StatusNotTagged:
	case StatusProtected:
		if f.LayerARN == "" {
			errs = append(errs, errors.New("protected needs layerArn"))
		}
	case StatusPending:
		if f.Reason != "" && !pendingReasons[f.Reason] {
			errs = append(errs, fmt.Errorf("reason %q is not a pending reason", f.Reason))
		}
	case StatusNotSupported:
		if !notSupportedReasons[f.Reason] {
			errs = append(errs, fmt.Errorf("not_supported needs a not-supported reason, got %q", f.Reason))
		}
	default:
		errs = append(errs, fmt.Errorf("unknown status %q", f.Status))
	}
	return errors.Join(errs...)
}

// unqualifiedFunctionARNRegion returns the region of an unqualified Lambda
// function ARN (arn:<partition>:lambda:<region>:<account>:function:<name>).
// A version or alias qualifier makes it false: rows are $LATEST only.
func unqualifiedFunctionARNRegion(arn string) (string, bool) {
	p := strings.Split(arn, ":")
	if len(p) != 7 || p[0] != "arn" || p[2] != "lambda" || p[5] != "function" ||
		p[3] == "" || p[4] == "" || p[6] == "" {
		return "", false
	}
	return p[3], true
}
