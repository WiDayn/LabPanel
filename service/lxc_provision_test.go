package service

import (
	"LabPanel/config"
	"LabPanel/models"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPlanLxcGPUUsesAllCardsAndRespectsInheritedDevice(t *testing.T) {
	gpu := map[string]string{"type": "gpu", "gputype": "physical"}
	for _, tt := range []struct {
		name       string
		caps       lxcGPUCapabilities
		instance   storageInstance
		want       []lxcGPUPlan
		wantLegacy bool
	}{
		{"legacy inherits", lxcGPUCapabilities{legacy: true}, storageInstance{ExpandedDevices: map[string]map[string]string{"accelerators": gpu}}, nil, true},
		{"legacy adds unfiltered device", lxcGPUCapabilities{legacy: true}, storageInstance{}, []lxcGPUPlan{{"labpanel-gpu", "add", []string{"gpu", "gputype=physical"}}}, true},
		{"CDI attaches all", lxcGPUCapabilities{cdi: true}, storageInstance{}, []lxcGPUPlan{{"labpanel-nvidia", "add", []string{"gpu", "gputype=physical", "id=nvidia.com/gpu=all"}}}, false},
		{"CDI overrides legacy profile device", lxcGPUCapabilities{cdi: true}, storageInstance{ExpandedDevices: map[string]map[string]string{"accelerators": gpu}}, []lxcGPUPlan{{"accelerators", "override", []string{"id=nvidia.com/gpu=all"}}}, false},
		{"CDI updates restored local device", lxcGPUCapabilities{cdi: true}, storageInstance{Devices: map[string]map[string]string{"accelerators": gpu}, ExpandedDevices: map[string]map[string]string{"accelerators": gpu}}, []lxcGPUPlan{{"accelerators", "set", []string{"id=nvidia.com/gpu=all"}}}, false},
		{"existing CDI on LTS", lxcGPUCapabilities{legacy: true, cdi: true}, storageInstance{ExpandedDevices: map[string]map[string]string{
			"accelerators": {"type": "gpu", "id": nvidiaAllCDI},
		}}, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, legacy, err := planLxcGPU(tt.caps, tt.instance, true, nil)
			if err != nil || legacy != tt.wantLegacy || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("plan %+v, legacy %v, error %v", got, legacy, err)
			}
		})
	}
}

func TestDirQuotaRequiresProjectQuotaMount(t *testing.T) {
	for _, test := range []struct {
		mount string
		want  bool
	}{
		{"ext4 rw,relatime,prjquota\n", true},
		{"xfs rw,relatime,pquota", true},
		{"ext4 rw,relatime,quota", false},
		{"ext4 rw,relatime,usrquota,grpquota", false},
		{"tmpfs rw,prjquota", false},
		{"", false},
	} {
		if got := supportsDirQuota(test.mount); got != test.want {
			t.Errorf("%q: got %v, want %v", test.mount, got, test.want)
		}
	}
}

