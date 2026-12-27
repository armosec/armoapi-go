package lambdaprotection

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// CurrentManifestVersion is the Manifest.ManifestVersion this package writes.
const CurrentManifestVersion = 1

// Architectures, as Lambda names them.
const (
	ArchX86_64 = "x86_64"
	ArchARM64  = "arm64"
)

// Manifest is the layer manifest (GET
// /cloud/v1/lambda/manifest?customerGUID=<guid>, X-API-KEY header), served
// per customer by cadashboardbe through careportsreceiver. The attacher reads
// it at the start of every run and caches it.
//
// The attacher converges every tagged function to the desired release. Older
// releases stay listed so the attacher can recognise them on functions (and
// report their agent version) and remove their env vars.
type Manifest struct {
	ManifestVersion int `json:"manifestVersion" bson:"manifestVersion"`
	// Revision changes whenever the content changes; the attacher echoes it
	// in AttacherReport.ManifestRevision.
	Revision string `json:"revision" bson:"revision"`
	// DesiredAgentVersion names the release in Releases that tagged functions
	// should carry.
	DesiredAgentVersion string `json:"desiredAgentVersion" bson:"desiredAgentVersion"`
	// Rollback is true when the desired release is older than the newest one.
	// The attacher then downgrades functions on newer releases without the
	// per-account upgrade rate limit.
	Rollback bool `json:"rollback,omitempty" bson:"rollback,omitempty"`
	// Disable is the kill switch: the attacher keeps the layer on protected
	// functions and sets the release's Env.Disable variable to "true".
	// Lambda still starts the agent, which is an extension, whatever the
	// wrapper does; with the variable set the wrapper skips the shim and the
	// agent stays idle. Wrapper and agent use one rule: the variable being
	// set, with any value, means disabled. Clearing Disable removes the
	// variable again.
	Disable bool `json:"disable,omitempty" bson:"disable,omitempty"`
	// MinAttacherVersion, when set, is the oldest attacher release that
	// understands this manifest. An older attacher changes no function and
	// keeps reporting.
	MinAttacherVersion string `json:"minAttacherVersion,omitempty" bson:"minAttacherVersion,omitempty"`
	// Releases is the agent-to-layer version map: every release the attacher
	// may install or find on a function.
	Releases []Release `json:"releases" bson:"releases"`
}

// Release is one agent release: its layer in each region and architecture,
// and the contract the attacher writes for it.
type Release struct {
	// AgentVersion is the agent's semver; also in the layer's description.
	AgentVersion string `json:"agentVersion" bson:"agentVersion"`
	// Layers has one entry per region and architecture the release was
	// published to. Layer version numbers are per region and never assumed
	// to match.
	Layers   []LayerVersion `json:"layers" bson:"layers"`
	Contract Contract       `json:"contract" bson:"contract"`
}

// LayerVersion is one published layer version.
type LayerVersion struct {
	Region       string `json:"region" bson:"region"`
	Architecture string `json:"architecture" bson:"architecture"`
	// LayerARN is the full layer version ARN, with its version number.
	LayerARN string `json:"layerArn" bson:"layerArn"`
	// UnzippedSizeBytes counts against Lambda's 250 MB unzipped limit.
	UnzippedSizeBytes int64 `json:"unzippedSizeBytes" bson:"unzippedSizeBytes"`
}

// Contract is what the attacher writes onto a function for a release, and
// which functions can take it. It comes with the release so agent-side
// changes need no attacher release.
type Contract struct {
	// WrapperPath is the exec wrapper the layer ships (e.g. /opt/armo/wrapper);
	// the attacher sets Env.ExecWrapper to it.
	WrapperPath string      `json:"wrapperPath" bson:"wrapperPath"`
	Env         EnvVarNames `json:"env" bson:"env"`
	Supported   Supported   `json:"supported" bson:"supported"`
}

// Default names of the env vars the attacher sets on a function (connect-flow
// §7.1). A release's Contract.Env wins where it names a role; these fill the
// roles it leaves empty (EnvVarNames.WithDefaults).
const (
	EnvExecWrapper    = "AWS_LAMBDA_EXEC_WRAPPER"
	EnvChainedWrapper = "ARMO_CHAINED_WRAPPER"
	EnvCustomerGUID   = "ARMO_CUSTOMER_GUID"
	EnvAPIURL         = "ARMO_API_URL"
	EnvStorageURL     = "ARMO_STORAGE_URL"
	EnvAPIKeyRef      = "ARMO_API_KEY_REF"
	EnvHTTPSProxy     = "ARMO_HTTPS_PROXY"
	EnvDisable        = "ARMO_DISABLE"
	EnvShimDebug      = "ARMO_SHIM_DEBUG"
	// EnvWrapperConflicts is the attacher's own; wrapper and agent ignore it.
	EnvWrapperConflicts = "ARMO_WRAPPER_CONFLICTS"

	// DefaultWrapperPath is the exec wrapper the ARMO layer ships.
	DefaultWrapperPath = "/opt/armo/wrapper"
)

