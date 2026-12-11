// SPDX-License-Identifier: AGPL-3.0-or-later

package printer

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The Windows pr3287 cannot hand a job to a command. It can write one to a
// file in a directory, so there the spool is filled by watching for those.
//
// A job is finished when its file can be renamed: pr3287 holds it open until
// the end of the job, and Windows does not rename a file that is open.

// IncomingDirName is the directory, inside a session's spool, that the Windows
// pr3287 writes to.
const IncomingDirName = "incoming"

const (
	// finishedSuffix marks a file pr3287 has let go of.
	finishedSuffix = ".finished"
	// collectInterval is how often the directory is looked at.
	collectInterval = time.Second
	// maxIncomingBytes is how big an unfinished job may grow. pr3287 itself
	// has no limit, and a host that never ends a job would fill the disk.
	maxIncomingBytes = MaxSpoolBytes
)

// collect moves finished jobs into the spool until the process has gone.
func (s *Session) collect(process *os.Process, exited <-chan struct{}) {
	spool := Spool{Dir: filepath.Dir(s.opts.FileDir)}
	ticker := time.NewTicker(collectInterval)
	defer ticker.Stop()
	reported := ""
	for {
		gone := false
		select {
		case <-exited:
			gone = true
		case <-ticker.C:
		}
		biggest, err := spool.collectFrom(s.opts.FileDir, time.Now())
		// Said once: a job that cannot be stored is tried again every time.
		if err != nil && err.Error() != reported {
			reported = err.Error()
			log.Printf("printer: %v", err)
		}
		if gone {
			return
		}
		if biggest > maxIncomingBytes {
			s.mu.Lock()
			s.stderr.Reset()
			fmt.Fprintf(&s.stderr, "a print job passed %d MB without ending, so the printer was stopped", maxIncomingBytes>>20)
			s.mu.Unlock()
			_ = process.Kill()
		}
	}
}

// collectFrom stores every finished job in dir, oldest first, and returns the
// size of the largest unfinished one.
func (s Spool) collectFrom(dir string, now time.Time) (biggest int64, failure error) {
	// Glob sorts, and pr3287 names files by the time they were started.
	paths, _ := filepath.Glob(filepath.Join(dir, "print-*"))
	for _, path := range paths {
		if !strings.HasSuffix(path, finishedSuffix) {
			if err := os.Rename(path, path+finishedSuffix); err != nil {
				if info, err := os.Stat(path); err == nil {
					biggest = max(biggest, info.Size())
				}
				continue
			}
			path += finishedSuffix
		}
		if err := s.collectFile(path, now); err != nil {
			failure = err
		}
	}
	return biggest, failure
}

func (s Spool) collectFile(path string, now time.Time) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	job, err := s.Receive(&textModeUndo{r: bufio.NewReader(f)}, now)
	f.Close()
	if job.Name == "" {
		return err
	}
	// Stored, whatever else went wrong, so it must not be stored again.
	if removeErr := os.Remove(path); removeErr != nil {
		return removeErr
	}
	return err
}

// textModeUndo gives back what pr3287 meant to write. It opens the file in
// text mode, where Windows puts a carriage return before every newline —
// including one that already has it, which is every line of a CR/LF job.
// Taking out the one before each newline is an exact reversal.
type textModeUndo struct{ r *bufio.Reader }

func (u *textModeUndo) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		c, err := u.r.ReadByte()
		if err != nil {
			if n > 0 {
				err = nil
			}
			return n, err
		}
		if c == '\r' {
			if next, err := u.r.Peek(1); err == nil && next[0] == '\n' {
				continue
			}
		}
		p[n] = c
		n++
	}
	return n, nil
}
