package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReportingBridgeDNS(t *testing.T) {
	const proxy = "host-record=mass-traffic.lxd,10.94.154.1"
	const host = "kanban.lab-panel.lxd"
	const rule = "interface-name=" + host + ",lxdbr0/4"
	for _, tc := range []struct {
		name, existing, want string
		conflict             bool
	}{
		{"empty", "", rule, false},
		{"preserve proxy", proxy, proxy + "\n" + rule, false},
		{"already installed", proxy + "\n" + rule, "", false},
		{"different mapping", "host-record=" + host + ",192.0.2.1", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var written string
			client := &http.Client{Transport: mountTestTransport(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				if r.URL.Path != "/1.0/networks/lxdbr0" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				if r.Method == http.MethodGet {
					w.Header().Set("ETag", `"network-version"`)
					json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"managed": true, "type": "bridge", "config": map[string]string{"raw.dnsmasq": tc.existing, "ipv4.nat": "true"}}})
					return w.Result(), nil
				}
				if r.Method != http.MethodPatch || r.Header.Get("If-Match") != `"network-version"` {
					t.Error("expected conditional PATCH")
				}
				var body map[string]map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || len(body["config"]) != 1 {
					t.Error("patch must only change raw.dnsmasq")
				}
				written = body["config"]["raw.dnsmasq"]
				w.Write([]byte("{}"))
				return w.Result(), nil
			})}
			err := ensureNetworkRecord(context.Background(), client, host)
			if (err != nil) != tc.conflict || written != tc.want {
				t.Fatalf("written %q, err %v", written, err)
			}
		})
	}
}
