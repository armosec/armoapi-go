package armotypes

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/armosec/armoapi-go/armotypes/cdr"
	"github.com/armosec/armoapi-go/armotypes/common"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apiserver/pkg/admission"
	"k8s.io/apiserver/pkg/authentication/user"
)

type AlertType int

const (
	AlertTypeRule AlertType = iota
	AlertTypeMalware
	AlertTypeAdmission
	AlertTypeCdr
	AlertTypeHttpRule
	AlertTypeNetworkScan
)

type AlertSourcePlatform int

const (
	AlertSourcePlatformUnknown     AlertSourcePlatform = iota
	AlertSourcePlatformK8sAgent                        // node-agent running on Kubernetes (user facing: "Kubernetes Node Agent")
	AlertSourcePlatformHostAgent                       // host-agent (user facing: "Linux Host Agent")
	AlertSourcePlatformCloud                           // CDR alerts from cloud sources (e.g. CloudTrail, Cloud Audit Logs) (user facing: "Cloud Log Agent")
	AlertSourcePlatformECSAgent                        // ecs-agent running on EC2 (user facing: "ECS Node Agent")
	AlertSourcePlatformPtraceAgent                     // ptrace-agent running on fargate or other environments without eBPF (user facing: "Linux Ptrace Agent")
	AlertSourcePlatformLambdaAgent                     // lambda-agent, the extension in an AWS Lambda function's execution environment (user facing: "AWS Lambda Agent")
)

type ProfileType int

const (
	ApplicationProfile ProfileType = iota
	NetworkProfile
)

type ProfileDependency int

const (
	Required ProfileDependency = iota
	Optional
	NotRequired
)

type ProfileMetadata struct {
	Status            string            `json:"status,omitempty" bson:"status,omitempty"`
	Completion        string            `json:"completion,omitempty" bson:"completion,omitempty"`
	Name              string            `json:"name,omitempty" bson:"name,omitempty"`
	FailOnProfile     bool              `json:"failOnProfile" bson:"failOnProfile"`
	Type              ProfileType       `json:"type" bson:"type"`
	ProfileDependency ProfileDependency `json:"profileDependency,omitempty" bson:"profileDependency,omitempty"`
	Error             string            `json:"errorMessage,omitempty" bson:"errorMessage,omitempty"`
}

type HostType string

const (
	HostTypeAci        HostType = "aci"
	HostTypeAks        HostType = "aks"
	HostTypeAutopilot  HostType = "autopilot"
	HostTypeAzureVm    HostType = "azurevm"
	HostTypeCloudRun   HostType = "cloudrun"
	HostTypeDoks       HostType = "doks"
	HostTypeDroplet    HostType = "droplet"
	HostTypeEc2        HostType = "ec2"
	HostTypeEcsEc2     HostType = "ecs-ec2"
	HostTypeEcsFargate HostType = "ecs-fargate"
	HostTypeEksEc2     HostType = "eks-ec2"
	HostTypeEksFargate HostType = "eks-fargate"
	HostTypeGce        HostType = "gce"
	HostTypeGke        HostType = "gke"
	HostTypeKubernetes HostType = "kubernetes"
	HostTypeLambda     HostType = "lambda" // an AWS Lambda function's execution environment
	HostTypeOther      HostType = "other"
)

// IsClusterBasedHostType returns true for host types that use a cluster name
// Standalone host types (EC2, GCE, Azure VM, Droplet, Cloud Run, etc.) use hostID instead.
// An empty hostType is treated as cluster-based (defaults to Kubernetes).
func IsClusterBasedHostType(hostType HostType) bool {
	if hostType == "" {
		return true
	}
	switch hostType {
	case HostTypeKubernetes,
		HostTypeEksEc2,
		HostTypeEksFargate,
		HostTypeEcsEc2,
		HostTypeEcsFargate:
		return true
	default:
		return false
	}
}

// ValidateHostTypeIdentifiers checks that the required identifiers are present
// based on the host type. Cluster-based types (Kubernetes, ECS) require a non-empty
// cluster. Standalone host types require a non-empty hostID.
// An empty hostType is treated as cluster-based (defaults to Kubernetes).
func ValidateHostTypeIdentifiers(hostType HostType, cluster, hostID string) error {
	if IsClusterBasedHostType(hostType) {
		if cluster == "" {
			return fmt.Errorf("cluster is required for host type %q", hostType)
		}
	} else {
		if hostID == "" {
			return fmt.Errorf("hostID is required for standalone host type %q", hostType)
		}
	}
	return nil
}

