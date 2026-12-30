// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"github.com/dfmpd/dfmpd-sdk/source"
)

const PluginID = "dfmpd-source-ytdlp"
const maxOutput = 4 * 1024 * 1024

type Settings struct {
	Executable   string   `json:"executable,omitempty"`
	AllowedHosts []string `json:"allowed_hosts,omitempty"`
	CookieFile   string   `json:"cookie_file,omitempty"`
}
type Client struct {
	metadataMu    sync.Mutex
	metadataCache map[media.Reference]cachedMetadata
	metadataOrder []media.Reference
	settings      Settings
	lifetime      context.Context
	cancel        context.CancelFunc
	gate          chan struct{}
}
type extracted struct {
	ID         string            `json:"id"`
	Type       string            `json:"_type"`
	Title      string            `json:"title"`
	Artist     string            `json:"artist"`
	Uploader   string            `json:"uploader"`
	Album      string            `json:"album"`
	Duration   *float64          `json:"duration"`
	URL        string            `json:"url"`
	WebpageURL string            `json:"webpage_url"`
	Headers    map[string]string `json:"http_headers"`
}

func fail(code protocol.Code, message string) error {
	return &protocol.Error{Code: code, Message: message}
}
func New(s Settings) (*Client, error) {
	if s.Executable == "" {
		s.Executable = "yt-dlp"
	}
	path, e := exec.LookPath(s.Executable)
	if e != nil {
		return nil, fail(protocol.Unavailable, "yt-dlp executable unavailable")
	}
	s.Executable = path
	if len(s.AllowedHosts) == 0 {
		s.AllowedHosts = []string{"youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be"}
	}
	if len(s.AllowedHosts) > 32 {
		return nil, fail(protocol.InvalidInput, "too many allowed hosts")
	}
	for _, host := range s.AllowedHosts {
		if host == "" || strings.ContainsAny(host, "/\\@?# \t\r\n") {
			return nil, fail(protocol.InvalidInput, "invalid allowed host")
		}
	}
	if s.CookieFile != "" {
		info, e := os.Lstat(s.CookieFile)
		if e != nil || !filepath.IsAbs(s.CookieFile) || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return nil, fail(protocol.InvalidInput, "cookie file must be a regular 0600 file")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{metadataCache: map[media.Reference]cachedMetadata{}, settings: s, lifetime: ctx, cancel: cancel, gate: make(chan struct{}, 2)}, nil
}
func (c *Client) Close(context.Context) error {
	c.cancel()
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	c.metadataCache = map[media.Reference]cachedMetadata{}
	c.metadataOrder = nil
	return nil
}

func (c *Client) publicURI(raw string) bool {
	if len(raw) == 0 || len(raw) > 2048 {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	for key := range u.Query() {
		switch strings.ToLower(key) {
		case "token", "access_token", "password", "api_key", "apikey", "authorization", "signature":
			return false
		}
	}
	for _, host := range c.settings.AllowedHosts {
		if strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	return false
}
func (c *Client) extract(ctx context.Context, uri string) (extracted, error) {
	if c.lifetime.Err() != nil {
		return extracted{}, fail(protocol.Unavailable, "yt-dlp connector is closed")
	}
	if !c.publicURI(uri) {
		return extracted{}, fail(protocol.InvalidInput, "explicit public URL on an allowed host is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(c.lifetime, cancel)
	defer stop()
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		return extracted{}, ctx.Err()
	}
	defer func() { <-c.gate }()
	args := []string{"--ignore-config", "--no-playlist", "--skip-download", "--dump-single-json", "--no-warnings", "--no-progress", "--socket-timeout", "5", "--retries", "0", "--fragment-retries", "0", "--format", "best[acodec!=none][vcodec!=none]/best"}
	if c.settings.CookieFile != "" {
		args = append(args, "--cookies", c.settings.CookieFile)
	}
	args = append(args, "--", uri)
	data, e := run(ctx, c.settings.Executable, args, maxOutput)
	if e != nil {
		if ctx.Err() != nil {
			return extracted{}, ctx.Err()
		}
		return extracted{}, fail(protocol.Unavailable, "yt-dlp extraction failed")
	}
	var v extracted
	if json.Unmarshal(data, &v) != nil || v.ID == "" || v.Type == "playlist" || !c.publicURI(v.WebpageURL) {
		return extracted{}, fail(protocol.Unavailable, "invalid extraction result")
	}
	u, e := url.Parse(v.URL)
	if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return extracted{}, fail(protocol.Unsupported, "a single HTTP media stream is required")
	}
	if v.Duration != nil && (*v.Duration < 0 || math.IsNaN(*v.Duration) || math.IsInf(*v.Duration, 0)) {
		return extracted{}, fail(protocol.Unavailable, "invalid media duration")
	}
	return v, nil
}
func document(instance string, v extracted) metadata.Document {
	r := media.Reference{InstanceID: instance, Kind: "track", ID: v.WebpageURL}
	d := metadata.Document{Subject: r, Title: v.Title, Album: v.Album, DurationSeconds: v.Duration}
	artist := v.Artist
	if artist == "" {
		artist = v.Uploader
	}
	if artist != "" {
		d.Artists = []string{artist}
	}
	return d
}
func (c *Client) Import(ctx context.Context, q source.ImportQuery) (source.Item, error) {
	v, e := c.extract(ctx, q.URI)
	if e != nil {
		return source.Item{}, e
	}
	d := document(q.InstanceID, v)
	c.remember(d)
	return source.Item{Reference: d.Subject, Metadata: d}, nil
}
func (c *Client) Search(ctx context.Context, q source.Query) (source.Page, error) {
	page := source.Page{Items: []source.Item{}, Offset: q.Offset}
	if q.Offset > 0 {
		return page, nil
	}
	item, e := c.Import(ctx, source.ImportQuery{InstanceID: q.InstanceID, URI: q.Query})
	if e != nil {
		return page, e
	}
	page.Items = append(page.Items, item)
	return page, nil
}
func (c *Client) Resolve(ctx context.Context, r media.Reference) (source.Descriptor, error) {
	if r.Kind != "track" {
		return source.Descriptor{}, fail(protocol.Unsupported, "only tracks can be resolved")
	}
	v, e := c.extract(ctx, r.ID)
	if e != nil {
		return source.Descriptor{}, e
	}
	d := document(r.InstanceID, v)
	// A provider redirect to another canonical public page must not silently
	// change the queue identity on a later playback attempt.
	if d.Subject != r {
		return source.Descriptor{}, fail(protocol.Unavailable, "media identity changed")
	}
	c.remember(d)
	return source.Descriptor{Subject: r, Kind: "http", Location: v.URL, Headers: v.Headers, Metadata: d}, nil
}
func (c *Client) Get(ctx context.Context, r media.Reference) (metadata.Document, error) {
	if e := ctx.Err(); e != nil {
		return metadata.Document{}, e
	}
	if c.lifetime.Err() != nil {
		return metadata.Document{}, fail(protocol.Unavailable, "yt-dlp connector is closed")
	}
	c.metadataMu.Lock()
	cached, ok := c.metadataCache[r]
	c.metadataMu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return copyDocument(cached.document), nil
	}

	if r.Kind != "track" {
		return metadata.Document{}, fail(protocol.Unsupported, "unsupported information subject")
	}
	v, e := c.extract(ctx, r.ID)
	if e != nil {
		return metadata.Document{}, e
	}
	d := document(r.InstanceID, v)
	if d.Subject != r {
		return metadata.Document{}, fail(protocol.Unavailable, "media identity changed")
	}
	c.remember(d)
	return d, nil
}
func Open(ctx context.Context, raw json.RawMessage) (*protocol.Backend, error) {
	var s Settings
	if protocol.Decode(raw, &s) != nil {
		return nil, fail(protocol.InvalidInput, "invalid yt-dlp settings")
	}
	c, e := New(s)
	if e != nil {
		return nil, e
	}
	b := &protocol.Backend{Close: c.Close}
	source.Register(b, c)
	metadata.Register(b, c)
	return b, nil
}

type cachedMetadata struct {
	document metadata.Document
	expires  time.Time
}

func copyDocument(d metadata.Document) metadata.Document {
	data, _ := json.Marshal(d)
	var copy metadata.Document
	_ = json.Unmarshal(data, &copy)
	return copy
}

// Retain only public metadata, never extracted stream URLs/headers/cookies.
func (c *Client) remember(d metadata.Document) {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	if c.lifetime.Err() != nil {
		return
	}
	if _, ok := c.metadataCache[d.Subject]; !ok {
		if len(c.metadataOrder) >= 64 {
			delete(c.metadataCache, c.metadataOrder[0])
			c.metadataOrder = c.metadataOrder[1:]
		}
		c.metadataOrder = append(c.metadataOrder, d.Subject)
	}
	c.metadataCache[d.Subject] = cachedMetadata{copyDocument(d), time.Now().Add(5 * time.Minute)}
}
