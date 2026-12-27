package health

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoints(t *testing.T) {
	failure := errors.New("internal database detail")
	cases := []struct {
		path       string
		dependency error
		code       int
		want       string
		calls      int
	}{
		{"/healthz", failure, 200, "{\"status\":\"alive\"}\n", 0},
		{"/readyz", nil, 200, "{\"status\":\"ready\"}\n", 1},
		{"/readyz", failure, 503, "{\"status\":\"not_ready\"}\n", 1},
	}
	for _, tc := range cases {
		calls := 0
		h := Handler(func(ctx context.Context) error {
			calls++
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("readiness probe must have a deadline")
			}
			return tc.dependency
		})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.code || w.Body.String() != tc.want || calls != tc.calls {
			t.Errorf("%s: status=%d body=%q calls=%d", tc.path, w.Code, w.Body, calls)
		}
	}
}
