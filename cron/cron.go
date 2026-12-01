package cron

import (
	"github.com/robfig/cron"
)

type Job interface {
	cron.Job
	Frequency() string
}

type Manager struct {
	cron *cron.Cron
}

func NewManager() *Manager {
	c := cron.New()
	return &Manager{c}
}

func (m *Manager) Register(jobs ...Job) error {
	schedules := make([]cron.Schedule, len(jobs))
	for i, job := range jobs {
		schedule, err := cron.Parse(job.Frequency())
		if err != nil {
			return err
		}
		schedules[i] = schedule
	}
	for i, job := range jobs {
		m.cron.Schedule(schedules[i], job)
	}
	return nil
}

func (m *Manager) RegisterFunc(frequency string, cmd func()) error {
	return m.cron.AddFunc(frequency, cmd)
}

func (m *Manager) Start() {
	m.cron.Start()
}

func (m *Manager) Stop() {
	m.cron.Stop()
}

func (m *Manager) Entries() []*cron.Entry {
	return m.cron.Entries()
}