// EnvVarNames names the env vars the attacher sets. Each field is a role; the
// attacher knows the value for each role. An empty role takes its default
// (WithDefaults). Detach removes every name in All, and restores a chained
// wrapper.
type EnvVarNames struct {
	// ExecWrapper is set to WrapperPath.
	ExecWrapper string `json:"execWrapper,omitempty" bson:"execWrapper,omitempty"`
	// ChainedWrapper holds the function's previous exec wrapper, when there
	// was one; the ARMO wrapper calls it.
	ChainedWrapper string `json:"chainedWrapper,omitempty" bson:"chainedWrapper,omitempty"`
	CustomerGUID   string `json:"customerGuid,omitempty" bson:"customerGuid,omitempty"`
	// APIURL is the event-receiver (careportsreceiver) base URL.
	APIURL string `json:"apiUrl,omitempty" bson:"apiUrl,omitempty"`
	// StorageURL is the storage gRPC endpoint the agent uploads and fetches
	// profiles from, in the form service discovery returns:
	// grpcs://<host>:443 (e.g. grpcs://storage.armosec.io:443). The agent
	// passes it as is.
	StorageURL string `json:"storageUrl,omitempty" bson:"storageUrl,omitempty"`
	// APIKeyRef is set to the ARN of the stack's secret in the function's
	// region, never to the key itself.
	APIKeyRef string `json:"apiKeyRef,omitempty" bson:"apiKeyRef,omitempty"`
	// HTTPSProxy is set only when the stack is configured with a proxy. The
	// agent then sends every outgoing call through it (ARMO and Secrets
	// Manager), respecting NO_PROXY.
	HTTPSProxy string `json:"httpsProxy,omitempty" bson:"httpsProxy,omitempty"`
	// Disable is set to "true" while Manifest.Disable is on. Wrapper and
	// agent treat it as on when it is set, whatever its value.
	Disable string `json:"disable,omitempty" bson:"disable,omitempty"`
	// ShimDebug is set only while debugging a function; the shim then writes
	// diagnostic lines to stderr.
	ShimDebug string `json:"shimDebug,omitempty" bson:"shimDebug,omitempty"`
	// WrapperConflicts holds when the attacher put ARMO's wrapper back after
	// another tool replaced it (Unix seconds, comma-separated), so it can stop
	// a fight (ReasonConflict). Absent on a function that never had one.
	WrapperConflicts string `json:"wrapperConflicts,omitempty" bson:"wrapperConflicts,omitempty"`
	// Remove lists names earlier releases set that this one no longer uses.
	Remove []string `json:"remove,omitempty" bson:"remove,omitempty"`
}

// DefaultEnvVarNames returns every role with its default name.
func DefaultEnvVarNames() EnvVarNames {
	return EnvVarNames{
		ExecWrapper:      EnvExecWrapper,
		ChainedWrapper:   EnvChainedWrapper,
		CustomerGUID:     EnvCustomerGUID,
		APIURL:           EnvAPIURL,
		StorageURL:       EnvStorageURL,
		APIKeyRef:        EnvAPIKeyRef,
		HTTPSProxy:       EnvHTTPSProxy,
		Disable:          EnvDisable,
		ShimDebug:        EnvShimDebug,
		WrapperConflicts: EnvWrapperConflicts,
	}
}

// WithDefaults returns e with every empty role set to its default name. The
// names e sets win.
func (e EnvVarNames) WithDefaults() EnvVarNames {
	d := DefaultEnvVarNames()
	for _, p := range []struct{ got, def *string }{
		{&e.ExecWrapper, &d.ExecWrapper},
		{&e.ChainedWrapper, &d.ChainedWrapper},
		{&e.CustomerGUID, &d.CustomerGUID},
		{&e.APIURL, &d.APIURL},
		{&e.StorageURL, &d.StorageURL},
		{&e.APIKeyRef, &d.APIKeyRef},
		{&e.HTTPSProxy, &d.HTTPSProxy},
		{&e.Disable, &d.Disable},
		{&e.ShimDebug, &d.ShimDebug},
		{&e.WrapperConflicts, &d.WrapperConflicts},
	} {
		if *p.got == "" {
			*p.got = *p.def
		}
	}
	return e
}

