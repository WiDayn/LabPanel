package service

import (
	"LabPanel/models"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mountTestTransport func(*http.Request) (*http.Response, error)

func (roundTrip mountTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}

func TestRenameLxcMountUsesOneConditionalUpdate(t *testing.T) {
	for _, tt := range []struct {
		name, newName, wantError   string
		putStatus, waitCode, calls int
	}{
		{"success", "next", "", 202, 200, 3},
		{"occupied name", "eth0", "已存在", 0, 0, 1},
		{"concurrent edit", "next", "配置已变更", 412, 0, 2},
		{"rejected by LXD", "next", "未完成挂载重命名", 202, 400, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			const instance = `{"metadata":{"type":"container","architecture":"x86_64","description":"keep me","config":{"user.keep":"value"},"profiles":[],"devices":{"old":{"type":"disk","source":"/mnt/data/old","path":"/data","recursive":"true"},"extra":{"type":"nic","network":"test"}},"expanded_devices":{"old":{"type":"disk","source":"/mnt/data/old","path":"/data"},"eth0":{"type":"nic"}}}}`
			calls := 0
			client := &http.Client{Transport: mountTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				status, body := 200, instance
				switch req.Method + " " + req.URL.Path {
				case "GET /1.0/instances/target":
				case "PUT /1.0/instances/target":
					if got := req.Header.Get("If-Match"); got != `"version"` {
						t.Errorf("If-Match = %q", got)
					}
					var input struct {
						Devices     map[string]map[string]string
						Config      map[string]string
						Description string
					}
					if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
						t.Fatal(err)
					}
					if next := input.Devices["next"]; next["path"] != "/data" || next["source"] != "/mnt/data/old" || next["readonly"] != "true" || next["recursive"] != "true" || input.Devices["old"] != nil || input.Devices["eth0"] != nil || input.Devices["extra"]["network"] != "test" || input.Config["user.keep"] != "value" || input.Description != "keep me" {
						t.Fatalf("unexpected update: %+v", input)
					}
					status, body = tt.putStatus, `{"operation":"/1.0/operations/test?project=default"}`
				case "GET /1.0/operations/test/wait":
					if req.URL.Query().Get("project") != "default" {
						t.Fatal("missing operation project")
					}
					body = fmt.Sprintf(`{"metadata":{"status_code":%d}}`, tt.waitCode)
				default:
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Etag": {`"version"`}}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			validate := func(_ storageInstance, name string, _ models.LxcStorageMount) error {
				if name != "old" {
					t.Fatalf("validated against %q, want old device excluded", name)
				}
				return nil
			}
			err := updateLxcMountName(context.Background(), client, "target", "old", models.LxcStorageMount{
				Name: tt.newName, Source: "/mnt/data/old", Path: "/data", Readonly: true,
			}, validate)
			if (tt.wantError == "" && err != nil) || (tt.wantError != "" && (err == nil || !strings.Contains(err.Error(), tt.wantError))) || calls != tt.calls {
				t.Fatalf("calls = %d, err = %v", calls, err)
			}
		})
	}
}
