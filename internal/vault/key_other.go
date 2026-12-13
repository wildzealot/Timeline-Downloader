//go:build !windows

package vault

import "errors"

func protect([]byte, bool) ([]byte, error) {
	return nil, errors.New("encrypted cases require Windows DPAPI")
}
