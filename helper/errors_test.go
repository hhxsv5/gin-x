package helper

import "testing"

func TestErrorBranches(t *testing.T) {
	if _, err := ExecShell("exit 3"); err == nil {
		t.Error("expected command failure")
	}
	if FileIsDir("/path/that/does/not/exist/gin-x") {
		t.Error("missing path is not a directory")
	}
	if _, err := Json2String(make(chan int)); err == nil {
		t.Error("expected JSON error")
	}
	if StringToInt64("invalid") != 0 || StringToFloat64("invalid") != 0 {
		t.Error("invalid numbers should return zero")
	}
	if _, err := ParseStringTime("2020-01-01 00:00:00", "Invalid/Timezone"); err == nil {
		t.Error("expected timezone error")
	}
}
