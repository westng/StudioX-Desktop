package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPreviewStreamRangeAndSessionLifetime(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondOfficeProbeDisabled(w, r) {
			return
		}
		switch r.URL.Path {
		case "/admin/video-collab/network/media-ticket":
			calls.Add(1)
			var input map[string]any
			if json.NewDecoder(r.Body).Decode(&input) != nil || input["route_preference"] != "auto" {
				t.Error("unexpected preview route")
			}
			writeJSON(w, fmt.Sprintf(`{"code":200,"data":{"url":"%s/api/v1/library/file-ref/content","mime_type":"video/mp4","expires_at":%d}}`, serverURL(r), time.Now().Unix()+180))
		case "/api/v1/library/file-ref/content":
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Range") != "bytes=2-4" {
				t.Error("incorrect upstream headers")
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeContent(w, r, "content", time.Time{}, strings.NewReader("0123456789"))
		default:
			t.Error("unexpected target")
		}
	}))
	defer server.Close()
	c := newFixtureClient(t, server, StaticTokenSource("test"))
	ctx := context.Background()
	ticket, err := c.VideoPreviewTicket(ctx, "7", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.VideoPreviewTicket(ctx, "7", false); err != nil || calls.Load() != 1 {
		t.Fatal("ticket was not reused")
	}
	stream, closeStream, err := c.VideoStream(ctx, ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStream()
	req, err := http.NewRequest(http.MethodGet, stream, nil)
	if err != nil {
		t.Fatal("invalid local request")
	}
	req.Header.Set("Range", "bytes=2-4")
	req.Header.Set("Cookie", "unrelated=test")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal("local playback request failed")
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 206 || response.Header.Get("Content-Range") != "bytes 2-4/10" || response.Header.Get("Content-Type") != "video/mp4" || string(body) != "234" {
		t.Fatal("video MIME or range lost")
	}
	c.CloseVideoPreviews()
	if _, _, err = c.VideoStream(ctx, ticket); err == nil {
		t.Fatal("a closed session reopened a stream")
	}
	until := time.Now().Add(time.Second)
	for {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			break
		}
		res.Body.Close()
		if time.Now().After(until) {
			t.Fatal("player endpoint outlived its session")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestVideoTicketWaitsForSourceAndRefreshesEarly(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondOfficeProbeDisabled(w, r) {
			return
		}
		var input map[string]any
		if json.NewDecoder(r.Body).Decode(&input) != nil || input["route_preference"] != "source_preview" {
			t.Error("missing fallback route")
		}
		if calls.Add(1) == 1 {
			writeJSON(w, `{"code":200,"data":{"status":"preview_preparing","retry_after_seconds":1}}`)
			return
		}
		writeJSON(w, fmt.Sprintf(`{"code":200,"data":{"url":"%s/content","expires_at":1800000000}}`, serverURL(r)))
	}))
	defer server.Close()
	c := newFixtureClient(t, server, StaticTokenSource("test"))
	defer c.CloseVideoPreviews()
	for i, seconds := range []int64{120, 61, 60} {
		c.now = func() time.Time { return time.Unix(1800000000-seconds, 0) }
		if _, err := c.VideoPreviewTicket(context.Background(), "1", true); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != []int32{2, 2, 3}[i] {
			t.Fatal("unexpected ticket issue count")
		}
	}
}

func TestResetNetworkCancelsProbeAndRotatesPlayback(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var probes, tickets atomic.Int32
	var firstContext string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		network := r.Header.Get("X-StudioX-Network-Context")
		if network == "" {
			t.Error("missing network context")
		}
		if r.URL.Path == "/admin/video-collab/network/probe" {
			if probes.Add(1) == 1 {
				firstContext = network
				close(started)
				<-release
			} else if network == firstContext {
				t.Error("reused previous network context")
			}
			respondOfficeProbeDisabled(w, r)
			return
		}
		tickets.Add(1)
		writeJSON(w, fmt.Sprintf(`{"code":200,"data":{"url":"%s/content","expires_at":%d}}`, serverURL(r), time.Now().Unix()+300))
	}))
	defer server.Close()
	defer close(release)
	c := newFixtureClient(t, server, StaticTokenSource("test"))
	defer c.CloseVideoPreviews()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.detectOfficeNetwork(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("probe did not start")
	}
	c.ResetNetwork()
	if err := <-done; err == nil || ctx.Err() != nil {
		t.Fatal("old probe was not cancelled by network change")
	}
	first, err := c.VideoPreviewTicket(ctx, "7", false)
	if err != nil {
		t.Fatal(err)
	}
	c.ResetNetwork()
	second, err := c.VideoPreviewTicket(ctx, "7", false)
	if err != nil || first.previewSession.Err() == nil || second.previewSession.Err() != nil || probes.Load() != 3 || tickets.Load() != 2 {
		t.Fatal("route or preview was reused across networks")
	}
}
