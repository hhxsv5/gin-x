package cron

import "testing"

type testJob struct{}

func (testJob) Run()              {}
func (testJob) Frequency() string { return "0 * * * * *" }
func TestManager(t *testing.T) {
	m := NewManager()
	if err := m.Register(testJob{}); err != nil {
		t.Fatal(err)
	}
	if err := m.RegisterFunc("0 * * * * *", func() {}); err != nil {
		t.Fatal(err)
	}
	if err := m.RegisterFunc("invalid", func() {}); err == nil {
		t.Fatal("expected invalid schedule error")
	}
	if got := len(m.Entries()); got != 2 {
		t.Fatalf("got %d entries", got)
	}
	m.Start()
	m.Stop()
}

type invalidJob struct{ testJob }

func (invalidJob) Frequency() string { return "invalid" }

func TestRegisterValidatesWholeBatchBeforeScheduling(t *testing.T) {
	m := NewManager()
	if err := m.Register(testJob{}); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(testJob{}, invalidJob{}, testJob{}); err == nil {
		t.Fatal("expected invalid frequency")
	}
	if n := len(m.Entries()); n != 1 {
		t.Fatalf("failed registration left %d jobs, want 1", n)
	}
	if err := m.Register(testJob{}, testJob{}, testJob{}); err != nil {
		t.Fatal(err)
	}
	if n := len(m.Entries()); n != 4 {
		t.Fatalf("retry left %d jobs, want 4", n)
	}
}
