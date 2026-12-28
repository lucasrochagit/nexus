package nexus

import "regexp"

var namePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// validName reports whether name can be used as a namespace, scope, config or
// prefix name.
func validName(name string) bool {
	return namePattern.MatchString(name)
}
