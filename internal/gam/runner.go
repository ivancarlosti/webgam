package gam

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// ChunkSink receives output as it is produced. stream is "stdout" or "stderr".
type ChunkSink func(stream, chunk string)

// ExecOptions describes one GAM invocation.
type ExecOptions struct {
	Bin         string
	Argv        []string
	Dir         string
	Env         []string
	Interactive bool
	OnChunk     ChunkSink
}

// Process is a running GAM child. stdout goes through a PTY so GAM never
// switches to block buffering and prompts appear immediately; stderr is a
// separate pipe so error output stays distinguishable and never pollutes the
// terminal stream. Cancelling kills the whole process group: a PyInstaller
// bootloader forks, and an orphan would keep the token refresh lock.
type Process struct {
	cmd    *exec.Cmd
	master *os.File
	sink   ChunkSink

	mu       sync.Mutex
	finished bool
	killed   atomic.Bool
	done     chan struct{}
	readers  sync.WaitGroup
	exitCode int
	waitErr  error
}

// Start launches GAM. The context bounds the lifetime of the process: when it
// is cancelled (or times out) the process group receives SIGTERM, then SIGKILL
// five seconds later if it is still alive.
func Start(ctx context.Context, opts ExecOptions) (*Process, error) {
	if opts.Bin == "" {
		return nil, errors.New("gam: no binary to execute")
	}
	master, slave, err := pty.Open()
	if err != nil {
		return nil, fmt.Errorf("gam: cannot open a pty: %w", err)
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		master.Close()
		slave.Close()
		return nil, fmt.Errorf("gam: cannot open a stderr pipe: %w", err)
	}

	cmd := exec.Command(opts.Bin, opts.Argv...)
	cmd.Dir = opts.Dir
	cmd.Env = opts.Env
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = stderrW
	// Setsid + Setctty give GAM its own session with the pty as controlling
	// terminal, so signals reach the whole tree through the process group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}

	_ = pty.Setsize(master, &pty.Winsize{Rows: 40, Cols: 160})

	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		stderrR.Close()
		stderrW.Close()
		return nil, fmt.Errorf("gam: cannot start %s: %w", opts.Bin, err)
	}
	// The child owns the slave end now; the parent must close its copies so
	// reads return EIO/EOF as soon as the process tree exits.
	slave.Close()
	stderrW.Close()

	p := &Process{cmd: cmd, master: master, sink: opts.OnChunk, done: make(chan struct{})}
	p.readers.Add(2)
	go p.readLoop(master, "stdout", true)
	go p.readLoop(stderrR, "stderr", false)

	go func() {
		err := cmd.Wait()
		p.readers.Wait()
		master.Close()
		stderrR.Close()

		p.mu.Lock()
		p.exitCode = exitCode(err)
		p.waitErr = err
		p.finished = true
		p.mu.Unlock()
		close(p.done)
	}()

	if ctx != nil {
		go func() {
			<-ctx.Done()
			p.Stop()
		}()
	}
	return p, nil
}

// readLoop forwards one stream until EOF. A trailing carriage return is held
// back so a CRLF split across two reads is never turned into two newlines.
func (p *Process) readLoop(r io.Reader, stream string, tty bool) {
	defer p.readers.Done()
	buf := make([]byte, 4096)
	carry := ""
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := carry + string(buf[:n])
			carry = ""
			if tty && strings.HasSuffix(chunk, "\r") {
				carry = "\r"
				chunk = chunk[:len(chunk)-1]
			}
			if text := NormalizeOutput(chunk); text != "" && p.sink != nil {
				p.sink(stream, text)
			}
		}
		if err != nil {
			return
		}
	}
}

// WriteLine sends one line to GAM's stdin. It is used to answer interactive
// prompts such as the OAuth verification code.
func (p *Process) WriteLine(line string) error {
	if strings.ContainsAny(line, "\r\n\x00") {
		return errors.New("gam: input must be a single line")
	}
	if len(line) > 4096 {
		return errors.New("gam: input is too long")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished {
		return errors.New("gam: the process has already finished")
	}
	if _, err := p.master.Write([]byte(line + "\n")); err != nil {
		return fmt.Errorf("gam: cannot write to stdin: %w", err)
	}
	return nil
}

// Stop terminates the process group: SIGTERM, then SIGKILL after five seconds.
func (p *Process) Stop() {
	p.mu.Lock()
	if p.finished || p.killed.Swap(true) {
		p.mu.Unlock()
		return
	}
	pid := p.cmd.Process.Pid
	p.mu.Unlock()

	_ = syscall.Kill(-pid, syscall.SIGTERM)
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-p.done:
		case <-timer.C:
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}()
}

// Done is closed when the process has exited and its output has been drained.
func (p *Process) Done() <-chan struct{} { return p.done }

// Wait blocks until the process is gone and returns its exit code.
func (p *Process) Wait() (int, error) {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitCode, p.waitErr
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
