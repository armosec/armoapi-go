package httpcapture

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/armosec/armoapi-go/armotypes"
	"go.mongodb.org/mongo-driver/bson"
)

// The wire string values are part of the contract — both sensor and backend match
// on them, so a rename is a breaking change and must be caught here.
func TestEnumWireValues(t *testing.T) {
	if DirectionRequest != "request" || DirectionResponse != "response" {
		t.Errorf("direction wire values changed: %q %q", DirectionRequest, DirectionResponse)
	}
	fid := map[CaptureFidelity]string{
		FidelityComplete: "complete", FidelityTruncated: "truncated",
		FidelityTupleMissing: "tuple-missing", FidelityPartial: "partial",
	}
	for got, want := range fid {
		if string(got) != want {
			t.Errorf("fidelity wire value = %q, want %q", got, want)
		}
	}
	attrs := map[string]string{
		AttrSuppressedReason: "http.capture.suppressed_reason",
		AttrSuppressedCount:  "http.capture.suppressed_count",
	}
	for got, want := range attrs {
		if got != want {
			t.Errorf("suppression attribute key = %q, want %q", got, want)
		}
	}
}

// NewTransactionID must be deterministic in its inputs (same parts → same id) and
// distinguish connections by the nonce even when every other part repeats — the
// ssl_ptr-reuse collision the id exists to defeat (spec §5.2).
func TestNewTransactionID(t *testing.T) {
	a := NewTransactionID("inst-1", 42, 100, 0xdeadbeef, 1)
	b := NewTransactionID("inst-1", 42, 100, 0xdeadbeef, 1)
	if a != b {
		t.Errorf("same inputs must yield same id: %q vs %q", a, b)
	}
	// Every input must independently affect the id — change exactly one from the
	// baseline at a time, so the test fails if any part is dropped from the id.
	for _, tc := range []struct {
		name string
		id   string
	}{
		{"nonce", NewTransactionID("inst-1", 42, 100, 0xdeadbeef, 2)},
		{"instanceID", NewTransactionID("inst-2", 42, 100, 0xdeadbeef, 1)},
		{"pid", NewTransactionID("inst-1", 43, 100, 0xdeadbeef, 1)},
		{"procStartNS", NewTransactionID("inst-1", 42, 101, 0xdeadbeef, 1)},
		{"sslPtr", NewTransactionID("inst-1", 42, 100, 0xdeadbee0, 1)},
	} {
		if tc.id == a {
			t.Errorf("changing %s must change the transaction id, but both were %q", tc.name, a)
		}
	}
}

