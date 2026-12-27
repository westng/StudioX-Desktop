package cloud

import (
	"context"
	"errors"
	"sync"
	"time"
)

type videoTicketKey struct {
	materialID string
	source     bool
}

// Only playback may reuse these addresses. Editing always obtains a read lease.
type videoTicketCache struct {
	mu       sync.Mutex
	session  string
	tickets  map[videoTicketKey]MediaTicket
	lifetime context.Context
	stop     context.CancelFunc
}

func (v *videoTicketCache) reset() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stop != nil {
		v.stop()
		v.stop = nil
	}
	v.lifetime = nil
	v.session = ""
	v.tickets = nil
}

func (c *Client) CloseVideoPreviews() { c.previews.reset() }

func (c *Client) InvalidateVideoPreview(id string) {
	v := &c.previews
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.tickets, videoTicketKey{materialID: id})
	delete(v.tickets, videoTicketKey{materialID: id, source: true})
}

func (c *Client) VideoPreviewTicket(ctx context.Context, id string, source bool) (MediaTicket, error) {
	if err := ctx.Err(); err != nil {
		return MediaTicket{}, err
	}
	session := c.accessToken()
	if session == "" {
		return MediaTicket{}, unauthorizedError("session is unavailable")
	}
	key := videoTicketKey{materialID: id, source: source}
	v := &c.previews
	v.mu.Lock()
	if v.session != session {
		v.session = session
		v.tickets = make(map[videoTicketKey]MediaTicket)
	}
	if v.stop == nil {
		v.lifetime, v.stop = context.WithCancel(context.Background())
	}
	cached, ok := v.tickets[key]
	lifetime := v.lifetime
	v.mu.Unlock()
	if ok && lifetime.Err() == nil && cached.ExpiresAt > c.now().Unix()+60 {
		return cached, nil
	}

	route := "auto"
	if source {
		route = "source_preview"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	stop := context.AfterFunc(lifetime, cancel)
	defer stop()
	// A missing office route still permits Cloud to select an external preview.
	if err := c.detectOfficeNetwork(ctx); isUnauthorizedError(err) {
		return MediaTicket{}, err
	}
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return MediaTicket{}, err
		}
		ticket, err := c.issuePreviewTicket(ctx, id, "preview", route)
		v.mu.Lock()
		if err == nil && lifetime != v.lifetime {
			v.mu.Unlock()
			return MediaTicket{}, context.Canceled
		}
		ticket.previewSession = lifetime
		if err == nil && ctx.Err() == nil && session == v.session && session == c.accessToken() && ticket.ExpiresAt > c.now().Unix()+60 {
			if len(v.tickets) >= 128 {
				clear(v.tickets)
			}
			v.tickets[key] = ticket
		}
		v.mu.Unlock()
		if err == nil {
			return ticket, ctx.Err()
		}
		var e *Error
		if !errors.As(err, &e) || e.Code != ErrorPreviewPreparing || attempt >= 15 {
			return MediaTicket{}, err
		}
		delay := [...]int{3, 5, 10}[min(attempt, 2)]
		if attempt == 0 && e.RetryAfterSeconds > 0 {
			delay = min(e.RetryAfterSeconds, 120)
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return MediaTicket{}, err
			}
			return MediaTicket{}, ctx.Err()
		case <-time.After(time.Duration(delay) * time.Second):
		}
	}
}
