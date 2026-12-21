package tidal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	Scope   = "user.read"
	jsonAPI = "application/vnd.api+json"
)

type TidalError struct {
	Message string
	Err     error
}

type TidalAuthError = TidalError

func (e *TidalError) Error() string {
	return e.Message
}

func (e *TidalError) Unwrap() error {
	return e.Err
}

type TidalProfile struct {
	ID            string
	Email         *string
	EmailVerified bool
	FirstName     *string
}

type TidalIdentity = TidalProfile

func NewPKCE() (verifier, challenge string, err error) {
	var raw [64]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw[:])
	digest := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(digest[:])
	return verifier, challenge, nil
}

type Config struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	APIURL       string
}

type TidalAuth struct {
	http         *http.Client
	clientID     string
	clientSecret string
	authURL      string
	tokenURL     string
	apiURL       string
}

func NewTidalAuth(httpClient *http.Client, cfg Config) *TidalAuth {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &TidalAuth{
		http:         httpClient,
		clientID:     cfg.ClientID,
		clientSecret: cfg.ClientSecret,
		authURL:      cfg.AuthURL,
		tokenURL:     cfg.TokenURL,
		apiURL:       strings.TrimRight(cfg.APIURL, "/"),
	}
}

func (a *TidalAuth) AuthorizeURL(redirectURI, state, challenge string) string {
	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {a.clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {Scope},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
		"state":                 {state},
	}
	return a.authURL + "?" + params.Encode()
}

func (a *TidalAuth) Exchange(ctx context.Context, code, verifier, redirectURI string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := decodeJSON(resp)
	if err != nil {
		return "", err
	}
	token := nonEmptyString(data["access_token"])
	if token == nil {
		return "", &TidalError{Message: "Tidal issued no access token"}
	}
	return *token, nil
}

func (a *TidalAuth) Identity(ctx context.Context, token string) (TidalProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.apiURL+"/users/me", nil)
	if err != nil {
		return TidalProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", jsonAPI)

	resp, err := a.http.Do(req)
	if err != nil {
		return TidalProfile{}, err
	}
	defer resp.Body.Close()

	body, err := decodeJSON(resp)
	if err != nil {
		return TidalProfile{}, err
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		return TidalProfile{}, &TidalError{Message: "Tidal sent no user id"}
	}
	userID := nonEmptyString(data["id"])
	if userID == nil {
		return TidalProfile{}, &TidalError{Message: "Tidal sent no user id"}
	}
	attributes, ok := data["attributes"].(map[string]any)
	if !ok {
		attributes = map[string]any{}
	}
	emailVerified, _ := attributes["emailVerified"].(bool)
	return TidalProfile{
		ID:            *userID,
		Email:         nonEmptyString(attributes["email"]),
		EmailVerified: emailVerified,
		FirstName:     nonEmptyString(attributes["firstName"]),
	}, nil
}

func decodeJSON(resp *http.Response) (map[string]any, error) {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, &TidalError{
			Message: fmt.Sprintf("Tidal answered %d without JSON", resp.StatusCode),
			Err:     err,
		}
	}
	obj, ok := parsed.(map[string]any)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !ok {
		return nil, &TidalError{Message: fmt.Sprintf("Tidal answered %d", resp.StatusCode)}
	}
	return obj, nil
}

func nonEmptyString(value any) *string {
	s, ok := value.(string)
	if !ok || s == "" {
		return nil
	}
	return &s
}
