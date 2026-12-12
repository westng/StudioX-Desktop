package cloud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxPreviewImageBytes = 10 << 20

// IssuePreviewTicket issues a short-lived Cloud media ticket strictly for
// in-app preview playback (images, videos, audio, posters). Unlike editing
// mount tickets, preview tickets explicitly permit proxy preview streams.
func (c *Client) IssuePreviewTicket(ctx context.Context, materialID, purpose string) (MediaTicket, error) {
	if purpose != "preview" && purpose != "poster" && purpose != "audio" {
		return MediaTicket{}, &Error{Code: ErrorInvalidRequest, Message: "unsupported material preview purpose"}
	}
	numericID, err := strconv.ParseInt(strings.TrimSpace(materialID), 10, 64)
	if err != nil || numericID < 1 {
		return MediaTicket{}, &Error{Code: ErrorInvalidRequest, Message: "material ID must be a positive numeric identity", Cause: err}
	}
	body := struct {
		SourceType      string `json:"source_type"`
		Purpose         string `json:"purpose"`
		BusinessType    string `json:"business_type"`
		ID              int64  `json:"id"`
		RoutePreference string `json:"route_preference"`
	}{
		SourceType:      "resource",
		Purpose:         purpose,
		BusinessType:    "material",
		ID:              numericID,
		RoutePreference: "auto",
	}
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/media-ticket", body, true, &envelope); err != nil {
		return MediaTicket{}, err
	}
	allowHTTP := c.baseURL != nil && c.baseURL.Scheme == "http"
	ticket, err := parsePreviewTicket(envelope, allowHTTP)
	if err != nil {
		return MediaTicket{}, err
	}
	ticket.MaterialID = strconv.FormatInt(numericID, 10)
	if ticket.ExpiresAt <= c.now().Unix() {
		return MediaTicket{}, &Error{Code: ErrorTicketExpired, Message: "media preview ticket is expired"}
	}
	return ticket, nil
}

// FetchPreviewImage returns bounded, in-memory image bytes for previewing a
// material image or video poster.
func (c *Client) FetchPreviewImage(ctx context.Context, materialID, purpose string) ([]byte, error) {
	if purpose != "preview" && purpose != "poster" {
		return nil, &Error{Code: ErrorInvalidRequest, Message: "unsupported preview image purpose"}
	}
	ticket, err := c.IssuePreviewTicket(ctx, materialID, purpose)
	if err != nil {
		return nil, err
	}
	if ticket.ReadURI == nil {
		return nil, invalidResponse("material preview URL is invalid", nil)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ticket.ReadURI.String(), nil)
	if err != nil {
		return nil, &Error{Code: ErrorInvalidResponse, Message: "material preview request is invalid"}
	}
	previewClient := *c.httpClient
	previewClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := previewClient.Do(req)
	if err != nil {
		return nil, &Error{Code: ErrorTransport, Message: "material preview request failed", Cause: err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &Error{Code: ErrorPreviewUnavailable, Status: response.StatusCode, Message: "material preview is unavailable"}
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(response.Header.Get("Content-Type"), ";", 2)[0]))
	if !strings.HasPrefix(contentType, "image/") {
		return nil, invalidResponse("material preview response is not an image", nil)
	}
	if response.ContentLength > maxPreviewImageBytes {
		return nil, invalidResponse("material preview exceeds the size limit", nil)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxPreviewImageBytes+1))
	if err != nil {
		clear(data)
		return nil, &Error{Code: ErrorTransport, Message: "material preview could not be read", Cause: err}
	}
	if len(data) == 0 || len(data) > maxPreviewImageBytes {
		clear(data)
		return nil, invalidResponse("material preview has an invalid size", nil)
	}
	return data, nil
}

func parsePreviewTicket(data json.RawMessage, allowHTTP bool) (MediaTicket, error) {
	var raw struct {
		URL            string `json:"url"`
		ExpiresAt      int64  `json:"expires_at"`
		Status         string `json:"status"`
		IsProxyPreview bool   `json:"is_proxy_preview"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return MediaTicket{}, invalidResponse("media preview ticket data has an invalid shape", err)
	}
	status := strings.ToLower(strings.TrimSpace(raw.Status))
	if status == "preview_preparing" || status == "preparing" {
		return MediaTicket{}, &Error{Code: ErrorPreviewPreparing, Message: "media preview is still preparing"}
	}
	if status == "preview_unavailable" || status == "unavailable" {
		return MediaTicket{}, &Error{Code: ErrorPreviewUnavailable, Message: "media preview is unavailable"}
	}
	parsed, err := url.Parse(strings.TrimSpace(raw.URL))
	schemeAllowed := parsed != nil && (parsed.Scheme == "https" || (allowHTTP && parsed.Scheme == "http"))
	if err != nil || !schemeAllowed || parsed.Host == "" || parsed.User != nil {
		return MediaTicket{}, &Error{Code: ErrorInvalidResponse, Message: "media preview ticket URL is invalid"}
	}
	if raw.ExpiresAt <= 0 {
		return MediaTicket{}, invalidResponse("media preview ticket is missing expiry", nil)
	}
	return MediaTicket{
		ReadURI:        parsed,
		ExpiresAt:      raw.ExpiresAt,
		Status:         status,
		IsProxyPreview: raw.IsProxyPreview,
	}, nil
}