// roles returns each role's name, in a fixed order, empty ones included.
func (e EnvVarNames) roles() []string {
	return []string{e.ExecWrapper, e.ChainedWrapper, e.CustomerGUID, e.APIURL,
		e.StorageURL, e.APIKeyRef, e.HTTPSProxy, e.Disable, e.ShimDebug, e.WrapperConflicts}
}

// All returns every name detach removes: each non-empty role, then Remove.
// Call it on WithDefaults() to include the defaults.
func (e EnvVarNames) All() []string {
	var out []string
	for _, n := range e.roles() {
		if n != "" {
			out = append(out, n)
		}
	}
	return append(out, e.Remove...)
}

// Supported says which functions can take the release. A function that fails
// a rule is reported not_supported with the matching Reason.
type Supported struct {
	// Runtimes are exact Lambda runtime IDs (e.g. "nodejs22.x", "python3.12").
	Runtimes      []string `json:"runtimes" bson:"runtimes"`
	Architectures []string `json:"architectures" bson:"architectures"`
	// PackageTypes is "Zip" in phase 1.
	PackageTypes []string `json:"packageTypes" bson:"packageTypes"`
	// MinTimeoutSeconds: functions with a shorter timeout are skipped
	// (low_timeout); 0 means no rule. It is an agent number (the agent holds
	// each invocation briefly after the response), so its value comes from
	// the agent's overhead measurements (SUB-10663), not from this package.
	MinTimeoutSeconds int32 `json:"minTimeoutSeconds,omitempty" bson:"minTimeoutSeconds,omitempty"`
	// MaxLayers is Lambda's layer limit, counting ours (layer_limit).
	MaxLayers int `json:"maxLayers" bson:"maxLayers"`
	// MaxUnzippedSizeBytes is the limit on the function's code plus all
	// layers, ours included (size_limit).
	MaxUnzippedSizeBytes int64 `json:"maxUnzippedSizeBytes" bson:"maxUnzippedSizeBytes"`
	// MaxEnvBytes is the limit on the env vars after ours are added
	// (env_size_limit).
	MaxEnvBytes int `json:"maxEnvBytes" bson:"maxEnvBytes"`
}

// Release returns the release with the given agent version.
func (m *Manifest) Release(agentVersion string) (*Release, bool) {
	for i := range m.Releases {
		if m.Releases[i].AgentVersion == agentVersion {
			return &m.Releases[i], true
		}
	}
	return nil, false
}

// Desired returns the release named by DesiredAgentVersion.
func (m *Manifest) Desired() (*Release, bool) {
	return m.Release(m.DesiredAgentVersion)
}

// ReleaseForLayerARN returns the release that published the layer version
// ARN, so the attacher can report which agent a function carries.
func (m *Manifest) ReleaseForLayerARN(layerARN string) (*Release, bool) {
	for i := range m.Releases {
		for _, l := range m.Releases[i].Layers {
			if l.LayerARN == layerARN {
				return &m.Releases[i], true
			}
		}
	}
	return nil, false
}

// IsArmoLayer reports whether the layer version ARN is one of ARMO's: it has
// the name of a layer in the manifest, whatever its version number.
func (m *Manifest) IsArmoLayer(layerARN string) bool {
	name := layerName(layerARN)
	if name == "" {
		return false
	}
	for _, r := range m.Releases {
		for _, l := range r.Layers {
			if layerName(l.LayerARN) == name {
				return true
			}
		}
	}
	return false
}

// layerName strips the version from a layer version ARN
// (arn:<partition>:lambda:<region>:<account>:layer:<name>:<version>); "" when
// it is not one.
func layerName(layerARN string) string {
	parts, ok := splitLayerARN(layerARN)
	if !ok {
		return ""
	}
	return strings.Join(parts[:7], ":")
}

// splitLayerARN splits a layer version ARN into its 8 parts. Every part must
// be set, the service must be lambda and the version a positive number.
func splitLayerARN(layerARN string) ([]string, bool) {
	parts := strings.Split(layerARN, ":")
	if len(parts) != 8 || parts[0] != "arn" || parts[2] != "lambda" || parts[5] != "layer" {
		return nil, false
	}
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
	}
	if v, err := strconv.Atoi(parts[7]); err != nil || v < 1 {
		return nil, false
	}
	return parts, true
}

