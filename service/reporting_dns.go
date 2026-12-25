package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// Preserve all other dnsmasq directives, including local download proxies.
func ensureNetworkRecord(ctx context.Context, client *http.Client, host string) error {
	const path = "/1.0/networks/" + ReportingBridge
	result, etag, err := requestMountLxd(ctx, client, http.MethodGet, path, "", nil)
	if err != nil {
		return err
	}
	var network struct {
		Type    string
		Managed bool
		Config  map[string]string
	}
	if err := json.Unmarshal(result.Metadata, &network); err != nil {
		return err
	}
	if !network.Managed || network.Type != "bridge" || network.Config == nil {
		return errors.New("需要由 LXD 管理的 lxdbr0 网桥")
	}
	raw := network.Config["raw.dnsmasq"]
	rule := "interface-name=" + host + "," + ReportingBridge + "/4"
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == rule {
			return nil
		}
		if strings.Contains(strings.ToLower(line), host) {
			return fmt.Errorf("网桥已有 %s 相关规则，请检查 raw.dnsmasq", host)
		}
	}
	if etag == "" {
		return errors.New("LXD 未提供网桥配置版本，未写入 DNS")
	}
	if raw != "" && !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	payload, err := json.Marshal(map[string]any{"config": map[string]string{"raw.dnsmasq": raw + rule}})
	if err != nil {
		return err
	}
	_, _, err = requestMountLxd(ctx, client, http.MethodPatch, path, etag, payload)
	return err
}

func EnsureBridgeRecord(host string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", localLxdSocket())
	}}
	defer transport.CloseIdleConnections()
	if err := ensureNetworkRecord(ctx, &http.Client{Transport: transport}, host); err != nil {
		return fmt.Errorf("配置上报网桥 DNS 失败: %w", err)
	}
	return nil
}
