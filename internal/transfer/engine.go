package transfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sync"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
)

// Pause reasons shown in the UI.
const (
	ReasonDisconnected = "Phone disconnected"
	ReasonRestarted    = "App restarted"
)

// ErrUnknownJob is returned for an unknown job ID.
var ErrUnknownJob = errors.New("transfer: unknown job")

// Options configures the engine.
type Options struct {
	ChunkSize int64 // bytes per step; default 32 MiB
	MaxActive int   // jobs interleaved per device; default 3
	DataDir   string
	Now       func() time.Time
	// AfterStep is a test hook called on the worker goroutine after every step.
	AfterStep func(jobID string)
}

type runtimeJob struct {
	Job
	rate           *Rate
	stepping       bool
	cleanupPending bool
	fresh          map[int]bool
}

type worker struct {
	id   string
	wake chan struct{}
	rr   int
}

// Engine runs transfer jobs. One worker per device moves one chunk at a time, rotating over the
// device's first MaxActive runnable jobs.
type Engine struct {
	opts   Options
	lookup func(deviceID string) (Device, bool)
	emit   func([]Snapshot)

	mu          sync.Mutex
	jobs        []*runtimeJob
	history     []Snapshot
	workers     map[string]*worker
	held        bool
	onFinished  []func(Snapshot)
	finishedQ   []Snapshot
	emitDirty   bool
	saveDirty   bool
	stateChange bool
	closed      bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	kick   chan struct{}
	saveMu sync.Mutex
}

