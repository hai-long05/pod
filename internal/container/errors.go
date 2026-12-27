package container

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
)

const (
	exitPodFailure    = 125 // pod itself failed
	exitCannotExecute = 126 // command found but could not be run
	exitNotFound      = 127 // command not found
	exitSignalBase    = 128 // plus the signal number
)

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit status %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

func Exit(err error) {
	if err == nil {
		os.Exit(0)
	}
	code := exitPodFailure
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
	}
	if ee == nil || ee.err != nil {
		fmt.Fprintf(os.Stderr, "pod: %v\n", err)
	}
	os.Exit(code)
}

func commandError(err error) error {
	code := exitCannotExecute
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		code = exitNotFound
	}
	return &exitError{code: code, err: fmt.Errorf("running command: %w", err)}
}
