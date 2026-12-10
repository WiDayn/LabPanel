package service

import (
	"LabPanel/models"
	"fmt"
	"testing"
	"time"
)

func TestLxcImageProgressMatchesExactContainerName(t *testing.T) {
	tasks := []models.LxcRestoreStatus{
		{Name: "LLM", Status: "running", Stage: "creating"},
		{Name: "llm", Status: "running", Stage: "creating"},
		{Name: "old", Status: "failed", Stage: "creating"},
	}
	applyLxcImageDownloadProgress(tasks, []byte(`{"running":[
		{"resources":{"instances":["/1.0/instances/LLM"]},"metadata":{"download_progress":"rootfs: 76% (268.02kB/s)"}},
		{"resources":{"instances":["/1.0/instances/llm"]},"metadata":{"download_progress":"rootfs: 0% (0B/s)"}},
		{"resources":{"instances":["/1.0/instances/old"]},"metadata":{"download_progress":"rootfs: 88% (1MB/s)"}}
	]}`))
	if got := tasks[0].ImageDownloadPct; got == nil || *got != 76 || tasks[0].ImageDownload != "rootfs: 76% (268.02kB/s)" {
		t.Fatalf("wrong LLM progress: %+v", tasks[0])
	}
	if got := tasks[1].ImageDownloadPct; got == nil || *got != 0 || tasks[2].ImageDownload != "" {
		t.Fatalf("invalid progress: %+v", tasks)
	}
}

func TestProvisionRetryReusesActiveTask(t *testing.T) {
	m := NewLxcRestoreManager()
	started, unblock := make(chan struct{}), make(chan struct{})
	startRunner := func(req models.CreateLxcRequest) ([]string, error) {
		close(started)
		<-unblock
		if req.Password != "original" {
			return nil, fmt.Errorf("request was replaced")
		}
		return []string{"quota warning"}, nil
	}
	defer func() {
		select {
		case <-unblock:
		default:
			close(unblock)
		}
	}()
	first, err := m.startProvision(models.CreateLxcRequest{Name: "async-container", Password: "original"}, startRunner)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("provision worker did not start")
	}
	retried, err := m.startProvision(models.CreateLxcRequest{Name: " async-container ", Password: "retry"}, startRunner)
	if err != nil || retried.TaskID != first.TaskID || retried.Status != models.LxcBackupStatusRunning {
		t.Fatalf("duplicate did not return original task: %+v, %v", retried, err)
	}
	if release, err := lockLxcOperation(first.Name); err == nil {
		release()
		t.Fatal("worker does not hold the operation lock")
	}
	if release, err := lockLxcOperation("different-container"); err != nil {
		t.Fatal(err)
	} else {
		release()
	}
	close(unblock)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		m.mu.RLock()
		status := *m.restores[first.Name]
		m.mu.RUnlock()
		if status.Status == models.LxcBackupStatusCompleted {
			if !status.ContainerCreated || len(status.Warnings) != 1 {
				t.Fatalf("unexpected final status: %+v", status)
			}
			release, err := lockLxcOperation(first.Name)
			if err != nil {
				t.Fatalf("completed task did not release the lock: %v", err)
			}
			release()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("task did not complete")
}
