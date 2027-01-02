package service

import (
	"math"
	"slices"
	"sync"
)

// BoardEstimator observes distinct reporter snapshots, not browser poll times.
// The host and a companion backed by an older host use the same projection.
type BoardEstimator struct {
	mu      sync.Mutex
	live    map[int64]*observedRate
	History *StageHistory
}

type observedRate struct {
	started, updated, seq int64
	step                  int
	unit                  string
	at, count             int64
	work, seconds         float64
	stageEnd              int64
}

const reportTimeout = 90

func (rate *observedRate) observe(run *Experiment) {
	if rate.started == run.Started && (run.Updated < rate.updated || run.Seq < rate.seq) {
		return // an older poll finished after a newer one
	}
	if rate.at == 0 || run.Started != rate.started || run.Step != rate.step ||
		run.Unit != rate.unit || run.Value < rate.count || run.Updated-rate.updated > reportTimeout {
		*rate = observedRate{
			started: run.Started, step: run.Step, unit: run.Unit, at: run.Updated,
			count: run.Value, stageEnd: run.EstimatedStage,
		}
	}
	rate.updated, rate.seq = run.Updated, run.Seq
	if run.Updated > rate.at && run.Value > rate.count {
		// Smooth work and time separately like tqdm. A heartbeat with no
		// progress belongs to the next interval, not a zero-speed sample.
		const alpha = 0.3
		rate.work = (1-alpha)*rate.work + alpha*float64(run.Value-rate.count)
		rate.seconds = (1-alpha)*rate.seconds + alpha*float64(run.Updated-rate.at)
		rate.at, rate.count = run.Updated, run.Value
	}
	if run.Total <= run.Value {
		rate.stageEnd = 0
	} else if rate.work > 0 {
		perUnit := rate.seconds / rate.work
		rate.stageEnd = completionTime(rate.at, float64(run.Total-run.Value)*perUnit)
	} else if rate.stageEnd == 0 && run.EstimatedStage > run.Updated {
		// A panel opened mid-run can use the host's counter baseline immediately.
		rate.stageEnd = run.EstimatedStage
	}
	run.EstimatedStage = rate.stageEnd
}

func completionTime(at int64, seconds float64) int64 {
	seconds = math.Ceil(seconds)
	if !(seconds > 0 && seconds <= float64(lastCalendarSecond-at)) {
		return 0
	}
	return at + int64(seconds)
}

// Compare only successfully completed runs of the same workload. The API
// supplies newest runs first. A median limits the influence of a stalled run.
func previousDuration(run *Experiment, runs []Experiment) int64 {
	var durations []int64
	for i := range runs {
		old := &runs[i]
		if old.State != "已完成" || old.Container != run.Container || old.Name != run.Name ||
			old.Cwd != run.Cwd || old.Started <= 0 || old.Updated <= old.Started ||
			old.Updated > run.Started || !slices.Equal(old.Stages, run.Stages) {
			continue
		}
		durations = append(durations, old.Updated-old.Started)
		if len(durations) == 5 {
			break
		}
	}
	if len(durations) == 0 {
		return 0
	}
	slices.Sort(durations)
	mid := len(durations) / 2
	return (durations[mid] + durations[(len(durations)-1)/2]) / 2
}

func projectFinish(run *Experiment, runs []Experiment, rate *observedRate) {
	run.EstimatedFinish, run.EstimateSource = 0, ""
	if run.EstimatedStage <= run.ServerTime {
		run.EstimatedStage = 0
	}
	if run.ETASeconds > 0 && run.ETASeconds <= lastCalendarSecond-run.Updated && run.Updated+run.ETASeconds > run.ServerTime {
		run.EstimatedFinish, run.EstimateSource = run.Updated+run.ETASeconds, "reporter"
		if run.Step == len(run.Stages) {
			run.EstimatedStage = run.EstimatedFinish
		} else if run.EstimatedStage > run.EstimatedFinish {
			run.EstimatedStage = 0
		}
		return
	}
	if run.Step < 1 || run.Step > len(run.Stages) {
		return
	}
	left := len(run.Stages) - run.Step
	if left == 0 && run.EstimatedStage != 0 {
		run.EstimatedFinish, run.EstimateSource = run.EstimatedStage, "rate"
		return
	}
	if run.Total > 0 && run.Total == run.Value && left == 0 {
		return
	}
	history := previousDuration(run, runs)
	if history > 0 && history <= lastCalendarSecond-run.Started {
		finish := run.Started + history
		if finish > run.ServerTime && finish > run.EstimatedStage {
			run.EstimatedFinish, run.EstimateSource = finish, "history"
			return
		}
	}
	if left > 0 && run.EstimatedStage > run.Updated && run.Total > run.Value && run.Value > 0 {
		// This is only a rough projection when the future steps have unknown
		// work. Keep the stage ETA distinct and disclose the assumption in UI.
		// The stage deadline is rounded up to a whole second. For fast jobs
		// close to the end, multiplying that rounding error by total work can
		// turn a one-second step into minutes. Prefer the unrounded rate.
		perUnit := float64(run.EstimatedStage-rate.at) / float64(run.Total-run.Value)
		if rate.work > 0 {
			perUnit = rate.seconds / rate.work
		}
		stageDuration := perUnit * float64(run.Total)
		finish := completionTime(run.EstimatedStage, float64(left)*stageDuration)
		if finish > run.ServerTime {
			run.EstimatedFinish, run.EstimateSource = finish, "stages"
		}
	}
}

func (board *BoardEstimator) Apply(runs []Experiment) {
	if board.History != nil {
		board.History.merge(runs)
	}
	board.mu.Lock()
	defer board.mu.Unlock()
	live := make(map[int64]*observedRate)
	for i := range runs {
		run := &runs[i]
		if run.State != "运行中" || run.ServerTime-run.Updated > reportTimeout {
			run.EstimatedFinish, run.EstimatedStage, run.EstimateSource = 0, 0, ""
			continue
		}
		rate := board.live[run.ID]
		if rate == nil {
			rate = &observedRate{}
		}
		rate.observe(run)
		live[run.ID] = rate
		projectFinish(run, runs, rate)
	}
	board.live = live
}
