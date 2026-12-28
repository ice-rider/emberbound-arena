package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestDistOnlyServesActualAssets(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("game")}, "sprites/orra.svg": {Data: []byte("<svg/>")}, ".env": {Data: []byte("private")}}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	mux := Routes(ok, ok, nil, files)
	for _, tc := range []struct {
		path string
		want int
	}{{"/", 200}, {"/sprites/orra.svg", 200}, {"/sprites", 404}, {"/.env", 404}, {"/api/nonexistent", 404}, {"/readyz", 204}, {"/missing.js", 404}} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.path, w.Code, tc.want)
		}
	}
}