type Provider string

const (
	ProviderAlibaba      Provider = "alibaba"
	ProviderAws          Provider = "aws"
	ProviderAzure        Provider = "azure"
	ProviderDigitalOcean Provider = "digitalocean"
	ProviderEquinixMetal Provider = "equinixmetal" // formerly Packet
	ProviderExoscale     Provider = "exoscale"
	ProviderGcp          Provider = "gcp"
	ProviderHetzner      Provider = "hetzner"
	ProviderIBM          Provider = "ibm"
	ProviderLinode       Provider = "linode"
	ProviderOpenStack    Provider = "openstack"
	ProviderOracle       Provider = "oracle"
	ProviderOther        Provider = "other"
	ProviderScaleway     Provider = "scaleway"
	ProviderVMware       Provider = "vmware"
	ProviderVultr        Provider = "vultr"
)

type CloudMetadata struct {
	AccountID    string   `json:"account_id,omitempty" bson:"account_id,omitempty"`
	ClusterName  string   `json:"cluster_name,omitempty" bson:"cluster_name,omitempty"`
	HostType     HostType `json:"host_type,omitempty" bson:"host_type,omitempty"`
	Hostname     string   `json:"hostname,omitempty" bson:"hostname,omitempty"`
	InstanceID   string   `json:"instance_id,omitempty" bson:"instance_id,omitempty"`
	InstanceType string   `json:"instance_type,omitempty" bson:"instance_type,omitempty"` // m5.large, ...
	MachineID    string   `json:"machine_id,omitempty" bson:"machine_id,omitempty"`
	OrgID        string   `json:"org_id,omitempty" bson:"org_id,omitempty"`
	PrivateIP    string   `json:"private_ip,omitempty" bson:"private_ip,omitempty"`
	PrivateIPs   []string `json:"private_ips,omitempty" bson:"private_ips,omitempty"`
	// Provider is the cloud provider name (e.g. aws, gcp, azure).
	Provider      Provider `json:"provider,omitempty" bson:"provider,omitempty"`
	PublicIP      string   `json:"public_ip,omitempty" bson:"public_ip,omitempty"`
	PublicIPs     []string `json:"public_ips,omitempty" bson:"public_ips,omitempty"`
	Region        string   `json:"region,omitempty" bson:"region,omitempty"`
	ResourceGroup string   `json:"resource_group,omitempty" bson:"resource_group,omitempty"` // Azure Resource Group
	Services      []string `json:"services,omitempty" bson:"services,omitempty"`
	Zone          string   `json:"zone,omitempty" bson:"zone,omitempty"`
}

// FrameStatus says how a call-stack frame was recovered and named.
type FrameStatus string

const (
	FrameStatusResolved                FrameStatus = "resolved"
	FrameStatusHeuristic               FrameStatus = "heuristic"
	FrameStatusHeuristicFP             FrameStatus = "heuristic-fp"
	FrameStatusUnresolvedNoMapping     FrameStatus = "unresolved-no-mapping"
	FrameStatusSymbolsUnavailable      FrameStatus = "symbols-unavailable"
	FrameStatusUnresolvedProcessExited FrameStatus = "unresolved-process-exited"
	FrameStatusJitUnresolved           FrameStatus = "jit-unresolved"
	FrameStatusUnwoundLate             FrameStatus = "unwound-late"
	FrameStatusIdentityRefused         FrameStatus = "identity-refused"
)

// StackStatus says whether the whole stack is complete, cut, or absent, and why.
type StackStatus string

const (
	StackStatusComplete              StackStatus = "complete"
	StackStatusTruncated             StackStatus = "truncated"
	StackStatusTruncatedAtCgo        StackStatus = "truncated-at-cgo"
	StackStatusUnwindRuleUnsupported StackStatus = "unwind-rule-unsupported"
	StackStatusNotCaptured           StackStatus = "not-captured"
	StackStatusFingerprintMismatch   StackStatus = "stack-fingerprint-mismatch"
	StackStatusTidMismatch           StackStatus = "tid-mismatch"
	StackStatusUncertain             StackStatus = "uncertain"
)