// NewEngine loads persisted state from opts.DataDir and starts the engine.
func NewEngine(opts Options, lookup func(string) (Device, bool), emit func([]Snapshot)) (*Engine, error) {
	if opts.ChunkSize <= 0 {
		opts.ChunkSize = 32 << 20
	}
	if opts.MaxActive <= 0 {
		opts.MaxActive = 3
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	jobs, hist, err := loadState(opts.DataDir)
	if err != nil {
		return nil, fmt.Errorf("transfer: loading queue: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{opts: opts, lookup: lookup, emit: emit, history: hist, workers: map[string]*worker{},
		ctx: ctx, cancel: cancel, kick: make(chan struct{}, 1)}
	for _, j := range jobs {
		if j.State == Running {
			j.State, j.Reason = Paused, ReasonRestarted
		}
		rj := &runtimeJob{Job: j, rate: NewRate(3 * time.Second), fresh: map[int]bool{}}
		e.jobs = append(e.jobs, rj)
		e.ensureWorkerLocked(j.Spec.DeviceID)
	}
	e.wg.Add(1)
	go e.background()
	return e, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Enqueue plans and queues a job.
func (e *Engine) Enqueue(ctx context.Context, spec JobSpec) (string, error) {
	if len(spec.Sources) == 0 {
		return "", errors.New("nothing to transfer")
	}
	if spec.Conflict == "" {
		spec.Conflict = KeepBoth
	}
	dev, ok := e.lookup(spec.DeviceID)
	if !ok {
		return "", errors.New("the phone is not connected")
	}
	var items []Item
	var err error
	switch spec.Direction {
	case Download:
		spec.DestDir = filepath.Clean(spec.DestDir)
		if err := mkdirAll(spec.DestDir); err != nil {
			return "", err
		}
		items, err = PlanDownload(ctx, dev, spec)
	case Upload:
		spec.DestDir = path.Clean("/" + spec.DestDir)
		items, err = PlanUpload(ctx, dev, spec)
	default:
		return "", fmt.Errorf("unknown direction %q", spec.Direction)
	}
	if err != nil {
		return "", err
	}
	j := &runtimeJob{Job: Job{ID: newID(), Spec: spec, Title: Title(spec.Sources), State: Queued, Items: items,
		CreatedAt: e.opts.Now()}, rate: NewRate(3 * time.Second), fresh: map[int]bool{}}
	j.recount()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return "", errors.New("transfer engine is closed")
	}
	if e.held {
		j.State = Paused
	}
	e.jobs = append(e.jobs, j)
	e.ensureWorkerLocked(spec.DeviceID)
	e.changedLocked()
	e.wakeLocked(spec.DeviceID)
	e.mu.Unlock()
	return j.ID, nil
}

func (e *Engine) ensureWorkerLocked(dev string) {
	if _, ok := e.workers[dev]; ok || e.closed {
		return
	}
	w := &worker{id: dev, wake: make(chan struct{}, 1)}
	e.workers[dev] = w
	e.wg.Add(1)
	go e.run(w)
}

func (e *Engine) wakeLocked(dev string) {
	if w, ok := e.workers[dev]; ok {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	}
}

func (e *Engine) changedLocked() {
	e.emitDirty, e.saveDirty, e.stateChange = true, true, true
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

func (e *Engine) find(id string) *runtimeJob {
	for _, j := range e.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

func (e *Engine) run(w *worker) {
	defer e.wg.Done()
	for {
		if e.ctx.Err() != nil {
			return
		}
		j := e.pick(w)
		if j == nil {
			select {
			case <-w.wake:
			case <-e.ctx.Done():
				return
			}
			continue
		}
		e.step(j)
		if e.opts.AfterStep != nil {
			e.opts.AfterStep(j.ID)
		}
	}
}

func (e *Engine) pick(w *worker) *runtimeJob {
	e.mu.Lock()
	defer e.mu.Unlock()
	var window []*runtimeJob
	for _, j := range e.jobs {
		if j.Spec.DeviceID != w.id || (j.State != Queued && j.State != Running) {
			continue
		}
		if len(window) < max(1, e.opts.MaxActive) {
			window = append(window, j)
		} else if j.State == Running {
			j.State = Queued // fell out of the active window after a reorder
			e.changedLocked()
		}
	}
	if len(window) == 0 {
		return nil
	}
	for _, j := range window {
		if j.State == Queued {
			j.State = Running
			e.changedLocked()
		}
	}
	j := window[w.rr%len(window)]
	w.rr++
	j.stepping = true
	return j
}

// step runs one chunk (or a batch of small files) of job j.
func (e *Engine) step(j *runtimeJob) {
	var dev Device
	defer func() {
		e.mu.Lock()
		j.stepping = false
		cleanup := j.cleanupPending
		j.cleanupPending = false
		var it Item
		var fresh bool
		if cleanup && j.Cursor < len(j.Items) {
			it, fresh = j.Items[j.Cursor], j.fresh[j.Cursor]
		}
		spec := j.Spec
		e.mu.Unlock()
		if cleanup {
			cleanupItem(context.Background(), dev, spec, it, fresh, partTag(j.ID))
		}
		e.flushFinished()
	}()
	dev, ok := e.lookup(j.Spec.DeviceID)
	if !ok {
		e.pauseDevice(j.Spec.DeviceID)
		return
	}
	e.mu.Lock()
	chunkSize := e.opts.ChunkSize
	e.mu.Unlock()
	var moved int64
	for count := 0; ; count++ {
		e.mu.Lock()
		if j.State != Running {
			e.mu.Unlock()
			return
		}
		idx := j.Cursor
		if idx >= len(j.Items) {
			e.finishLocked(j, Completed, "")
			e.mu.Unlock()
			return
		}
		it := j.Items[idx]
		fresh := j.fresh[idx]
		spec := j.Spec
		e.mu.Unlock()

		if it.Skipped || it.State == Completed {
			e.mu.Lock()
			j.Cursor++
			e.mu.Unlock()
			continue
		}
		budget := chunkSize - moved
		if moved > 0 && (count >= 256 || (!it.IsDir && it.Size-it.Done > budget)) {
			return // the next file starts a fresh step
		}
		before := it
		var done bool
		var err error
		if spec.Direction == Download {
			done, err = downloadStep(e.ctx, dev, spec, &it, budget, fresh, partTag(j.ID))
		} else {
			done, err = uploadStep(e.ctx, dev, spec, &it, budget, chunkSize, fresh)
		}
		delta := it.Done - before.Done
		now := e.opts.Now()
		e.mu.Lock()
		if err == nil {
			j.fresh[idx] = true
		}
		if it.Size != before.Size {
			j.BytesTotal += it.Size - before.Size
		}
		j.BytesDone += delta
		if delta > 0 {
			j.rate.Add(now, delta)
		}
		if done {
			it.State = Completed
			if !it.IsDir {
				j.FilesDone++
			}
			j.Cursor++
		}
		j.Items[idx] = it
		e.emitDirty, e.saveDirty = true, true
		if err == nil && j.State == Running && j.Cursor >= len(j.Items) {
			e.finishLocked(j, Completed, "")
			e.mu.Unlock()
			return
		}
		e.mu.Unlock()
		if err != nil {
			e.handleErr(j, err)
			return
		}
		if delta > 0 {
			moved += delta
		}
		if !done || moved >= chunkSize {
			return
		}
	}
}

func (e *Engine) handleErr(j *runtimeJob, err error) {
	if errors.Is(err, mtp.ErrDisconnected) {
		e.pauseDevice(j.Spec.DeviceID)
		return
	}
	if e.ctx.Err() != nil {
		return // shutting down; the job resumes after restart
	}
	e.mu.Lock()
	if j.State == Running {
		if j.Cursor < len(j.Items) {
			j.Items[j.Cursor].State = Failed
		}
		e.finishLocked(j, Failed, describe(err))
	}
	e.mu.Unlock()
}

// pauseDevice pauses all queued/running jobs of a device because it is gone.
func (e *Engine) pauseDevice(dev string) {
	e.mu.Lock()
	for _, j := range e.jobs {
		if j.Spec.DeviceID != dev {
			continue
		}
		// Handles from this connection mean nothing after a reconnect, whatever state the job is in.
		j.fresh = map[int]bool{}
		if j.State == Running || j.State == Queued {
			j.State, j.Reason = Paused, ReasonDisconnected
			j.rate.Reset()
		}
	}
	e.changedLocked()
	e.mu.Unlock()
}

// finishLocked ends a job. Completed and canceled jobs move to history; failed jobs stay for retry.
func (e *Engine) finishLocked(j *runtimeJob, st State, reason string) {
	now := e.opts.Now()
	j.State, j.Reason = st, reason
	if st == Completed || st == Canceled {
		j.FinishedAt = &now
		for i, x := range e.jobs {
			if x == j {
				e.jobs = append(e.jobs[:i], e.jobs[i+1:]...)
				break
			}
		}
		snap := e.snapshotLocked(j, now)
		snap.Files = fileRecords(j.Items)
		e.history = append([]Snapshot{snap}, e.history...)
		if len(e.history) > maxHistory {
			e.history = e.history[:maxHistory]
		}
	}
	e.finishedQ = append(e.finishedQ, e.snapshotLocked(j, now))
	e.changedLocked()
}

func (e *Engine) flushFinished() {
	e.mu.Lock()
	q := e.finishedQ
	e.finishedQ = nil
	cbs := append([]func(Snapshot){}, e.onFinished...)
	e.mu.Unlock()
	for _, s := range q {
		for _, cb := range cbs {
			cb(s)
		}
	}
}

func (e *Engine) snapshotLocked(j *runtimeJob, now time.Time) Snapshot {
	s := Snapshot{ID: j.ID, Spec: j.Spec, Title: j.Title, State: j.State, Reason: j.Reason, BytesTotal: j.BytesTotal,
		BytesDone: j.BytesDone, FilesTotal: j.FilesTotal, FilesDone: j.FilesDone, CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt, ETASeconds: -1}
	if j.State == Running {
		s.SpeedBps = j.rate.BytesPerSec(now)
		s.ETASeconds = ETA(j.BytesTotal-j.BytesDone, s.SpeedBps)
	}
	if j.Cursor < len(j.Items) {
		s.Current = path.Base(filepath.ToSlash(j.Items[j.Cursor].Src))
	}
	return s
}

// Jobs returns unfinished and failed jobs in queue order.
func (e *Engine) Jobs() []Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.opts.Now()
	out := make([]Snapshot, 0, len(e.jobs))
	for _, j := range e.jobs {
		out = append(out, e.snapshotLocked(j, now))
	}
	return out
}

// History returns finished jobs, newest first.
func (e *Engine) History() []Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Snapshot(nil), e.history...)
}

// ClearHistory forgets finished jobs.
func (e *Engine) ClearHistory() error {
	e.mu.Lock()
	e.history = nil
	e.changedLocked()
	e.mu.Unlock()
	return nil
}

// OnFinished registers a callback for jobs that completed, failed or were canceled.
func (e *Engine) OnFinished(fn func(Snapshot)) {
	e.mu.Lock()
	e.onFinished = append(e.onFinished, fn)
	e.mu.Unlock()
}

// Pause pauses a queued or running job at the next chunk boundary.
func (e *Engine) Pause(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	if j.State == Queued || j.State == Running {
		j.State, j.Reason = Paused, ""
		j.rate.Reset()
		e.changedLocked()
	}
	return nil
}

// Resume resumes a paused job.
func (e *Engine) Resume(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	if j.State == Paused {
		if j.Reason != "" {
			j.fresh = map[int]bool{}
		}
		j.State, j.Reason = Queued, ""
		e.ensureWorkerLocked(j.Spec.DeviceID)
		e.changedLocked()
		e.wakeLocked(j.Spec.DeviceID)
	}
	return nil
}

// Retry requeues a failed job from where it stopped.
func (e *Engine) Retry(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	if j.State != Failed {
		return nil
	}
	if j.Cursor < len(j.Items) {
		j.Items[j.Cursor].State = Queued
	}
	j.fresh = map[int]bool{}
	j.State, j.Reason, j.FinishedAt = Queued, "", nil
	e.ensureWorkerLocked(j.Spec.DeviceID)
	e.changedLocked()
	e.wakeLocked(j.Spec.DeviceID)
	return nil
}

// Cancel stops a job and removes its partial file.
func (e *Engine) Cancel(id string) error {
	e.mu.Lock()
	j := e.find(id)
	if j == nil {
		e.mu.Unlock()
		return ErrUnknownJob
	}
	var it Item
	hasItem := j.Cursor < len(j.Items)
	fresh := false
	if hasItem {
		it, fresh = j.Items[j.Cursor], j.fresh[j.Cursor]
	}
	stepping := j.stepping
	if stepping {
		j.cleanupPending = true
	}
	spec := j.Spec
	e.finishLocked(j, Canceled, "")
	e.mu.Unlock()
	e.flushFinished()
	if !stepping && hasItem {
		dev, _ := e.lookup(spec.DeviceID)
		go cleanupItem(context.Background(), dev, spec, it, fresh, partTag(id))
	}
	return nil
}

// MoveTo moves a job to position index in the queue.
func (e *Engine) MoveTo(id string, index int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	from := -1
	for i, j := range e.jobs {
		if j.ID == id {
			from = i
		}
	}
	if from < 0 {
		return ErrUnknownJob
	}
	j := e.jobs[from]
	e.jobs = append(e.jobs[:from], e.jobs[from+1:]...)
	index = max(0, min(index, len(e.jobs)))
	e.jobs = append(e.jobs[:index], append([]*runtimeJob{j}, e.jobs[index:]...)...)
	e.changedLocked()
	return nil
}

// Configure changes the chunk size and the number of interleaved jobs per device.
func (e *Engine) Configure(chunkSize int64, maxActive int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if chunkSize > 0 {
		e.opts.ChunkSize = chunkSize
	}
	if maxActive > 0 {
		e.opts.MaxActive = maxActive
	}
}

// PauseAll pauses every job; jobs enqueued afterwards start paused until ResumeAll.
func (e *Engine) PauseAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	for _, j := range e.jobs {
		if j.State == Queued || j.State == Running {
			j.State, j.Reason = Paused, ""
			j.rate.Reset()
		}
	}
	e.changedLocked()
}

