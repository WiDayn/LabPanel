package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestCompanionGuideIsolationAndValidation(t *testing.T) {
	router := bridgeGuides("18081")
	origin := "http://" + reportingHost + ":18081"
	get := func(path, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, origin+path, nil)
		r.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		return rec
	}
	response := get("/instructions.json", "")
	var doc guideBundle
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &doc) != nil || doc != guides(origin) {
		t.Fatal("missing instructions", response.Code)
	}
	for _, item := range []string{doc.Prompt, doc.Skill} {
		if !strings.Contains(item, "etaSeconds") || !strings.Contains(item, origin+"/instructions.json") || !strings.Contains(item, "http://"+reportingHost+" ") || strings.Contains(item, "{{guides}}") {
			t.Fatal("missing ETA, sync or portless registration")
		}
	}
	tag := response.Header().Get("ETag")
	if tag != strconv.Quote(doc.Revision) || get("/instructions.json", "W/"+tag).Code != 304 || get("/instructions.json", `"old"`).Code != 200 {
		t.Fatal("conditional sync", tag)
	}
	if get("/PROMPT.md", "").Body.String() != doc.Prompt || get("/SKILL.md", "").Body.String() != doc.Skill {
		t.Fatal("inconsistent bundle")
	}
	if get("/api/experiments", "").Code != 404 || get("/api/system-settings", "").Code != 404 {
		t.Fatal("admin routes leaked")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "http://example.org/instructions.json", nil))
	if rec.Code != 403 {
		t.Fatal("accepted unrelated origin")
	}
}
