package lambdaprotection

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// decodeStrict decodes a fixture and fails on any field the types don't know,
// so the examples (also quoted in connect-flow.md §6.1) can't drift from the types.
func decodeStrict(t *testing.T, path string, v any) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return raw
}

// roundTrip checks that encoding v gives back the fixture's JSON.
func roundTrip(t *testing.T, raw []byte, v any) {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	w, _ := json.Marshal(want)
	g, _ := json.Marshal(got)
	if !bytes.Equal(w, g) {
		t.Fatalf("wire shape changed:\nwant %s\ngot  %s", w, g)
	}
}

func TestReportExample(t *testing.T) {
	var r AttacherReport
	raw := decodeStrict(t, "testdata/report.json", &r)
	if err := r.Validate(); err != nil {
		t.Fatalf("example report invalid: %v", err)
	}
	roundTrip(t, raw, &r)
	if r.RunType != RunTypeFull || !r.Batch.Last || len(r.Functions) != 3 {
		t.Fatalf("unexpected decode: %+v", r)
	}
	if r.Functions[1].Reason != ReasonLayerLimit {
		t.Fatalf("reason lost: %+v", r.Functions[1])
	}
	if f := r.Functions[0]; f.RoleARN == "" || len(f.Layers) != 1 || f.VPC == nil || f.VPC.VPCID == "" ||
		f.DeadLetterTargetARN == "" || len(f.FileSystems) != 1 || f.FileSystems[0].LocalMountPath == "" {
		t.Fatalf("configuration lost: %+v", f)
	}
	for _, f := range r.Functions {
		if f.CodeSha256 == "" || f.LastModified == nil || f.LastModified.IsZero() {
			t.Fatalf("codeSha256 or lastModified lost: %+v", f)
		}
	}
}

func TestManifestExample(t *testing.T) {
	var m Manifest
	raw := decodeStrict(t, "testdata/manifest.json", &m)
	if err := m.Validate(); err != nil {
		t.Fatalf("example manifest invalid: %v", err)
	}
	roundTrip(t, raw, &m)
}

func TestManifestLookups(t *testing.T) {
	var m Manifest
	decodeStrict(t, "testdata/manifest.json", &m)

	d, ok := m.Desired()
	if !ok || d.AgentVersion != "0.4.1" {
		t.Fatalf("Desired: %v %v", d, ok)
	}
	l, ok := d.Layer("us-east-1", ArchARM64)
	if !ok || !strings.HasSuffix(l.LayerARN, ":armo-lambda-agent-arm64:7") {
		t.Fatalf("Layer: %+v %v", l, ok)
	}
	if _, ok := d.Layer("eu-west-1", ArchARM64); ok {
		t.Fatal("eu-west-1 arm64 is not published")
	}

	old := "arn:aws:lambda:us-east-1:999999999999:layer:armo-lambda-agent-x86_64:8"
	r, ok := m.ReleaseForLayerARN(old)
	if !ok || r.AgentVersion != "0.4.0" {
		t.Fatalf("ReleaseForLayerARN: %v %v", r, ok)
	}
	if _, ok := m.ReleaseForLayerARN("arn:aws:lambda:us-east-1:999999999999:layer:armo-lambda-agent-x86_64:1"); ok {
		t.Fatal("unknown version must not match a release")
	}

	for arn, want := range map[string]bool{
		// A version the manifest no longer lists is still ours.
		"arn:aws:lambda:us-east-1:999999999999:layer:armo-lambda-agent-x86_64:1": true,
		"arn:aws:lambda:us-east-1:999999999999:layer:other-layer:3":              false,
		"arn:aws:lambda:us-east-1:111111111111:layer:armo-lambda-agent-x86_64:9": false,
		"not-an-arn": false,
	} {
		if got := m.IsArmoLayer(arn); got != want {
			t.Errorf("IsArmoLayer(%q) = %v, want %v", arn, got, want)
		}
	}
}

