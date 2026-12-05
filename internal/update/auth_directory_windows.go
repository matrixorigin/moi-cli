//go:build windows

package update

// Windows authentication-directory ACLs are implemented with the native
// credential backend, not approximated with POSIX permission bits.
func prepareAuthDirectory() error {
	return invalid("AUTH_DIRECTORY_UNSUPPORTED")
}
