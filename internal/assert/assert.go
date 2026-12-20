// Package assert provides minimal generic test assertions.
//
// Functions report through t.Errorf and let the test continue, except the
// Require* functions and NoError, which stop the test with t.Fatalf because
// the code after them usually cannot run meaningfully.
//
// The optional msgAndArgs is a format string followed by its arguments and is
// prefixed to the failure message to add context (e.g. a loop index).
package assert

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func context(msgAndArgs []any) string {
	if len(msgAndArgs) == 0 {
		return ""
	}
	format, ok := msgAndArgs[0].(string)
	if !ok {
		return fmt.Sprint(msgAndArgs...) + ": "
	}
	return fmt.Sprintf(format, msgAndArgs[1:]...) + ": "
}

func Equal[T comparable](t testing.TB, got, want T, msgAndArgs ...any) {
	t.Helper()
	if got != want {
		t.Errorf("%sgot %#v, want %#v", context(msgAndArgs), got, want)
	}
}

func RequireEqual[T comparable](t testing.TB, got, want T, msgAndArgs ...any) {
	t.Helper()
	if got != want {
		t.Fatalf("%sgot %#v, want %#v", context(msgAndArgs), got, want)
	}
}

// SliceEqual reports an error if the slices differ in length or any element.
// A nil slice and an empty slice are considered equal.
func SliceEqual[T comparable](t testing.TB, got, want []T, msgAndArgs ...any) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%sgot %v, want %v", context(msgAndArgs), got, want)
	}
}

func MapEqual[K, V comparable](t testing.TB, got, want map[K]V, msgAndArgs ...any) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("%sgot %v, want %v", context(msgAndArgs), got, want)
	}
}

func True(t testing.TB, cond bool, msgAndArgs ...any) {
	t.Helper()
	if !cond {
		t.Errorf("%sexpected condition to be true", context(msgAndArgs))
	}
}

func NoError(t testing.TB, err error, msgAndArgs ...any) {
	t.Helper()
	if err != nil {
		t.Fatalf("%sunexpected error: %v", context(msgAndArgs), err)
	}
}

func Error(t testing.TB, err error, msgAndArgs ...any) {
	t.Helper()
	if err == nil {
		t.Errorf("%sexpected an error, got nil", context(msgAndArgs))
	}
}

func ErrorIs(t testing.TB, err, target error, msgAndArgs ...any) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("%sgot error %v, want one matching %v", context(msgAndArgs), err, target)
	}
}

func NotErrorIs(t testing.TB, err, target error, msgAndArgs ...any) {
	t.Helper()
	if errors.Is(err, target) {
		t.Errorf("%sgot error %v, want one not matching %v", context(msgAndArgs), err, target)
	}
}

func Contains(t testing.TB, s, substr string, msgAndArgs ...any) {
	t.Helper()
	if !strings.Contains(s, substr) {
		t.Errorf("%s%q does not contain %q", context(msgAndArgs), s, substr)
	}
}
