package service

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Experiment struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Container string   `json:"container"`
	PID       int      `json:"pid"`
	LocalPID  int      `json:"localPid"`
	Command   string   `json:"command"`
	Cwd       string   `json:"cwd"`
	Output    string   `json:"output"`
	Log       string   `json:"log"`
	Note      string   `json:"note"`
	Source    string   `json:"source"`
	Stages    []string `json:"stages"`
	Started   int64    `json:"started"`
	Updated   int64    `json:"updated"`
	GPU       string   `json:"gpu"`
	Memory    string   `json:"memory"`
	Progress
}
type Progress struct {
	Seq   int64  `json:"seq"`
	Step  int    `json:"step"`
	Value int64  `json:"value"`
	Total int64  `json:"total"`
	Unit  string `json:"unit"`
	State string `json:"state"`
}
type Target struct {
	Container string `json:"container"`
	Endpoint  string `json:"endpoint"`
	ip        string
}

const RegistrationTTL = 15 * time.Minute

var runMu sync.Mutex
var jobName = regexp.MustCompile("^[a-z0-9]+-[a-z0-9]+-[a-z0-9]+$")
var bootID, _ = os.ReadFile("/proc/sys/kernel/random/boot_id")
var Denied = errors.New("来源地址未匹配，请从实验所在容器直连网桥并关闭代理")
var UnknownTicket = errors.New("凭据不存在，请重新复制完整指令")
var ExpiredTicket = errors.New("注册凭据已过期，请重新复制指令")
var Invalid = errors.New("请核对名称、绝对路径、阶段、进度及容器内 PID")
var Conflict = errors.New("进程已绑定、已退出或更新顺序错误")

func InitExperiments() error {
	_, err := GetMetricsStore().db.Exec(`CREATE TABLE IF NOT EXISTS experiments (
 id INTEGER PRIMARY KEY, credential TEXT UNIQUE NOT NULL, ip TEXT NOT NULL,
 identity TEXT NOT NULL, live INTEGER NOT NULL, payload BLOB NOT NULL);
 CREATE INDEX IF NOT EXISTS experiment_live ON experiments(live);
 CREATE TABLE IF NOT EXISTS experiment_tickets (
 credential TEXT PRIMARY KEY, expires INTEGER NOT NULL, containers BLOB NOT NULL);`)
	return err
}

