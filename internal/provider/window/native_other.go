//go:build !windows

package window

import "errors"

func List() ([]Info, error)                     { return nil, nil }
func Activate(handle uintptr, pid uint32) error { return errors.ErrUnsupported }
func Close(handle uintptr, pid uint32) error    { return errors.ErrUnsupported }