func validFunction() FunctionReport {
	return FunctionReport{
		ARN:          "arn:aws:lambda:us-east-1:123456789012:function:f",
		Name:         "f",
		Region:       "us-east-1",
		Architecture: ArchX86_64,
		Status:       StatusNotTagged,
		ObservedAt:   time.Date(2026, 12, 15, 10, 1, 0, 0, time.UTC),
	}
}

func TestFunctionReportValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*FunctionReport)
		wantErr string
	}{
		{"not tagged", func(*FunctionReport) {}, ""},
		{"protected with layer", func(f *FunctionReport) {
			f.Status, f.LayerARN = StatusProtected, "arn:aws:lambda:us-east-1:1:layer:l:1"
		}, ""},
		{"protected without layer", func(f *FunctionReport) { f.Status = StatusProtected }, "layerArn"},
		{"pending without reason", func(f *FunctionReport) { f.Status = StatusPending }, ""},
		{"pending with retry reason", func(f *FunctionReport) {
			f.Status, f.Reason = StatusPending, ReasonAttachError
		}, ""},
		{"pending with skip reason", func(f *FunctionReport) {
			f.Status, f.Reason = StatusPending, ReasonLowMemory
		}, "not a pending reason"},
		{"not supported with reason", func(f *FunctionReport) {
			f.Status, f.Reason = StatusNotSupported, ReasonContainerImage
		}, ""},
		{"not supported with conflict", func(f *FunctionReport) {
			f.Status, f.Reason = StatusNotSupported, ReasonConflict
		}, ""},
		{"pending with conflict", func(f *FunctionReport) {
			f.Status, f.Reason = StatusPending, ReasonConflict
		}, "not a pending reason"},
		{"not supported without reason", func(f *FunctionReport) { f.Status = StatusNotSupported }, "not-supported reason"},
		{"not supported with retry reason", func(f *FunctionReport) {
			f.Status, f.Reason = StatusNotSupported, ReasonInProgress
		}, "not-supported reason"},
		{"failed is not a status", func(f *FunctionReport) { f.Status = "failed" }, "unknown status"},
		{"no arn", func(f *FunctionReport) { f.ARN = "" }, "arn is required"},
		{"no region", func(f *FunctionReport) { f.Region = "" }, "region is required"},
		{"qualified arn", func(f *FunctionReport) { f.ARN += ":3" }, "unqualified"},
		{"alias arn", func(f *FunctionReport) { f.ARN += ":prod" }, "unqualified"},
		{"not a function arn", func(f *FunctionReport) {
			f.ARN = "arn:aws:lambda:us-east-1:123456789012:layer:l:1"
		}, "unqualified"},
		{"arn region differs", func(f *FunctionReport) { f.Region = "eu-west-1" }, "not eu-west-1"},
		{"no observedAt", func(f *FunctionReport) { f.ObservedAt = time.Time{} }, "observedAt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := validFunction()
			tt.mutate(&f)
			checkErr(t, f.Validate(), tt.wantErr)
		})
	}
}

