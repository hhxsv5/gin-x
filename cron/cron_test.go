package cron

import "testing"

type testJob struct{}

func (testJob) Run()              {}
func (testJob) Frequency() string { return "0 * * * * *" }
func TestManager(t *testing.T) {
	m := NewManager()
	m.Register(testJob{})
	m.RegisterFunc("0 * * * * *", func() {})
	m.RegisterFunc("invalid", func() {})
	if got := len(m.Entries()); got != 2 {
		t.Fatalf("got %d entries", got)
	}
	m.Start()
	m.Stop()
}