// A Fragment round-trips through JSON with the contract field names, and Data
// (bytes) survives — this is the binary-safe carrier for raw captured payload.
func TestFragmentJSONRoundTrip(t *testing.T) {
	in := Fragment{
		ProtocolVersion: CurrentProtocolVersion,
		TransactionID:   "inst-1:2a:64:deadbeef:1",
		Direction:       DirectionResponse,
		Part:            PartBody,
		SequenceNumber:  3,
		EndOfStream:     true,
		CapturedAt:      1700000000000000000,
		Data:            []byte{0x00, 0x01, 0xff, 'h', 'i'}, // non-UTF8: proves bytes carrier
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	// Pin the exact wire shape (field names + order + base64 Data) so a JSON-tag
	// regression is caught — round-tripping the same Go type alone would not.
	const wantJSON = `{"protocolVersion":"1.0","transactionId":"inst-1:2a:64:deadbeef:1","direction":"response","part":"body","sequenceNumber":3,"endOfStream":true,"capturedAt":1700000000000000000,"data":"AAH/aGk="}`
	if string(b) != wantJSON {
		t.Fatalf("wire JSON =\n  %s\nwant\n  %s", b, wantJSON)
	}
	var out Fragment
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.ProtocolVersion != in.ProtocolVersion || out.TransactionID != in.TransactionID ||
		out.Direction != in.Direction || out.Part != in.Part ||
		out.SequenceNumber != in.SequenceNumber || out.EndOfStream != in.EndOfStream ||
		out.CapturedAt != in.CapturedAt || string(out.Data) != string(in.Data) {
		t.Errorf("round-trip mismatch:\n in=%+v\nout=%+v", in, out)
	}
}

// SuppressedReason/SuppressedCount are omitted from the wire when zero (the common
// case — most fragments withhold nothing) and round-trip when set. This is the
// non-loss signal Fidelity/FidelityReason must never be reused for; a caller
// accidentally omitting `omitempty` here would silently bloat every fragment on the
// wire, which is exactly the kind of regression a JSON-shape pin catches.
func TestFragmentSuppressionFieldsOmitEmptyAndRoundTrip(t *testing.T) {
	zero := Fragment{
		ProtocolVersion: CurrentProtocolVersion,
		TransactionID:   "t1", Direction: DirectionResponse, Part: PartBody,
	}
	b, err := json.Marshal(zero)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("suppressed")) {
		t.Fatalf("suppression fields must be omitted when zero, got: %s", b)
	}

	suppressed := Fragment{
		ProtocolVersion: CurrentProtocolVersion,
		TransactionID:   "t1", Direction: DirectionResponse, Part: PartBody,
		SuppressedReason: "ws-keepalive", SuppressedCount: 19,
	}
	b, err = json.Marshal(suppressed)
	if err != nil {
		t.Fatal(err)
	}
	const wantFragment = `"suppressedReason":"ws-keepalive","suppressedCount":19`
	if !bytes.Contains(b, []byte(wantFragment)) {
		t.Fatalf("wire JSON =\n  %s\nwant it to contain\n  %s", b, wantFragment)
	}
	var out Fragment
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.SuppressedReason != "ws-keepalive" || out.SuppressedCount != 19 {
		t.Errorf("suppression fields did not round-trip: %+v", out)
	}
	// Fidelity must stay untouched by a suppression — the two are orthogonal signals,
	// and a caller that set one while forgetting the other would silently conflate
	// "withheld" with "lost".
	if out.Fidelity != "" || out.FidelityReason != "" {
		t.Errorf("a suppression must not carry a fidelity mark, got fidelity=%q reason=%q", out.Fidelity, out.FidelityReason)
	}
}

// The reused identity (per fragment, "B") and the reused process tree (per
// transaction, "A") round-trip — proving we compose the existing armotypes structs
// rather than inventing our own process/cloud attribution.
func TestReusedIdentityAndProcessTree(t *testing.T) {
	// Fragment carries the lightweight identity (B).
	f := Fragment{
		ProtocolVersion: CurrentProtocolVersion,
		TransactionID:   "t1", Direction: DirectionRequest, Part: PartHeaders,
		CustomerGUID: "cust-abc", SandboxID: "sbx-1",
		K8s:   &armotypes.RuntimeAlertK8sDetails{PodName: "orders-7c9", WorkloadName: "orders", NodeName: "node-7"},
		Cloud: &armotypes.CloudMetadata{AccountID: "1234", Region: "eu-central-1"},
	}
	var fo Fragment
	if b, err := json.Marshal(f); err != nil {
		t.Fatal(err)
	} else if err := json.Unmarshal(b, &fo); err != nil {
		t.Fatal(err)
	}
	if fo.K8s == nil || fo.K8s.PodName != "orders-7c9" || fo.Cloud == nil || fo.Cloud.Region != "eu-central-1" || fo.CustomerGUID != "cust-abc" {
		t.Errorf("fragment identity did not round-trip: %+v", fo)
	}

	// The FIRST fragment (request headers, seq 0) carries the full process lineage
	// (A): P1 spawned by P2. On other fragments ProcessTree is nil.
	first := Fragment{
		ProtocolVersion: CurrentProtocolVersion, TransactionID: "t1",
		Direction: DirectionRequest, Part: PartHeaders, SequenceNumber: 0,
		ProcessTree: &armotypes.ProcessTree{ProcessTree: armotypes.Process{
			PID: 200, Comm: "sandbox-agent",
			ChildrenMap: map[armotypes.CommPID]*armotypes.Process{
				{Comm: "python3", PID: 201}: {PID: 201, PPID: 200, Comm: "python3"},
			},
		}},
		ServerAddress: "api.example.com", ServerPort: 443, SensorInstanceID: "node-7",
	}
	var firstO Fragment
	if b, err := json.Marshal(first); err != nil {
		t.Fatal(err)
	} else if err := json.Unmarshal(b, &firstO); err != nil {
		t.Fatal(err)
	}
	if firstO.ProcessTree == nil || firstO.ProcessTree.ProcessTree.PID != 200 || firstO.ProcessTree.FindProcessByPID(201) == nil {
		t.Errorf("process tree/lineage did not round-trip on the first fragment: %+v", firstO.ProcessTree)
	}
	if fo.ProcessTree != nil {
		t.Error("non-first fragment must not carry a process tree")
	}
}

