package monitor

import (
	"errors"
	"fmt"
)

// InputError is a problem with what the user asked for (an invalid URL, an
// unknown period or site...), as opposed to an internal failure. The message
// is meant to be shown to the user.
type InputError struct{ msg string }

func (e *InputError) Error() string { return e.msg }

func inputError(format string, args ...any) error { return &InputError{fmt.Sprintf(format, args...)} }

// IsInputError reports whether err (or an error it wraps) is an InputError.
func IsInputError(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}
