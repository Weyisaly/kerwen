package cron

import (
	"errors"
	"log"
	"sync"
	"time"

	"gorm.io/gorm"
)

var ErrJobNotFound = errors.New("cron job not found")

// DefaultManager is set by the service bootstrap for authenticated admin routes.
var DefaultManager *Manager

// Job is a single scheduled task with a name, interval, and function to run.
type Job struct {
	Name      string
	Interval  time.Duration
	Fn        func(db *gorm.DB) error
	Enabled   bool
	nextRun   time.Time
	lastRun   time.Time
	lastError error
	mu        sync.Mutex
}

// Manager runs cron jobs on their intervals.
type Manager struct {
	jobs    []*Job
	db      *gorm.DB
	stop    chan struct{}
	running bool
	mu      sync.Mutex
}

// NewManager creates a new cron manager.
func NewManager(db *gorm.DB) *Manager {
	m := &Manager{
		jobs: make([]*Job, 0),
		db:   db,
		stop: make(chan struct{}),
	}
	DefaultManager = m
	return m
}

// Register adds a job to the manager.
func (m *Manager) Register(job *Job) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job.nextRun = time.Now().Add(job.Interval)
	m.jobs = append(m.jobs, job)
}

// Start runs all enabled registered jobs on their intervals.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.mu.Unlock()

	for _, job := range m.jobs {
		go m.runLoop(job)
	}
	log.Printf("cron manager started with %d job(s)", len(m.jobs))
}

// Stop halts all cron jobs.
func (m *Manager) Stop() {
	close(m.stop)
	m.mu.Lock()
	m.running = false
	m.mu.Unlock()
}

func (m *Manager) runLoop(job *Job) {
	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()

	// Execute immediately on start
	job.mu.Lock()
	enabled := job.Enabled
	job.mu.Unlock()
	if enabled {
		job.execute(m.db)
	}

	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			job.mu.Lock()
			enabled := job.Enabled
			job.mu.Unlock()
			if enabled {
				job.execute(m.db)
			}
		}
	}
}

// SetEnabled changes a registered job's runtime state.
func (m *Manager) SetEnabled(name string, enabled bool) error {
	job := m.findJob(name)
	if job == nil {
		return ErrJobNotFound
	}
	job.mu.Lock()
	job.Enabled = enabled
	if enabled && job.nextRun.Before(time.Now()) {
		job.nextRun = time.Now().Add(job.Interval)
	}
	job.mu.Unlock()
	return nil
}

// RunNow executes a registered job synchronously and returns its error.
func (m *Manager) RunNow(name string) error {
	job := m.findJob(name)
	if job == nil {
		return ErrJobNotFound
	}
	job.execute(m.db)
	job.mu.Lock()
	err := job.lastError
	job.mu.Unlock()
	return err
}

func (m *Manager) findJob(name string) *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, job := range m.jobs {
		if job.Name == name {
			return job
		}
	}
	return nil
}

func (j *Job) execute(db *gorm.DB) {
	j.mu.Lock()
	defer j.mu.Unlock()

	start := time.Now()
	err := j.Fn(db)
	j.lastRun = start
	j.lastError = err
	if err != nil {
		log.Printf("cron job %q failed: %v", j.Name, err)
	} else {
		log.Printf("cron job %q completed in %v", j.Name, time.Since(start))
	}
	j.nextRun = time.Now().Add(j.Interval)
}

// GetStatus returns status information for all jobs.
func (m *Manager) GetStatus() []map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()

	status := make([]map[string]any, 0, len(m.jobs))
	for _, job := range m.jobs {
		job.mu.Lock()
		status = append(status, map[string]any{
			"name":       job.Name,
			"enabled":    job.Enabled,
			"interval":   job.Interval.String(),
			"next_run":   job.nextRun,
			"last_run":   job.lastRun,
			"last_error": job.lastError,
		})
		job.mu.Unlock()
	}
	return status
}
