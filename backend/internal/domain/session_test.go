package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateSessionID(t *testing.T) {
	t.Parallel()

	for _, id := range []SessionID{"ao-1", "worker_T017", "A9"} {
		if err := ValidateSessionID(id); err != nil {
			t.Errorf("ValidateSessionID(%q) = %v, want nil", id, err)
		}
	}

	for _, id := range []SessionID{"", "worker.1", "worker 1", "../worker", SessionID(strings.Repeat("x", MaxSessionIDLength+1))} {
		if err := ValidateSessionID(id); !errors.Is(err, ErrInvalidSessionID) {
			t.Errorf("ValidateSessionID(%q) = %v, want ErrInvalidSessionID", id, err)
		}
	}
}