// FrameRuntime is the machine-readable runtime lane a frame belongs to
// (Trace.Language stays the display-cased UI value).
type FrameRuntime string

const (
	FrameRuntimeNative FrameRuntime = "native"
	FrameRuntimeGo     FrameRuntime = "go"
	FrameRuntimePython FrameRuntime = "python"
	FrameRuntimePHP    FrameRuntime = "php"
	FrameRuntimePerl   FrameRuntime = "perl"
	FrameRuntimeRuby   FrameRuntime = "ruby"
	FrameRuntimeJava   FrameRuntime = "java"
	FrameRuntimeNode   FrameRuntime = "node"
	FrameRuntimeDotnet FrameRuntime = "dotnet"
)

type StackFrame struct {
	// Frame ID
	FrameID string `json:"frameId,omitempty" bson:"frameId,omitempty"`
	// Function name
	Function string `json:"function,omitempty" bson:"function,omitempty"`
	// File name
	File string `json:"file,omitempty" bson:"file,omitempty"`
	// Line number
	Line *int `json:"line,omitempty" bson:"line,omitempty"`
	// Address
	Address string `json:"address,omitempty" bson:"address,omitempty"`
	// Arguments
	Arguments []string `json:"arguments,omitempty" bson:"arguments,omitempty"`
	// User/Kernel space
	UserSpace bool `json:"userSpace,omitempty" bson:"userSpace,omitempty"`
	// Native/Source code
	NativeCode *bool `json:"nativeCode,omitempty" bson:"nativeCode,omitempty"`
	// Anomaly flag
	Anomaly bool `json:"anomaly,omitempty" bson:"anomaly,omitempty"`
	// How the frame was recovered and named
	Status FrameStatus `json:"status,omitempty"     bson:"status,omitempty"`
	// Runtime lane the frame belongs to
	Runtime FrameRuntime `json:"runtime,omitempty"    bson:"runtime,omitempty"`
	// Index into Trace.Modules
	ModuleIdx *int `json:"moduleIdx,omitempty"  bson:"moduleIdx,omitempty"`
	// Offset of the address inside the module file, hex, same convention as Address
	FileOffset string `json:"fileOffset,omitempty" bson:"fileOffset,omitempty"`
	// What named the frame: symtab | cache | deferred
	Source string `json:"source,omitempty"     bson:"source,omitempty"`
}

// TraceModule is one entry per distinct executable mapping the frames resolved
// against. A stack of 64 frames typically spans 2-4 modules, so the identity is
// kept once per trace and referenced by StackFrame.ModuleIdx.
type TraceModule struct {
	Path    string `json:"path,omitempty"    bson:"path,omitempty"`    // as the kernel reported it
	BuildID string `json:"buildId,omitempty" bson:"buildId,omitempty"` // ELF build-id, hex; empty until captured
	Inode   string `json:"inode,omitempty"   bson:"inode,omitempty"`   // hex, same convention as Address: BSON has no unsigned type and a uint64 above MaxInt64 fails the whole document
	Device  string `json:"device,omitempty"  bson:"device,omitempty"`  // hex, same
}

type Trace struct {
	// Trace ID
	TraceID string `json:"traceId,omitempty" bson:"traceId,omitempty"`
	// Stack trace
	Stack []StackFrame `json:"stack,omitempty" bson:"stack,omitempty"`
	// Package name
	Package string `json:"package,omitempty" bson:"package,omitempty"`
	// Language
	Language string `json:"language,omitempty" bson:"language,omitempty"`
	// Whether the whole stack is complete, cut, or absent
	Status StackStatus `json:"status,omitempty"             bson:"status,omitempty"`
	// Set when Status is not-captured, e.g. rate-limited, vma-busy, kernel-unsupported, pipeline-down
	StatusReason string `json:"statusReason,omitempty"       bson:"statusReason,omitempty"`
	// Frames recovered before the walk stopped, when Status is truncated
	TruncatedAt *int `json:"truncatedAt,omitempty"        bson:"truncatedAt,omitempty"`
	// Executable mappings the frames resolved against
	Modules []TraceModule `json:"modules,omitempty"            bson:"modules,omitempty"`
	// Hook the event came from: execve | execveat | openat | open | connect
	Hook string `json:"hook,omitempty"               bson:"hook,omitempty"`
	// The per-hook key that matched the stack to the event; not TraceID, which stays unique per alert
	JoinKey string `json:"joinKey,omitempty"            bson:"joinKey,omitempty"`
	// Thread ID the stack was walked on
	Tid uint32 `json:"tid,omitempty"                bson:"tid,omitempty"`
	// Process start time on the boot clock, nanoseconds
	ProcessStartBootNs int64 `json:"processStartBootNs,omitempty" bson:"processStartBootNs,omitempty"`
	// Stack record time on the boot clock, nanoseconds
	RecordBootNs int64 `json:"recordBootNs,omitempty"       bson:"recordBootNs,omitempty"`
	// Event time on the boot clock, nanoseconds
	EventBootNs int64 `json:"eventBootNs,omitempty"        bson:"eventBootNs,omitempty"`
	// The capture mechanism's wire and vocabulary versions, e.g. "wire/13+vocab/1"; the agent build is AgentVersion
	MechanismVersion string `json:"mechanismVersion,omitempty"   bson:"mechanismVersion,omitempty"`
}

