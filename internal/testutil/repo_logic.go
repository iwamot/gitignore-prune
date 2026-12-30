package testutil

import "strings"

// gitEnvNames returns the names of the GIT_* entries in environ.
func gitEnvNames(environ []string) []string {
	var names []string
	for _, entry := range environ {
		name, _, found := strings.Cut(entry, "=")
		if found && strings.HasPrefix(name, "GIT_") {
			names = append(names, name)
		}
	}
	return names
}
