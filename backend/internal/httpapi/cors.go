package httpapi

import (
	"net/http"
	"strings"
)

const listenbrainzPrefix = "/listenbrainz/"
const sharedPrefix = "/shared/"

func withAPICORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, listenbrainzPrefix) {
			rest := strings.TrimLeft(path[len(listenbrainzPrefix):], "/")
			r2 := r.Clone(r.Context())
			r2.URL.Path = listenbrainzPrefix + rest
			handleCORS(w, r2, next, []string{"GET", "POST", "OPTIONS"}, []string{"authorization", "content-type"})
			return
		}
		if strings.HasPrefix(path, sharedPrefix) {
			handleCORS(w, r, next, []string{"GET"}, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handleCORS(w http.ResponseWriter, r *http.Request, next http.Handler, allowMethods, allowHeaders []string) {
	origin := r.Header.Get("Origin")
	if origin == "" {
		next.ServeHTTP(w, r)
		return
	}

	if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
		reqMethod := strings.ToUpper(r.Header.Get("Access-Control-Request-Method"))
		methodOK := false
		for _, m := range allowMethods {
			if m == reqMethod {
				methodOK = true
				break
			}
		}
		if !methodOK {
			http.Error(w, "Disallowed CORS method", http.StatusBadRequest)
			return
		}
		if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
			for _, h := range strings.Split(reqHeaders, ",") {
				hl := strings.ToLower(strings.TrimSpace(h))
				if hl == "" {
					continue
				}
				if !isCORSHeaderAllowed(hl, allowHeaders) {
					http.Error(w, "Disallowed CORS headers", http.StatusBadRequest)
					return
				}
			}
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", strings.Join(allowMethods, ", "))
		if len(allowHeaders) > 0 {
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		}
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusOK)
		return
	}

	w.Header().Set("Access-Control-Allow-Origin", "*")
	next.ServeHTTP(w, r)
}

func isCORSHeaderAllowed(header string, allowHeaders []string) bool {
	switch header {
	case "accept", "accept-language", "content-language":
		return true
	}
	for _, h := range allowHeaders {
		if h == header {
			return true
		}
	}
	return false
}
