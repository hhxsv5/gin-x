package log

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

var dailyMu sync.Mutex
var dailyOutput *DailyLogWriter

func InitDailyLog(prefix, path string) error {
	dailyMu.Lock()
	defer dailyMu.Unlock()
	d, err := NewDailyLogWriter(prefix, path)
	if err != nil {
		return err
	}
	log.SetOutput(d)
	if dailyOutput != nil {
		_ = dailyOutput.Close()
	}
	dailyOutput = d
	log.SetLevel(log.DebugLevel)
	return nil
}

func entry() *log.Entry {
	_, f, l, ok := runtime.Caller(2)
	if !ok {
		f, l = "", 0
	}
	return log.WithFields(log.Fields{
		"file": f,
		"line": l,
	})
}

func Debug(data ...interface{}) {
	entry().Debug(data...)
}

func Info(data ...interface{}) {
	entry().Info(data...)
}

func Warn(data ...interface{}) {
	entry().Warn(data...)
}

func Error(data ...interface{}) {
	entry().Error(data...)
}

func Fatal(data ...interface{}) {
	entry().Fatal(data...)
}

type DailyLogWriter struct {
	prefix string
	path   string
	file   *os.File
	date   string
	mu     sync.Mutex
	now    func() time.Time
	closed bool
}

func (d *DailyLogWriter) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return 0, os.ErrClosed
	}
	if d.date != d.now().Format("2006-01-02") {
		if err := d.init(); err != nil {
			return 0, err
		}
	}
	return d.file.Write(p)
}

// Close releases the current log file. Writes after Close return an error.
func (d *DailyLogWriter) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	if d.file != nil {
		return d.file.Close()
	}
	return nil
}

// init must be called while holding d.mu, except during construction.
func (d *DailyLogWriter) init() error {
	if len(d.path) == 0 {
		return errors.New("invalid log path")
	}
	if err := os.MkdirAll(d.path, 0777); err != nil {
		return err
	}
	date := d.now().Format("2006-01-02")
	name := date + ".log"
	if d.prefix != "" {
		name = d.prefix + "-" + name
	}
	file, err := os.OpenFile(filepath.Join(d.path, name), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0666)
	if err != nil {
		return err
	}
	old := d.file
	d.file, d.date = file, date
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func NewDailyLogWriter(prefix string, path string) (*DailyLogWriter, error) {
	d := &DailyLogWriter{
		prefix: prefix,
		path:   path,
		now:    time.Now,
	}
	if err := d.init(); err != nil {
		return nil, err
	}
	return d, nil
}
