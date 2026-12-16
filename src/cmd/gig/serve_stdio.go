package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/toolkit"
)

const (
	serveProtocolVersion = 1
	serveToolName        = "gig"
	serveReadBufSize     = 64 * 1024
	maxServeLineBytes    = 16 * 1024 * 1024
	maxServeCaptureBytes = 16 * 1024 * 1024
)

var errServeLineTooLong = fmt.Errorf("request line exceeds %d bytes", maxServeLineBytes)

type serveBanner struct {
	Protocol int    `json:"protocol"`
	Tool     string `json:"tool"`
	Version  string `json:"version"`
}

type serveRequest struct {
	ID        uint64   `json:"id"`
	Args      []string `json:"args"`
	Dir       string   `json:"dir,omitempty"`
	Stdin     []byte   `json:"stdin_b64,omitempty"`
	EnvUnset  []string `json:"env_unset,omitempty"`
	TimeoutMS int      `json:"timeout_ms,omitempty"`
}

type serveResponse struct {
	ID       uint64 `json:"id"`
	ExitCode int    `json:"exit_code"`
	Stdout   []byte `json:"stdout_b64,omitempty"`
	Stderr   []byte `json:"stderr_b64,omitempty"`
}

func serveCmd() *cobra.Command {
	var stdio bool
	cmd := &cobra.Command{
		Use:           "serve",
		Short:         "Run a stateless NDJSON v1 worker over stdio",
		Hidden:        true,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !stdio {
				return envelope.Usage("--stdio is required")
			}
			return runServeStdio()
		},
	}
	cmd.Flags().BoolVar(&stdio, "stdio", false, "serve NDJSON v1 requests over stdin/stdout")
	return cmd
}

func runServeStdio() error {
	protoIn, protoOut, protoErr := os.Stdin, os.Stdout, os.Stderr
	// Redirect os.Stdout immediately so stray writes outside a request can never
	// corrupt NDJSON framing on protoOut.
	os.Stdout = protoErr
	defer func() {
		os.Stdin, os.Stdout, os.Stderr = protoIn, protoOut, protoErr
	}()
	return serveStdioLoop(protoIn, protoOut, func(req serveRequest) serveResponse {
		return executeServeRequest(req, protoIn, protoErr)
	})
}

func serveStdioLoop(protoIn io.Reader, protoOut io.Writer, run func(serveRequest) serveResponse) error {
	out := bufio.NewWriter(protoOut)
	if err := writeNDJSONLine(out, serveBanner{
		Protocol: serveProtocolVersion,
		Tool:     serveToolName,
		Version:  version,
	}); err != nil {
		return err
	}

	in := bufio.NewReaderSize(protoIn, serveReadBufSize)
	for {
		line, err := readBoundedLine(in, maxServeLineBytes)
		if errors.Is(err, errServeLineTooLong) {
			if werr := writeNDJSONLine(out, serveResponse{
				ExitCode: toolkit.ExitInvalidArgs,
				Stderr:   []byte(err.Error()),
			}); werr != nil {
				return werr
			}
			continue
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			if errors.Is(err, io.EOF) {
				return nil
			}
			continue
		}

		resp, panicked := dispatchServeLine(trimmed, run)
		if werr := writeNDJSONLine(out, resp); werr != nil {
			return werr
		}
		if panicked {
			return &exitCodeError{code: toolkit.ExitGeneralError}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func writeNDJSONLine(w *bufio.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.WriteByte('\n'); err != nil {
		return err
	}
	return w.Flush()
}

func readBoundedLine(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			if !tooLong {
				if len(buf)+len(chunk) > limit {
					tooLong = true
					buf = nil
				} else {
					buf = append(buf, chunk...)
				}
			}
			continue
		}
		if tooLong || len(buf)+len(chunk) > limit {
			return nil, errServeLineTooLong
		}
		buf = append(buf, chunk...)
		return buf, err
	}
}

func dispatchServeLine(line []byte, run func(serveRequest) serveResponse) (resp serveResponse, panicked bool) {
	var req serveRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return serveResponse{
			ExitCode: toolkit.ExitInvalidArgs,
			Stderr:   []byte(err.Error()),
		}, false
	}
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			resp = serveResponse{
				ID:       req.ID,
				ExitCode: toolkit.ExitGeneralError,
				Stderr:   fmt.Appendf(nil, "panic: %v", r),
			}
		}
	}()
	return run(req), false
}