type BaseRuntimeAlert struct {
	// AlertName is either RuleName or MalwareName
	AlertName string `json:"alertName,omitempty" bson:"alertName,omitempty"`
	// Arguments of specific alerts (e.g. for unexpected files: open file flags; for unexpected process: return code)
	Arguments map[string]interface{} `json:"arguments,omitempty" bson:"arguments,omitempty"`
	// Infected process id
	InfectedPID uint32 `json:"infectedPID,omitempty" bson:"infectedPID,omitempty"`
	// Process tree unique id
	ProcessTreeUniqueID uint32 `json:"processTreeUniqueID,omitempty" bson:"processTreeUniqueID,omitempty"`
	// Fix suggestions
	FixSuggestions string `json:"fixSuggestions,omitempty" bson:"fixSuggestions,omitempty"`
	// MD5 hash of the file that was infected
	MD5Hash string `json:"md5Hash,omitempty" bson:"md5Hash,omitempty"`
	// SHA1 hash of the file that was infected
	SHA1Hash string `json:"sha1Hash,omitempty" bson:"sha1Hash,omitempty"`
	// SHA256 hash of the file that was infected
	SHA256Hash string `json:"sha256Hash,omitempty" bson:"sha256Hash,omitempty"`
	// Severity of the alert
	Severity int `json:"severity,omitempty" bson:"severity,omitempty"`
	// Size of the file that was infected
	Size string `json:"size,omitempty" bson:"size,omitempty"`
	// Timestamp of the alert
	Timestamp time.Time `json:"timestamp" bson:"timestamp"`
	// Nanoseconds of the alert
	Nanoseconds uint64 `json:"nanoseconds,omitempty" bson:"nanoseconds,omitempty"`
	// Trace of the alert
	Trace Trace `json:"trace,omitempty" bson:"trace,omitempty"`
	// Unique ID of the alert
	UniqueID string `json:"uniqueID,omitempty" bson:"uniqueID,omitempty"`
	// Profile metadata
	ProfileMetadata *ProfileMetadata `json:"profileMetadata,omitempty" bson:"profileMetadata,omitempty"`
	// Identifiers of the alert
	Identifiers *common.Identifiers `json:"identifiers,omitempty" bson:"identifiers,omitempty"`
	// Version of the agent that generated the alert
	AgentVersion string `json:"agentVersion,omitempty" bson:"agentVersion,omitempty"`
}

type RuleAlert struct {
	// Rule Description
	RuleDescription string `json:"ruleDescription,omitempty" bson:"ruleDescription,omitempty"`
}

type MalwareAlert struct {
	MalwareFile        File             `json:"malwareFile,omitempty" bson:"malwareFile,omitempty"`
	Action             string           `json:"action,omitempty" bson:"action,omitempty"`
	DetectionMethod    string           `json:"detectionMethod,omitempty" bson:"detectionMethod,omitempty"`
	ProcessTree        ProcessTree      `json:"processTree,omitempty" bson:"processTree,omitempty"`
	Signature          MalwareSignature `json:"signature,omitempty" bson:"signature,omitempty"`
	MalwareDescription string           `json:"malwareDescription,omitempty" bson:"malwareDescription,omitempty"`
}

