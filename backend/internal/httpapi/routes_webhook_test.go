package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

const testWebhookURL = "https://discord.com/api/webhooks/123456789012345678/secretTOKENvalue_wxyz"

func TestWebhookRoutesRequireSession(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/auth/me/webhook"},
		{http.MethodDelete, "/auth/me/webhook"},
		{http.MethodPost, "/auth/me/webhook/test"},
	}
	for _, tc := range cases {
		_, resp, _ := doReq(t, srv, tc.method, tc.path, map[string]string{"url": testWebhookURL}, nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s status = %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestWebhookSaveMaskRejectClear(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	srv := newAuthTestServer(t, tx, nil, nil)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	req, resp, raw := doReq(t, srv, http.MethodPut, "/auth/me/webhook", map[string]string{"url": testWebhookURL}, headers, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT webhook = %d (%s)", resp.StatusCode, string(raw))
	}
	testdb.ValidateResponse(t, req, resp)
	wantMask := "https://discord.com/api/webhooks/1234…/…wxyz"
	if got := decodeJSONMap(t, raw)["weekly_report_webhook"]; got != wantMask {
		t.Errorf("mask = %v, want %q", got, wantMask)
	}
	if strings.Contains(string(raw), "secretTOKEN") {
		t.Errorf("raw webhook leaked in response")
	}
	reloaded, _ := auth.LoadUserByID(context.Background(), tx, user.ID)
	if reloaded.DiscordWebhookURL == nil || *reloaded.DiscordWebhookURL != testWebhookURL {
		t.Fatalf("stored webhook = %v", reloaded.DiscordWebhookURL)
	}

	_, _, meRaw := doReq(t, srv, http.MethodGet, "/auth/me", nil, headers, nil)
	if decodeJSONMap(t, meRaw)["weekly_report_webhook"] != wantMask || strings.Contains(string(meRaw), "secretTOKEN") {
		t.Errorf("unexpected /auth/me webhook: %s", string(meRaw))
	}

	delReq, delResp, delRaw := doReq(t, srv, http.MethodDelete, "/auth/me/webhook", nil, headers, nil)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE webhook = %d", delResp.StatusCode)
	}
	testdb.ValidateResponse(t, delReq, delResp)
	if decodeJSONMap(t, delRaw)["weekly_report_webhook"] != nil {
		t.Errorf("expected nil webhook after delete")
	}
	reloaded, _ = auth.LoadUserByID(context.Background(), tx, user.ID)
	if reloaded.DiscordWebhookURL != nil {
		t.Fatalf("expected nil stored webhook after delete")
	}

	for _, bad := range []string{"https://example.com/api/webhooks/1/t", "http://discord.com/api/webhooks/1/t", ""} {
		_, r, _ := doReq(t, srv, http.MethodPut, "/auth/me/webhook", map[string]string{"url": bad}, headers, nil)
		if r.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("bad url %q status = %d, want 422", bad, r.StatusCode)
		}
	}
}

func TestWebhookTestMessage(t *testing.T) {
	tx := testdb.BeginTx(t, testAuthPkgKey)
	var postedBody []byte
	var failErr error
	var failStatus int

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != testWebhookURL {
				t.Fatalf("unexpected webhook url %s", r.URL.String())
			}
			postedBody, _ = io.ReadAll(r.Body)
			if failErr != nil {
				return nil, failErr
			}
			status := http.StatusNoContent
			if failStatus != 0 {
				status = failStatus
			}
			return &http.Response{
				StatusCode: status,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	srv := newAuthTestServer(t, tx, nil, client)
	user := seedUser(t, tx, "alice", nil)
	headers := map[string]string{"Cookie": sessionCookieHeader(srv, user.ID)}

	if _, r, _ := doReq(t, srv, http.MethodPost, "/auth/me/webhook/test", nil, headers, nil); r.StatusCode != http.StatusConflict {
		t.Fatalf("test without webhook = %d, want 409", r.StatusCode)
	}

	doReq(t, srv, http.MethodPut, "/auth/me/webhook", map[string]string{"url": testWebhookURL}, headers, nil)

	req, resp, _ := doReq(t, srv, http.MethodPost, "/auth/me/webhook/test", nil, headers, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("test webhook = %d, want 204", resp.StatusCode)
	}
	testdb.ValidateResponse(t, req, resp)
	var payload struct {
		Embeds []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"embeds"`
	}
	if err := json.Unmarshal(postedBody, &payload); err != nil || len(payload.Embeds) != 1 {
		t.Fatalf("unexpected webhook payload: %s", string(postedBody))
	}
	if payload.Embeds[0].Title != "tidalwave is connected" || !strings.Contains(payload.Embeds[0].Description, "alice") {
		t.Errorf("unexpected embed: %+v", payload.Embeds[0])
	}

	failStatus = http.StatusNotFound
	_, r404, raw404 := doReq(t, srv, http.MethodPost, "/auth/me/webhook/test", nil, headers, nil)
	if r404.StatusCode != http.StatusBadGateway || strings.Contains(string(raw404), "secretTOKEN") {
		t.Errorf("discord 404 -> %d %s", r404.StatusCode, string(raw404))
	}

	failStatus = 0
	failErr = errors.New("connect error")
	_, rErr, rawErr := doReq(t, srv, http.MethodPost, "/auth/me/webhook/test", nil, headers, nil)
	if rErr.StatusCode != http.StatusBadGateway || strings.Contains(string(rawErr), "secretTOKEN") {
		t.Errorf("discord net err -> %d %s", rErr.StatusCode, string(rawErr))
	}
}
