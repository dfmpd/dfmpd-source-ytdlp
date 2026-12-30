// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/source"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("DFMPD_YTDLP_FIXTURE"); mode != "" {
		switch mode {
		case "stall":
			if socket := os.Getenv("DFMPD_YTDLP_READY"); socket != "" {
				conn, e := net.Dial("unix", socket)
				if e != nil {
					os.Exit(4)
				}
				conn.Write([]byte{1})
				var b [1]byte
				conn.Read(b[:])
			} else {
				<-time.NewTimer(time.Hour).C
			}
		case "large":
			os.Stdout.WriteString(strings.Repeat("x", maxOutput+1))
		case "invalid":
			os.Stdout.WriteString("not JSON")
		default:
			uri := os.Args[len(os.Args)-1]
			typeName := "video"
			stream := "https://delivery.invalid/signed?token=private-fixture"
			if mode == "playlist" {
				typeName = "playlist"
			}
			if mode == "file" {
				stream = "file:///etc/passwd"
			}
			json.NewEncoder(os.Stdout).Encode(map[string]any{"id": "fixture", "_type": typeName, "webpage_url": uri, "url": stream, "title": "Fixture", "duration": 60, "http_headers": map[string]string{"Authorization": "private-fixture"}})
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestImportAndPrivateResolve(t *testing.T) {
	t.Setenv("DFMPD_YTDLP_FIXTURE", "ok")
	c, e := New(Settings{Executable: os.Args[0], AllowedHosts: []string{"example.invalid"}})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close(t.Context())
	uri := "https://example.invalid/video"
	item, e := c.Import(t.Context(), source.ImportQuery{InstanceID: "videos", URI: uri})
	if e != nil || item.Reference.ID != uri {
		t.Fatal("import failed", e)
	}
	b, _ := json.Marshal(item)
	if strings.Contains(string(b), "private-fixture") || strings.Contains(string(b), "delivery.invalid") {
		t.Fatal("delivery leaked in import")
	}
	d, e := c.Resolve(t.Context(), item.Reference)
	if e != nil || d.Headers["Authorization"] != "private-fixture" || d.Metadata.Subject != d.Subject {
		t.Fatal("private resolve failed", e)
	}
	if _, e := c.Import(t.Context(), source.ImportQuery{InstanceID: "videos", URI: "https://example.invalid/video?token=secret"}); e == nil {
		t.Fatal("secret URI accepted")
	}
	if _, e := c.Resolve(t.Context(), media.Reference{InstanceID: "videos", Kind: "album", ID: uri}); e == nil {
		t.Fatal("non-track resolved")
	}
}

func TestExtractorFaultsAreBounded(t *testing.T) {
	for _, mode := range []string{"invalid", "large", "playlist", "file", "stall"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("DFMPD_YTDLP_FIXTURE", mode)
			c, e := New(Settings{Executable: os.Args[0], AllowedHosts: []string{"example.invalid"}})
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close(t.Context())
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			if mode == "stall" {
				cancel()
			}
			_, e = c.Import(ctx, source.ImportQuery{InstanceID: "videos", URI: "https://example.invalid/video"})
			if e == nil {
				t.Fatal("fault accepted")
			}
			if mode == "stall" && !errors.Is(e, context.Canceled) {
				t.Fatal("cancellation lost", e)
			}
		})
	}
}

func TestRunCancellationKillsStartedChild(t *testing.T) {
	t.Setenv("DFMPD_YTDLP_FIXTURE", "stall")
	socket := filepath.Join(t.TempDir(), "ready")
	listener, e := net.Listen("unix", socket)
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	listener.(*net.UnixListener).SetDeadline(time.Now().Add(5 * time.Second))
	t.Setenv("DFMPD_YTDLP_READY", socket)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := run(ctx, os.Args[0], nil, 1024); done <- e }()
	conn, e := listener.Accept()
	if e != nil {
		t.Fatal("child did not start", e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	var ready [1]byte
	if _, e := conn.Read(ready[:]); e != nil {
		t.Fatal(e)
	}
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("stalled child accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not reap child")
	}
	if _, e := conn.Read(ready[:]); e == nil {
		t.Fatal("child remained connected after cancellation")
	}
}
