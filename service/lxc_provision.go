package service

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultRootQuota = "200GB"
const nvidiaAllCDI = "nvidia.com/gpu=all"

func lxcHostCommand(timeout time.Duration, stdin io.Reader, command string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stdin = stdin
	cmd.WaitDelay = 2 * time.Second
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s 执行超时: %w", command, ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", command, err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

// LxcProvisionError is returned only after this request successfully created or imported the instance.
type LxcProvisionError struct {
	Name  string
	Stage string
	Cause error
}

func (e *LxcProvisionError) Error() string {
	return fmt.Sprintf("容器 %s 已创建，但%s失败: %v。请检查列表中的该容器，不要重复创建同名容器", e.Name, e.Stage, e.Cause)
}

func (e *LxcProvisionError) Unwrap() error { return e.Cause }

type lxcGPUCapabilities struct {
	legacy bool
	cdi    bool
}

func lxcGPUFeatures() (lxcGPUCapabilities, error) {
	var server struct {
		APIExtensions []string `json:"api_extensions"`
		Environment   struct {
			ServerVersion string `json:"server_version"`
		} `json:"environment"`
	}
	if err := readStorageJSON(&server, "query", "/1.0"); err != nil {
		return lxcGPUCapabilities{}, err
	}
	var caps lxcGPUCapabilities
	var metadataAvailable bool
	for _, extension := range server.APIExtensions {
		caps.cdi = caps.cdi || extension == "gpu_cdi"
		metadataAvailable = metadataAvailable || extension == "metadata_configuration"
	}
	if metadataAvailable {
		var metadata struct {
			Configs map[string]map[string]struct {
				Keys []map[string]any `json:"keys"`
			} `json:"configs"`
		}
		if err := readStorageJSON(&metadata, "query", "/1.0/metadata/configuration"); err != nil {
			return caps, err
		}
		if len(metadata.Configs["instance"]) == 0 {
			return caps, fmt.Errorf("LXD 未返回实例配置选项")
		}
		for _, section := range metadata.Configs["instance"] {
			for _, key := range section.Keys {
				_, found := key["nvidia.runtime"]
				caps.legacy = caps.legacy || found
			}
		}
	} else if major, _, _ := strings.Cut(server.Environment.ServerVersion, "."); major == "5" {
		caps.legacy = true
	}
	return caps, nil
}

type lxcGPUPlan struct {
	device   string
	action   string
	settings []string
}

// Match the expanded profile devices first so creation does not attach a second copy.
func planLxcGPU(capabilities lxcGPUCapabilities, instance storageInstance, nvidia bool, otherVendors []string) ([]lxcGPUPlan, bool, error) {
	var plans []lxcGPUPlan
	deviceNames := make([]string, 0, len(instance.ExpandedDevices))
	for name := range instance.ExpandedDevices {
		deviceNames = append(deviceNames, name)
	}
	sort.Strings(deviceNames)
	var generic, cdiAll string
	for _, name := range deviceNames {
		device := instance.ExpandedDevices[name]
		if device["type"] != "gpu" || (device["gputype"] != "" && device["gputype"] != "physical") {
			continue
		}
		if device["id"] == nvidiaAllCDI {
			cdiAll = name
		} else if device["id"] == "" && device["pci"] == "" && device["productid"] == "" && device["vendorid"] == "" {
			generic = name
		}
	}
	used := make(map[string]bool)
	for _, name := range deviceNames {
		used[name] = true
	}
	add := func(base string, settings ...string) {
		name := base
		for i := 2; used[name]; i++ {
			name = base + strconv.Itoa(i)
		}
		used[name] = true
		plans = append(plans, lxcGPUPlan{name, "add", append([]string{"gpu", "gputype=physical"}, settings...)})
	}
	if !nvidia {
		if generic == "" && len(otherVendors) > 0 {
			add("labpanel-gpu")
		}
		return plans, false, nil
	}
	if capabilities.cdi && (cdiAll != "" || !capabilities.legacy) {
		if generic != "" {
			if cdiAll != "" {
				return nil, false, fmt.Errorf("同时继承了通用 GPU 和 NVIDIA 全卡 CDI；请在 profile 中保留一种 NVIDIA 分配方式")
			}
			action := "override"
			if _, local := instance.Devices[generic]; local {
				action = "set"
			}
			plans = append(plans, lxcGPUPlan{generic, action, []string{"id=" + nvidiaAllCDI}})
		} else if cdiAll == "" {
			add("labpanel-nvidia", "id="+nvidiaAllCDI)
		}
		for _, vendor := range otherVendors {
			covered := false
			for _, dev := range instance.ExpandedDevices {
				covered = covered || (dev["type"] == "gpu" && (dev["gputype"] == "" || dev["gputype"] == "physical") &&
					strings.EqualFold(dev["vendorid"], vendor) && dev["id"] == "" && dev["pci"] == "" && dev["productid"] == "")
			}
			if !covered {
				add("labpanel-gpu-"+vendor, "vendorid="+vendor)
			}
		}
		return plans, false, nil
	}
	if !capabilities.legacy {
		return nil, false, fmt.Errorf("此 LXD 不支持 NVIDIA CDI 或 nvidia.runtime")
	}
	if generic == "" {
		add("labpanel-gpu")
	}
	return plans, true, nil
}

func configureProvisionGPU(name string, instance storageInstance) ([]string, error) {
	var resources struct {
		GPU struct {
			Cards []struct {
				VendorID string `json:"vendor_id"`
			} `json:"cards"`
		} `json:"gpu"`
	}
	if err := readStorageJSON(&resources, "query", "/1.0/resources"); err != nil {
		return nil, err
	}
	vendors := map[string]bool{}
	for _, card := range resources.GPU.Cards {
		if id := strings.ToLower(card.VendorID); len(id) == 4 {
			if _, err := strconv.ParseUint(id, 16, 16); err == nil {
				vendors[id] = true
			}
		}
	}
	nvidia := vendors["10de"]
	delete(vendors, "10de")
	others := make([]string, 0, len(vendors))
	for id := range vendors {
		others = append(others, id)
	}
	sort.Strings(others)
	var features lxcGPUCapabilities
	var expected []string
	if nvidia {
		var err error
		features, err = lxcGPUFeatures()
		if err != nil {
			return nil, err
		}
		expected, err = readNvidiaUUIDs("")
		if err != nil {
			return nil, err
		}
	}
	plans, legacy, err := planLxcGPU(features, instance, nvidia, others)
	if err != nil {
		return nil, err
	}
	if nvidia && features.legacy {
		if _, err := lxcStorageCommand(20*time.Second, "config", "set", name, "nvidia.runtime="+strconv.FormatBool(legacy)); err != nil {
			return nil, err
		}
	}
	for _, plan := range plans {
		args := append([]string{"config", "device", plan.action, name, plan.device}, plan.settings...)
		if _, err := lxcStorageCommand(20*time.Second, args...); err != nil {
			return nil, fmt.Errorf("设备 %s (%s): %w", plan.device, plan.action, err)
		}
	}
	return expected, nil
}

func readNvidiaUUIDs(name string) ([]string, error) {
	args := []string{"nvidia-smi", "--query-gpu=uuid", "--format=csv,noheader"}
	var output []byte
	var err error
	if name == "" {
		output, err = lxcHostCommand(15*time.Second, nil, args[0], args[1:]...)
	} else {
		output, err = lxcStorageCommand(20*time.Second, append([]string{"exec", name, "--"}, args...)...)
	}
	if err != nil {
		return nil, fmt.Errorf("读取 NVIDIA GPU UUID 失败: %w", err)
	}
	var uuids []string
	for _, line := range strings.Split(string(output), "\n") {
		if id := strings.TrimSpace(line); strings.HasPrefix(id, "GPU-") {
			uuids = append(uuids, id)
		}
	}
	if len(uuids) == 0 {
		return nil, fmt.Errorf("nvidia-smi 未返回可用 GPU")
	}
	sort.Strings(uuids)
	return uuids, nil
}

func provisionRootDevice(instance storageInstance) (string, map[string]string, error) {
	for name, device := range instance.ExpandedDevices {
		if device["type"] == "disk" && device["path"] == "/" && device["pool"] != "" {
			return name, device, nil
		}
	}
	return "", nil, fmt.Errorf("找不到有效的根磁盘或存储池")
}

func supportsDirQuota(mount string) bool {
	fields := strings.Fields(mount)
	if len(fields) != 2 || (fields[0] != "ext4" && fields[0] != "xfs") {
		return false
	}
	for _, option := range strings.Split(fields[1], ",") {
		if option == "prjquota" || option == "pquota" {
			return true
		}
	}
	return false
}

func configureProvisionQuota(name string, instance storageInstance, expectedPool string) (bool, string, error) {
	key, device, err := provisionRootDevice(instance)
	if err != nil {
		return false, "", err
	}
	pool := device["pool"]
	if expectedPool != "" && pool != expectedPool {
		return false, "", fmt.Errorf("要求使用存储池 %s，实际为 %s", expectedPool, pool)
	}
	// Respect an existing explicit root-device size on the profile or backup.
	if device["size"] != "" {
		return false, "", nil
	}
	var info storagePoolInfoJSON
	if err := readStorageJSON(&info, "query", "/1.0/storage-pools/"+url.PathEscape(pool)); err != nil {
		return false, "", err
	}
	switch info.Driver {
	case "dir":
		output, err := lxcHostCommand(5*time.Second, nil, "findmnt", "-n", "-o", "FSTYPE,OPTIONS", "--target", info.Config["source"])
		if err != nil || !supportsDirQuota(string(output)) {
			return false, fmt.Sprintf("存储池 %s 未检测到启用的 ext4/XFS 项目配额，未应用默认 200 GB 限额", pool), nil
		}
	case "btrfs", "zfs", "lvm", "ceph":
	default:
		return false, fmt.Sprintf("未确认存储池 %s（%s）可实施容器配额，未应用默认 200 GB 限额", pool, info.Driver), nil
	}
	action := "override"
	if _, local := instance.Devices[key]; local {
		action = "set"
	}
	if _, err := lxcStorageCommand(30*time.Second, "config", "device", action, name, key, "size="+defaultRootQuota); err != nil {
		return false, "", err
	}
	var configured storageInstance
	if err := readStorageJSON(&configured, "query", "/1.0/instances/"+url.PathEscape(name)); err != nil {
		return false, "", err
	}
	if configured.ExpandedDevices[key]["size"] != defaultRootQuota {
		return false, "", fmt.Errorf("LXD 未保留根磁盘的 %s 配额设置", defaultRootQuota)
	}
	return info.Driver == "dir", "", nil
}

func verifyDirQuota(name string) error {
	output, err := lxcStorageCommand(15*time.Second, "exec", name, "--", "df", "-P", "-B1", "/")
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) > 1 {
		fields := strings.Fields(lines[len(lines)-1])
		if len(fields) >= 6 {
			total, err := strconv.ParseInt(fields[len(fields)-5], 10, 64)
			if err == nil && total >= 180_000_000_000 && total <= 200_000_001_024 {
				return nil
			}
		}
	}
	return fmt.Errorf("容器内未报告约 200 GB 的根文件系统，无法确认项目配额生效: %s", strings.TrimSpace(string(output)))
}

