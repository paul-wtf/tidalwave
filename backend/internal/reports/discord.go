package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	webhookRE  = regexp.MustCompile(`^https://(discord\.com|discordapp\.com)/api/webhooks/([0-9]+)/([A-Za-z0-9_-]+)$`)
	markdownRE = regexp.MustCompile("([\\\\*_~`|>\\[\\]])")
)

type WebhookFailed struct {
	Message string
	Err     error
}

func (e *WebhookFailed) Error() string {
	return e.Message
}

func (e *WebhookFailed) Unwrap() error {
	return e.Err
}

func ValidWebhook(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !webhookRE.MatchString(trimmed) {
		return "", false
	}
	return trimmed, true
}

func Mask(raw string) string {
	m := webhookRE.FindStringSubmatch(raw)
	if m == nil {
		return "…"
	}
	host, id, token := m[1], m[2], m[3]
	if len(id) > 4 {
		id = id[:4]
	}
	if len(token) > 4 {
		token = token[len(token)-4:]
	}
	return fmt.Sprintf("https://%s/api/webhooks/%s…/…%s", host, id, token)
}

func Escape(text string) string {
	return markdownRE.ReplaceAllString(text, `\$1`)
}

type allowedMentions struct {
	Parse []string `json:"parse"`
}

type webhookPayload struct {
	Username        string          `json:"username"`
	Embeds          []any           `json:"embeds"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

func Post(ctx context.Context, httpClient *http.Client, webhookURL string, embed any) error {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	payload := webhookPayload{
		Username: "tidalwave",
		Embeds:   []any{embed},
		// Artist names are user data; "@everyone" in one must not ping a server.
		AllowedMentions: allowedMentions{Parse: []string{}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return &WebhookFailed{Message: fmt.Sprintf("Discord unreachable: %T", err), Err: err}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return &WebhookFailed{Message: fmt.Sprintf("Discord unreachable: %T", err), Err: err}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &WebhookFailed{Message: fmt.Sprintf("Discord answered %d", resp.StatusCode)}
	}
	return nil
}
