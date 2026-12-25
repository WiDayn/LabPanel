package service

import (
	"net/netip"
	"testing"
)

func TestReportingBridgeDNS(t *testing.T) {
	const proxy = "host-record=mass-traffic.lxd,10.94.154.1"
	const host = "kanban.lab-panel.lxd"
	const ip = "10.94.154.2"
	const oldRule = "interface-name=" + host + ",lxdbr0/4"
	const rule = "host-record=" + host + "," + ip
	for _, tc := range []struct {
		name, existing, previous, want string
		conflict                       bool
	}{
		{"empty", "", "", rule, false},
		{"preserve proxy", proxy, "", proxy + "\n" + rule, false},
		{"upgrade", proxy + "\n" + oldRule, "", proxy + "\n" + rule, false},
		{"restart", proxy + "\n" + rule, ip, proxy + "\n" + rule, false},
		{"unmanaged", "host-record=" + host + ",192.0.2.1", "", "", true},
		{"duplicate", oldRule + "\n" + oldRule, "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := reportingRecord(tc.existing, host, tc.previous, ip)
			if (err != nil) != tc.conflict || got != tc.want {
				t.Fatalf("got %q, err %v", got, err)
			}
		})
	}
}

func TestReportingReservation(t *testing.T) {
	prefix := netip.MustParsePrefix("10.0.0.1/24")
	used := map[string]bool{"10.0.0.2": true, "10.0.0.4": true, "10.0.0.5": true}
	for _, tc := range []struct {
		name, pool, previous, wantIP, wantPool string
	}{
		{"default", "", "", "10.0.0.3", "10.0.0.2-10.0.0.2,10.0.0.4-10.0.0.254"},
		{"restart", "10.0.0.4-10.0.0.254", "10.0.0.3", "10.0.0.3", "10.0.0.4-10.0.0.254"},
		{"multiple pools", "10.0.0.4-10.0.0.5,10.0.0.11-10.0.0.18", "", "10.0.0.11", "10.0.0.4-10.0.0.5,10.0.0.12-10.0.0.18"},
		{"exhausted", "10.0.0.4-10.0.0.5", "", "", ""},
		{"last DHCP address", "10.0.0.3-10.0.0.3", "", "", ""},
		{"gateway", "", "10.0.0.1", "", ""},
		{"occupied", "", "10.0.0.2", "", ""},
		{"different subnet", "", "10.1.0.2", "", ""},
		{"bad range", "10.0.0.254-10.0.0.255", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ip, pool, err := reserveIP(prefix, tc.pool, used, tc.previous)
			if (err != nil) != (tc.wantIP == "") || ip != tc.wantIP || pool != tc.wantPool {
				t.Fatalf("ip %q, pool %q, err %v", ip, pool, err)
			}
		})
	}
}
