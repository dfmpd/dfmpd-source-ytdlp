// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/dfmpd/dfmpd-sdk/protocol"
	"github.com/dfmpd/dfmpd-source-ytdlp/internal/ytdlp"
)

func main() {
	if len(os.Args) != 1 {
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := protocol.Serve(ctx, os.Stdin, os.Stdout, ytdlp.PluginID, ytdlp.Open); e != nil {
		os.Stderr.WriteString("yt-dlp connector stopped\n")
		os.Exit(1)
	}
}