func (s *LxcService) finishProvision(name, password, pool string, restored bool) ([]string, error) {
	fail := func(stage string, err error) ([]string, error) {
		return nil, &LxcProvisionError{Name: name, Stage: stage, Cause: err}
	}
	var instance storageInstance
	if err := readStorageJSON(&instance, "query", "/1.0/instances/"+url.PathEscape(name)); err != nil {
		return fail("读取实例配置", err)
	}
	if instance.Type != "container" || instance.Status != "Stopped" {
		return fail("检查实例状态", fmt.Errorf("预期为已停止的容器，实际为 %s / %s", instance.Type, instance.Status))
	}
	expected, err := configureProvisionGPU(name, instance)
	if err != nil {
		return fail("配置 GPU", err)
	}
	verifyQuota, warning, err := configureProvisionQuota(name, instance, pool)
	if err != nil {
		return fail("配置根磁盘", err)
	}
	if _, err := lxcStorageCommand(60*time.Second, "start", name); err != nil {
		return fail("启动容器", err)
	}
	if err := waitProvisionCloudInit(name); err != nil {
		return fail("等待 cloud-init", err)
	}
	if restored {
		if err := s.configureHostname(name); err != nil {
			return fail("配置 hostname", err)
		}
	}
	if verifyQuota {
		if err := verifyDirQuota(name); err != nil {
			return fail("验证根磁盘配额", err)
		}
	}
	if len(expected) != 0 {
		actual, err := readNvidiaUUIDs(name)
		if err != nil {
			return fail("验证 GPU", err)
		}
		if !slices.Equal(expected, actual) {
			return fail("验证 GPU", fmt.Errorf("宿主机和容器可见的 NVIDIA GPU UUID 不一致：宿主机 %v，容器 %v", expected, actual))
		}
	}
	if err := s.configureSSH(name, password); err != nil {
		return fail("配置 SSH", err)
	}
	if warning != "" {
		return []string{warning}, nil
	}
	return nil, nil
}
