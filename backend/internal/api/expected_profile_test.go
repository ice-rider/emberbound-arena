package api

import (
	"net/http/httptest"
	"testing"
)

func TestExpectedProfileHeader(t *testing.T) {
	const valid = "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct {
		name           string
		values         []string
		required, want bool
	}{
		{"optional absent", nil, false, true}, {"required absent", nil, true, false},
		{"required canonical", []string{valid}, true, true}, {"optional canonical", []string{valid}, false, true},
		{"empty", []string{""}, false, false}, {"malformed", []string{"owner"}, true, false},
		{"duplicate", []string{valid, valid}, true, false}, {"list", []string{valid + "," + valid}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			for _, v := range tc.values {
				r.Header.Add("X-Expected-Profile", v)
			}
			if _, ok := expectedProfile(t.Context(), r, tc.required); ok != tc.want {
				t.Fatal(ok)
			}
		})
	}
}
