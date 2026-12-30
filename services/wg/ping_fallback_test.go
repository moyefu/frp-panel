package wg

import (
	"errors"
	"reflect"
	"testing"
)

func TestRunICMPPingerWithFallback(t *testing.T) {
	t.Run("succeeds on initial attempt", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{true}) {
			t.Fatalf("attempts=%v want=[true]", attempts)
		}
	})

	t.Run("privileged fails then unprivileged succeeds", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if privileged {
				return errors.New("operation not permitted")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{true, false}) {
			t.Fatalf("attempts=%v want=[true false]", attempts)
		}
	})

	t.Run("unprivileged fails then privileged succeeds", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(false, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if !privileged {
				return errors.New("permission denied")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{false, true}) {
			t.Fatalf("attempts=%v want=[false true]", attempts)
		}
	})

	t.Run("both fail returns first error", func(t *testing.T) {
		firstErr := errors.New("first")
		secondErr := errors.New("second")
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if privileged {
				return firstErr
			}
			return secondErr
		})
		if !errors.Is(err, firstErr) {
			t.Fatalf("got err=%v want=%v", err, firstErr)
		}
		if !reflect.DeepEqual(attempts, []bool{true, false}) {
			t.Fatalf("attempts=%v want=[true false]", attempts)
		}
	})
}
