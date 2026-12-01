package pager

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParsePager(t *testing.T) {
	tests := []struct {
		query, form  string
		start, limit uint64
	}{
		{"", "", 0, 20}, {"page=18446744073709551615&page_size=100", "", ^uint64(0), 100}, {"page=3&page_size=10", "", 20, 10},
		{"page=0&page_size=0", "", 0, 20}, {"page=bad&page_size=bad", "", 0, 20},
		{"page=2&page_size=101", "", 100, 100}, {"", "page=4&page_size=5", 15, 5},
		{"page=2&page_size=3", "page=4&page_size=5", 3, 3},
	}
	for _, tt := range tests {
		t.Run(tt.query+"/"+tt.form, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/?"+tt.query, strings.NewReader(tt.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			start, limit := ParsePager(c)
			if start != tt.start || limit != tt.limit {
				t.Fatalf("got (%d,%d), want (%d,%d)", start, limit, tt.start, tt.limit)
			}
		})
	}
}
func TestBuildPager(t *testing.T) {
	p := BuildPager([]string{"a"}, 9)
	if p["total"] != 9 || p["list"].([]string)[0] != "a" {
		t.Fatal(p)
	}
}
