package runstate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/authenticity-labs/snapi/internal/reference"
)

func TestLockSerializesRuntimeOwnership(t *testing.T) {
	ref, _ := reference.NewLocalReference("heir-fair", "sand", "app", 1)
	root := t.TempDir()
	first, err := Acquire(context.Background(), root, ref)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := Acquire(ctx, root, ref); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second Acquire() error = %v, want deadline exceeded", err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Acquire(context.Background(), root, ref)
	if err != nil {
		t.Fatal(err)
	}
	_ = second.Close()
}