type HttpRuleAlert struct {
	Request struct {
		Method  string            `json:"method,omitempty" bson:"method,omitempty"`   // e.g., "GET"
		URL     string            `json:"url,omitempty" bson:"url,omitempty"`         // e.g., "/index.html"
		Header  map[string]string `json:"header,omitempty" bson:"header,omitempty"`   // e.g., "Content-Type" -> ["application/json"]
		Body    string            `json:"body,omitempty" bson:"body,omitempty"`       // e.g., "<html>...</html>"
		Proto   string            `json:"proto,omitempty" bson:"proto,omitempty"`     // e.g., "HTTP/1.1"
		Payload string            `json:"payload,omitempty" bson:"payload,omitempty"` // e.g., "'OR 1=1"'"
	} `json:"request,omitempty" bson:"request,omitempty"`

	Response struct {
		StatusCode   int               `json:"statusCode,omitempty" bson:"statusCode,omitempty"`     // e.g., 200
		Header       map[string]string `json:"header,omitempty" bson:"header,omitempty"`             // e.g., "Content-Type" -> ["application/json"]
		Body         string            `json:"body,omitempty" bson:"body,omitempty"`                 // e.g., "<html>...</html>"
		Proto        string            `json:"proto,omitempty" bson:"proto,omitempty"`               // e.g., "HTTP/1.1"
		FullResponse string            `json:"fullResponse,omitempty" bson:"fullResponse,omitempty"` // e.g., "{...}"
	} `json:"response,omitempty" bson:"response,omitempty"`

	SourcePodInfo RuntimeAlertK8sDetails `json:"sourcePodInfo,omitempty" bson:"podInfo,omitempty"`
	AttackerIp    string                 `json:"attackerIp,omitempty" bson:"attackerIp,omitempty"`

	// Enrichment fields for the layer 7 alert
	PastActivityCount *int   `json:"pastActivityCount,omitempty" bson:"pastActivityCount,omitempty"`
	Country           string `json:"country,omitempty" bson:"country,omitempty"`
	City              string `json:"city,omitempty" bson:"city,omitempty"`
	Explain           string `json:"explain,omitempty" bson:"explain,omitempty"`
}

type AdmissionAlert struct {
	Kind             schema.GroupVersionKind     `json:"kind,omitempty" bson:"kind,omitempty"`
	RequestNamespace string                      `json:"requestNamespace,omitempty" bson:"requestNamespace,omitempty"`
	ObjectName       string                      `json:"objectName,omitempty" bson:"objectName,omitempty"`
	Resource         schema.GroupVersionResource `json:"resource,omitempty" bson:"resource,omitempty"`
	Subresource      string                      `json:"subresource,omitempty" bson:"subresource,omitempty"`
	Operation        admission.Operation         `json:"operation,omitempty" bson:"operation,omitempty"`
	Options          *unstructured.Unstructured  `json:"options,omitempty" bson:"options,omitempty"`
	DryRun           bool                        `json:"dryRun,omitempty" bson:"dryRun,omitempty"`
	Object           *unstructured.Unstructured  `json:"object,omitempty" bson:"object,omitempty"`
	OldObject        *unstructured.Unstructured  `json:"oldObject,omitempty" bson:"oldObject,omitempty"`
	UserInfo         *user.DefaultInfo           `json:"userInfo,omitempty" bson:"userInfo,omitempty"`
}

