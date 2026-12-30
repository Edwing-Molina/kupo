// Package wallet implementa adaptadores de infraestructura para Apple Wallet, Google Wallet y despacho acotado.
package wallet

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	// DefaultDispatcherWorkers es el número de workers concurrentes del dispatcher acotado (ADR 0008).
	DefaultDispatcherWorkers = 5
	// DefaultDispatcherQueueSize es la capacidad máxima en memoria anti-OOM (ADR 0008).
	DefaultDispatcherQueueSize = 256
	// DefaultTaskTimeout es el timeout máximo por tarea de sincronización/push (RNF11).
	DefaultTaskTimeout = 5 * time.Second
)

type dispatchJob struct {
	name string
	fn   func(ctx context.Context)
}

// BoundedDispatcher ejecuta tareas push de Wallet de forma asíncrona, acotada en memoria y drenable en shutdown.
type BoundedDispatcher struct {
	jobs        chan dispatchJob
	taskTimeout time.Duration
	logger      *slog.Logger
	wg          sync.WaitGroup
	mu          sync.RWMutex
	closed      bool
}

// NewBoundedDispatcher inicializa el worker pool acotado para actualizaciones Wallet (RF18).
func NewBoundedDispatcher(workers, queueSize int, taskTimeout time.Duration, logger *slog.Logger) *BoundedDispatcher {
	if workers <= 0 {
		workers = DefaultDispatcherWorkers
	}
	if queueSize <= 0 {
		queueSize = DefaultDispatcherQueueSize
	}
	if taskTimeout <= 0 {
		taskTimeout = DefaultTaskTimeout
	}

	d := &BoundedDispatcher{
		jobs:        make(chan dispatchJob, queueSize),
		taskTimeout: taskTimeout,
		logger:      logger,
	}

	for range workers {
		d.wg.Add(1)
		go d.worker()
	}
	return d
}

// Enqueue encola una tarea no bloqueante. Si la cola está llena o cerrada, descarta con warning anti-OOM.
func (d *BoundedDispatcher) Enqueue(name string, fn func(ctx context.Context)) bool {
	if fn == nil {
		return false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.closed {
		return false
	}
	select {
	case d.jobs <- dispatchJob{name: name, fn: fn}:
		return true
	default:
		if d.logger != nil {
			d.logger.Warn("wallet dispatcher queue full; dropping task under backpressure", "task", name)
		}
		return false
	}
}

// Shutdown cierra la admisión de tareas y espera el drenado hasta que termine o expire ctx.
func (d *BoundedDispatcher) Shutdown(ctx context.Context) error {
	d.mu.Lock()
	if !d.closed {
		d.closed = true
		close(d.jobs)
	}
	d.mu.Unlock()

	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *BoundedDispatcher) worker() {
	defer d.wg.Done()
	for job := range d.jobs {
		d.runJob(job)
	}
}

func (d *BoundedDispatcher) runJob(job dispatchJob) {
	ctx, cancel := context.WithTimeout(context.Background(), d.taskTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil && d.logger != nil {
			d.logger.Error("wallet dispatcher task panicked", "task", job.name, "panic", r)
		}
	}()
	job.fn(ctx)
}