// Layer returns the release's layer for a region and architecture.
func (r *Release) Layer(region, architecture string) (LayerVersion, bool) {
	for _, l := range r.Layers {
		if l.Region == region && l.Architecture == architecture {
			return l, true
		}
	}
	return LayerVersion{}, false
}

// Validate checks what cadashboardbe must not serve and the attacher must not
// apply. An attacher that gets an invalid manifest keeps its cached one.
func (m *Manifest) Validate() error {
	var errs []error
	if m.ManifestVersion < 1 {
		errs = append(errs, errors.New("manifestVersion is required"))
	}
	if m.Revision == "" {
		errs = append(errs, errors.New("revision is required"))
	}
	seen := map[string]bool{}
	// A layer version ARN maps to one agent release (ReleaseForLayerARN), so
	// it may appear in only one release.
	layerOwner := map[string]int{}
	for i := range m.Releases {
		r := &m.Releases[i]
		if seen[r.AgentVersion] {
			errs = append(errs, fmt.Errorf("releases[%d]: duplicate agentVersion %q", i, r.AgentVersion))
		}
		seen[r.AgentVersion] = true
		if err := r.validate(); err != nil {
			errs = append(errs, fmt.Errorf("releases[%d]: %w", i, err))
		}
		for j, l := range r.Layers {
			if l.LayerARN == "" {
				continue
			}
			if k, dup := layerOwner[l.LayerARN]; dup && k != i {
				errs = append(errs, fmt.Errorf("releases[%d].layers[%d]: layerArn %s is also in releases[%d]", i, j, l.LayerARN, k))
			}
			layerOwner[l.LayerARN] = i
		}
	}
	if _, ok := m.Desired(); !ok {
		errs = append(errs, fmt.Errorf("desiredAgentVersion %q is not in releases", m.DesiredAgentVersion))
	}
	return errors.Join(errs...)
}

func (r *Release) validate() error {
	var errs []error
	if r.AgentVersion == "" {
		errs = append(errs, errors.New("agentVersion is required"))
	}
	if len(r.Layers) == 0 {
		errs = append(errs, errors.New("layers is empty"))
	}
	seen := map[string]bool{}
	for i, l := range r.Layers {
		key := l.Region + "/" + l.Architecture
		if seen[key] {
			errs = append(errs, fmt.Errorf("layers[%d]: duplicate %s", i, key))
		}
		seen[key] = true
		if l.Region == "" || l.LayerARN == "" {
			errs = append(errs, fmt.Errorf("layers[%d]: region and layerArn are required", i))
		}
		if l.Architecture != ArchX86_64 && l.Architecture != ArchARM64 {
			errs = append(errs, fmt.Errorf("layers[%d]: unknown architecture %q", i, l.Architecture))
		}
		if l.LayerARN != "" {
			if parts, ok := splitLayerARN(l.LayerARN); !ok {
				errs = append(errs, fmt.Errorf("layers[%d]: %q is not a layer version ARN", i, l.LayerARN))
			} else if l.Region != "" && parts[3] != l.Region {
				errs = append(errs, fmt.Errorf("layers[%d]: layerArn is in region %s, not %s", i, parts[3], l.Region))
			}
		}
	}
	c := r.Contract
	if c.WrapperPath == "" {
		errs = append(errs, errors.New("contract.wrapperPath is required"))
	}
	// Env roles are optional: an empty one takes its default. Two roles must
	// not share a name, or detach and attach would fight over it.
	seenEnv := map[string]bool{}
	e := c.Env.WithDefaults()
	for _, n := range e.roles() {
		if seenEnv[n] {
			errs = append(errs, fmt.Errorf("contract.env: %s is used by two roles", n))
		}
		seenEnv[n] = true
	}
	s := c.Supported
	if len(s.Runtimes) == 0 || len(s.Architectures) == 0 || len(s.PackageTypes) == 0 {
		errs = append(errs, errors.New("contract.supported needs runtimes, architectures and packageTypes"))
	}
	if s.MaxLayers <= 0 || s.MaxUnzippedSizeBytes <= 0 || s.MaxEnvBytes <= 0 {
		errs = append(errs, errors.New("contract.supported needs maxLayers, maxUnzippedSizeBytes and maxEnvBytes"))
	}
	return errors.Join(errs...)
}