func TestAttacherReportValidate(t *testing.T) {
	valid := func() AttacherReport {
		return AttacherReport{
			ReportVersion:   CurrentReportVersion,
			MessageID:       "m",
			RunID:           "r",
			RunType:         RunTypeEvent,
			AttacherVersion: "1.0.0",
			AWSAccountID:    "123456789012",
			StartedAt:       time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
			Functions:       []FunctionReport{validFunction()},
		}
	}
	tests := []struct {
		name    string
		mutate  func(*AttacherReport)
		wantErr string
	}{
		{"valid", func(*AttacherReport) {}, ""},
		{"empty batch is fine", func(r *AttacherReport) { r.Functions = nil }, ""},
		{"no version", func(r *AttacherReport) { r.ReportVersion = 0 }, "reportVersion"},
		{"no message id", func(r *AttacherReport) { r.MessageID = "" }, "messageId"},
		{"no run id", func(r *AttacherReport) { r.RunID = "" }, "runId"},
		{"bad run type", func(r *AttacherReport) { r.RunType = "sweep" }, "runType"},
		{"negative batch", func(r *AttacherReport) { r.Batch.Index = -1 }, "batch.index"},
		{"no account", func(r *AttacherReport) { r.AWSAccountID = "" }, "awsAccountId"},
		{"no attacher version", func(r *AttacherReport) { r.AttacherVersion = "" }, "attacherVersion"},
		{"bad row is located", func(r *AttacherReport) { r.Functions[0].ARN = "" }, "functions[0]: arn"},
		{"no startedAt", func(r *AttacherReport) { r.StartedAt = time.Time{} }, "startedAt"},
		{"counts add up", func(r *AttacherReport) {
			r.Regions = []RegionSummary{{Region: "us-east-1", Counts: StatusCounts{Total: 3, NotTagged: 1, Protected: 2}}}
		}, ""},
		{"counts don't add up", func(r *AttacherReport) {
			r.Regions = []RegionSummary{{Region: "us-east-1", Counts: StatusCounts{Total: 0, Protected: 2}}}
		}, "not total 0"},
		{"negative count", func(r *AttacherReport) {
			r.Regions = []RegionSummary{{Region: "us-east-1", Counts: StatusCounts{Total: 0, Pending: -1, Protected: 1}}}
		}, "negative"},
		{"function in another account", func(r *AttacherReport) {
			r.Functions[0].ARN = "arn:aws:lambda:us-east-1:999999999999:function:f"
		}, "not 123456789012"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := valid()
			tt.mutate(&r)
			checkErr(t, r.Validate(), tt.wantErr)
		})
	}
}

func TestManifestValidate(t *testing.T) {
	load := func(t *testing.T) Manifest {
		var m Manifest
		decodeStrict(t, "testdata/manifest.json", &m)
		return m
	}
	tests := []struct {
		name    string
		mutate  func(*Manifest)
		wantErr string
	}{
		{"valid", func(*Manifest) {}, ""},
		{"rollback and disable", func(m *Manifest) {
			m.DesiredAgentVersion, m.Rollback, m.Disable = "0.4.0", true, true
		}, ""},
		{"no version", func(m *Manifest) { m.ManifestVersion = 0 }, "manifestVersion"},
		{"no revision", func(m *Manifest) { m.Revision = "" }, "revision"},
		{"desired not listed", func(m *Manifest) { m.DesiredAgentVersion = "9.9.9" }, "not in releases"},
		{"duplicate release", func(m *Manifest) { m.Releases[1].AgentVersion = "0.4.1" }, "duplicate agentVersion"},
		{"no layers", func(m *Manifest) { m.Releases[0].Layers = nil }, "layers is empty"},
		{"duplicate layer", func(m *Manifest) {
			m.Releases[0].Layers = append(m.Releases[0].Layers, m.Releases[0].Layers[0])
		}, "duplicate us-east-1/x86_64"},
		{"bad arch", func(m *Manifest) { m.Releases[0].Layers[0].Architecture = "amd64" }, "unknown architecture"},
		{"not a layer arn", func(m *Manifest) {
			m.Releases[0].Layers[0].LayerARN = "arn:aws:lambda:us-east-1:1:function:f"
		}, "not a layer version ARN"},
		{"malformed layer arn", func(m *Manifest) {
			m.Releases[0].Layers[0].LayerARN = "not-an-arn:x:x:x:x:layer:name:1"
		}, "not a layer version ARN"},
		{"layer arn without version", func(m *Manifest) {
			m.Releases[0].Layers[0].LayerARN = "arn:aws:lambda:us-east-1:999999999999:layer:armo:latest"
		}, "not a layer version ARN"},
		{"layer arn in another region", func(m *Manifest) {
			m.Releases[0].Layers[0].Region = "eu-west-1"
		}, "not eu-west-1"},
		{"layer arn in two releases", func(m *Manifest) {
			m.Releases[1].Layers[0].LayerARN = m.Releases[0].Layers[0].LayerARN
		}, "is also in releases[0]"},
		{"no wrapper", func(m *Manifest) { m.Releases[0].Contract.WrapperPath = "" }, "wrapperPath"},
		{"env roles default", func(m *Manifest) { m.Releases[0].Contract.Env = EnvVarNames{} }, ""},
		{"env role clash", func(m *Manifest) { m.Releases[0].Contract.Env.Disable = EnvAPIURL }, "used by two roles"},
		{"new env role clash", func(m *Manifest) { m.Releases[1].Contract.Env.ShimDebug = EnvStorageURL }, "used by two roles"},
		{"env role clashes with a default", func(m *Manifest) {
			m.Releases[0].Contract.Env = EnvVarNames{APIURL: EnvExecWrapper}
		}, "used by two roles"},
		{"no runtimes", func(m *Manifest) { m.Releases[0].Contract.Supported.Runtimes = nil }, "runtimes"},
		{"no limits", func(m *Manifest) { m.Releases[0].Contract.Supported.MaxEnvBytes = 0 }, "maxEnvBytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t)
			tt.mutate(&m)
			checkErr(t, m.Validate(), tt.wantErr)
		})
	}
}

