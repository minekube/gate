//go:build musl

package proxy

import "errors"

// newViaLite fails, as ViaLite needs a Gate that links to glibc. Vivianite doesn't.
func (r *viaManagedRunner) newViaLite() (viaRuntime, error) {
	return nil, errors.New("this build of Gate for Alpine Linux can't run ViaLite; " +
		"set via.engine to vivianite and remove what belongs to ViaLite, such as version and binaryPath, " +
		"or use the build for glibc")
}
