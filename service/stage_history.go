package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A 1.3 host retains only the current stage baseline. Record each distinct
// boundary in the companion even when no browser is polling the board.
type StageHistory struct {
	mu      sync.RWMutex
	entries map[int64]stageEntry
}

type stageEntry struct {
	Started int64         `json:"started"`
	Starts  map[int]int64 `json:"starts"`
}

func (h *StageHistory) merge(runs []Experiment) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for i := range runs {
		run := &runs[i]
		entry, ok := h.entries[run.ID]
		if !ok || entry.Started != run.Started || run.StageStarts != nil {
			continue
		}
		// Copy only timestamps present in this authorized snapshot. Never
		// expose a new step through an older, still in-flight response.
		run.StageStarts = make(map[int]int64)
		for step, at := range entry.Starts {
			if step <= run.Step && at >= run.Started && at <= run.Updated {
				run.StageStarts[step] = at
			}
		}
	}
}

func readStageHistory(path string) (*StageHistory, error) {
	h := &StageHistory{entries: make(map[int64]stageEntry)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &h.entries); err != nil {
		return nil, err
	}
	if h.entries == nil {
		return nil, errors.New("invalid stage history")
	}
	return h, nil
}

func (h *StageHistory) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".stages-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(h.entries)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func stageSource(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := &url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro&_pragma=query_only(1)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// The poller is the sole writer. Read only timing fields. Scan history on
// startup. Keep the oldest active ID in the next scan to pick up a final
// step reported in the same request as completion.
func (h *StageHistory) capture(ctx context.Context, db *sql.DB, lastID int64) (int64, bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, live, json_extract(CAST(payload AS TEXT), '$.started'),
		json_extract(CAST(payload AS TEXT), '$.step'), json_extract(CAST(payload AS TEXT), '$.stageStart')
		FROM experiments WHERE id>? AND json_valid(CAST(payload AS TEXT)) ORDER BY id`, lastID)
	if err != nil {
		return lastID, false, err
	}
	defer rows.Close()
	// Do not block the board if the host is busy checkpointing its WAL.
	type boundary struct {
		id, started, at int64
		step            int
	}
	var pending []boundary
	seenActive := false
	for rows.Next() {
		var id int64
		var live bool
		var started, step, at sql.NullInt64
		if err := rows.Scan(&id, &live, &started, &step, &at); err != nil {
			return lastID, false, err
		}
		seenActive = seenActive || live
		if !seenActive {
			lastID = id
		}
		if started.Int64 <= 0 || step.Int64 < 1 || step.Int64 > 50 {
			continue
		}
		if step.Int64 == 1 {
			at.Int64 = started.Int64
		}
		if at.Int64 >= started.Int64 {
			pending = append(pending, boundary{id: id, started: started.Int64, at: at.Int64, step: int(step.Int64)})
		}
	}
	if err := rows.Err(); err != nil {
		return lastID, false, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	changed := false
	for _, point := range pending {
		entry := h.entries[point.id]
		if entry.Started != point.started || entry.Starts == nil {
			entry = stageEntry{Started: point.started, Starts: make(map[int]int64)}
			h.entries[point.id] = entry
		}
		if _, known := entry.Starts[point.step]; !known {
			entry.Starts[point.step] = point.at
			changed = true
		}
	}
	return lastID, changed, nil
}

func StartStageHistory(source, path string) (*StageHistory, func()) {
	noop := func() {}
	if source == "" {
		return nil, noop
	}
	history, err := readStageHistory(path)
	if err != nil {
		log.Printf("读取阶段计时失败: %v", err)
		return nil, noop
	}
	db, err := stageSource(source)
	if err != nil {
		log.Printf("打开阶段计时源失败: %v", err)
		return nil, noop
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer db.Close()
		var lastID int64
		dirty, failed := false, false
		for {
			check, stop := context.WithTimeout(ctx, time.Second)
			next, changed, err := history.capture(check, db, lastID)
			stop()
			dirty = dirty || changed
			if err == nil {
				lastID = next
				if dirty {
					err = history.save(path)
					dirty = err != nil
				}
			}
			if err != nil && !failed && ctx.Err() == nil {
				log.Printf("阶段计时暂不可用: %v", err)
			}
			failed = err != nil
			delay := 2 * time.Second
			if failed {
				delay = 30 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
	return history, func() { cancel(); <-done }
}
