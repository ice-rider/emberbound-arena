package main

import (
	"bytes"
	"io"
	"testing"
)

func TestCLIRestoresSamePrivateInput(t *testing.T) {
	o, err := parseOptions([]string{"-battle-id", "b-000102030405060708090a0b0c0d0e0f", "-seed", "1011121314151617"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	r, err := o.entropy(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 24)
	for i := range want {
		want[i] = byte(i)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("restored wrong private identity/seed: %x", got)
	}
	o.battleID = ""
	if _, err := o.entropy(nil); err == nil {
		t.Fatal("ambiguous CLI seed accepted")
	}
}