// ResumeAll resumes every paused job.
func (e *Engine) ResumeAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = false
	for _, j := range e.jobs {
		if j.State == Paused {
			if j.Reason != "" {
				j.fresh = map[int]bool{}
			}
			j.State, j.Reason = Queued, ""
			e.ensureWorkerLocked(j.Spec.DeviceID)
			e.wakeLocked(j.Spec.DeviceID)
		}
	}
	e.changedLocked()
}

// DeviceAttached resumes jobs that paused because this device went away.
func (e *Engine) DeviceAttached(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, j := range e.jobs {
		if j.Spec.DeviceID == id && j.State == Paused && j.Reason == ReasonDisconnected {
			j.State, j.Reason = Queued, ""
			j.fresh = map[int]bool{}
		}
	}
	e.ensureWorkerLocked(id)
	e.changedLocked()
	e.wakeLocked(id)
}

// DeviceDetached pauses the device's jobs.
func (e *Engine) DeviceDetached(id string) { e.pauseDevice(id) }

// background emits snapshots (throttled to 10/s) and persists state.
func (e *Engine) background() {
	defer e.wg.Done()
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	var lastSave time.Time
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
		case <-e.kick:
		}
		e.mu.Lock()
		doEmit := e.emitDirty
		e.emitDirty = false
		doSave := e.saveDirty && (e.stateChange || time.Since(lastSave) > e.progressSaveInterval())
		if doSave {
			e.saveDirty, e.stateChange = false, false
		}
		e.mu.Unlock()
		if doEmit && e.emit != nil {
			e.emit(e.Jobs())
		}
		if doSave {
			_ = e.save()
			lastSave = time.Now()
		}
	}
}

