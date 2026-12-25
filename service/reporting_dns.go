package service

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"strings"
	"time"
)

const (
	reportingNetwork = "/1.0/networks/" + ReportingBridge
	addressKey       = "user.labpanel.kanban"
	addressLabel     = ReportingBridge + ":kanban"
)

type reportingNetworkInfo struct {
	Type    string
	Managed bool
	Config  map[string]string
}

func broadcast(prefix netip.Prefix) netip.Addr {
	ip := prefix.Addr().As4()
	binary.BigEndian.PutUint32(ip[:], binary.BigEndian.Uint32(ip[:])|(^uint32(0)>>prefix.Bits()))
	return netip.AddrFrom4(ip)
}

// Limit reservations to the configured dynamic pool. LXD's default range
// starts at network+2 and ends one address before the broadcast address.
func reserveIP(prefix netip.Prefix, ranges string, used map[string]bool, previous string) (string, string, error) {
	network := prefix.Masked().Addr()
	end := broadcast(prefix)
	gateway := prefix.Addr()
	selected, err := netip.ParseAddr(previous)
	if previous != "" && (err != nil || !prefix.Contains(selected) || selected == network || selected == end || selected == gateway || used[previous]) {
		return "", "", fmt.Errorf("上报预留地址 %s 不可用，请检查网桥配置", previous)
	}
	if ranges == "" {
		ranges = network.Next().Next().String() + "-" + end.Prev().String()
	}
	var remaining []string
	for _, part := range strings.Split(ranges, ",") {
		start, stop, _ := strings.Cut(strings.TrimSpace(part), "-")
		first, _ := netip.ParseAddr(start)
		last, _ := netip.ParseAddr(stop)
		if !prefix.Contains(first) || !prefix.Contains(last) || last.Less(first) || first == network || last == end {
			return "", "", fmt.Errorf("无效的 DHCP 地址范围 %q", part)
		}
		if !selected.IsValid() {
			for ip := first; !last.Less(ip); ip = ip.Next() {
				if ip != gateway && !used[ip.String()] {
					selected = ip
					break
				}
			}
		}
		if !selected.IsValid() || selected.Less(first) || last.Less(selected) {
			remaining = append(remaining, strings.TrimSpace(part))
			continue
		}
		if first.Less(selected) {
			remaining = append(remaining, first.String()+"-"+selected.Prev().String())
		}
		if selected.Less(last) {
			remaining = append(remaining, selected.Next().String()+"-"+last.String())
		}
	}
	if !selected.IsValid() || len(remaining) == 0 {
		return "", "", errors.New("网桥缺少可预留的空闲 IPv4 地址")
	}
	return selected.String(), strings.Join(remaining, ","), nil
}

func reportingRecord(raw, host, previous, ip string) (string, error) {
	rule := "host-record=" + host + "," + ip
	legacy := "interface-name=" + host + "," + ReportingBridge + "/4"
	lines := strings.Split(raw, "\n")
	replaced := false
	for i, line := range lines {
		value := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if !strings.Contains(strings.ToLower(value), host) {
			continue
		}
		if replaced || (value != legacy && !(previous != "" && value == "host-record="+host+","+previous)) {
			return "", fmt.Errorf("网桥已有 %s 相关规则，请检查 raw.dnsmasq", host)
		}
		lines[i] = strings.Replace(line, value, rule, 1)
		replaced = true
	}
	if replaced {
		return strings.Join(lines, "\n"), nil
	}
	if raw != "" && !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	return raw + rule, nil
}

func networkUsage(ctx context.Context, client *http.Client, previous string) (map[string]bool, bool, error) {
	used := map[string]bool{}
	var leases []struct{ Address string }
	var instances []storageInstance
	var forwards []struct {
		Address string `json:"listen_address"`
	}
	for path, dst := range map[string]any{
		reportingNetwork + "/leases":                   &leases,
		reportingNetwork + "/forwards?recursion=1":     &forwards,
		"/1.0/instances?recursion=1&all-projects=true": &instances,
	} {
		result, _, err := requestMountLxd(ctx, client, http.MethodGet, path, "", nil)
		if err != nil {
			return nil, false, err
		}
		if err = json.Unmarshal(result.Metadata, dst); err != nil {
			return nil, false, err
		}
	}
	for _, l := range leases {
		used[l.Address] = true
	}
	for _, f := range forwards {
		used[f.Address] = true
	}
	for _, inst := range instances {
		for _, dev := range inst.ExpandedDevices {
			if dev["network"] == ReportingBridge || dev["parent"] == ReportingBridge {
				used[dev["ipv4.address"]] = true
			}
		}
	}
	// Include local addresses and static neighbours outside LXD's lease list.
	data, err := exec.CommandContext(ctx, "ip", "-j", "-4", "addr", "show").Output()
	if err != nil {
		return nil, false, err
	}
	var interfaces []struct {
		Ifname string
		Info   []struct {
			Local, Label string
			Prefixlen    int
		} `json:"addr_info"`
	}
	if err = json.Unmarshal(data, &interfaces); err != nil {
		return nil, false, err
	}
	attached := false
	for _, iface := range interfaces {
		for _, addr := range iface.Info {
			if iface.Ifname == ReportingBridge && addr.Label == addressLabel && addr.Prefixlen == 32 && addr.Local == previous {
				attached = true
			} else {
				used[addr.Local] = true
			}
		}
	}
	data, err = exec.CommandContext(ctx, "ip", "-4", "neigh", "show", "dev", ReportingBridge).Output()
	if err != nil {
		return nil, false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && strings.Contains(line, "lladdr") {
			used[fields[0]] = true
		}
	}
	return used, attached, nil
}

