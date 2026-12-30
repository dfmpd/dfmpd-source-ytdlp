// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"github.com/dfmpd/dfmpd-sdk/source"
	"os"
	"testing"
	"time"
)

// This opt-in test extracts metadata and resolves a descriptor. It never reads
// the media stream and does not print signed URLs, headers or cookie diagnostics.
func TestRealYouTubeExtraction(t *testing.T) {
	uri := os.Getenv("DFMPD_YTDLP_TEST_URL")
	if uri == "" {
		t.Skip("set DFMPD_YTDLP_TEST_URL to an explicit public YouTube page")
	}
	c, e := New(Settings{})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close(context.Background())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	item, e := c.Import(ctx, source.ImportQuery{InstanceID: "youtube", URI: uri})
	if e != nil {
		t.Fatal("real extraction failed:", e)
	}
	if item.Reference.ID == "" || item.Metadata.Title == "" {
		t.Fatal("public identity/metadata missing")
	}
	descriptor, e := c.Resolve(ctx, item.Reference)
	if e != nil {
		t.Fatal("late resolution failed:", e)
	}
	if descriptor.Kind != "http" || descriptor.Location == "" {
		t.Fatal("private delivery missing")
	}
	doc, e := c.Get(ctx, item.Reference)
	if e != nil || doc.Subject != item.Reference {
		t.Fatal("public metadata unavailable")
	}
}
