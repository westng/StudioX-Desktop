package cloud

import (
	"context"
	"crypto/rand"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// VideoStream supplies the MIME type from Cloud for extensionless FileRef
// content. AVFoundation rejects these URLs when served as octet-stream.
// The local endpoint represents one ticket and lives only for this playback.
func (c *Client) VideoStream(ctx context.Context, ticket MediaTicket) (string, func(), error) {
	if ticket.ReadURI == nil || ticket.ExpiresAt <= c.now().Unix() {
		return "", nil, invalidResponse("invalid video ticket", nil)
	}
	lifetime := ticket.previewSession
	if lifetime == nil || lifetime.Err() != nil || ctx.Err() != nil {
		return "", nil, context.Canceled
	}
	upstream := ticket.ReadURI.String()
	if !strings.HasSuffix(ticket.ReadURI.Path, "/api/v1/library/file-ref/content") || (ticket.MIMEType != "video/mp4" && ticket.MIMEType != "video/webm") {
		return upstream, func() {}, nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, &Error{Code: ErrorPreviewUnavailable, Message: "video stream unavailable"}
	}
	host := listener.Addr().String()
	path := "/" + rand.Text()
	stream, cancel := context.WithTimeout(ctx, time.Unix(ticket.ExpiresAt, 0).Sub(c.now()))
	stopSession := context.AfterFunc(lifetime, cancel)
	client := *c.httpClient
	client.Jar = nil
	// A movie can run longer than the JSON client timeout. Bound the initial
	// response separately so a stalled upstream can still trigger fallback.
	client.Timeout = 0
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
		BaseContext:       func(net.Listener) context.Context { return stream },
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host || r.RequestURI != path || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			requestCtx, stopRequest := context.WithCancel(r.Context())
			defer stopRequest()
			req, err := http.NewRequestWithContext(requestCtx, r.Method, upstream, nil)
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			req.Header.Set("Accept-Encoding", "identity")
			if value := r.Header.Get("Range"); value != "" {
				req.Header.Set("Range", value)
			}
			timer := time.AfterFunc(20*time.Second, stopRequest)
			resp, err := client.Do(req)
			timer.Stop()
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			for _, name := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
				if value := resp.Header.Get(name); value != "" {
					w.Header().Set(name, value)
				}
			}
			w.Header().Set("Content-Type", ticket.MIMEType)
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(resp.StatusCode)
			if r.Method == http.MethodGet {
				_, _ = io.Copy(w, resp.Body)
			}
		}),
	}
	context.AfterFunc(stream, func() {
		stopSession()
		_ = server.Close()
	})
	go func() {
		defer cancel()
		_ = server.Serve(listener)
	}()
	return "http://" + host + path, cancel, nil
}
