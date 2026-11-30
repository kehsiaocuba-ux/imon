// Package secret protects the email password kept in settings.json: on
// Windows it is encrypted with DPAPI for the current Windows user (only that
// user, on that computer, can decrypt it).
package secret

import "errors"

// ErrUnsupported: this system has no per-user protection imon can use.
var ErrUnsupported = errors.New("password protection is only available on Windows")
