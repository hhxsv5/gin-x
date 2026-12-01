package middleware

import (
	"bytes"
	"github.com/gin-gonic/gin"
	logrus "github.com/sirupsen/logrus"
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

func TestCorsPreflightAndDomainBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		origin  string
		allowed bool
	}{{"https://eviltest.com", false}, {"https://test.com.attacker.org", false}, {"https://test.com", true}, {"https://api.test.com", true}, {"https://test.com/path", false}} {
		r := gin.New()
		r.Use(Cors())
		r.OPTIONS("/", func(c *gin.Context) { t.Error("preflight reached handler") })
		req := httptest.NewRequest("OPTIONS", "/", nil)
		req.Header.Set("Origin", tt.origin)
		req.Header.Set("Access-Control-Request-Method", "PATCH")
		req.Header.Set("Access-Control-Request-Headers", "authorization, x-custom")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if (w.Header().Get("Access-Control-Allow-Origin") != "") != tt.allowed {
			t.Fatalf("%s: %v", tt.origin, w.Header())
		}
		if tt.allowed && (w.Header().Get("Access-Control-Allow-Headers") != "authorization, x-custom" || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "PATCH")) {
			t.Fatal(w.Header())
		}
		if !strings.Contains(strings.Join(w.Header()["Vary"], ","), "Origin") {
			t.Fatal(w.Header())
		}
	}
}
func TestRecoveryAbortsAndDoesNotLogCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	logger := logrus.StandardLogger()
	previous := logger.Out
	logger.SetOutput(&output)
	defer logger.SetOutput(previous)
	r := gin.New()
	r.Use(Recovery())
	called := false
	r.GET("/", func(c *gin.Context) { panic("failure") }, func(c *gin.Context) { called = true })
	req := httptest.NewRequest("GET", "/?token=secret-query", nil)
	req.Header.Set("Authorization", "Bearer secret-header")
	req.Header.Set("Cookie", "secret-cookie")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if called || w.Code != 200 || !strings.Contains(w.Body.String(), `"code":"500"`) {
		t.Fatalf("called=%v status=%d body=%s", called, w.Code, w.Body.String())
	}
	if strings.Contains(output.String(), "secret-") {
		t.Fatal("sensitive request data was logged")
	}
}

func TestRecoveryPreservesCommittedResponse(t *testing.T) {
	r := gin.New()
	r.Use(Recovery())
	r.GET("/", func(c *gin.Context) {
		c.String(201, "partial")
		panic("after write")
	}, func(c *gin.Context) { t.Error("continued after panic") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 201 || w.Body.String() != "partial" {
		t.Fatalf("got status %d and body %q", w.Code, w.Body.String())
	}
}
