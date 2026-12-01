package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		origin, method, allow string
		status                int
	}{{"http://localhost:3000", "GET", "http://localhost:3000", 204}, {"https://api.test.com", "GET", "https://api.test.com", 204}, {"https://example.org", "GET", "", 204}, {"http://[invalid", "GET", "", 204}, {"http://127.0.0.1", "OPTIONS", "http://127.0.0.1", 200}}
	for _, tt := range tests {
		t.Run(tt.origin+tt.method, func(t *testing.T) {
			r := gin.New()
			r.Use(Cors())
			r.Any("/", func(c *gin.Context) { c.Status(204) })
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/", nil)
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("Token", "x")
			r.ServeHTTP(w, req)
			if w.Code != tt.status || w.Header().Get("Access-Control-Allow-Origin") != tt.allow {
				t.Fatalf("%d %v", w.Code, w.Header())
			}
			if tt.allow != "" && (!strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Token") || w.Header().Get("Access-Control-Allow-Credentials") != "true") {
				t.Fatal(w.Header())
			}
		})
	}
}
func TestRecovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Recovery())
	r.GET("/", func(*gin.Context) { panic("oops") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"code":"500"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestStackHelpers(t *testing.T) {
	if string(source([][]byte{[]byte("  hello  ")}, 1)) != "hello" || string(source(nil, 1)) != "???" || string(function(0)) != "???" || len(stack(0)) == 0 {
		t.Fatal("unexpected stack helper result")
	}
}
