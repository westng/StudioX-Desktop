package ports

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestValidateReadArgs(t *testing.T) {
	if err := ValidateReadArgs(2, make([]byte, 3), 5); err != nil {
		t.Fatalf("valid read rejected: %v", err)
	}
	if err := ValidateReadArgs(3, make([]byte, 3), 5); err == nil {
		t.Fatal("read beyond file accepted")
	}
}

func TestReadAllAt(t *testing.T) {
	source := []byte("studiox")
	got, err := ReadAllAt(context.Background(), func(_ context.Context, offset int64, p []byte) (int, error) {
		if offset >= int64(len(source)) {
			return 0, io.EOF
		}
		n := copy(p, source[offset:])
		return n, nil
	}, int64(len(source)))
	if err != nil || string(got) != string(source) {
		t.Fatalf("got %q, err %v", got, err)
	}
	_, err = ReadAllAt(context.Background(), func(context.Context, int64, []byte) (int, error) { return 0, errors.New("boom") }, 1)
	if err == nil {
		t.Fatal("expected source error")
	}
}