func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error %v, want one containing %q", err, want)
	}
}

func TestEnvVarNamesDefaults(t *testing.T) {
	var m Manifest
	decodeStrict(t, "testdata/manifest.json", &m)

	// The current release names its roles; they are the defaults.
	cur := m.Releases[0].Contract.Env
	want := DefaultEnvVarNames()
	want.HTTPSProxy = ""
	want.Remove = []string{"ARMO_API_KEY"}
	if got, _ := json.Marshal(cur); string(got) != mustJSON(t, want) {
		t.Fatalf("example env = %s, want %s", got, mustJSON(t, want))
	}
	if m.Releases[0].Contract.WrapperPath != DefaultWrapperPath {
		t.Fatalf("wrapperPath %q", m.Releases[0].Contract.WrapperPath)
	}

	// The older release names none: every role takes its default.
	old := m.Releases[1].Contract.Env.WithDefaults()
	if mustJSON(t, old) != mustJSON(t, DefaultEnvVarNames()) {
		t.Fatalf("defaults not applied: %+v", old)
	}

	// A name the release sets wins over the default.
	e := EnvVarNames{ChainedWrapper: "OTHER_CHAINED"}.WithDefaults()
	if e.ChainedWrapper != "OTHER_CHAINED" || e.ExecWrapper != EnvExecWrapper || e.Disable != EnvDisable {
		t.Fatalf("WithDefaults: %+v", e)
	}
}

func TestEnvVarNamesAll(t *testing.T) {
	e := EnvVarNames{Remove: []string{"ARMO_API_KEY"}}.WithDefaults()
	want := []string{EnvExecWrapper, EnvChainedWrapper, EnvCustomerGUID, EnvAPIURL,
		EnvStorageURL, EnvAPIKeyRef, EnvHTTPSProxy, EnvDisable, EnvShimDebug, EnvWrapperConflicts,
		"ARMO_API_KEY"}
	if got := e.All(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("All = %v, want %v", got, want)
	}
	if got := (EnvVarNames{APIURL: "X"}).All(); len(got) != 1 || got[0] != "X" {
		t.Fatalf("All without defaults = %v", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The manifest is stored in Mongo (config-service), so its BSON keys must be
// the JSON keys.
func TestManifestBSONKeysMatchJSON(t *testing.T) {
	for _, v := range []any{Manifest{}, Release{}, LayerVersion{}, Contract{}, EnvVarNames{}, Supported{}} {
		rt := reflect.TypeOf(v)
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if f.Tag.Get("json") != f.Tag.Get("bson") {
				t.Errorf("%s.%s: json %q, bson %q", rt.Name(), f.Name, f.Tag.Get("json"), f.Tag.Get("bson"))
			}
		}
	}
}
