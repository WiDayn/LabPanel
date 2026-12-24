package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestExperimentLifecycle(t *testing.T) {
	if err := InitMetricsStore(filepath.Join(t.TempDir(), "metrics.db"), 1); err != nil {
		t.Fatal(err)
	}
	if err := InitExperiments(); err != nil {
		t.Fatal(err)
	}
	token := "test"
	ip := "127.0.0.1"
	r := Experiment{PID: os.Getpid(), Stages: []string{"setup", "train"}, Progress: Progress{Seq: 1, Step: 1, State: "运行中"}}
	data, _ := json.Marshal(r)
	_, err := GetMetricsStore().db.Exec("INSERT INTO experiments(credential,ip,identity,live,payload) VALUES(?,?,?,1,?)", fmt.Sprintf("%x", sha256.Sum256([]byte(token))), ip, processIdentity(r.PID), data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Report(token, "127.0.0.2", r); err != Denied {
		t.Fatal("wrong source accepted")
	}
	if err := SaveNote("1", "new"); err != nil {
		t.Fatal(err)
	}
	r.Progress = Progress{Seq: 2, Step: 2, State: "已完成", Value: 5, Total: 5}
	for i := 0; i < 2; i++ {
		if _, err := Report(token, ip, r); err != nil {
			t.Fatal(err)
		}
	}
	r.Seq++
	if _, err := Report(token, ip, r); err != Conflict {
		t.Fatal("terminal state changed")
	}
	runs, err := Experiments(false)
	if err != nil || len(runs) != 1 || runs[0].Note != "new" || runs[0].Value != 5 {
		t.Fatal(err, runs)
	}
}

func TestRegistrationCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.db")
	open := func() {
		if err := InitMetricsStore(path, 1); err != nil {
			t.Fatal(err)
		}
		if err := InitExperiments(); err != nil {
			t.Fatal(err)
		}
	}
	open()
	token, expires, err := Issue([]Target{{Container: "lab", ip: "10.0.0.2"}, {Container: "lab", ip: "10.0.1.2"}})
	if err != nil || len(token) != 22 {
		t.Fatal("issuance failed", err)
	}
	open()
	db := GetMetricsStore().db
	key := credentialKey(token)
	for _, ip := range []string{"10.0.0.2", "10.0.1.2"} {
		name, err := ticketContainer(db, key, ip, expires-1)
		if err != nil || name != "lab" {
			t.Fatal(ip, err)
		}
	}
	if _, err := ticketContainer(db, key, "10.0.0.2", expires); err != ExpiredTicket {
		t.Fatal(err)
	}
	if _, err := ticketContainer(db, key, "127.0.0.1", expires-1); err != Denied {
		t.Fatal(err)
	}
	if _, err := ticketContainer(db, "invalid", "10.0.0.2", expires-1); err != UnknownTicket {
		t.Fatal(err)
	}
}
