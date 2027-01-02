package service

import (
	"math"
	"testing"
)

func TestBoardEstimator(t *testing.T) {
	var board BoardEstimator
	run := Experiment{ID: 7, Name: "proj-train-a", Container: "x", Cwd: "/lab", Started: 1000,
		Stages: []string{"training", "eval"}, Progress: Progress{Seq: 1, Step: 1, State: "运行中", Unit: "epoch", Total: 100}}
	sample := func(now, count int64) Experiment {
		run.Updated, run.ServerTime, run.Value = now, now, count
		run.Seq++
		runs := []Experiment{run}
		board.Apply(runs)
		return runs[0]
	}
	if r := sample(1000, 20); r.EstimatedFinish != 0 {
		t.Fatal("invented initial rate", r)
	}
	if r := sample(1010, 30); r.EstimatedStage != 1080 || r.EstimatedFinish != 1180 || r.EstimateSource != "stages" {
		t.Fatal("resumed experiment", r)
	}
	if r := sample(1015, 30); r.EstimatedFinish != 1180 {
		t.Fatal("heartbeat moved projection", r)
	}
	if r := sample(1020, 50); r.EstimatedStage != 1052 {
		t.Fatal("EMA not weighted by elapsed time", r)
	}
	run.ETASeconds = 444
	if r := sample(1030, 60); r.EstimatedFinish != 1474 || r.EstimateSource != "reporter" {
		t.Fatal("ETA override", r)
	}
	run.ETASeconds = 0
	run.Step = 2
	if r := sample(1040, 2); r.EstimatedFinish != 0 {
		t.Fatal("stage rate leaked", r)
	}
	if r := sample(1060, 12); r.EstimatedFinish != 1236 || r.EstimateSource != "rate" {
		t.Fatal("last stage", r)
	}
	run.Unit = "sample"
	if r := sample(1070, 16); r.EstimatedFinish != 0 {
		t.Fatal("unit rate leaked", r)
	}
	run.Total = 0
	if r := sample(1080, 20); r.EstimatedFinish != 0 {
		t.Fatal("unknown total", r)
	}
	run.Total = math.MaxInt64
	if r := sample(1090, 24); r.EstimatedFinish != 0 {
		t.Fatal("timestamp overflow", r)
	}
	run.Total = 100
	if r := sample(1200, 26); r.EstimatedFinish != 0 {
		t.Fatal("reporting gap", r)
	}
	run.ETASeconds = 200
	run.State = "上报中断"
	if r := sample(1210, 26); r.EstimatedFinish != 0 || len(board.live) != 0 {
		t.Fatal("stale", r)
	}
	run.State = "已完成"
	if r := sample(1220, 100); r.EstimatedFinish != 0 {
		t.Fatal("finished", r)
	}
}

func TestBoardHistoryAndLegacyEstimates(t *testing.T) {
	var board BoardEstimator
	run := Experiment{ID: 6, Name: "p-t-a", Container: "x", Started: 5000, Updated: 5020, ServerTime: 5021,
		Stages: []string{"data", "fit"}, Progress: Progress{Step: 1, State: "运行中", Total: 100, Value: 5}}
	runs := []Experiment{run}
	for i, duration := range []int64{150, 200, 3400, 50, 40} {
		past := run
		past.ID, past.State, past.Started, past.Updated = int64(i+1), "已完成", 100, 100+duration
		if duration == 50 {
			past.Container = "y"
		}
		if duration == 40 {
			past.State = "失败"
		}
		runs = append(runs, past)
	}
	board.Apply(runs)
	if r := runs[0]; r.EstimatedFinish != 5200 || r.EstimateSource != "history" {
		t.Fatal("median of comparable runs", r)
	}
	run.ID = 8
	run.EstimatedStage = 5150
	runs = []Experiment{run}
	board.Apply(runs)
	if r := runs[0]; r.EstimatedStage != 5150 || r.EstimatedFinish <= 5150 {
		t.Fatal("existing baseline", r)
	}
	run.ServerTime = 5120
	runs = []Experiment{run}
	board.Apply(runs)
	if r := runs[0]; r.EstimatedFinish != 0 || r.EstimatedStage != 0 {
		t.Fatal("expired", r)
	}
}
