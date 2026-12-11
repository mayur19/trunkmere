// Package notimpl marks work that is planned but not written yet. Every stub
// names the task in docs/TASKS.md that will replace it.
package notimpl

import (
	"errors"
	"fmt"
)

// Error is returned by code paths that do not exist yet.
type Error struct {
	Task string // task ID in docs/TASKS.md, for example "TM-301"
	What string // short description of the missing piece
}

func (e *Error) Error() string {
	return fmt.Sprintf("not implemented: %s (%s)", e.What, e.Task)
}

// New returns a not-implemented error for a task.
func New(task, what string) error { return &Error{Task: task, What: what} }

// Is reports whether err is, or wraps, a not-implemented error.
func Is(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// TaskOf returns the task ID carried by err, or "" if there is none.
func TaskOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Task
	}
	return ""
}
