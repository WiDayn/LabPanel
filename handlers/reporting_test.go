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
		router.ServeHTTP(response, httptest.NewRequest("GET", "http://kanban.lab-panel.lxd"+path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, response.Code)
		}
		if path == "/health" {
			continue
		}
		if response.Body.String() != guides("http://"+reportingHost).Skill || !strings.Contains(response.Body.String(), "http://"+reportingHost+"/health") || strings.Contains(response.Body.String(), ":27707") {
			t.Errorf("%s missing direct access to Skill", path)
		}
	}
	for _, host := range []string{"other.lxd", reportingHost + ":27707"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "http://"+host+"/health", nil))
		if response.Code != http.StatusForbidden {
			t.Fatal("unexpected host accepted")
		}
	}
}
