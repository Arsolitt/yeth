package yeth

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNoApplications is returned when an operation finds no applications to hash.
var ErrNoApplications = errors.New("no applications found")

// AppNotFoundError reports that a named application could not be found.
type AppNotFoundError struct {
	Name string
}

func (e *AppNotFoundError) Error() string {
	return fmt.Sprintf("application %q not found", e.Name)
}

// DependencyNotFoundError reports that an application depends on an application
// name that is not present in the graph.
type DependencyNotFoundError struct {
	App        string
	Dependency string
}

func (e *DependencyNotFoundError) Error() string {
	return fmt.Sprintf("application %q: dependency %q not found", e.App, e.Dependency)
}

// PathDependencyNotFoundError reports that an application depends on a path that
// does not exist.
type PathDependencyNotFoundError struct {
	App  string
	Path string
}

func (e *PathDependencyNotFoundError) Error() string {
	return fmt.Sprintf("application %q: path dependency %q not found", e.App, e.Path)
}

// CircularDependencyError reports a cycle in the application dependency graph.
// Cycle lists the applications in the cycle, starting and ending at the same
// name.
type CircularDependencyError struct {
	Cycle []string
}

func (e *CircularDependencyError) Error() string {
	return "circular dependency: " + strings.Join(e.Cycle, " -> ")
}

// DuplicateAppError reports that two or more directories share an application
// name (their base names).
type DuplicateAppError struct {
	Name string
	Dirs []string
}

func (e *DuplicateAppError) Error() string {
	return fmt.Sprintf("duplicate application %q in %s", e.Name, strings.Join(e.Dirs, ", "))
}

// NotFileOrDirectoryError reports that a path is missing, cannot be examined,
// or is neither a regular file nor a directory.
type NotFileOrDirectoryError struct {
	Path string
}

func (e *NotFileOrDirectoryError) Error() string {
	return fmt.Sprintf("%q is neither a file nor a directory", e.Path)
}

// NotDirectoryError reports that a path is missing or is not a directory.
type NotDirectoryError struct {
	Path string
}

func (e *NotDirectoryError) Error() string {
	return fmt.Sprintf("%q is not a directory", e.Path)
}