func TestProvisionQuotaVerifiesSettingsAndUsesCorrectDeviceAction(t *testing.T) {
	for _, tt := range []struct {
		name   string
		action string
		local  bool
		size   string
	}{
		{"profile override", "override", false, "200GB"},
		{"local update", "set", true, "200GB"},
		{"ignored by server", "override", false, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("LXC_TEST_ACTION", tt.action)
			t.Setenv("LXC_TEST_SIZE", tt.size)
			provisionFakeCommand(t, "findmnt", `[ "$5" = /ssd ] && echo 'xfs rw,relatime,prjquota'`)
			provisionFakeCommand(t, "lxc", `[ "$1" = --force-local ] && shift
case "$1 $2" in
  'query /1.0/storage-pools/ssd') echo '{"driver":"dir","config":{"source":"/ssd"}}';;
  'config device') [ "$3" = "$LXC_TEST_ACTION" ] && [ "$4" = target ] && [ "$5" = osdisk ] && [ "$6" = size=200GB ];;
  'query /1.0/instances/target') printf '{"expanded_devices":{"osdisk":{"size":"%s"}}}\n' "$LXC_TEST_SIZE";;
  'exec target') [ "$4" = df ] && printf 'Filesystem 1-blocks Used Available Capacity Mounted\n/dev/test 200000000000 1000000000 199000000000 1%% /\n';;
  *) exit 2;;
esac`)
			root := map[string]string{"type": "disk", "path": "/", "pool": "ssd"}
			instance := storageInstance{ExpandedDevices: map[string]map[string]string{"osdisk": root}}
			if tt.local {
				instance.Devices = instance.ExpandedDevices
			}
			checkUsage, warning, err := configureProvisionQuota("target", instance, "ssd")
			if tt.size == "" {
				if err == nil || !strings.Contains(err.Error(), "LXD 未保留") || checkUsage {
					t.Fatalf("bad result for ignored setting: checkUsage=%v, error=%v", checkUsage, err)
				}
				return
			}
			if err != nil || warning != "" || !checkUsage {
				t.Fatalf("checkUsage=%v, warning=%q, error=%v", checkUsage, warning, err)
			}
			if err := verifyDirQuota("target"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func provisionFakeCommand(t *testing.T, name, script string) {
	t.Helper()
	file := filepath.Join(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0], name)
	if err := os.WriteFile(file, []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestLxcProvisionDoesNotTouchExistingInstance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(dir, "calls")
	t.Setenv("LXC_TEST_LOG", log)
	provisionFakeCommand(t, "lxc", `printf '%s\n' "$*" >>"$LXC_TEST_LOG"
echo 'Error: Instance already exists' >&2
exit 1`)
	service := &LxcService{cfg: &config.Config{LxcImage: "ubuntu:24.04"}}
	_, err := service.CreateContainer(models.CreateLxcRequest{Name: "occupied", Password: "another"})
	var partial *LxcProvisionError
	if err == nil || errors.As(err, &partial) || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("unexpected error: %v", err)
	}
	data, _ := os.ReadFile(log)
	if string(data) != "--force-local init ubuntu:24.04 occupied\n" {
		t.Fatalf("called commands after failed init: %s", data)
	}
}

func TestLxcProvisionReportsPartialFailureAndExecutesCDI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(dir, "calls")
	t.Setenv("LXC_TEST_LOG", log)
	provisionFakeCommand(t, "nvidia-smi", `printf '%s\n' GPU-a GPU-b`)
	provisionFakeCommand(t, "findmnt", `echo 'ext4 rw,relatime'`)
	provisionFakeCommand(t, "lxc", `[ "$1" = --force-local ] && shift
printf '%s\n' "$*" >>"$LXC_TEST_LOG"
case "$1 $2" in
  'init ubuntu:24.04') [ "$4" = '--storage=ssd' ];;
  'query /1.0/instances/target') echo '{"type":"container","status":"Stopped","expanded_devices":{"osdisk":{"type":"disk","path":"/","pool":"ssd"},"accelerators":{"type":"gpu"}}}';;
  'query /1.0/resources') echo '{"gpu":{"cards":[{"vendor_id":"10de"},{"vendor_id":"10de"}]}}';;
  'query /1.0') echo '{"api_extensions":["metadata_configuration","gpu_cdi"],"environment":{"server_version":"6.10.2"}}';;
  'query /1.0/metadata/configuration') echo '{"configs":{"instance":{"miscellaneous":{"keys":[{"user.*":{}}]}}}}';;
  'query /1.0/storage-pools/ssd') echo '{"name":"ssd","status":"Created","driver":"dir","config":{"source":"/ssd"}}';;
  'config device') [ "$3" = override ] && [ "$5" = accelerators ] && [ "$6" = 'id=nvidia.com/gpu=all' ];;
  'start target') :;;
  'exec target')
    case "$4" in
      sh) case "$6" in *cloud-init*) :;; *) echo 'SSH restart failed' >&2; exit 1;; esac;;
      chpasswd) IFS= read -r password; [ "$password" = 'root: exercise ' ];;
      nvidia-smi) printf '%s\n' GPU-a GPU-b;;
      *) exit 2;;
    esac;;
  *) exit 2;;
esac`)
	service := &LxcService{cfg: &config.Config{LxcImage: "ubuntu:24.04", LxcStoragePool: "ssd"}}
	_, err := service.CreateContainer(models.CreateLxcRequest{Name: "target", Password: " exercise "})
	var partial *LxcProvisionError
	if !errors.As(err, &partial) || partial.Stage != "配置 SSH" || !strings.Contains(err.Error(), "SSH restart failed") {
		t.Fatalf("unexpected result: %v", err)
	}
	data, _ := os.ReadFile(log)
	if strings.Contains(string(data), "nvidia.runtime=") || strings.Contains(string(data), "size=200GB") {
		t.Fatalf("configured unsupported settings: %s", data)
	}
}
