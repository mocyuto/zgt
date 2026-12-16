//go:build !darwin

package git

import "errors"

// cloneFile is unsupported on this platform.
func cloneFile(src, dst string) error {
	return errors.ErrUnsupported
}
