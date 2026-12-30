// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

type output struct {
	bytes.Buffer
	max    int
	cancel context.CancelFunc
}

func (b *output) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		b.cancel()
		return 0, errors.New("extraction output too large")
	}
	return b.Buffer.Write(p)
}

// Reserve the leader until the final group signal, including normal completion
// with leftover descendants. Never log child stdout/stderr or raw exec errors.
func run(parent context.Context, executable string, args []string, max int) ([]byte, error) {
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	// Linux Pdeathsig belongs to the creating thread, so retain that thread
	// until its child has exited instead of relying on Go scheduler lifetime.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	cmd := exec.Command(executable, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.WaitDelay = time.Second
	b := &output{max: max, cancel: cancel}
	cmd.Stdout, cmd.Stderr = b, io.Discard
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e := cmd.Start(); e != nil {
		return nil, errors.New("extractor could not start")
	}
	exited := make(chan error, 1)
	go func() {
		for {
			_, _, e := syscall.Syscall6(syscall.SYS_WAITID, 1, uintptr(cmd.Process.Pid), 0, syscall.WEXITED|syscall.WNOWAIT, 0, 0)
			if e == syscall.EINTR {
				continue
			}
			if e != 0 {
				exited <- e
			} else {
				exited <- nil
			}
			return
		}
	}()
	observed := false
	var observeErr error
	select {
	case observeErr = <-exited:
		observed = true
	case <-ctx.Done():
	}
	if observeErr == nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	} else {
		_ = cmd.Process.Kill()
	}
	if !observed {
		select {
		case observeErr = <-exited:
		case <-time.After(time.Second):
			go func() { <-exited; _ = cmd.Wait() }()
			return nil, errors.New("extractor cleanup deadline exceeded")
		}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case e := <-done:
		if e != nil || observeErr != nil || ctx.Err() != nil {
			return nil, errors.New("extractor failed or canceled")
		}
		return append([]byte(nil), b.Bytes()...), nil
	case <-time.After(2 * time.Second):
		return nil, errors.New("extractor reap deadline exceeded")
	}
}