func configureReporting(ctx context.Context, client *http.Client, host string) (net.Listener, string, error) {
	result, etag, err := requestMountLxd(ctx, client, http.MethodGet, reportingNetwork, "", nil)
	if err != nil {
		return nil, "", err
	}
	var network reportingNetworkInfo
	if err = json.Unmarshal(result.Metadata, &network); err != nil {
		return nil, "", err
	}
	cfg := network.Config
	prefix, err := netip.ParsePrefix(cfg["ipv4.address"])
	if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() > 29 || !network.Managed || network.Type != "bridge" || etag == "" {
		return nil, "", errors.New("需要带有可分配私有 IPv4 地址的 LXD 托管网桥 lxdbr0")
	}
	if cfg["ipv4.dhcp"] == "false" || cfg["ipv4.ovn.ranges"] != "" || strings.Contains(cfg["raw.dnsmasq"], "dhcp-range=") {
		return nil, "", errors.New("网桥使用自定义地址管理，无法自动预留上报地址")
	}
	previous := cfg[addressKey]
	used, attached, err := networkUsage(ctx, client, previous)
	if err != nil {
		return nil, "", err
	}
	for _, field := range strings.FieldsFunc(cfg["raw.dnsmasq"], func(r rune) bool { return strings.ContainsRune(",= \n\t", r) }) {
		if ip, err := netip.ParseAddr(field); err == nil && field != previous {
			used[ip.String()] = true
		}
	}
	ip, ranges, err := reserveIP(prefix, cfg["ipv4.dhcp.ranges"], used, previous)
	if err != nil {
		return nil, "", err
	}
	raw, err := reportingRecord(cfg["raw.dnsmasq"], host, previous, ip)
	if err != nil {
		return nil, "", err
	}
	// Bind before changing DNS. Remove only an alias created by this attempt
	// if the port is busy or the conditional LXD update is rejected.
	if !attached {
		if err = addReportingAddress(ctx, ip); err != nil {
			return nil, "", err
		}
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip, "80"))
	if err == nil && (ip != previous || raw != cfg["raw.dnsmasq"] || ranges != cfg["ipv4.dhcp.ranges"]) {
		payload, _ := json.Marshal(map[string]any{"config": map[string]string{
			addressKey: ip, "ipv4.dhcp.ranges": ranges, "raw.dnsmasq": raw,
		}})
		_, _, err = requestMountLxd(ctx, client, http.MethodPatch, reportingNetwork, etag, payload)
	}
	if err != nil {
		if listener != nil {
			listener.Close()
		}
		if !attached {
			cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			exec.CommandContext(cleanup, "ip", "-4", "addr", "del", ip+"/32", "dev", ReportingBridge, "label", addressLabel).Run()
		}
		return nil, "", err
	}
	// LXD can recreate the bridge's addresses when applying the patch.
	if !ReportingAddressPresent(ip) {
		if err = addReportingAddress(ctx, ip); err != nil {
			listener.Close()
			return nil, "", err
		}
	}
	return listener, prefix.Addr().String(), nil
}

func addReportingAddress(ctx context.Context, ip string) error {
	out, err := exec.CommandContext(ctx, "ip", "-4", "addr", "add", ip+"/32", "dev", ReportingBridge, "label", addressLabel).CombinedOutput()
	if err != nil {
		return fmt.Errorf("添加上报 IP %s 失败: %w %s", ip, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ReportingAddressPresent(ip string) bool {
	iface, err := net.InterfaceByName(ReportingBridge)
	if err != nil {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if a.String() == ip+"/32" {
			return true
		}
	}
	return false
}

func ListenReporting(host string) (net.Listener, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", localLxdSocket())
	}}
	defer transport.CloseIdleConnections()
	return configureReporting(ctx, &http.Client{Transport: transport}, host)
}
