package auth

import (
	"testing"
	"time"
)

func TestSessionCodecPythonVectors(t *testing.T) {
	codec := NewSessionCodec("test-secret")

	vectors := []struct {
		uid   int
		token string
	}{
		{1, "eyJ1aWQiOjF9.Xn4INk6MOLeTI4FilpWMXd0UX9o"},
		{42, "eyJ1aWQiOjQyfQ.VS79QPdwAGsyF638gOqUQXEyCTg"},
		{999999, "eyJ1aWQiOjk5OTk5OX0.3m0iXLz1sRyuoLL1gbWTeXWExbo"},
	}

	for _, tc := range vectors {
		got := codec.Encode(tc.uid)
		if got != tc.token {
			t.Errorf("Encode(%d) = %q, want %q", tc.uid, got, tc.token)
		}
		uid, ok := codec.Decode(tc.token)
		if !ok || uid != tc.uid {
			t.Errorf("Decode(%q) = (%d, %v), want (%d, true)", tc.token, uid, ok, tc.uid)
		}
	}

	// Zlib-compressed token produced by Python itsdangerous URLSafeSerializer.
	zlibToken := ".eJyrVirNTFGyMtdRKkgE0koVwwQo1QIAOUFi0w.smzcH1UTGDbTR3F7o44_e_PQ_RQ"
	uid, ok := codec.Decode(zlibToken)
	if !ok || uid != 7 {
		t.Errorf("Decode(zlibToken) = (%d, %v), want (7, true)", uid, ok)
	}
}

func TestSessionCodecRejectsInvalid(t *testing.T) {
	codec := NewSessionCodec("test-secret")
	other := NewSessionCodec("wrong-secret")

	valid := codec.Encode(42)
	tampered := valid[:len(valid)-1] + "X"
	if valid[len(valid)-1] == 'X' {
		tampered = valid[:len(valid)-1] + "Y"
	}

	badTokens := []string{
		"",
		"not-a-token",
		".onlydot",
		tampered,
		other.Encode(42),
	}
	for _, tok := range badTokens {
		if uid, ok := codec.Decode(tok); ok {
			t.Errorf("Decode(%q) unexpectedly succeeded with uid=%d", tok, uid)
		}
	}
}

func TestFlowCodecRoundTripAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	codec := NewFlowCodec("test-secret")
	codec.now = func() time.Time { return now }

	flowTok, err := codec.EncodeFlow("state123", "verifier456", "signin")
	if err != nil {
		t.Fatalf("EncodeFlow: %v", err)
	}
	gotFlow, ok := codec.DecodeFlow(flowTok)
	if !ok || gotFlow.State != "state123" || gotFlow.Verifier != "verifier456" || gotFlow.Intent != "signin" {
		t.Fatalf("DecodeFlow = (%+v, %v)", gotFlow, ok)
	}

	first := "Paul"
	pendTok, err := codec.EncodePending("tidal-42", &first)
	if err != nil {
		t.Fatalf("EncodePending: %v", err)
	}
	gotPend, ok := codec.DecodePending(pendTok)
	if !ok || gotPend.TidalUserID != "tidal-42" || gotPend.FirstName == nil || *gotPend.FirstName != "Paul" {
		t.Fatalf("DecodePending = (%+v, %v)", gotPend, ok)
	}

	// Cross-cookie decoding must fail because keys differ.
	if _, ok := codec.DecodePending(flowTok); ok {
		t.Error("DecodePending accepted a flow token")
	}

	// Expiry check.
	now = now.Add((FlowMaxAge + 1) * time.Second)
	if _, ok := codec.DecodeFlow(flowTok); ok {
		t.Error("DecodeFlow accepted an expired token")
	}
	if _, ok := codec.DecodePending(pendTok); !ok {
		t.Error("DecodePending rejected a still-valid token")
	}

	now = now.Add(PendingMaxAge * time.Second)
	if _, ok := codec.DecodePending(pendTok); ok {
		t.Error("DecodePending accepted an expired token")
	}
}
