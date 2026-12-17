//go:build !windows

package service

import "errors"

var errUnsupported = errors.New("service: Windows SCM is supported on Windows only")

func ListServices() ([]Info, error) {
	return nil, errUnsupported
}

func Control(name string, op Operation, forceAdmin bool) (string, error) {
	return "", errUnsupported
}

func RunElevatedAction(name string, op Operation) error {
	return errUnsupported
}