type RuntimeAlertK8sDetails struct {
	ClusterName       string            `json:"clusterName,omitempty" bson:"clusterName,omitempty"`
	ClusterUID        string            `json:"clusterUID,omitempty" bson:"clusterUID,omitempty"`
	ContainerName     string            `json:"containerName,omitempty" bson:"containerName,omitempty"`
	HostNetwork       *bool             `json:"hostNetwork,omitempty" bson:"hostNetwork,omitempty"`
	OldImage          string            `json:"oldImage,omitempty" bson:"oldImage,omitempty"`
	Image             string            `json:"image,omitempty" bson:"image,omitempty"`
	ImageDigest       string            `json:"imageDigest,omitempty" bson:"imageDigest,omitempty"`
	Namespace         string            `json:"namespace,omitempty" bson:"namespace,omitempty"`
	NodeName          string            `json:"nodeName,omitempty" bson:"nodeName,omitempty"`
	ContainerID       string            `json:"containerID,omitempty" bson:"containerID,omitempty"`
	PodName           string            `json:"podName,omitempty" bson:"podName,omitempty"`
	PodNamespace      string            `json:"podNamespace,omitempty" bson:"podNamespace,omitempty"`
	PodUID            string            `json:"podUID,omitempty" bson:"podUID,omitempty"`
	PodLabels         map[string]string `json:"podLabels,omitempty" bson:"podLabels,omitempty"`
	WorkloadName      string            `json:"workloadName,omitempty" bson:"workloadName,omitempty"`
	WorkloadNamespace string            `json:"workloadNamespace,omitempty" bson:"workloadNamespace,omitempty"`
	WorkloadKind      string            `json:"workloadKind,omitempty" bson:"workloadKind,omitempty"`
	WorkloadUID       string            `json:"workloadUID,omitempty" bson:"workloadUID,omitempty"`
	// WorkloadLabels holds the labels of the pod's owner workload, the one named
	// in WorkloadKind and WorkloadName (for example the Job of a Job pod).
	//
	// Nil when the workload is the pod itself: its labels are in PodLabels.
	// Non-nil whenever the workload is not the pod, also when the owner has no
	// labels (an empty map). The JSON tag is omitzero and not omitempty, so an
	// empty map is sent as {} and only a nil map is dropped. A consumer relies on
	// this: a workload that is not the pod, with no workloadLabels field, means
	// that the sender predates the field.
	//
	// The bson tag keeps omitempty, so the difference is lost in storage.
	WorkloadLabels map[string]string `json:"workloadLabels,omitzero" bson:"workloadLabels,omitempty"`
}

type RuntimeAlertECSDetails struct {
	ClusterARN        string `json:"clusterArn,omitempty" bson:"clusterArn,omitempty"`
	ECSClusterName    string `json:"ecsClusterName,omitempty" bson:"ecsClusterName,omitempty"`
	ServiceName       string `json:"serviceName,omitempty" bson:"serviceName,omitempty"`
	TaskARN           string `json:"taskArn,omitempty" bson:"taskArn,omitempty"`
	TaskFamily        string `json:"taskFamily,omitempty" bson:"taskFamily,omitempty"`
	TaskDefinitionARN string `json:"taskDefinitionArn,omitempty" bson:"taskDefinitionArn,omitempty"`
	ECSContainerName  string `json:"ecsContainerName,omitempty" bson:"ecsContainerName,omitempty"`
	ContainerARN      string `json:"containerArn,omitempty" bson:"containerArn,omitempty"`
	ECSContainerID    string `json:"ecsContainerID,omitempty" bson:"ecsContainerID,omitempty"`
	ContainerInstance string `json:"containerInstance,omitempty" bson:"containerInstance,omitempty"` // EC2 instance ID (EC2 launch type only)
	LaunchType        string `json:"launchType,omitempty" bson:"launchType,omitempty"`               // EC2 or FARGATE
	AvailabilityZone  string `json:"availabilityZone,omitempty" bson:"availabilityZone,omitempty"`
	ECSImage          string `json:"ecsImage,omitempty" bson:"ecsImage,omitempty"`
	ECSImageDigest    string `json:"ecsImageDigest,omitempty" bson:"ecsImageDigest,omitempty"`
}

// RuntimeAlertLambdaDetails is what the Lambda agent stamps on every alert it
// raises in an AWS Lambda execution environment (AlertSourcePlatformLambdaAgent).
// Embedded in RuntimeAlert like RuntimeAlertECSDetails, so the JSON keys sit at
// the top level of the alert and must not collide with any other embedded block.
//
// FunctionARN and FunctionVersion are not yet required by Validate: an older
// layer may not send them.
type RuntimeAlertLambdaDetails struct {
	// FunctionARN is the unqualified function ARN (no version or alias):
	// arn:aws:lambda:<region>:<account>:function:<name>. It is the profile
	// scope's hostID for HostTypeLambda.
	FunctionARN     string `json:"functionArn,omitempty" bson:"functionArn,omitempty"`
	FunctionName    string `json:"functionName,omitempty" bson:"functionName,omitempty"`
	FunctionVersion string `json:"functionVersion,omitempty" bson:"functionVersion,omitempty"` // e.g. "7" or "$LATEST"
	MemorySizeMB    int    `json:"memorySizeMB,omitempty" bson:"memorySizeMB,omitempty"`
	Architecture    string `json:"architecture,omitempty" bson:"architecture,omitempty"` // x86_64 or arm64
	// ExecutionEnvironmentID is the agent's random ID for its execution
	// environment, generated once at init. It is also the profile series ID.
	ExecutionEnvironmentID string `json:"executionEnvironmentId,omitempty" bson:"executionEnvironmentId,omitempty"`
	// InvokedFunctionARN and RequestID come from the invocation the alert was
	// raised in. Both are empty for an alert raised outside an invocation
	// (init, or after the response).
	InvokedFunctionARN string `json:"invokedFunctionArn,omitempty" bson:"invokedFunctionArn,omitempty"` // qualified, shows the alias
	RequestID          string `json:"requestId,omitempty" bson:"requestId,omitempty"`
}

