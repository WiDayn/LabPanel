package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Experiment struct {
	ID              int64               `json:"id"`
	Name            string              `json:"name"`
	Container       string              `json:"container"`
	PID             int                 `json:"pid"`
	LocalPID        int                 `json:"localPid"`
	Command         string              `json:"command"`
	Cwd             string              `json:"cwd"`
	Output          string              `json:"output"`
	Log             string              `json:"log"`
	Note            string              `json:"note"`
	Source          string              `json:"source"`
	Stages          []string            `json:"stages"`
	StageStarts     map[int]int64       `json:"stageStarts,omitempty"`
	Started         int64               `json:"started"`
	Updated         int64               `json:"updated"`
	GPU             string              `json:"gpu"`
	Memory          string              `json:"memory"`
	Processes       []ExperimentProcess `json:"processes,omitempty"`
	GPUs            []ExperimentGPU     `json:"gpus,omitempty"`
	EstimatedFinish int64               `json:"estimatedFinishAt,omitempty"`
	EstimatedStage  int64               `json:"estimatedStageAt,omitempty"`
	EstimateSource  string              `json:"estimateSource,omitempty"`
	ServerTime      int64               `json:"serverTime,omitempty"`
	Progress
}
type Progress struct {
	LocalPIDs  []int  `json:"localPids,omitempty"`
	ETASeconds int64  `json:"etaSeconds,omitempty"`
	Seq        int64  `json:"seq"`
	Step       int    `json:"step"`
	Value      int64  `json:"value"`
	Total      int64  `json:"total"`
	Unit       string `json:"unit"`
	State      string `json:"state"`
}

type Reporter struct {
	Container string
	UUID      string
	IP        string
}

var runMu sync.Mutex
var jobName = regexp.MustCompile("^[a-z0-9]+-[a-z0-9]+-[a-z0-9]+$")
var bootID, _ = os.ReadFile("/proc/sys/kernel/random/boot_id")
var Denied = errors.New("来源地址未匹配，请从实验所在容器直连网桥并关闭代理")
var Invalid = errors.New("请核对名称、绝对路径、阶段、进度、预计剩余秒数及容器内进程列表")
var Conflict = errors.New("进程已绑定、已退出或更新顺序错误")

