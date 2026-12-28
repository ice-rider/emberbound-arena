package api

import "testing"

func TestStrictPracticeSlotBody(t *testing.T) {
	for _, bad := range []string{`{"slot":1}`, `{"slot":1,"heroId":"vey","attack":50}`, `{"slot":1,"heroId":"vey","heroId":"orra"}`, `{"slot":null,"heroId":"vey"}`, `{"slot":1,"heroId":""}`, `{"slot":1,"heroId":null}{}`, `{"slot":1,"heroId":5}`} {
		if _, ok := decodeSlot([]byte(bad)); ok {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, tc := range []struct{ body, want string }{{`{"heroId":"vey","slot":2}`, "vey"}, {`{"slot":2,"heroId":null}`, ""}} {
		got, ok := decodeSlot([]byte(tc.body))
		if !ok || got.Slot != 2 || got.Hero != tc.want {
			t.Error(got, ok)
		}
	}
}
