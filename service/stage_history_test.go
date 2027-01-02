package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"
)

// A phase can change units, pause, or start with a restored counter. Only a
// step transition starts a new timer. Exercise the stored representation too.
func TestStageBoundaries(t *testing.T) {
	r := experimentRecord{Experiment: Experiment{
		Started: 1000, Updated: 1000, Stages: []string{"prepare", "train", "eval"},
		Progress: Progress{Step: 1, Value: 3, Total: 12, Unit: "files", State: "运行中"},
	}}
	r.advance(r.Progress, 1000)
	r.advance(Progress{Step: 1, Value: 3, Total: 24, Unit: "shards", State: "运行中"}, 1010)
	r.advance(Progress{Step: 1, Value: 10, Total: 24, Unit: "shards", State: "运行中"}, 1020)
	if r.StageStarts[1] != 1000 || r.StageStart != 1010 || r.EstimatedStage != 1040 {
		t.Fatal("counter baseline and step clock must be independent", r)
	}
	r.advance(Progress{Step: 2, Value: 50, Total: 100, Unit: "epochs", State: "运行中"}, 1040)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored experimentRecord
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	restored.advance(Progress{Step: 2, Value: 55, Total: 100, Unit: "epochs", State: "运行中"}, 1070)
	if restored.EstimatedStage != 1340 || restored.EstimatedFinish != 0 {
		t.Fatal("resumed progress used work from before registration", restored)
	}
	restored.advance(Progress{Step: 3, Total: 5, State: "运行中"}, 1340)
	restored.advance(Progress{Step: 3, Total: 5, Value: 5, State: "已完成"}, 1360)
	if !maps.Equal(restored.StageStarts, map[int]int64{1: 1000, 2: 1040, 3: 1340}) ||
		restored.Updated != 1360 || restored.EstimatedFinish != 0 || restored.EstimatedStage != 0 {
		t.Fatal("lost phase boundaries", restored)
	}
	partial := experimentRecord{Experiment: Experiment{Started: 345, Updated: 345, Progress: Progress{Step: 3}}}
	partial.advance(Progress{Step: 3, State: "运行中"}, 345)
	partial.advance(Progress{Step: 5, State: "运行中"}, 401)
	if !maps.Equal(partial.StageStarts, map[int]int64{3: 345, 5: 401}) {
		t.Fatal("missing steps were invented", partial.StageStarts)
	}
}

func TestLegacyStageHistory(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "host #1.db")
	path := filepath.Join(root, "cache", "stages.json")
	writer, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err = writer.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE experiments (id INTEGER PRIMARY KEY,live INTEGER,payload BLOB);
		INSERT INTO experiments VALUES
		(1,0,'{"started":900}'),
		(2,1,CAST('{"started":1000,"step":1,"stageStart":1000}' AS BLOB)),
		(3,1,CAST('{"started":1100,"step":3,"stageStart":1120}' AS BLOB));`); err != nil {
		t.Fatal(err)
	}
	reader, err := stageSource(source)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if _, err = reader.Exec("UPDATE experiments SET live=0"); err == nil {
		t.Fatal("stage source allowed a write")
	}
	h, err := readStageHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	var cursor int64
	scan := func(wantCursor int64, wantChange bool) {
		t.Helper()
		next, changed, err := h.capture(context.Background(), reader, cursor)
		if err != nil || changed != wantChange || next != wantCursor {
			t.Fatalf("scan cursor=%d changed=%t err=%v", next, changed, err)
		}
		cursor = next
	}
	scan(1, true)
	scan(1, false)
	change := func(stmt string) {
		t.Helper()
		if _, err := writer.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	change(`UPDATE experiments SET payload='{"started":1000,"step":2,"stageStart":1040}' WHERE id=2`)
	scan(1, true)
	change(`UPDATE experiments SET payload='{"started":1000,"step":2,"stageStart":1045}' WHERE id=2`)
	scan(1, false)
	if err := h.save(path); err != nil {
		t.Fatal(err)
	}
	h, err = readStageHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	change(`UPDATE experiments SET live=0,payload='{"started":1000,"step":3,"stageStart":1090}' WHERE id=2`)
	scan(2, true)
	change(`UPDATE experiments SET live=0 WHERE id=3`)
	scan(3, false)
	snapshots := []Experiment{
		{ID: 2, Started: 1000, Updated: 1100, Progress: Progress{Step: 3}},
		{ID: 2, Started: 1000, Updated: 1060, Progress: Progress{Step: 2}},
		{ID: 2, Started: 2000, Updated: 2010, Progress: Progress{Step: 1}},
		{ID: 3, Started: 1100, Updated: 1140, Progress: Progress{Step: 3}},
		{ID: 3, Started: 1100, Updated: 1140, Progress: Progress{Step: 3}, StageStarts: map[int]int64{2: 1110, 3: 1121}},
	}
	h.merge(snapshots)
	for i, want := range []map[int]int64{{1: 1000, 2: 1040, 3: 1090}, {1: 1000, 2: 1040}, nil, {3: 1120}, {2: 1110, 3: 1121}} {
		if !maps.Equal(snapshots[i].StageStarts, want) {
			t.Errorf("snapshot %d: %v want %v", i, snapshots[i].StageStarts, want)
		}
	}
}
