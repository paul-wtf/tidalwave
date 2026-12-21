package testdb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
)

var (
	openapiOnce sync.Once
	openapiVal  validator.Validator
	openapiRaw  []byte
	openapiErr  error
)

func loadOpenAPI() (validator.Validator, []byte, error) {
	openapiOnce.Do(func() {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			openapiErr = fmt.Errorf("cannot locate testdb package path")
			return
		}
		specPath := filepath.Join(filepath.Dir(file), "..", "..", "openapi.json")
		raw, err := os.ReadFile(specPath)
		if err != nil {
			openapiErr = fmt.Errorf("read %s: %w", specPath, err)
			return
		}
		openapiRaw = raw

		doc, err := libopenapi.NewDocument(raw)
		if err != nil {
			openapiErr = fmt.Errorf("parse openapi.json: %w", err)
			return
		}
		v, errs := validator.NewValidator(doc)
		if len(errs) > 0 {
			openapiErr = fmt.Errorf("build openapi validator: %v", errs)
			return
		}
		openapiVal = v
	})
	return openapiVal, openapiRaw, openapiErr
}

func ValidateResponse(t *testing.T, req *http.Request, resp *http.Response) {
	t.Helper()
	v, _, err := loadOpenAPI()
	if err != nil {
		t.Fatalf("load openapi validator: %v", err)
	}

	var bodyBytes []byte
	if resp.Body != nil {
		bodyBytes, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read response body: %v", err)
		}
		resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	ok, errs := v.ValidateHttpResponse(req, resp)
	resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	if !ok {
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		t.Fatalf("openapi validation failed for %s %s (%d):\n%s\nbody: %s",
			req.Method, req.URL.RequestURI(), resp.StatusCode, strings.Join(msgs, "\n"), string(bodyBytes))
	}
}

type OpenAPIRoute struct {
	Method string
	Path   string
}

func OpenAPIRoutes(t *testing.T) []OpenAPIRoute {
	t.Helper()
	_, raw, err := loadOpenAPI()
	if err != nil {
		t.Fatalf("load openapi.json: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode openapi paths: %v", err)
	}
	var routes []OpenAPIRoute
	for p, methods := range doc.Paths {
		for m := range methods {
			mu := strings.ToUpper(m)
			switch mu {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
				routes = append(routes, OpenAPIRoute{Method: mu, Path: p})
			}
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	return routes
}
