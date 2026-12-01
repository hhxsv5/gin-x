package response

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/hhxsv5/gin-x/enums/codes"
	"net/http/httptest"
	"testing"
	"time"
)

func TestJSONResponses(t *testing.T) {
	tests := []struct {
		name, code, msg string
		success         bool
		data            interface{}
	}{
		{"success", codes.Success, "success", true, "value"},
		{"default error", codes.ParamError, "params error", false, nil},
		{"custom error", codes.SystemError, "custom", false, nil},
		{"unknown error", "unknown", "", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			before := time.Now().UnixNano() / 1e6
			if tt.success {
				SuccessJSON(c, tt.data)
			} else {
				FailJSON(c, tt.code, tt.msg)
			}
			var got Response
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || got.Success != tt.success || got.Code != tt.code || got.Msg != tt.msg || got.Data != tt.data || got.Timestamp < before || got.Timestamp > time.Now().UnixNano()/1e6 {
				t.Fatalf("unexpected response: %+v", got)
			}
		})
	}
}
func TestResponseString(t *testing.T) {
	r := Response{Code: "x"}
	var got Response
	if err := json.Unmarshal([]byte(r.String()), &got); err != nil || got.Code != "x" {
		t.Fatalf("%+v %v", got, err)
	}
	if (Response{Data: make(chan int)}).String() != "" {
		t.Fatal("expected marshal error")
	}
}
