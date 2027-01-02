package handlers

import (
	"encoding/json"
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
		case "/api/lxc/delete", "/api/lxc/storage/mounts/test/data", "/api/docker/images", "/api/proxies", "/api/documents/42", "/api/lxc/backup-status":
			w.WriteHeader(http.StatusNoContent)
		case "/api/experiments":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[{"id":1,"name":"a-b-c","state":"运行中","step":1,"stages":["prepare","train"],"total":10,"value":2,"updated":100,"serverTime":101,"estimatedStageAt":180}]`))
		default:
			t.Errorf("unexpected upstream route %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	router, err := CompanionRouter(upstream.URL, nil)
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
		{"DELETE", "/api/lxc/delete", "Bearer fixture", 204},
		{"PUT", "/api/lxc/storage/mounts/test/data", "Bearer fixture", 204},
		{"GET", "/api/lxc/backup-status", "Bearer fixture", 204},
		{"DELETE", "/api/docker/images", "Bearer fixture", 204},
		{"GET", "/api/proxies", "Bearer fixture", 204},
		{"GET", "/api/documents/42", "Bearer fixture", 204},
		{"GET", "/api/experiments/instructions", "Bearer expired", 401},
		{"GET", "/api/experiments/instructions", "Bearer fixture", 200},
		{"GET", "/api/experiments", "Bearer fixture", 200},
		{"GET", "/api/other", "Bearer fixture", 404},
		{"POST", "/api/lxc/delete", "Bearer fixture", 404},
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
		if tc.path == "/api/experiments" {
			var runs []struct {
				End int64 `json:"estimatedFinishAt"`
			}
			if err := json.NewDecoder(response.Body).Decode(&runs); err != nil || len(runs) != 1 || runs[0].End != 280 {
				t.Errorf("companion did not estimate full run %v %v", runs, err)
			}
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
		if _, err := CompanionRouter(origin, nil); err == nil {
			t.Errorf("accepted invalid origin %q", origin)
		}
	}
}