func (e *Engine) progressSaveInterval() time.Duration {
	n := 0
	for _, j := range e.jobs {
		n += len(j.Items)
	}
	return 2*time.Second + time.Duration(n/1000)*time.Second
}

func (e *Engine) save() error {
	if e.opts.DataDir == "" {
		return nil
	}
	e.mu.Lock()
	doc := queueDoc{Version: 1}
	for _, j := range e.jobs {
		jj := j.Job
		jj.Items = append([]Item(nil), j.Items...)
		doc.Jobs = append(doc.Jobs, jj)
	}
	hist := append([]Snapshot(nil), e.history...)
	e.mu.Unlock()
	e.saveMu.Lock()
	defer e.saveMu.Unlock()
	if err := writeJSON(filepath.Join(e.opts.DataDir, queueFile), doc); err != nil {
		return err
	}
	return writeJSON(filepath.Join(e.opts.DataDir, historyFile), hist)
}

// Close stops the workers after their current chunk and saves the queue.
func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	e.mu.Unlock()
	e.cancel()
	e.wg.Wait()
	return e.save()
}

// partTag shortens a job ID for use in part-file names.
func partTag(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func fileRecords(items []Item) []FileRecord {
	var out []FileRecord
	for _, it := range items {
		if it.IsDir {
			continue
		}
		if len(out) == maxHistoryFiles {
			break
		}
		st := it.State
		if st == "" {
			st = Canceled
		}
		out = append(out, FileRecord{Name: path.Base(filepath.ToSlash(it.Dst)), Path: it.Dst, Size: it.Size, State: st, Skipped: it.Skipped})
	}
	return out
}
