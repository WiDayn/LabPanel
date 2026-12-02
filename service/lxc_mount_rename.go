package service

import (
	"LabPanel/models"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func localLxdSocket() string {
	if path := os.Getenv("LXD_SOCKET"); path != "" {
		return path
	}
	if dir := os.Getenv("LXD_DIR"); dir != "" {
		return filepath.Join(dir, "unix.socket")
	}
	const snapSocket = "/var/snap/lxd/common/lxd/unix.socket"
	if info, err := os.Stat(snapSocket); err == nil && info.Mode()&os.ModeSocket != 0 {
		return snapSocket
	}
	return "/var/lib/lxd/unix.socket"
}

type mountLxdResponse struct {
	Operation string          `json:"operation"`
	Metadata  json.RawMessage `json:"metadata"`
	Error     string          `json:"error"`
}

func requestMountLxd(ctx context.Context, client *http.Client, method, path, etag string, payload []byte) (mountLxdResponse, string, error) {
	var result mountLxdResponse
	req, err := http.NewRequestWithContext(ctx, method, "http://unix.socket"+path, bytes.NewReader(payload))
	if err != nil {
		return result, "", err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return result, "", fmt.Errorf("连接 LXD 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return result, "", fmt.Errorf("容器配置已变更，请刷新后重试")
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return result, "", fmt.Errorf("读取 LXD 响应失败 (%s): %w", resp.Status, err)
	}
	if resp.StatusCode >= 300 || result.Error != "" {
		return result, "", fmt.Errorf("LXD 更新请求失败 (%s): %s", resp.Status, result.Error)
	}
	return result, resp.Header.Get("ETag"), nil
}

func renameLxcMount(instanceName, oldName string, mount models.LxcStorageMount) error {
	socket := localLxdSocket()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	return updateLxcMountName(ctx, client, instanceName, oldName, mount, validateDirectoryMount)
}

func updateLxcMountName(ctx context.Context, client *http.Client, instanceName, oldName string, mount models.LxcStorageMount, validate func(storageInstance, string, models.LxcStorageMount) error) error {
	path := "/1.0/instances/" + url.PathEscape(instanceName)
	result, etag, err := requestMountLxd(ctx, client, http.MethodGet, path, "", nil)
	if err != nil {
		return err
	}
	if etag == "" {
		return fmt.Errorf("LXD 未返回配置版本，未修改挂载")
	}
	var instance storageInstance
	if err := json.Unmarshal(result.Metadata, &instance); err != nil {
		return err
	}
	if instance.Type != "container" || !editableDirectoryMount(instance.Devices[oldName]) || !editableDirectoryMount(instance.ExpandedDevices[oldName]) {
		return fmt.Errorf("只能重命名容器自有的宿主机目录挂载")
	}
	if hasLxcDevice(instance, mount.Name) {
		return fmt.Errorf("设备 %s 已存在", mount.Name)
	}
	if err := checkLxcMountRemoval(instance, oldName); err != nil {
		return err
	}
	if err := validate(instance, oldName, mount); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result.Metadata, &fields); err != nil {
		return err
	}
	// Send the complete writable configuration; using the GET's ETag prevents lost updates.
	payload := make(map[string]json.RawMessage)
	for _, key := range []string{"architecture", "config", "description", "ephemeral", "profiles", "stateful"} {
		if value, exists := fields[key]; exists {
			payload[key] = value
		}
	}
	device := instance.Devices[oldName]
	device["source"], device["path"], device["readonly"] = mount.Source, mount.Path, strconv.FormatBool(mount.Readonly)
	delete(instance.Devices, oldName)
	instance.Devices[mount.Name] = device
	if payload["devices"], err = json.Marshal(instance.Devices); err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	result, _, err = requestMountLxd(ctx, client, http.MethodPut, path, etag, body)
	if err != nil || result.Operation == "" {
		return err
	}
	opURL, err := url.ParseRequestURI(result.Operation)
	if err != nil || opURL.Host != "" || !strings.HasPrefix(opURL.Path, "/1.0/operations/") {
		return fmt.Errorf("LXD 返回了无效的更新任务地址，请刷新后核对")
	}
	opURL.Path += "/wait"
	result, _, err = requestMountLxd(ctx, client, http.MethodGet, opURL.RequestURI(), "", nil)
	if err != nil {
		return fmt.Errorf("无法确认挂载重命名结果，请刷新后核对: %w", err)
	}
	var op struct {
		StatusCode int    `json:"status_code"`
		Error      string `json:"err"`
	}
	if err := json.Unmarshal(result.Metadata, &op); err != nil {
		return err
	}
	if op.Error != "" || op.StatusCode != 200 {
		return fmt.Errorf("LXD 未完成挂载重命名 (%d): %s", op.StatusCode, op.Error)
	}
	return nil
}