// Match the container's own network to a local interface and the bound listener.
func Targets(listener net.Addr) ([]Target, error) {
	items, err := NewLxcService().ListContainers()
	if err != nil {
		return nil, err
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	tcp := listener.(*net.TCPAddr)
	out := []Target{}
	for _, item := range items {
		for _, address := range item.IPv4Addresses {
			ip := net.ParseIP(address)
			if ip.To4() == nil || ip.IsLoopback() {
				continue
			}
			for _, addr := range addrs {
				network, ok := addr.(*net.IPNet)
				if !ok || !network.Contains(ip) || network.IP.Equal(ip) {
					continue
				}
				if !tcp.IP.IsUnspecified() && !tcp.IP.Equal(network.IP) {
					continue
				}
				out = append(out, Target{Container: item.Name, ip: address, Endpoint: "http://" + net.JoinHostPort(network.IP.String(), strconv.Itoa(tcp.Port)) + "/api/experiments/report"})
				break
			}
		}
	}
	return out, nil
}
func credentialKey(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

func Issue(targets []Target) (string, int64, error) {
	containers := make(map[string]string)
	for _, target := range targets {
		if name, used := containers[target.ip]; used && name != target.Container {
			return "", 0, Invalid
		}
		containers[target.ip] = target.Container
	}
	var secret [16]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", 0, err
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	db := GetMetricsStore().db
	now := time.Now()
	expires := now.Add(RegistrationTTL).Unix()
	data, err := json.Marshal(containers)
	if err != nil {
		return "", 0, err
	}
	// Keep recently expired tickets for actionable diagnostics.
	if _, err = db.Exec("DELETE FROM experiment_tickets WHERE expires<?", now.Add(-24*time.Hour).Unix()); err != nil {
		return "", 0, err
	}
	_, err = db.Exec("INSERT INTO experiment_tickets(credential,expires,containers) VALUES(?,?,?)", credentialKey(token), expires, data)
	return token, expires, err
}

func ticketContainer(db *sql.DB, key, ip string, now int64) (string, error) {
	var expires int64
	var data []byte
	err := db.QueryRow("SELECT expires,containers FROM experiment_tickets WHERE credential=?", key).Scan(&expires, &data)
	if err == sql.ErrNoRows {
		return "", UnknownTicket
	}
	if err != nil {
		return "", err
	}
	if now >= expires {
		return "", ExpiredTicket
	}
	var containers map[string]string
	if err = json.Unmarshal(data, &containers); err != nil {
		return "", err
	}
	if containers[ip] == "" {
		return "", Denied
	}
	return containers[ip], nil
}

func processIdentity(pid int) string {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil || len(bootID) == 0 {
		return ""
	}
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" {
		return ""
	}
	return fmt.Sprintf("%s:%d:%s", strings.TrimSpace(string(bootID)), pid, fields[19])
}
func resolveExperiment(r *Experiment) string {
	entries, _ := os.ReadDir("/proc")
	identity := ""
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		_, owner := processOwner(pid)
		if owner != r.Container {
			continue
		}
		base := "/proc/" + e.Name()
		before := processIdentity(pid)
		status, _ := os.ReadFile(base + "/status")
		for _, line := range strings.Split(string(status), "\n") {
			if !strings.HasPrefix(line, "NSpid:") {
				continue
			}
			ids := strings.Fields(line)
			if len(ids) != 3 || ids[2] != strconv.Itoa(r.LocalPID) {
				continue
			}
			if identity != "" || before == "" || before != processIdentity(pid) {
				return ""
			}
			cmd, _ := os.ReadFile(base + "/comm")
			r.Command = strings.TrimSpace(string(cmd))
			r.PID = pid
			identity = before
		}
	}
	return identity
}
func (r Experiment) valid() bool {
	if r.Step < 1 || r.Step > len(r.Stages) || r.Total < 0 || r.Value < 0 || r.Total > 0 && r.Value > r.Total || len(r.Unit) > 48 {
		return false
	}
	return r.State == "运行中" || r.State == "已完成" || r.State == "失败" || r.State == "已取消"
}
func (r *Experiment) resources() {
	gpu := GetGPUMonitorService()
	gpu.mu.RLock()
	defer gpu.mu.RUnlock()
	if !gpu.snapshot.Available {
		return
	}
	var cards []string
	var memory int64
	for _, card := range gpu.snapshot.GPUs {
		for _, p := range card.Processes {
			if p.PID == r.PID && p.ContainerName == r.Container && p.Identity == processIdentity(r.PID) && p.Identity != "" {
				cards = append(cards, fmt.Sprintf("GPU %d", card.Index))
				memory += p.UsedMemoryMiB
			}
		}
	}
	if len(cards) > 0 {
		r.GPU = strings.Join(cards, ", ")
		r.Memory = fmt.Sprintf("%d MiB", memory)
	}
}
func Report(token, ip string, input Experiment) (int64, error) {
	runMu.Lock()
	defer runMu.Unlock()
	db := GetMetricsStore().db
	key := credentialKey(token)
	var id int64
	var identity, boundIP string
	var data []byte
	err := db.QueryRow("SELECT id,identity,payload,ip FROM experiments WHERE credential=?", key).Scan(&id, &identity, &data, &boundIP)
	if err == nil && boundIP != ip {
		return 0, Denied
	}
	now := time.Now().Unix()
	if err == sql.ErrNoRows {
		container, err := ticketContainer(db, key, ip, now)
		if err != nil {
			return 0, err
		}
		if input.Seq != 1 || input.State != "运行中" || !input.valid() || len(input.Stages) > 50 || len(input.Name) > 96 || !jobName.MatchString(input.Name) || input.LocalPID <= 0 || !strings.HasPrefix(input.Cwd, "/") || len([]rune(input.Note)) > 200 {
			return 0, Invalid
		}
		for _, path := range []string{input.Output, input.Log} {
			if path != "" && !strings.HasPrefix(path, "/") {
				return 0, Invalid
			}
		}
		for _, stage := range input.Stages {
			if strings.TrimSpace(stage) == "" || len(stage) > 120 {
				return 0, Invalid
			}
		}
		input.Container = container
		input.ID = 0
		input.GPU = "—"
		input.Memory = ""
		input.Started = now
		input.Updated = now
		identity = resolveExperiment(&input)
		if identity == "" {
			return 0, Invalid
		}
		var count int
		if err = db.QueryRow("SELECT COUNT(*) FROM experiments WHERE live=1 AND identity=?", identity).Scan(&count); err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, Conflict
		}
		input.resources()
		data, _ = json.Marshal(input)
		tx, err := db.Begin()
		if err != nil {
			return 0, err
		}
		defer tx.Rollback()
		if _, err = tx.Exec("DELETE FROM experiment_tickets WHERE credential=?", key); err != nil {
			return 0, err
		}
		res, err := tx.Exec("INSERT INTO experiments(credential,ip,identity,live,payload) VALUES(?,?,?,1,?)", key, ip, identity, data)
		if err != nil {
			return 0, err
		}
		if err = tx.Commit(); err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	if err != nil {
		return 0, err
	}
	var r Experiment
	if err = json.Unmarshal(data, &r); err != nil {
		return 0, err
	}
	if input.Progress == r.Progress {
		return id, nil
	}
	if r.State != "运行中" || input.Seq <= r.Seq || input.Step < r.Step || input.Step == r.Step && input.Value < r.Value {
		return 0, Conflict
	}
	if input.State == "运行中" && identity != processIdentity(r.PID) {
		return 0, Conflict
	}
	r.Progress = input.Progress
	if !r.valid() {
		return 0, Invalid
	}
	r.Updated = now
	if identity == processIdentity(r.PID) {
		r.resources()
	}
	data, _ = json.Marshal(r)
	_, err = db.Exec("UPDATE experiments SET live=?,payload=? WHERE id=?", r.State == "运行中", data, id)
	return id, err
}
func SaveNote(id string, note string) error {
	runMu.Lock()
	defer runMu.Unlock()
	db := GetMetricsStore().db
	var data []byte
	if err := db.QueryRow("SELECT payload FROM experiments WHERE id=?", id).Scan(&data); err != nil {
		return err
	}
	var r Experiment
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	r.Note = note
	data, _ = json.Marshal(r)
	_, err := db.Exec("UPDATE experiments SET payload=? WHERE id=?", data, id)
	return err
}
func Experiments(activeOnly bool) ([]Experiment, error) {
	query := "SELECT id,identity,payload FROM experiments "
	if activeOnly {
		query += "WHERE live=1 "
	}
	rows, err := GetMetricsStore().db.Query(query + "ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Experiment{}
	for rows.Next() {
		var id int64
		var identity string
		var data []byte
		if err := rows.Scan(&id, &identity, &data); err != nil {
			return nil, err
		}
		var r Experiment
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		r.ID = id
		if r.State == "运行中" {
			if identity != processIdentity(r.PID) {
				if activeOnly {
					continue
				}
				r.State = "已退出"
			} else {
				if time.Now().Unix()-r.Updated > 90 {
					r.State = "上报中断"
				}
				if !activeOnly {
					r.resources()
				}
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
