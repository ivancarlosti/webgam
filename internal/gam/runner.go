package gam

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// ChunkSink receives output as it is produced. stream is "stdout" or "stderr".
type ChunkSink func(stream, chunk string)

// ExecOptions describes one GAM invocation.
type ExecOptions struct {
	// Bin is the executable returned by Paths.ResolveBin.
	Bin string
	// Argv is the already validated argument vector.
	Argv []string
	// Dir is the working directory, normally the project folder.
	Dir string
	// Env is the environment built by Paths.GamEnv.
	Env []string
	// OnChunk, when set, is called for every chunk of output.
	OnChunk ChunkSink
}

// Process is a running GAM child. stdout goes through a PTY so GAM never
// switches to block buffering and prompts appear immediately; stderr is a
// separate pipe so error output stays distinguishable.
type Process struct {
	cmd    *exec.Cmd
	master *os.File
	sink   ChunkSink

	mu       sync.Mutex
	finished bool
	canceled bool
	exitCode int
	waitErr  error

	done    chan struct{}
	readers sync.WaitGroup
}

// Start launches GAM. The context bounds the lifetime of the process: when it
// is cancelled the whole process group receives SIGTERM, then SIGKILL five
// seconds later if it is still alive. GAM's PyInstaller bootloader forks, so
// killing the group matters.
func Start(ctx context.Context, opts ExecOptions) (*Process, error) {
	if opts.Bin == "" {
		return nil, errors.New("gam: no binary to execute")
	}
	master, slave, err := pty.Open()
	if err != nil {
		return nil, fmt.Errorf("gam: cannot open a pty: %w", err)
	}
	stderrRead, stderrWrite, err := os.Pipe()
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
	cmd.Stderr = stderrWrite
	// Setsid + Setctty give GAM its own session with the pty as controlling
	// terminal, so signals reach the whole tree through the process group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}

	_ = pty.Setsize(master, &pty.Winsize{Rows: 40, Cols: 200})

	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		stderrRead.Close()
		stderrWrite.Close()
		return nil, fmt.Errorf("gam: cannot start %s: %w", opts.Bin, err)
	}
	// The child owns the slave end now; the parent closes its copies so reads
	// return EIO as soon as the process tree is gone.
	slave.Close()
	stderrWrite.Close()

	process := &Process{cmd: cmd, master: master, sink: opts.OnChunk, done: make(chan struct{})}
	process.readers.Add(2)
	go process.readLoop(master, "stdout")
	go process.readLoop(stderrRead, "stderr")

	go func() {
		select {
		case <-ctx.Done():
			process.terminate()
		case <-process.done:
		}
	}()

	return process, nil
}

// readLoop forwards everything the child writes.
func (p *Process) readLoop(reader io.Reader, stream string) {
	defer p.readers.Done()
	buf := make([]byte, 32*1024)
	for {
		read, err := reader.Read(buf)
		if read > 0 && p.sink != nil {
			if text := Normalize(string(buf[:read])); text != "" {
				p.sink(stream, text)
			}
		}
		if err != nil {
			if closer, ok := reader.(io.Closer); ok {
				closer.Close()
			}
			return
		}
	}
}

// Write sends input to the process (an OAuth code, a y/n confirmation).
func (p *Process) Write(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished {
		return errors.New("gam: the process has already finished")
	}
	if _, err := p.master.Write([]byte(text)); err != nil {
		return fmt.Errorf("gam: cannot write to the process: %w", err)
	}
	return nil
}

// Wait blocks until the process tree exits and returns its exit code.
func (p *Process) Wait() (int, error) {
	err := p.cmd.Wait()
	p.mu.Lock()
	p.finished = true
	if state := p.cmd.ProcessState; state != nil {
		p.exitCode = state.ExitCode()
	}
	p.waitErr = err
	p.mu.Unlock()

	p.readers.Wait()
	p.master.Close()
	close(p.done)

	return p.exitCode, err
}

// ExitCode returns the code observed by Wait.
func (p *Process) ExitCode() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitCode
}

// Done is closed when the process has been reaped.
func (p *Process) Done() <-chan struct{} { return p.done }

// Cancel terminates the process group.
func (p *Process) Cancel() {
	p.mu.Lock()
	p.canceled = true
	pid := 0
	if p.cmd.Process != nil {
		pid = p.cmd.Process.Pid
	}
	p.mu.Unlock()
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
}

// terminate escalates from SIGTERM to SIGKILL.
func (p *Process) terminate() {
	p.Cancel()
	select {
	case <-p.done:
		return
	case <-time.After(5 * time.Second):
	}
	p.mu.Lock()
	pid := 0
	if p.cmd.Process != nil {
		pid = p.cmd.Process.Pid
	}
	p.mu.Unlock()
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// Run executes GAM to completion with a timeout and returns the collected
// stdout, stderr and exit code. It is the shortcut used by the internal probes
// (version detection, project verification).
func Run(ctx context.Context, opts ExecOptions, stdout, stderr *Buffer, timeout time.Duration) (int, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sink := func(stream, chunk string) {
		if stream == "stdout" {
			stdout.Append(chunk)
			return
		}
		stderr.Append(chunk)
	}
	opts.OnChunk = sink

	process, err := Start(runCtx, opts)
	if err != nil {
		return -1, err
	}
	code, waitErr := process.Wait()
	if runCtx.Err() != nil {
		return code, fmt.Errorf("gam: timed out after %s", timeout)
	}
	if waitErr != nil && code < 0 {
		return code, waitErr
	}
	return code, nil
}