func InitExperiments() error {
	db := GetMetricsStore().db
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var legacy int
	if err = tx.QueryRow("SELECT count(*) FROM pragma_table_info('experiments') WHERE name='credential'").Scan(&legacy); err != nil {
		return err
	}
	if legacy > 0 {
		if _, err = tx.Exec("ALTER TABLE experiments RENAME TO experiments_v130"); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS experiments (
 id INTEGER PRIMARY KEY, owner TEXT NOT NULL, ip TEXT NOT NULL,
 identity TEXT NOT NULL, live INTEGER NOT NULL, payload BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS reporting_settings (
 id INTEGER PRIMARY KEY CHECK(id=1), enabled INTEGER NOT NULL);
 INSERT OR IGNORE INTO reporting_settings VALUES(1,0);`); err != nil {
		return err
	}
	if legacy > 0 {
		// Historical runs stay visible to the panel. A reused address cannot claim them.
		if _, err = tx.Exec(`INSERT INTO experiments(id,owner,ip,identity,live,payload)
 SELECT id,'',ip,identity,live,payload FROM experiments_v130;
 DROP TABLE experiments_v130;
 DROP TABLE IF EXISTS experiment_tickets;`); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`CREATE INDEX IF NOT EXISTS experiment_live ON experiments(live);
 CREATE INDEX IF NOT EXISTS experiment_owner ON experiments(owner,id);`); err != nil {
		return err
	}
	return tx.Commit()
}

func ReportingEnabled() (bool, error) {
	var enabled bool
	err := GetMetricsStore().db.QueryRow("SELECT enabled FROM reporting_settings WHERE id=1").Scan(&enabled)
	return enabled, err
}

func SetReporting(enabled bool) error {
	_, err := GetMetricsStore().db.Exec("UPDATE reporting_settings SET enabled=? WHERE id=1", enabled)
	return err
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

// Largest timestamp that fits the four-digit calendar year displayed by the panel.
const lastCalendarSecond int64 = 253402300799

func (r Experiment) valid() bool {
	if r.ETASeconds < 0 || r.ETASeconds > lastCalendarSecond-r.Updated {
		return false
	}
	if r.Step < 1 || r.Step > len(r.Stages) || r.Total < 0 || r.Value < 0 || r.Total > 0 && r.Value > r.Total || len(r.Unit) > 48 {
		return false
	}
	return r.State == "运行中" || r.State == "已完成" || r.State == "失败" || r.State == "已取消"
}

// Keep an independent baseline for each stage. Resumed jobs may start with
// a nonzero counter, so only use observations made after registration.
func (r *experimentRecord) advance(next Progress, now int64) {
	// A counter can change units mid-step. Keep the step's original start
	// separate from the throughput baseline, which resets on a unit change.
	if r.StageStarts == nil {
		r.StageStarts = make(map[int]int64)
		if r.Step == 1 && r.Started > 0 {
			r.StageStarts[1] = r.Started
		} else if r.Step > 0 && r.StageStart >= r.Started && r.StageStart > 0 {
			r.StageStarts[r.Step] = r.StageStart
		}
	}
	if next.Step != r.Step || (r.StageStart == 0 && r.Started == now) {
		r.StageStarts[next.Step] = now
	}
	if r.StageStart == 0 && r.Updated > 0 {
		r.StageStart, r.StageBase = r.Updated, r.Value
	}
	if r.StageStart == 0 || next.Step != r.Step || next.Unit != r.Unit || now < r.StageStart {
		r.StageStart, r.StageBase = now, next.Value
	}
	r.Progress = next
	r.Updated = now
	r.EstimatedFinish, r.EstimatedStage, r.EstimateSource = 0, 0, ""
	if r.State != "运行中" {
		return
	}
	if next.ETASeconds > 0 && next.ETASeconds <= lastCalendarSecond-now {
		r.EstimatedFinish = now + next.ETASeconds
	}
	if next.Total <= next.Value || next.Value <= r.StageBase || now <= r.StageStart {
		return
	}
	seconds := math.Ceil(float64(next.Total-next.Value) * float64(now-r.StageStart) / float64(next.Value-r.StageBase))
	if seconds > float64(lastCalendarSecond-now) {
		return
	}
	r.EstimatedStage = now + int64(seconds)
	if next.Step == len(r.Stages) && next.ETASeconds == 0 {
		r.EstimatedFinish = r.EstimatedStage
	}
}

func RegisterExperiment(peer Reporter, input Experiment) (int64, error) {
	if peer.UUID == "" || peer.Container == "" {
		return 0, Denied
	}
	now := time.Now().Unix()
	if input.LocalPID == 0 && len(input.LocalPIDs) > 0 {
		input.LocalPID = input.LocalPIDs[0]
	}
	input.Updated = now
	if input.ID != 0 || len(input.Source) > 128 {
		return 0, Invalid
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
	input.Container = peer.Container
	input.clearGPUs()
	input.Started = now
	input.StageStarts = nil
	input.Processes = nil
	input.ServerTime = 0
	ids, err := workerIDs(input.LocalPID, input.LocalPIDs)
	if err != nil {
		return 0, err
	}
	input.LocalPIDs = ids
	bindings, err := resolveWorkers(peer.Container, append([]int{input.LocalPID}, ids...))
	if err != nil {
		return 0, err
	}
	primary := bindings[0]
	identity := primary.Identity
	input.PID, input.Command = primary.PID, primary.Command
	record := experimentRecord{Experiment: input, Workers: bindings[1:]}
	record.advance(input.Progress, now)
	runMu.Lock()
	defer runMu.Unlock()
	if identity != processIdentity(input.PID) {
		return 0, Conflict
	}
	db := GetMetricsStore().db
	var id int64
	var owner string
	var data []byte
	err = db.QueryRow("SELECT id,owner,payload FROM experiments WHERE live=1 AND identity=?", identity).Scan(&id, &owner, &data)
	if err == nil {
		var prior Experiment
		if err = json.Unmarshal(data, &prior); err != nil {
			return 0, err
		}
		if owner == peer.UUID && prior.Name == input.Name && prior.Cwd == input.Cwd && prior.LocalPID == input.LocalPID && slices.Equal(prior.LocalPIDs, input.LocalPIDs) {
			return id, nil
		}
		return 0, Conflict
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	if err := checkWorkerClaims(db, peer.UUID, 0, bindings); err != nil {
		return 0, err
	}
	record.resources(record.liveProcesses(identity))
	data, err = json.Marshal(record)
	if err != nil {
		return 0, err
	}
	res, err := db.Exec("INSERT INTO experiments(owner,ip,identity,live,payload) VALUES(?,?,?,1,?)", peer.UUID, peer.IP, identity, data)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateExperiment(peer Reporter, id int64, progress Progress) (int64, error) {
	if peer.UUID == "" {
		return 0, Denied
	}
	runMu.Lock()
	defer runMu.Unlock()
	db := GetMetricsStore().db
	var identity string
	var data []byte
	err := db.QueryRow("SELECT identity,payload FROM experiments WHERE id=? AND owner=?", id, peer.UUID).Scan(&identity, &data)
	if err == sql.ErrNoRows {
		return 0, Denied
	}
	if err != nil {
		return 0, err
	}
	var r experimentRecord
	if err = json.Unmarshal(data, &r); err != nil {
		return 0, err
	}
	if progress.LocalPIDs == nil {
		progress.LocalPIDs = r.LocalPIDs
	} else {
		progress.LocalPIDs, err = workerIDs(r.LocalPID, progress.LocalPIDs)
		if err != nil {
			return 0, err
		}
	}
	if reflect.DeepEqual(progress, r.Progress) {
		return id, nil
	}
	if r.State != "运行中" || progress.Seq <= r.Seq || progress.Step < r.Step || progress.Step == r.Step && progress.Value < r.Value {
		return 0, Conflict
	}
	keys := r.liveProcesses(identity)
	if progress.State == "运行中" && len(keys) == 0 {
		return 0, Conflict
	}
	if !slices.Equal(r.LocalPIDs, progress.LocalPIDs) {
		r.clearGPUs()
		workers, err := resolveWorkers(r.Container, progress.LocalPIDs)
		if err != nil {
			return 0, err
		}
		if err = checkWorkerClaims(db, peer.UUID, id, workers); err != nil {
			return 0, err
		}
		r.Workers = workers
		keys = r.liveProcesses(identity)
		if len(keys) == 0 {
			return 0, Conflict
		}
	}
	r.advance(progress, time.Now().Unix())
	if !r.valid() {
		return 0, Invalid
	}
	if len(keys) > 0 {
		r.resources(keys)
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
	var r experimentRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	r.Note = note
	data, _ = json.Marshal(r)
	_, err := db.Exec("UPDATE experiments SET payload=? WHERE id=?", data, id)
	return err
}

func Experiments(activeOnly bool) ([]Experiment, error) {
	return listExperiments(activeOnly, "", 0)
}

func ContainerExperiments(peer Reporter, id int64) ([]Experiment, error) {
	if peer.UUID == "" {
		return nil, Denied
	}
	return listExperiments(false, peer.UUID, id)
}

func listExperiments(activeOnly bool, owner string, id int64) ([]Experiment, error) {
	query := "SELECT id,identity,payload FROM experiments "
	var args []any
	if owner != "" {
		query += "WHERE owner=? "
		args = append(args, owner)
		if id != 0 {
			query += "AND id=? "
			args = append(args, id)
		}
	}
	if activeOnly {
		query += "WHERE live=1 "
	}
	rows, err := GetMetricsStore().db.Query(query+"ORDER BY id DESC", args...)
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
		var r experimentRecord
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		r.ID = id
		if r.State == "运行中" {
			if keys := r.liveProcesses(identity); len(keys) == 0 {
				if activeOnly {
					continue
				}
				r.State = "已退出"
			} else {
				if time.Now().Unix()-r.Updated > reportTimeout {
					r.State = "上报中断"
				}
				if !activeOnly {
					// Only show current assignments on the live board. The stored
					// sample is retained for history after workers release CUDA.
					r.clearGPUs()
					r.resources(keys)
				}
			}
		}
		if r.State != "运行中" {
			r.EstimatedFinish = 0
			r.EstimatedStage = 0
			r.ETASeconds = 0
		}
		r.ServerTime = time.Now().Unix()
		out = append(out, r.Experiment)
	}
	return out, rows.Err()
}
