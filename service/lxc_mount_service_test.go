package service

import (
	"LabPanel/models"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLxcMountTemplatesDeduplicateReusableDevices(t *testing.T) {
	disk := func(source, path, readonly string) map[string]string {
		return map[string]string{"type": "disk", "source": source, "path": path, "readonly": readonly}
	}
	target := storageInstance{
		Name: "target", Type: "container", Location: "node1",
		Devices:         map[string]map[string]string{"local": {"type": "none"}},
		ExpandedDevices: map[string]map[string]string{"inherit": {"type": "nic"}, "own": disk("/mnt/data/own", "/own", "false")},
	}
	instances := []storageInstance{
		{Name: "zeta", Type: "container", Location: "node1", ExpandedDevices: map[string]map[string]string{
			"data":    disk("/mnt/data/zeta", "/workspace", "false"),
			"inherit": disk("/mnt/data/inherit", "/inherit", "true"),
			"local":   disk("/mnt/data/local", "/local", "true"),
			"scratch": disk("/mnt/data/scratch", "/scratch", "false"),
		}},
		{Name: "alpha", Type: "container", Location: "node1", ExpandedDevices: map[string]map[string]string{
			"data":        disk("/mnt/data/alpha", "/workspace", "yes"),
			"outside":     disk("/mnt/datasets/foo", "/only-prefix", "true"),
			"nonabsolute": disk("/mnt/data/alpha", "foo", "true"),
			"root":        disk("/mnt/data/root", "/", "false"),
			"volume":      {"type": "disk", "pool": "ssd", "source": "volume", "path": "/volume"},
		}},
		{Name: "vm", Type: "virtual-machine", Location: "node1", ExpandedDevices: map[string]map[string]string{"vm": disk("/mnt/data/vm", "/vm", "false")}},
		{Name: "remote", Type: "container", Location: "node2", ExpandedDevices: map[string]map[string]string{"remote": disk("/mnt/data/other", "/other", "false")}},
		target,
	}
	want := []models.LxcMountTemplate{
		{Name: "data", Source: "/mnt/data/alpha", Path: "/workspace", Readonly: true, SourceContainer: "alpha"},
		{Name: "scratch", Source: "/mnt/data/scratch", Path: "/scratch", Readonly: false, SourceContainer: "zeta"},
	}
	if got := lxcMountTemplates(target, instances, []string{"/mnt/data"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestChangeLxcMountRejectsBothLocalAndInheritedDeviceNames(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(dir, "calls")
	t.Setenv("LXC_TEST_LOG", log)
	script := `#!/bin/sh
printf '%s\n' "$*" >>"$LXC_TEST_LOG"
[ "$*" = '--force-local query /1.0/instances/target' ] || exit 1
printf '%s\n' '{"type":"container","devices":{"masked":{"type":"none"}},"expanded_devices":{"eth0":{"type":"nic"}}}'
`
	if err := os.WriteFile(filepath.Join(dir, "lxc"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, device := range []string{"eth0", "masked"} {
		mount := models.LxcStorageMount{Name: device, Source: "/mnt/data/a", Path: "/data"}
		err := ChangeLxcMount("target", device, &mount, true)
		if err == nil || !strings.Contains(err.Error(), "设备 "+device+" 已存在") {
			t.Fatalf("duplicate %q returned %v", device, err)
		}
	}
	calls, err := os.ReadFile(log)
	if err != nil || string(calls) != strings.Repeat("--force-local query /1.0/instances/target\n", 2) {
		t.Fatalf("unexpected calls: %s (%v)", calls, err)
	}
}
