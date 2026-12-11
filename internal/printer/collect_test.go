// SPDX-License-Identifier: AGPL-3.0-or-later

package printer

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jnnngs/3270Web/internal/assets"
)

func TestTextModeUndoRemovesOnlyTheAddedReturns(t *testing.T) {
	for in, want := range map[string]string{
		"a\r\nb\r\n":     "a\nb\n",     // a job without CR/LF
		"a\r\r\nb\r\r\n": "a\r\nb\r\n", // a job with it
		"a\rb\r":         "a\rb\r",     // overstrikes are part of the job
		"":               "",
	} {
		got, err := io.ReadAll(&textModeUndo{r: bufio.NewReader(strings.NewReader(in))})
		if err != nil || string(got) != want {
			t.Errorf("%q became %q (%v), want %q", in, got, err, want)
		}
	}
}

func TestCollectFromStoresFinishedJobsOnce(t *testing.T) {
	spool := Spool{Dir: t.TempDir()}
	in := filepath.Join(spool.Dir, IncomingDirName)
	if err := os.Mkdir(in, 0o750); err != nil {
		t.Fatal(err)
	}
	// One of them was let go of on an earlier look that could not store it.
	for _, name := range []string{"print-1.txt" + finishedSuffix, "print-2.txt"} {
		if err := os.WriteFile(filepath.Join(in, name), []byte("job"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := spool.collectFrom(in, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if jobs, _ := spool.List(); len(jobs) != 2 {
		t.Errorf("stored %d jobs, want 2", len(jobs))
	}
}

// The whole Windows path against the pr3287 this repository ships: a host that
// prints, the files it writes, and what ends up in the spool.
func TestWindowsPrintsIntoTheSpool(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("elsewhere pr3287 hands jobs to a command")
	}
	exe, err := assets.ExtractPr3287()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		crlf bool
		// printed is what a job of A, newline, B should come out as.
		printed string
	}{
		{"with CR/LF", true, "A\u00e9\r\nB\r\n"},
		{"without", false, "A\u00e9\nB\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := newPrintHost(t)
			// A directory with a space, as a Windows user's often has.
			spool := Spool{Dir: filepath.Join(t.TempDir(), "print jobs")}
			s := New(exe, Options{
				Host: "127.0.0.1", Port: host.port, LU: "PRT1", CRLF: tc.crlf,
				FileDir: filepath.Join(spool.Dir, IncomingDirName),
			})
			if err := s.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Stop() })
			conn := host.accept(t)

			// SCS: A, e acute, new line, B, new line.
			job := []byte{0xC1, 0x51, 0x15, 0xC2, 0x15}
			host.print(t, conn, job)

			// Part of a job is not a job.
			time.Sleep(2 * collectInterval)
			if jobs, _ := spool.List(); len(jobs) != 0 {
				t.Fatalf("a job was stored before the host ended it")
			}
			host.endJob(t, conn)
			waitForJobs(t, spool, 1)
			host.print(t, conn, job)
			host.endJob(t, conn)
			waitForJobs(t, spool, 2)

			jobs, _ := spool.List()
			for _, j := range jobs {
				path, _ := spool.Path(j.Name)
				got, _ := os.ReadFile(path)
				if string(got) != tc.printed {
					t.Errorf("printed %q, want %q", got, tc.printed)
				}
			}

			// What had arrived when the printer was stopped is kept, as it is
			// where pr3287 hands jobs to a command.
			host.print(t, conn, job)
			time.Sleep(collectInterval / 2)
			if err := s.Stop(); err != nil {
				t.Fatal(err)
			}
			if jobs, _ := spool.List(); len(jobs) != 3 {
				t.Errorf("%d jobs after stopping mid-job, want 3", len(jobs))
			}
			if err := spool.Remove(); err != nil {
				t.Errorf("the spool could not be removed: %v", err)
			}
		})
	}
}

func waitForJobs(t *testing.T, spool Spool, want int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if jobs, _ := spool.List(); len(jobs) == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	jobs, _ := spool.List()
	t.Fatalf("%d jobs in the spool, want %d", len(jobs), want)
}

// printHost is the host's side of a TN3270E printer session (RFC 2355), just
// enough to send SCS jobs.
type printHost struct {
	ln   net.Listener
	port int
	seq  byte
}

func newPrintHost(t *testing.T) *printHost {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return &printHost{ln: ln, port: ln.Addr().(*net.TCPAddr).Port}
}

func (h *printHost) accept(t *testing.T) net.Conn {
	t.Helper()
	conn, err := h.ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(time.Minute))

	send(t, conn, 0xFF, 0xFD, 0x28) // DO TN3270E
	until(t, conn, 0xFF, 0xFB, 0x28)
	send(t, conn, 0xFF, 0xFA, 0x28, 8, 2, 0xFF, 0xF0) // SEND DEVICE-TYPE
	until(t, conn, 0xFF, 0xF0)
	is := append([]byte{0xFF, 0xFA, 0x28, 2, 4}, "IBM-3287-1\x01PRT1"...) // DEVICE-TYPE IS
	send(t, conn, append(is, 0xFF, 0xF0)...)
	until(t, conn, 0xFF, 0xF0)
	send(t, conn, 0xFF, 0xFA, 0x28, 3, 4, 2, 3, 0xFF, 0xF0) // FUNCTIONS IS RESPONSES, SCS-CTL-CODES
	return conn
}

// print sends SCS data and waits for pr3287 to say it has it.
func (h *printHost) print(t *testing.T, conn net.Conn, scs []byte) {
	t.Helper()
	h.record(t, conn, 1, scs)
}

func (h *printHost) endJob(t *testing.T, conn net.Conn) {
	t.Helper()
	h.record(t, conn, 8, nil)
}

func (h *printHost) record(t *testing.T, conn net.Conn, kind byte, data []byte) {
	t.Helper()
	h.seq++
	rec := append([]byte{kind, 0, 2, 0, h.seq}, data...) // always respond
	send(t, conn, append(rec, 0xFF, 0xEF)...)
	// RESPONSE, positive, device end.
	until(t, conn, 2, 0, 0, 0, h.seq, 0, 0xFF, 0xEF)
}

func send(t *testing.T, conn net.Conn, b ...byte) {
	t.Helper()
	if _, err := conn.Write(b); err != nil {
		t.Fatal(err)
	}
}

func until(t *testing.T, conn net.Conn, want ...byte) {
	t.Helper()
	var got []byte
	one := make([]byte, 1)
	for !bytes.HasSuffix(got, want) {
		if _, err := conn.Read(one); err != nil {
			t.Fatalf("waiting for % x, got % x: %v", want, got, err)
		}
		got = append(got, one...)
	}
}
