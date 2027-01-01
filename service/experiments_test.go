package service

import (
	"LabPanel/models"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestExperimentLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.db")
	if err := InitMetricsStore(path, 1); err != nil {
		t.Fatal(err)
	}
	db := GetMetricsStore().db
	_, err := db.Exec(`CREATE TABLE experiments (id INTEGER PRIMARY KEY, credential TEXT UNIQUE NOT NULL, ip TEXT NOT NULL,identity TEXT NOT NULL,live INTEGER NOT NULL,payload BLOB NOT NULL);
 CREATE INDEX experiment_live ON experiments(live);
 INSERT INTO experiments VALUES(1,'legacy','10.0.0.2','old',0,'{"state":"已完成"}');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = InitExperiments(); err != nil {
		t.Fatal(err)
	}
	if err = SetReporting(true); err != nil {
		t.Fatal(err)
	}
	if err = InitExperiments(); err != nil {
		t.Fatal(err)
	}
	if enabled, err := ReportingEnabled(); err != nil || !enabled {
		t.Fatal(enabled, err)
	}
	peer := Reporter{"lab", "uuid-1", "10.0.0.2"}
	other := Reporter{"lab", "uuid-2", "10.0.0.2"}
	r := Experiment{PID: os.Getpid(), Stages: []string{"setup", "train"}, Progress: Progress{Seq: 1, Step: 1, State: "运行中"}}
	data, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO experiments(owner,ip,identity,live,payload) VALUES(?,?,?,1,?)", peer.UUID, peer.IP, processIdentity(r.PID), data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateExperiment(other, 2, r.Progress); err != Denied {
		t.Fatal("wrong owner accepted")
	}
	if runs, err := ContainerExperiments(other, 0); err != nil || len(runs) != 0 {
		t.Fatal(err, runs)
	}
	if err := SaveNote("2", "new"); err != nil {
		t.Fatal(err)
	}
	r.Progress = Progress{Seq: 2, Step: 2, State: "已完成", Value: 5, Total: 5}
	for i := 0; i < 2; i++ {
		if _, err := UpdateExperiment(peer, 2, r.Progress); err != nil {
			t.Fatal(err)
		}
	}
	r.Seq++
	if _, err := UpdateExperiment(peer, 2, r.Progress); err != Conflict {
		t.Fatal("terminal state changed")
	}
	runs, err := Experiments(false)
	if err != nil || len(runs) != 2 || runs[1].ID != 1 || runs[1].State != "已完成" || runs[0].Note != "new" || runs[0].Value != 5 {
		t.Fatal(err, runs)
	}
	if runs, err := ContainerExperiments(peer, 0); err != nil || len(runs) != 1 || runs[0].ID != 2 {
		t.Fatal(err, runs)
	}
}

func TestReporterConnection(t *testing.T) {
	client := procEndpoint(&net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 80}, "tcp")
	server := procEndpoint(&net.TCPAddr{IP: net.IPv4(10, 0, 0, 2), Port: 5000}, "tcp")
	path := filepath.Join(t.TempDir(), "tcp")
	if err := os.WriteFile(path, []byte("0: "+client+" "+server+" 01\n1: "+server+" "+client+" 06\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !hasClientSocket(path, client, server) || hasClientSocket(path, server, client) {
		t.Fatal("connection match mismatch")
	}
}

func TestExperimentGPUAttribution(t *testing.T) {
	ids, err := workerIDs(12, []int{13, 12, 15, 13})
	if err != nil || !slices.Equal(ids, []int{13, 15}) {
		t.Fatalf("worker set: %v, %v", ids, err)
	}
	if _, err := workerIDs(12, []int{0}); err != Invalid {
		t.Fatal("invalid worker accepted")
	}
	r := Experiment{Container: "lab", Progress: Progress{State: "运行中"}}
	keys := map[int]string{101: "first", 102: "second"}
	p := models.GPUProcess{PID: 101, Identity: "first", ContainerName: "lab", UsedMemoryMiB: 210}
	q := models.GPUProcess{PID: 102, Identity: "second", ContainerName: "lab", UsedMemoryMiB: 230}
	stale := q
	stale.Identity = "reused"
	other := p
	other.ContainerName = "other"
	cards := []models.GPUDevice{
		{Index: 0, Processes: []models.GPUProcess{p, p, q}},
		{Index: 1, Processes: []models.GPUProcess{p, stale}},
		{Index: 2, Processes: []models.GPUProcess{other, stale}},
	}
	r.matchGPUs(cards, keys)
	if r.GPU != "GPU 0, GPU 1" || r.Memory != "650 MiB" || len(r.GPUs) != 2 || r.GPUs[0].Memory != 440 || !slices.Equal(r.GPUs[0].PIDs, []int{101, 102}) {
		t.Fatal(r)
	}
	r.State = "已完成"
	r.matchGPUs(cards, map[int]string{102: "second"})
	if len(r.GPUs) != 2 {
		t.Fatal("lost the last multi-card sample")
	}
	r.State = "运行中"
	r.matchGPUs(cards, map[int]string{102: "second"})
	if r.GPU != "GPU 0" || r.Memory != "230 MiB" {
		t.Fatal("retired worker still counted", r)
	}
}

func TestExperimentEstimates(t *testing.T) {
	r := experimentRecord{Experiment: Experiment{Stages: []string{"training", "evaluate"}}}
	p := Progress{Step: 1, Value: 40, Total: 100, Unit: "epoch", State: "运行中"}
	r.advance(p, 1000)
	if r.EstimatedStage != 0 || r.EstimatedFinish != 0 {
		t.Fatal("no samples")
	}
	p.Value = 50
	r.advance(p, 1020)
	if r.EstimatedStage != 1120 || r.EstimatedFinish != 0 {
		t.Fatal("resumed first stage", r)
	}
	p.ETASeconds = 145
	r.advance(p, 1030)
	if r.EstimatedFinish != 1175 {
		t.Fatal("reported ETA", r)
	}
	p = Progress{Step: 2, Unit: "batch", State: "运行中"}
	r.advance(p, 1050)
	p.Value = 2
	r.advance(p, 1055)
	if r.EstimatedStage != 0 || r.EstimatedFinish != 0 {
		t.Fatal("unknown total", r)
	}
	p.Total = 20
	p.Value = 4
	r.advance(p, 1060)
	if r.EstimatedFinish != 1100 || r.EstimatedStage != 1100 {
		t.Fatal("final stage estimate", r)
	}
	p.State = "已完成"
	r.advance(p, 1100)
	if r.EstimatedStage != 0 || r.EstimatedFinish != 0 {
		t.Fatal("terminal ETA", r)
	}
}