func executeServeRequest(req serveRequest, protoIn, protoErr *os.File) serveResponse {
	if len(req.Args) > 0 && req.Args[0] == "serve" {
		return serveResponse{
			ID:       req.ID,
			ExitCode: toolkit.ExitInvalidArgs,
			Stderr:   []byte("serve cannot be invoked recursively"),
		}
	}

	restoreDirEnv, err := applyDirAndEnv(req.Dir, req.EnvUnset)
	if err != nil {
		return serveResponse{
			ID:       req.ID,
			ExitCode: toolkit.ExitGeneralError,
			Stderr:   []byte(err.Error()),
		}
	}
	defer restoreDirEnv()

	pipes, err := openServePipes(req.Stdin)
	if err != nil {
		return serveResponse{
			ID:       req.ID,
			ExitCode: toolkit.ExitGeneralError,
			Stderr:   []byte(err.Error()),
		}
	}
	os.Stdin, os.Stdout, os.Stderr = pipes.inR, pipes.outW, pipes.errW
	defer func() {
		os.Stdin, os.Stdout, os.Stderr = protoIn, protoErr, protoErr
		pipes.closeAll()
	}()

	ctx := context.Background()
	if req.TimeoutMS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)
		defer cancel()
	}

	root := newRootCmd(req.Args)
	root.SetIn(pipes.inR)
	root.SetOut(pipes.outW)
	root.SetErr(pipes.errW)
	root.SetContext(ctx)

	cmd, execErr := root.ExecuteC()
	exitCode := mapServeExit(cmd, execErr, req.Args, pipes.outW, pipes.errW)
	stdout, stderr := pipes.finish()
	return serveResponse{
		ID:       req.ID,
		ExitCode: exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
	}
}

func mapServeExit(cmd *cobra.Command, err error, args []string, stdout, stderr *os.File) int {
	if err == nil {
		return toolkit.ExitSuccess
	}
	var exit *exitCodeError
	if errors.As(err, &exit) {
		return exit.code
	}
	return report(cmd, err, args, stdout, stderr)
}

type savedEnv struct {
	name    string
	value   string
	existed bool
}

func applyDirAndEnv(dir string, envUnset []string) (func(), error) {
	origDir, wdErr := os.Getwd()
	changedDir := false
	if dir != "" {
		if err := os.Chdir(dir); err != nil {
			return nil, err
		}
		changedDir = true
	}

	saved := make([]savedEnv, 0, len(envUnset))
	seen := make(map[string]struct{}, len(envUnset))
	for _, name := range envUnset {
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		val, existed := os.LookupEnv(name)
		saved = append(saved, savedEnv{name: name, value: val, existed: existed})
		_ = os.Unsetenv(name)
	}

	return func() {
		for _, s := range saved {
			if s.existed {
				_ = os.Setenv(s.name, s.value)
			} else {
				_ = os.Unsetenv(s.name)
			}
		}
		if changedDir && wdErr == nil {
			_ = os.Chdir(origDir)
		}
	}, nil
}

type servePipes struct {
	inR, inW   *os.File
	outR, outW *os.File
	errR, errW *os.File
	stdout     []byte
	stderr     []byte
	wg         sync.WaitGroup
	once       sync.Once
}

func openServePipes(stdin []byte) (*servePipes, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, err
	}

	p := &servePipes{inR: inR, inW: inW, outR: outR, outW: outW, errR: errR, errW: errW}
	if len(stdin) == 0 {
		_ = inW.Close()
	} else {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer inW.Close()
			_, _ = inW.Write(stdin)
		}()
	}
	p.wg.Add(2)
	go func() {
		defer p.wg.Done()
		defer outR.Close()
		p.stdout = drainBounded(outR, maxServeCaptureBytes)
	}()
	go func() {
		defer p.wg.Done()
		defer errR.Close()
		p.stderr = drainBounded(errR, maxServeCaptureBytes)
	}()
	return p, nil
}

func drainBounded(r io.Reader, limit int64) []byte {
	data, _ := io.ReadAll(io.LimitReader(r, limit))
	_, _ = io.Copy(io.Discard, r)
	return data
}

func (p *servePipes) closeAll() {
	p.once.Do(func() {
		_ = p.outW.Close()
		_ = p.errW.Close()
		_ = p.inR.Close()
		p.wg.Wait()
	})
}

func (p *servePipes) finish() ([]byte, []byte) {
	p.closeAll()
	return p.stdout, p.stderr
}
