package router

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

type testController struct {
	Get   func(*gin.Context) `request:"get /hello"`
	Post  func(*gin.Context) `request:"POST /hello"`
	Skip  func(*gin.Context) `request:"-"`
	Bad   func(*gin.Context) `request:"INVALID /bad"`
	Other string
}

func (testController) NewController() Controller { return testController{} }
func TestRegisterControllers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	sr := NewSlimRouter(e)
	sr.Use(func(c *gin.Context) { c.Header("X-Global", "yes"); c.Next() })
	ctrl := testController{Get: func(c *gin.Context) { c.String(200, "get") }, Post: func(c *gin.Context) { c.String(201, "post") }}
	sr.RegisterController(ctrl)
	group := sr.RegisterGroup("/v1", func(c *gin.Context) { c.Header("X-Group", "yes"); c.Next() })
	group.RegisterGroup("/nested").RegisterController(&ctrl)
	for _, tt := range []struct {
		method, path, body string
		code               int
		grouped            bool
	}{{"GET", "/hello", "get", 200, false}, {"POST", "/hello", "post", 201, false}, {"GET", "/v1/nested/hello", "get", 200, true}, {"GET", "/bad", "404 page not found", 404, false}} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.code || w.Body.String() != tt.body || w.Header().Get("X-Global") != "yes" || (tt.grouped && w.Header().Get("X-Group") != "yes") {
			t.Fatalf("%s %s: %d %q %v", tt.method, tt.path, w.Code, w.Body.String(), w.Header())
		}
	}
}
func TestSupportedMethods(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{MethodGet, MethodPost, MethodPut, MethodDelete, MethodHead, MethodPatch, MethodOptions, MethodAny} {
		t.Run(method, func(t *testing.T) {
			e := gin.New()
			if !guessMethod(e, method, "/", func(c *gin.Context) { c.Status(204) }) {
				t.Fatal("not registered")
			}
			reqMethod := method
			if method == MethodAny {
				reqMethod = "GET"
			}
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest(reqMethod, "/", nil))
			if w.Code != 204 {
				t.Fatal(w.Code)
			}
		})
	}
}

func TestRegisterControllerRejectsNil(t *testing.T) {
	for _, ctrl := range []Controller{nil, (*testController)(nil)} {
		func() {
			defer func() {
				if got := recover(); got != "router: controller must be a struct or a non-nil pointer to a struct" {
					t.Errorf("unexpected registration failure: %v", got)
				}
			}()
			NewSlimRouter(gin.New()).RegisterController(ctrl)
		}()
	}
}
