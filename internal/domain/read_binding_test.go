package domain

import (
	"fmt"
	"testing"
)

func TestAuthorizedListEntryBindingMatchesVersionOneContract(t *testing.T) {
	binding, err := NewAuthorizedListEntryReadBinding("material-1", "version-1", 1024, "sha256:test")
	if err != nil {
		t.Fatal(err)
	}
	const expected = "authorized-list-entry:v1:ea9ec927c49c2c2daed0e2cf9251dd2ce3c19d08898025d598415ddc58266ce1"
	if binding.ValueForExchange() != expected {
		t.Fatalf("binding = %s, want %s", binding, expected)
	}
	if fmt.Sprint(binding) != "[redacted]" || fmt.Sprintf("%#v", binding) != "[redacted]" {
		t.Fatal("binding formatting exposed its exchange value")
	}
}

func TestOpaqueReadBindingRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"", " binding", "binding ", "binding\nvalue", "binding\x01value"} {
		if _, err := ParseOpaqueReadBinding(value); err == nil {
			t.Fatalf("accepted invalid binding %q", value)
		}
	}
	if _, err := ParseOpaqueReadBinding(string(make([]byte, maximumReadBindingLength+1))); err == nil {
		t.Fatal("accepted overlong binding")
	}
}
