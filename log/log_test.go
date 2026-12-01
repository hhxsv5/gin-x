package log

import (
	"bytes"
	logrus "github.com/sirupsen/logrus"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyLogWriter(t *testing.T) {
	root, err := ioutil.TempDir("", "gin-x-log-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "logs")
	w, err := NewDailyLogWriter("app", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer w.file.Close()
	if _, err = w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	b, err := ioutil.ReadFile(filepath.Join(dir, "app-"+time.Now().Format("2006-01-02")+".log"))
	if err != nil || string(b) != "hello" {
		t.Fatalf("%q %v", b, err)
	}
}
func TestDailyLogWriterInvalidPath(t *testing.T) {
	if _, err := NewDailyLogWriter("", ""); err == nil {
		t.Fatal("expected error")
	}
	root, err := ioutil.TempDir("", "gin-x-log-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	f := filepath.Join(root, "file")
	if err := ioutil.WriteFile(f, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDailyLogWriter("", f); err == nil {
		t.Fatal("expected error")
	}
}

func TestLogArguments(t *testing.T) {
	var b bytes.Buffer
	logger := logrus.StandardLogger()
	oldOut, oldLevel := logger.Out, logger.Level
	defer func() { logger.SetOutput(oldOut); logger.SetLevel(oldLevel) }()
	logger.SetOutput(&b)
	logger.SetLevel(logrus.DebugLevel)
	Debug("one", "two")
	Info("one", "two")
	Warn("one", "two")
	Error("one", "two")
	if strings.Count(b.String(), "onetwo") != 4 || strings.Contains(b.String(), "[one two]") {
		t.Fatal(b.String())
	}
}

func TestDailyLogRotationAndClose(t *testing.T) {
	dir, err := ioutil.TempDir("", "gin-x-rotate-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	w, err := NewDailyLogWriter("app", dir)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local)
	w.now = func() time.Time { return first }
	if _, err = w.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	w.now = func() time.Time { return first.Add(24 * time.Hour) }
	if _, err = w.Write([]byte("second")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"app-2020-01-01.log": "first", "app-2020-01-02.log": "second"} {
		b, err := ioutil.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("x")); err == nil {
		t.Fatal("write after close should fail")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}