type NetworkScanAlert struct {
	Domain    string   `json:"domain,omitempty" bson:"domain,omitempty"`
	Addresses []string `json:"addresses,omitempty" bson:"addresses,omitempty"`
}

// AdmissionEvidence identifies a remembered admission request. It is the
// admission-side counterpart to Process: an admission event has no PID, and its
// useful identity (who did what to which object) has no home in Process.
type AdmissionEvidence struct {
	Username        string   `json:"username" bson:"username"`
	Groups          []string `json:"groups,omitempty" bson:"groups,omitempty"`
	Operation       string   `json:"operation,omitempty" bson:"operation,omitempty"`
	Resource        string   `json:"resource,omitempty" bson:"resource,omitempty"`
	Subresource     string   `json:"subresource,omitempty" bson:"subresource,omitempty"`
	Kind            string   `json:"kind,omitempty" bson:"kind,omitempty"`
	ObjectName      string   `json:"objectName,omitempty" bson:"objectName,omitempty"`
	ObjectNamespace string   `json:"objectNamespace,omitempty" bson:"objectNamespace,omitempty"`
}

// CorrelationEvidence is one remembered event that contributed to a
// correlation alert — the "other end" of the chain, which the triggering event
// alone cannot describe.
//
// Process and Admission are a tagged union: exactly one is set, determined by
// the engine that wrote the entry (node-agent or the operator).
type CorrelationEvidence struct {
	// Name is the state variable the entry was stored under.
	Name string `json:"name" bson:"name"`
	// EventType is the stream the remembered event came from.
	EventType EventType `json:"eventType" bson:"eventType"`
	// Timestamp is the kernel/request time of the remembered event, not the
	// time it was observed. Ordering comparisons rely on this.
	Timestamp time.Time  `json:"timestamp" bson:"timestamp"`
	Scope     StateScope `json:"scope,omitempty" bson:"scope,omitempty"`
	// Key is the subject discriminator, empty for scope-wide markers.
	Key string `json:"key,omitempty" bson:"key,omitempty"`

	Process   *Process           `json:"process,omitempty" bson:"process,omitempty"`
	Admission *AdmissionEvidence `json:"admission,omitempty" bson:"admission,omitempty"`

	// Values carries author-supplied extras from the rule's StateWrite.Value.
	Values map[string]interface{} `json:"values,omitempty" bson:"values,omitempty"`
}

// CorrelationAlert is inlined into RuntimeAlert. Because both node-agent and
// the operator build RuntimeAlert, this single type carries correlation
// evidence for both engines.
type CorrelationAlert struct {
	Correlations []CorrelationEvidence `json:"correlations,omitempty" bson:"correlations,omitempty"`
}

type RuntimeAlert struct {
	BaseRuntimeAlert          `json:",inline" bson:"inline"`
	RuleAlert                 `json:",inline" bson:"inline"`
	MalwareAlert              `json:",inline" bson:"inline"`
	AdmissionAlert            `json:",inline" bson:"inline"`
	RuntimeAlertK8sDetails    `json:",inline" bson:"inline"`
	RuntimeAlertECSDetails    `json:",inline" bson:"inline"`
	RuntimeAlertLambdaDetails `json:",inline" bson:"inline"`
	cdr.CdrAlert              `json:"cdrevent,omitempty" bson:"cdrevent"`
	HttpRuleAlert             `json:",inline" bson:"inline"`
	NetworkScanAlert          `json:"networkscan,inline" bson:"networkscan"`
	CorrelationAlert          `json:",inline" bson:"inline"`
	// CI is the CI identity that the sensor reports about itself. Optional
	// enrichment, nil when the sensor does not know it. See CIIdentity.
	CI                  *CIIdentity         `json:"ci,omitempty" bson:"ci,omitempty"`
	AlertType           AlertType           `json:"alertType" bson:"alertType"`
	AlertSourcePlatform AlertSourcePlatform `json:"alertSourcePlatform" bson:"alertSourcePlatform"`
	// Rule ID
	RuleID string `json:"ruleID,omitempty" bson:"ruleID,omitempty"`
	// IsTriggerAlert indicates if this alert is a trigger alert
	IsTriggerAlert bool `json:"isTriggerAlert,omitempty" bson:"isTriggerAlert,omitempty"`
	// Hostname is the name of the node agent pod
	HostName string          `json:"hostName" bson:"hostName"`
	Message  string          `json:"message" bson:"message"`
	Fields   json.RawMessage `json:"fields,omitempty" bson:"fields,omitempty"`
}

