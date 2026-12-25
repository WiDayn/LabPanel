package service

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const ReportingBridge = "lxdbr0"

type reportingPeer struct {
	Reporter
	initPID      int
	initIdentity string
}

type ReporterLookup struct {
	mu        sync.Mutex
	refreshed time.Time
	peers     map[string]reportingPeer
}

// Resolve only LXD NICs on the managed bridge. The trusted instance UUID
// survives IP changes, while a recreated container gets a different UUID.
func discoverPeers(ctx context.Context) (map[string]reportingPeer, error) {
	var instances []struct {
		Name    string
		Config  map[string]string
		Devices map[string]map[string]string `json:"expanded_devices"`
		State   struct {
			PID     int
			Network map[string]struct{ Addresses []struct{ Address string } }
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "lxc", "list", "--format=json").Output()
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &instances); err != nil {
		return nil, err
	}
	peers := make(map[string]reportingPeer)
	for _, instance := range instances {
		uuid := instance.Config["volatile.uuid"]
		pid := instance.State.PID
		if uuid == "" || pid <= 0 {
			continue
		}
		identity := processIdentity(pid)
		if identity == "" {
			continue
		}
		for device, nic := range instance.Devices {
			if nic["type"] != "nic" || nic["network"] != ReportingBridge {
				continue
			}
			name := nic["name"]
			if name == "" {
				name = device
			}
			for _, a := range instance.State.Network[name].Addresses {
				ip := net.ParseIP(a.Address)
				if ip.To4() == nil || !ip.IsGlobalUnicast() {
					continue
				}
				if static := nic["ipv4.address"]; static != "" && static != ip.String() {
					continue
				}
				if _, duplicate := peers[ip.String()]; duplicate {
					peers[ip.String()] = reportingPeer{}
					continue
				}
				peers[ip.String()] = reportingPeer{Reporter{instance.Name, uuid, ip.String()}, pid, identity}
			}
		}
	}
	return peers, nil
}

// Verify the reverse end of this exact TCP connection in the container's
// network namespace. Ignore forwarded headers and client-supplied names.
func (l *ReporterLookup) Resolve(ctx context.Context, remote string, local *net.TCPAddr) (Reporter, error) {
	client, err := net.ResolveTCPAddr("tcp4", remote)
	if err != nil || client.IP.To4() == nil || local == nil || local.IP.To4() == nil {
		return Reporter{}, Denied
	}
	l.mu.Lock()
	if time.Since(l.refreshed) > 5*time.Second {
		l.peers, err = discoverPeers(ctx)
		l.refreshed = time.Now()
	}
	peer := l.peers[client.IP.String()]
	l.mu.Unlock()
	if err != nil {
		return Reporter{}, err
	}
	if peer.initPID <= 0 || processIdentity(peer.initPID) != peer.initIdentity {
		return Reporter{}, Denied
	}
	_, owner := processOwner(peer.initPID)
	if owner != peer.Container {
		return Reporter{}, Denied
	}
	for _, table := range []string{"tcp", "tcp6"} {
		path := fmt.Sprintf("/proc/%d/net/%s", peer.initPID, table)
		if hasClientSocket(path, procEndpoint(client, table), procEndpoint(local, table)) && processIdentity(peer.initPID) == peer.initIdentity {
			return peer.Reporter, nil
		}
	}
	return Reporter{}, Denied
}

func procEndpoint(addr *net.TCPAddr, table string) string {
	ip := addr.IP.To4()
	if table == "tcp6" {
		ip = ip.To16()
	}
	var b strings.Builder
	for len(ip) > 0 {
		fmt.Fprintf(&b, "%08X", binary.NativeEndian.Uint32(ip))
		ip = ip[4:]
	}
	return fmt.Sprintf("%s:%04X", b.String(), addr.Port)
}

func hasClientSocket(path, client, server string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) > 3 && fields[1] == client && fields[2] == server && fields[3] == "01" {
			return true
		}
	}
	return false
}
