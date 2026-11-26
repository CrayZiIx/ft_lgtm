package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	CompileTimeout  = 20 * time.Second
	RunTimeout      = 5 * time.Second
	OutputLimit     = 10 * 1024
	DiagnosticLimit = 10 * 1024
)

type Failure struct {
	Stage   string
	Kind    string // compile, runtime, timeout, output_limit, or infrastructure
	Message string
}

func (f *Failure) Error() string { return f.Message }

type Result struct {
	Stdout          string
	Stderr          string
	CompileDuration time.Duration
	RunDuration     time.Duration
}

type Runner struct {
	Rustc      string
	Bubblewrap string
	Wasmtime   string
}

func New() *Runner { return &Runner{Rustc: "rustc", Bubblewrap: "bwrap", Wasmtime: "wasmtime"} }

// Execute owns its workspace for the entire compile and run sequence.
func (r *Runner) Execute(ctx context.Context, source string) (result Result, execErr error) {
	ctx, compileSpan := otel.Tracer("lgtm/backend").Start(ctx, "compile")
	compileDone := false
	defer func() {
		if !compileDone {
			if execErr != nil {
				compileSpan.RecordError(execErr)
				compileSpan.SetStatus(codes.Error, execErr.Error())
			}
			compileSpan.End()
		}
	}()
	if runtime.GOOS != "linux" {
		return result, &Failure{Stage: "compile", Kind: "infrastructure", Message: "code execution requires Linux"}
	}
	workspace, err := os.MkdirTemp("", "lgtm-job-*")
	if err != nil {
		return result, infra("compile", err)
	}
	defer os.RemoveAll(workspace)
	if err := os.WriteFile(filepath.Join(workspace, "main.rs"), []byte(source), 0600); err != nil {
		return result, infra("compile", err)
	}

	sysroot, err := exec.Command(r.Rustc, "--print", "sysroot").Output()
	if err != nil {
		return result, infra("compile", fmt.Errorf("rustc sysroot: %w", err))
	}
	root := strings.TrimSpace(string(sysroot))
	args := []string{"--die-with-parent", "--new-session", "--unshare-all", "--clearenv", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "TMPDIR", "/work", "--ro-bind", root, "/toolchain", "--dev", "/dev", "--proc", "/proc", "--tmpfs", "/tmp", "--bind", workspace, "/work", "--chdir", "/work"}
	for _, path := range []string{"/usr", "/lib", "/lib64", "/bin"} {
		if _, err := os.Stat(path); err == nil {
			args = append(args, "--ro-bind", path, path)
		}
	}
	args = append(args, "--", "/toolchain/bin/rustc", "--sysroot", "/toolchain", "--edition=2021", "--target=wasm32-wasip1", "-o", "/work/main.wasm", "/work/main.rs")
	compileCtx, cancel := context.WithTimeout(ctx, CompileTimeout)
	start := time.Now()
	cmd := exec.CommandContext(compileCtx, r.Bubblewrap, args...)
	cmd.WaitDelay = time.Second
	diagnostics := &limitedBuffer{limit: DiagnosticLimit}
	cmd.Stdout, cmd.Stderr = diagnostics, diagnostics
	err = cmd.Run()
	result.CompileDuration = time.Since(start)
	cancel()
	if err != nil {
		if errors.Is(compileCtx.Err(), context.DeadlineExceeded) {
			return result, &Failure{Stage: "compile", Kind: "timeout", Message: "compilation timed out"}
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && !diagnostics.overflow && !strings.HasPrefix(diagnostics.String(), "bwrap:") {
			return result, &Failure{Stage: "compile", Kind: "compile", Message: diagnostics.String()}
		}
		return result, infra("compile", err)
	}
	compileSpan.End()
	compileDone = true
	ctx, runSpan := otel.Tracer("lgtm/backend").Start(ctx, "run")
	defer func() {
		if execErr != nil {
			runSpan.RecordError(execErr)
			runSpan.SetStatus(codes.Error, execErr.Error())
		}
		runSpan.End()
	}()

	runCtx, stop := context.WithTimeout(ctx, RunTimeout)
	defer stop()
	start = time.Now()
	// The CLI enforces guest linear memory and execution time; CommandContext is a second deadline.
	cmd = exec.CommandContext(runCtx, r.Wasmtime, "run", "-W", "max-memory-size=10485760,timeout=5s", filepath.Join(workspace, "main.wasm"))
	cmd.WaitDelay = time.Second
	shared := &outputBudget{limit: OutputLimit, cancel: stop}
	cmd.Stdout = &streamWriter{budget: shared, stream: &result.Stdout}
	cmd.Stderr = &streamWriter{budget: shared, stream: &result.Stderr}
	err = cmd.Run()
	result.RunDuration = time.Since(start)
	if shared.exceeded() {
		return result, &Failure{Stage: "run", Kind: "output_limit", Message: "program output exceeded 10 KiB"}
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return result, &Failure{Stage: "run", Kind: "timeout", Message: "execution timed out"}
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return result, &Failure{Stage: "run", Kind: "runtime", Message: "program exited with an error"}
		}
		return result, infra("run", err)
	}
	return result, nil
}

func infra(stage string, err error) error {
	return &Failure{Stage: stage, Kind: "infrastructure", Message: fmt.Sprintf("%s infrastructure error: %v", stage, err)}
}

type limitedBuffer struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len()+n > b.limit {
		b.overflow = true
		p = p[:max(0, b.limit-b.Len())]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}

type outputBudget struct {
	mu          sync.Mutex
	used, limit int
	overflow    bool
	cancel      context.CancelFunc
}

func (b *outputBudget) exceeded() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.overflow }

type streamWriter struct {
	budget *outputBudget
	stream *string
}

func (w *streamWriter) Write(p []byte) (int, error) {
	b := w.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	remaining := max(0, b.limit-b.used)
	if n > remaining {
		b.overflow = true
		b.cancel()
		p = p[:remaining]
	}
	*w.stream += string(p)
	b.used += len(p)
	return n, nil
}

var _ io.Writer = (*streamWriter)(nil)
