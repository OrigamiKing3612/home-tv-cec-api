package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/origamiking3612/home-tv-cec-api/internal/cec"
	"github.com/origamiking3612/home-tv-cec-api/internal/controller"
)

type powerControl struct {
	calls int
	on    bool
	err   error
}

func (c *powerControl) Select(context.Context, int) error      { return nil }
func (c *powerControl) Power(_ context.Context, on bool) error { c.calls++; c.on = on; return c.err }
func (c *powerControl) Status() controller.Status              { return controller.Status{} }
func TestPowerEndpoints(t *testing.T) {
	for _, tc := range []struct {
		path string
		on   bool
		err  error
		want int
	}{
		{"/power/on", true, nil, http.StatusOK},
		{"/power/off", false, nil, http.StatusOK},
		{"/power/on", true, cec.ErrUnavailable, http.StatusServiceUnavailable},
		{"/power/off", false, cec.ErrTransmission, http.StatusBadGateway},
		{"/power/on", true, context.DeadlineExceeded, http.StatusGatewayTimeout},
		{"/power/off", false, controller.ErrBusy, http.StatusTooManyRequests},
	} {
		t.Run(tc.path+http.StatusText(tc.want), func(t *testing.T) {
			control := &powerControl{calls: 0, on: false, err: tc.err}
			handler := New(control, "secret", [3]string{}, time.Second)
			request := httptest.NewRequest(http.MethodPost, tc.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized || control.calls != 0 {
				t.Fatal("unauthorized command accepted")
			}
			request = httptest.NewRequest(http.MethodPost, tc.path, nil)
			request.Header.Set("Authorization", "Bearer secret")
			response = httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.want || control.calls != 1 || control.on != tc.on {
				t.Fatalf("status %d, control %+v", response.Code, control)
			}
			if tc.err == nil {
				var result map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result["verified"] != false || result["result"] != "sent" {
					t.Fatalf("response %s", response.Body.String())
				}
			}
		})
	}
}