// CaptureConfig round-trips the caps + masking controls the backend delivers.
func TestCaptureConfigRoundTrip(t *testing.T) {
	mask := false
	in := CaptureConfig{
		ProtocolVersion: CurrentProtocolVersion, Enabled: true,
		MaxFragmentBytes: 1 << 20, MaxTransactionBytes: 8 << 20,
		MaxTransactionsPerHour: 5000, MaxTransactionsPerSandboxPerHour: 500,
		MaskKnownCredentialHeaders: &mask, ExtraCredentialHeaders: []string{"x-acme-signature"},
		DefaultLevel: CaptureLevelHeaders,
		Rules: []CaptureRule{
			{Protocol: CaptureProtocolHTTPS, Host: "api.openai.com", PathContains: "/v1/chat/completions", Level: CaptureLevelFull},
			{Level: CaptureLevelNone},
		},
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out CaptureConfig
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !out.Enabled || out.MaxTransactionsPerHour != 5000 || out.MaxTransactionsPerSandboxPerHour != 500 ||
		out.MaxTransactionBytes != 8<<20 ||
		out.MaskKnownCredentialHeaders == nil || *out.MaskKnownCredentialHeaders != false ||
		len(out.ExtraCredentialHeaders) != 1 {
		t.Errorf("config did not round-trip: %+v", out)
	}
	if out.DefaultLevel != CaptureLevelHeaders || len(out.Rules) != 2 ||
		out.Rules[0].Protocol != CaptureProtocolHTTPS || out.Rules[0].Host != "api.openai.com" ||
		out.Rules[0].PathContains != "/v1/chat/completions" || out.Rules[0].Level != CaptureLevelFull ||
		out.Rules[1].Level != CaptureLevelNone {
		t.Errorf("capture policy did not round-trip: %+v", out)
	}
}

func TestCaptureSource(t *testing.T) {
	if AttrCaptureSource != "http.capture.source" {
		t.Errorf("AttrCaptureSource = %q", AttrCaptureSource)
	}
	wire := map[CaptureSource]string{
		CaptureSourceSSL: "ssl", CaptureSourceGoTLS: "gotls", CaptureSourceCleartext: "cleartext",
	}
	for got, want := range wire {
		if string(got) != want {
			t.Errorf("capture source wire value = %q, want %q", got, want)
		}
		if !got.Valid() {
			t.Errorf("%q should be valid", got)
		}
		if n := NormalizeCaptureSource(want); n != got {
			t.Errorf("NormalizeCaptureSource(%q) = %q, want %q", want, n, got)
		}
	}
	for _, raw := range []string{"", "SSL", "openssl", "bogus"} {
		if CaptureSource(raw).Valid() {
			t.Errorf("%q should be invalid", raw)
		}
		if n := NormalizeCaptureSource(raw); n != "" {
			t.Errorf("NormalizeCaptureSource(%q) = %q, want empty", raw, n)
		}
	}
}

func TestCoveredBy(t *testing.T) {
	keys := map[string]string{
		AttrCoveredBy:        "http.capture.covered_by",
		AttrOrigDstAddress:   "http.capture.orig_dst_address",
		AttrOrigDstPort:      "http.capture.orig_dst_port",
		AttrConnLocalAddress: "http.capture.conn_local_address",
		AttrConnLocalPort:    "http.capture.conn_local_port",
	}
	for got, want := range keys {
		if got != want {
			t.Errorf("coverage attribute key = %q, want %q", got, want)
		}
	}
	if CoveredByGateway != "gateway" || !CoveredByGateway.Valid() {
		t.Errorf("CoveredByGateway = %q, valid=%v", CoveredByGateway, CoveredByGateway.Valid())
	}
	for _, raw := range []string{"", "Gateway", "proxy"} {
		if CoveredBy(raw).Valid() {
			t.Errorf("%q should be invalid", raw)
		}
	}
}

// fragmentBeforeCoverage is Fragment's identity subset as it was before the coverage
// fields, standing in for an older reader.
type fragmentBeforeCoverage struct {
	TransactionID    string `json:"transactionId"`
	ServerAddress    string `json:"serverAddress,omitempty"`
	ServerPort       uint16 `json:"serverPort,omitempty"`
	SensorInstanceID string `json:"sensorInstanceId,omitempty"`
}

// The coverage fields are optional both ways: an old fragment decodes and re-encodes
// without them, and an old reader decodes a covered fragment.
func TestFragmentCoverageFieldsOptional(t *testing.T) {
	old := []byte(`{"protocolVersion":"1.0","transactionId":"t1","direction":"request","part":"headers","sequenceNumber":0,"endOfStream":false,"capturedAt":1,"data":null,"serverAddress":"203.0.113.7","serverPort":443}`)
	var f Fragment
	if err := json.Unmarshal(old, &f); err != nil {
		t.Fatalf("old fragment must decode: %v", err)
	}
	if f.CoveredBy != "" || f.OrigDstAddress != "" || f.OrigDstPort != 0 || f.ConnLocalAddress != "" || f.ConnLocalPort != 0 {
		t.Errorf("old fragment must decode with zero coverage, got %+v", f)
	}
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"coveredBy", "origDst", "connLocal"} {
		if bytes.Contains(b, []byte(k)) {
			t.Errorf("an uncovered fragment must not carry %q, got %s", k, b)
		}
	}

	covered := Fragment{
		ProtocolVersion: CurrentProtocolVersion, TransactionID: "t2",
		Direction: DirectionRequest, Part: PartHeaders,
		ServerAddress: "203.0.113.7", ServerPort: 443,
		CoveredBy: CoveredByGateway, OrigDstAddress: "203.0.113.7", OrigDstPort: 443,
		ConnLocalAddress: "10.0.0.5", ConnLocalPort: 41234,
	}
	b, err = json.Marshal(covered)
	if err != nil {
		t.Fatal(err)
	}
	const want = `"coveredBy":"gateway","origDstAddress":"203.0.113.7","origDstPort":443,"connLocalAddress":"10.0.0.5","connLocalPort":41234`
	if !bytes.Contains(b, []byte(want)) {
		t.Fatalf("wire JSON =\n  %s\nwant it to contain\n  %s", b, want)
	}
	var back Fragment
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.CoveredBy != covered.CoveredBy || back.OrigDstAddress != covered.OrigDstAddress || back.OrigDstPort != covered.OrigDstPort ||
		back.ConnLocalAddress != covered.ConnLocalAddress || back.ConnLocalPort != covered.ConnLocalPort {
		t.Errorf("coverage fields did not round-trip: %+v", back)
	}
	var older fragmentBeforeCoverage
	if err := json.Unmarshal(b, &older); err != nil {
		t.Fatalf("an older reader must accept a covered fragment: %v", err)
	}
	if older.TransactionID != "t2" || older.ServerAddress != "203.0.113.7" || older.ServerPort != 443 {
		t.Errorf("older reader lost fields: %+v", older)
	}
}

// The coverage fields keep their camel-case names on a BSON path too, and are omitted when empty.
func TestFragmentCoverageBSONNames(t *testing.T) {
	b, err := bson.Marshal(Fragment{CoveredBy: CoveredByGateway, OrigDstAddress: "203.0.113.7", OrigDstPort: 443, ConnLocalAddress: "10.0.0.5", ConnLocalPort: 41234})
	if err != nil {
		t.Fatal(err)
	}
	raw := bson.Raw(b)
	for _, k := range []string{"coveredBy", "origDstAddress", "origDstPort", "connLocalAddress", "connLocalPort"} {
		if _, err := raw.LookupErr(k); err != nil {
			t.Errorf("bson document has no %q: %v", k, err)
		}
	}
	b, err = bson.Marshal(Fragment{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bson.Raw(b).LookupErr("coveredBy"); err == nil {
		t.Error("an uncovered fragment must omit coveredBy in bson")
	}
}
