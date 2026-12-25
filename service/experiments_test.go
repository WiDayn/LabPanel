package service

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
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
