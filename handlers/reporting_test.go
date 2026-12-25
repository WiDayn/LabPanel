package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReportingEndpoint(t *testing.T) {
	router := (&Gateway{}).routes()
	for _, path := range []string{"/", "/health", "/SKILL.md"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "http://kanban.lab-panel.lxd:27707"+path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, response.Code)
		}
		if path != "/health" && !strings.Contains(response.Body.String(), "http://"+reportingAuthority+"/SKILL.md") && !strings.Contains(response.Body.String(), "http://"+reportingAuthority+"/health") {
			t.Errorf("%s missing current URL", path)
		}
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "http://kanban.lab-panel.lxd:80/health", nil))
	if response.Code != http.StatusForbidden {
		t.Fatal("unexpected port accepted")
	}
}