func (ra *RuntimeAlert) GetAlertSourcePlatform() AlertSourcePlatform {
	if ra.AlertSourcePlatform != AlertSourcePlatformUnknown {
		return ra.AlertSourcePlatform
	}

	if ra.AlertType == AlertTypeCdr {
		return AlertSourcePlatformCloud
	}

	// Check ECS before PodName: ECS alerts often have K8s-style fields (e.g. PodName) filled for
	// backend compatibility, so we must use ECS-specific fields first to avoid misclassifying as K8s.
	if ra.TaskFamily != "" || ra.ServiceName != "" || ra.ECSClusterName != "" {
		if ra.LaunchType == "FARGATE" {
			return AlertSourcePlatformPtraceAgent
		}
		return AlertSourcePlatformECSAgent
	}

	if ra.PodName != "" {
		return AlertSourcePlatformK8sAgent
	}

	return AlertSourcePlatformHostAgent
}

const HostContainerID = "host"

func (ra *RuntimeAlert) Validate() error {
	if ra.RuleID == "" {
		return fmt.Errorf("ruleID is required")
	}

	switch ra.AlertSourcePlatform {
	case AlertSourcePlatformK8sAgent:
		requiredFields := map[string]string{
			"WorkloadNamespace": ra.WorkloadNamespace,
			"WorkloadKind":      ra.WorkloadKind,
			"PodNamespace":      ra.PodNamespace,
			"PodName":           ra.PodName,
			"ContainerName":     ra.RuntimeAlertK8sDetails.ContainerName,
		}
		for fieldName, fieldValue := range requiredFields {
			if fieldValue == "" {
				if ra.ContainerID != HostContainerID {
					return fmt.Errorf("%s is required", fieldName)
				}
			}
		}
	default:
		return nil
	}

	return nil
}

type ProcessTree struct {
	ProcessTree Process `json:"processTree" bson:"processTree"`
	UniqueID    uint32  `json:"uniqueID,omitempty" bson:"uniqueID,omitempty"`
	ContainerID string  `json:"containerID,omitempty" bson:"containerID,omitempty"`
}

type KDRMonitoredEntitiesCounters struct {
	ClustersCount   int `json:"clustersCount"`
	NodesCount      int `json:"nodesCount"`
	NamespacesCount int `json:"namespacesCount"`
	PodsCount       int `json:"podsCount"`
	ContainersCount int `json:"containersCount"`
}

type KDRMonitoredClusters struct {
	MonitoredClusters    []string `json:"monitored,omitempty"`
	NotMonitoredClusters []string `json:"notMonitored,omitempty"`
}

type RuntimeIncidentExceptionPolicy struct {
	BaseExceptionPolicy `json:",inline"`
	Name                string `json:"name"`
	IncidentTypeId      string `json:"incidentTypeId"`
	Severity            string `json:"severity"`
	SeverityScore       int    `json:"severityScore"`
}

// FindProcessByPID searches for a process by PID in the process tree
func (pt *ProcessTree) FindProcessByPID(pid uint32) *Process {
	return findProcessRecursive(&pt.ProcessTree, pid)
}

// findProcessRecursive recursively searches for a process by PID
func findProcessRecursive(proc *Process, pid uint32) *Process {
	if proc.PID == pid {
		return proc
	}

	proc.MigrateToMap()

	for _, child := range proc.ChildrenMap {
		if found := findProcessRecursive(child, pid); found != nil {
			return found
		}
	}

	return nil
}
