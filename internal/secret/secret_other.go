//go:build !windows

package secret

// Supported reports whether Protect works on this system.
func Supported() bool { return false }

// Protect is not available here (use IMON_SMTP_PASSWORD or settings.json).
func Protect(string) (string, error) { return "", ErrUnsupported }

// Unprotect is not available here.
func Unprotect(string) (string, error) { return "", ErrUnsupported }
