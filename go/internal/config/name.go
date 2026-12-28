package config

import "regexp"

var namePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// ValidName reports whether name can be used as a namespace, scope, config or
// prefix name.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}
