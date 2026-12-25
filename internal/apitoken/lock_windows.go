// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows

package apitoken

// lockFile is a no-op on Windows: there is no cross-process lock here, so the
// store relies on the in-process mutex and, in Verify, on the re-read-and-
// overlay that preserves a concurrent change in the fresh copy.
//
// shortcut: a Windows server running the token CLI at the same instant keeps the
// small residual window; a port using LockFileEx would close it.
func lockFile(path string) (func(), error) {
	return func() {}, nil
}
