package service

import (
	"LabPanel/models"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Keep host boot IDs and process start keys in SQLite, out of API responses.
type experimentRecord struct {
	Experiment
	Workers    []workerBinding `json:"workers,omitempty"`
	StageStart int64           `json:"stageStart,omitempty"`
	StageBase  int64           `json:"stageBase,omitempty"`
}

type ExperimentProcess struct {
	PID      int    `json:"pid"`
	LocalPID int    `json:"localPid"`
	Command  string `json:"command"`
}
type workerBinding struct {
	ExperimentProcess
	Identity string `json:"identity"`
}
type ExperimentGPU struct {
	Index  int   `json:"index"`
	Memory int64 `json:"usedMemoryMiB"`
	PIDs   []int `json:"pids"`
}

func workerIDs(primary int, pids []int) ([]int, error) {
	if primary <= 0 || len(pids) > 256 {
		return nil, Invalid
	}
	seen := map[int]bool{primary: true}
	var ids []int
	for _, pid := range pids {
		if pid <= 0 {
			return nil, Invalid
		}
		if !seen[pid] {
			ids = append(ids, pid)
			seen[pid] = true
		}
	}
	sort.Ints(ids)
	return ids, nil
}

// Resolve the whole set in one pass so duplicate local PIDs across namespaces
// cannot silently bind a worker from another container.
func resolveWorkers(container string, ids []int) ([]workerBinding, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	wanted := make(map[int]bool, len(ids))
	for _, pid := range ids {
		wanted[pid] = true
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	found := make(map[int]workerBinding, len(ids))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		_, owner := processOwner(pid)
		if owner != container {
			continue
		}
		base := "/proc/" + entry.Name()
		key := processIdentity(pid)
		status, _ := os.ReadFile(base + "/status")
		for _, line := range strings.Split(string(status), "\n") {
			if !strings.HasPrefix(line, "NSpid:") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) != 3 {
				break
			}
			local, err := strconv.Atoi(fields[2])
			if err != nil || !wanted[local] {
				break
			}
			cmd, _ := os.ReadFile(base + "/comm")
			if _, exists := found[local]; exists || key == "" || key != processIdentity(pid) {
				return nil, Invalid
			}
			found[local] = workerBinding{
				ExperimentProcess: ExperimentProcess{PID: pid, LocalPID: local, Command: strings.TrimSpace(string(cmd))},
				Identity:          key,
			}
			break
		}
	}
	out := make([]workerBinding, 0, len(ids))
	for _, local := range ids {
		worker, ok := found[local]
		if !ok {
			return nil, Invalid
		}
		out = append(out, worker)
	}
	return out, nil
}

func (r *experimentRecord) bindings(primaryKey string) []workerBinding {
	primary := workerBinding{ExperimentProcess: ExperimentProcess{PID: r.PID, LocalPID: r.LocalPID, Command: r.Command}, Identity: primaryKey}
	return append([]workerBinding{primary}, r.Workers...)
}

// The caller holds runMu through the database write.
func checkWorkerClaims(db *sql.DB, owner string, except int64, workers []workerBinding) error {
	if len(workers) == 0 {
		return nil
	}
	keys := make(map[string]bool, len(workers))
	for _, w := range workers {
		if w.Identity == "" || processIdentity(w.PID) != w.Identity {
			return Conflict
		}
		keys[w.Identity] = true
	}
	rows, err := db.Query("SELECT identity,payload FROM experiments WHERE live=1 AND owner=? AND id<>?", owner, except)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var identity string
		var payload []byte
		if err := rows.Scan(&identity, &payload); err != nil {
			return err
		}
		if keys[identity] {
			return Conflict
		}
		var other experimentRecord
		if err := json.Unmarshal(payload, &other); err != nil {
			return err
		}
		for _, w := range other.Workers {
			if keys[w.Identity] {
				return Conflict
			}
		}
	}
	return rows.Err()
}

// Only live, verified identities can become links in the two process tables.
func (r *experimentRecord) liveProcesses(primaryKey string) map[int]string {
	keys := make(map[int]string)
	r.Processes = nil
	for _, worker := range r.bindings(primaryKey) {
		if worker.Identity != "" && worker.Identity == processIdentity(worker.PID) {
			keys[worker.PID] = worker.Identity
			r.Processes = append(r.Processes, worker.ExperimentProcess)
		}
	}
	return keys
}

func (r *Experiment) clearGPUs() {
	r.GPUs = nil
	r.GPU = "—"
	r.Memory = ""
}

func (r *Experiment) resources(keys map[int]string) {
	gpu := GetGPUMonitorService()
	gpu.mu.RLock()
	snapshot := gpu.snapshot
	gpu.mu.RUnlock()
	if snapshot.Available {
		r.matchGPUs(snapshot.GPUs, keys)
	}
}

func (r *Experiment) matchGPUs(cards []models.GPUDevice, keys map[int]string) {
	var devices []ExperimentGPU
	var labels []string
	var total int64
	for _, card := range cards {
		usage := ExperimentGPU{Index: card.Index}
		seen := map[int]bool{}
		for _, p := range card.Processes {
			if p.ContainerName != r.Container || p.Identity == "" || keys[p.PID] != p.Identity || seen[p.PID] {
				continue
			}
			seen[p.PID] = true
			usage.Memory += p.UsedMemoryMiB
			usage.PIDs = append(usage.PIDs, p.PID)
		}
		if len(usage.PIDs) == 0 {
			continue
		}
		total += usage.Memory
		devices = append(devices, usage)
		labels = append(labels, fmt.Sprintf("GPU %d", card.Index))
	}
	// Workers may release their cards before the final report.
	if r.State != "运行中" && len(devices) < len(r.GPUs) {
		return
	}
	if len(devices) > 0 {
		r.GPUs = devices
		r.GPU = strings.Join(labels, ", ")
		r.Memory = fmt.Sprintf("%d MiB", total)
	}
}
