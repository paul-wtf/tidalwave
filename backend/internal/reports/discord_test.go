package reports

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const goodWebhook = "https://discord.com/api/webhooks/123456789012345678/abc-DEF_ghi123wxyz"

func TestValidWebhookAccepted(t *testing.T) {
	cases := []string{
		goodWebhook,
		"https://discordapp.com/api/webhooks/123456789012345678/abc-DEF_ghi123wxyz",
		"  https://discord.com/api/webhooks/1/t  ",
	}
	for _, raw := range cases {
		got, ok := ValidWebhook(raw)
		if !ok || got != strings.TrimSpace(raw) {
			t.Fatalf("ValidWebhook(%q) = (%q, %v), want (%q, true)", raw, got, ok, strings.TrimSpace(raw))
		}
	}
}

func TestValidWebhookRefused(t *testing.T) {
	cases := []string{
		"http://discord.com/api/webhooks/1/t",
		"https://discord.com.evil.example/api/webhooks/1/t",
		"https://evil.example/https://discord.com/api/webhooks/1/t",
		"https://user@discord.com/api/webhooks/1/t",
		"https://discord.com:8443/api/webhooks/1/t",
		"https://ptb.discord.com/api/webhooks/1/t",
		"https://discord.com/api/webhooks/1",
		"https://discord.com/api/webhooks/abc/t",
		"https://discord.com/api/webhooks/1/t/slack",
		"https://discord.com/api/webhooks/1/t?wait=true",
		"https://discord.com/api/webhooks/1/t#x",
		"https://discord.com/api/v10/webhooks/1/t",
		"",
	}
	for _, raw := range cases {
		if got, ok := ValidWebhook(raw); ok {
			t.Fatalf("ValidWebhook(%q) = (%q, true), want refused", raw, got)
		}
	}
}

func TestMaskKeepsHostAndHidesToken(t *testing.T) {
	masked := Mask(goodWebhook)
	want := "https://discord.com/api/webhooks/1234…/…wxyz"
	if masked != want {
		t.Fatalf("Mask = %q, want %q", masked, want)
	}
	if strings.Contains(masked, "abc-DEF") {
		t.Fatalf("Mask leaked token: %q", masked)
	}
	if got := Mask("not-a-webhook"); got != "…" {
		t.Fatalf("Mask(invalid) = %q, want %q", got, "…")
	}
}

func TestPostSendsEmbedsWithoutPingingAnyone(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		body, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := Post(context.Background(), srv.Client(), srv.URL, map[string]any{"title": "hi"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantJSON := `{"username":"tidalwave","embeds":[{"title":"hi"}],"allowed_mentions":{"parse":[]}}`
	var want map[string]any
	_ = json.Unmarshal([]byte(wantJSON), &want)

	gotNorm, _ := json.Marshal(got)
	wantNorm, _ := json.Marshal(want)
	if string(gotNorm) != string(wantNorm) {
		t.Fatalf("payload = %s, want %s", gotNorm, wantNorm)
	}
}

func TestPostRaisesWhenDiscordRefuses(t *testing.T) {
	codes := []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError}
	for _, code := range codes {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		err := Post(context.Background(), srv.Client(), srv.URL, map[string]any{"title": "hi"})
		srv.Close()

		var wf *WebhookFailed
		if !errors.As(err, &wf) {
			t.Fatalf("status %d: expected WebhookFailed, got %v", code, err)
		}
		wantSub := strconv.Itoa(code)
		if !strings.Contains(wf.Error(), wantSub) {
			t.Fatalf("status %d: error %q does not contain %q", code, wf.Error(), wantSub)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPostRaisesWhenDiscordIsUnreachable(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}),
	}
	err := Post(context.Background(), client, goodWebhook, map[string]any{"title": "hi"})
	var wf *WebhookFailed
	if !errors.As(err, &wf) {
		t.Fatalf("expected WebhookFailed, got %v", err)
	}
}
