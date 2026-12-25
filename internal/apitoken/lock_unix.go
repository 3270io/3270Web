// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package apitoken

import (
	"os"
	"syscall"
)

// lockFile takes an exclusive advisory lock on a lock file, blocking until it is
// free, and returns a function that releases it. The OS drops the lock if the
// process exits, so a crash cannot wedge the store. Used to make the token
// file's read-modify-write atomic across processes — the server and the token
// CLI run as separate processes against the same file.
func lockFile(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return func() {}, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
