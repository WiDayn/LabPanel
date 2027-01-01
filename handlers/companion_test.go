package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompanionRouting(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/login" && r.Method == "POST" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.RequestURI() {
		case "/api/system-settings":
			w.Write([]byte(`{"username":"operator"}`))
		case "/api/gpu/monitor?range=24h":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected upstream route %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	router, err := CompanionRouter(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	for _, tc := range []struct {
		method, path, token string
		status              int
	}{
		{"POST", "/api/login", "", 204},
		{"GET", "/api/gpu/monitor?range=24h", "", 401},
		{"GET", "/api/gpu/monitor?range=24h", "Bearer fixture", 204},
		{"GET", "/api/version", "", 200},
		{"POST", "/api/system-update/apply", "", 401},
		{"POST", "/api/system-update/apply", "Bearer expired", 401},
		// Invalid source fails locally, without starting a deployment or calling the main updater.
		{"POST", "/api/system-update/apply", "Bearer fixture", 500},
		{"DELETE", "/api/lxc/delete", "Bearer fixture", 404},
	} {
		r, err := http.NewRequest(tc.method, server.URL+tc.path, strings.NewReader(`{"source":"unknown"}`))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", tc.token)
		response, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != tc.status {
			t.Errorf("%s %s: %d, expected %d", tc.method, tc.path, response.StatusCode, tc.status)
		}
	}
}

func TestCompanionRejectsInvalidOrigin(t *testing.T) {
	t.Setenv("PORT", "18081")
	for _, origin := range []string{"http://127.0.0.1:18081", "http://127.0.0.1:8080/path", "http://example.org:8080", "http://127.0.0.1"} {
		if _, err := CompanionRouter(origin); err == nil {
			t.Errorf("accepted invalid origin %q", origin)
		}
	}
}
