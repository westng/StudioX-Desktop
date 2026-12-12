package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	exportPollInterval = 1200 * time.Millisecond
	exportPollMaxWait  = 3 * time.Minute
)

// DownloadTicket describes a short-lived single-material download ticket.
type DownloadTicket struct {
	Mode        string
	DownloadURI *url.URL
	FileName    string
	MimeType    string
}

// DownloadPackage describes a batch ZIP download ticket or async export task.
type DownloadPackage struct {
	Mode        string
	ExportID    string
	Status      string
	FileName    string
	MimeType    string
	DownloadURI *url.URL
	Manifest    string
	ExpiresAt   int64
}

// IssueDownloadTicket requests a short-lived download URL for a single material.
func (c *Client) IssueDownloadTicket(ctx context.Context, materialID string) (DownloadTicket, error) {
	numericID, err := strconv.ParseInt(strings.TrimSpace(materialID), 10, 64)
	if err != nil || numericID < 1 {
		return DownloadTicket{}, &Error{Code: ErrorInvalidRequest, Message: "material ID must be a positive numeric identity", Cause: err}
	}
	var envelope json.RawMessage
	endpoint := fmt.Sprintf("admin/library/material/download-ticket/%d", numericID)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &envelope); err != nil {
		return DownloadTicket{}, err
	}
	var raw struct {
		Mode        string `json:"mode"`
		DownloadURL string `json:"download_url"`
		Name        string `json:"name"`
		MimeType    string `json:"mime_type"`
	}
	if err := json.Unmarshal(envelope, &raw); err != nil {
		return DownloadTicket{}, invalidResponse("material download ticket has an invalid shape", err)
	}
	allowHTTP := c.baseURL != nil && c.baseURL.Scheme == "http"
	parsed, err := parseDownloadURL(raw.DownloadURL, allowHTTP)
	if err != nil {
		return DownloadTicket{}, err
	}
	return DownloadTicket{
		Mode:        strings.TrimSpace(raw.Mode),
		DownloadURI: parsed,
		FileName:    strings.TrimSpace(raw.Name),
		MimeType:    strings.TrimSpace(raw.MimeType),
	}, nil
}

// CreateResourcesDownloadPackage requests a batch ZIP download package for multiple materials.
func (c *Client) CreateResourcesDownloadPackage(ctx context.Context, materialIDs []string) (DownloadPackage, error) {
	ids := make([]int64, 0, len(materialIDs))
	seen := make(map[int64]struct{}, len(materialIDs))
	for _, rawID := range materialIDs {
		numericID, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
		if err != nil || numericID < 1 {
			return DownloadPackage{}, &Error{Code: ErrorInvalidRequest, Message: "material IDs must be positive numeric identities", Cause: err}
		}
		if _, exists := seen[numericID]; exists {
			continue
		}
		seen[numericID] = struct{}{}
		ids = append(ids, numericID)
	}
	if len(ids) == 0 {
		return DownloadPackage{}, &Error{Code: ErrorInvalidRequest, Message: "at least one material ID is required for package download"}
	}

	body := struct {
		ResourceIDs  []int64 `json:"resource_ids"`
		DeliveryMode string  `json:"delivery_mode"`
	}{
		ResourceIDs:  ids,
		DeliveryMode: "stream",
	}
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, "admin/library/material/resources/download", body, true, &envelope); err != nil {
		return DownloadPackage{}, err
	}
	allowHTTP := c.baseURL != nil && c.baseURL.Scheme == "http"
	return parseDownloadPackage(envelope, allowHTTP)
}

// GetExportStatus queries the state of an async MediaHub export package.
func (c *Client) GetExportStatus(ctx context.Context, exportID string) (DownloadPackage, error) {
	trimmed := strings.TrimSpace(exportID)
	if trimmed == "" {
		return DownloadPackage{}, &Error{Code: ErrorInvalidRequest, Message: "export ID is required"}
	}
	var envelope json.RawMessage
	endpoint := "admin/video-collab/network/export/" + url.PathEscape(trimmed)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &envelope); err != nil {
		return DownloadPackage{}, err
	}
	allowHTTP := c.baseURL != nil && c.baseURL.Scheme == "http"
	return parseDownloadPackage(envelope, allowHTTP)
}

// DownloadToWriter streams a single-material download ticket into dst.
func (c *Client) DownloadToWriter(ctx context.Context, ticket DownloadTicket, dst io.Writer, onProgress func(written, total int64)) (int64, error) {
	if ticket.DownloadURI == nil || dst == nil {
		return 0, &Error{Code: ErrorInvalidRequest, Message: "material download target is invalid"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ticket.DownloadURI.String(), nil)
	if err != nil {
		return 0, &Error{Code: ErrorInvalidResponse, Message: "material download request is invalid"}
	}
	return c.streamDownloadRequest(req, dst, onProgress)
}

// DownloadPackageToWriter streams a batch ZIP download package into dst.
func (c *Client) DownloadPackageToWriter(ctx context.Context, pkg DownloadPackage, dst io.Writer, onProgress func(written, total int64)) (int64, error) {
	if dst == nil {
		return 0, &Error{Code: ErrorInvalidRequest, Message: "package download destination is invalid"}
	}
	if pkg.Mode == "mediahub_stream" {
		if pkg.DownloadURI == nil || strings.TrimSpace(pkg.Manifest) == "" {
			return 0, invalidResponse("stream export ticket is missing download URL or manifest", nil)
		}
		form := url.Values{"manifest": {pkg.Manifest}}.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, pkg.DownloadURI.String(), strings.NewReader(form))
		if err != nil {
			return 0, &Error{Code: ErrorInvalidResponse, Message: "package download request is invalid"}
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return c.streamDownloadRequest(req, dst, onProgress)
	}

	current := pkg
	if current.DownloadURI == nil && current.ExportID != "" {
		deadline := time.NewTimer(exportPollMaxWait)
		defer deadline.Stop()
		ticker := time.NewTicker(exportPollInterval)
		defer ticker.Stop()
		for current.DownloadURI == nil {
			switch current.Status {
			case "failed", "expired", "canceled", "unknown":
				return 0, &Error{Code: ErrorServer, Message: "package export failed"}
			}
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-deadline.C:
				return 0, &Error{Code: ErrorTransport, Message: "package export timed out"}
			case <-ticker.C:
				next, err := c.GetExportStatus(ctx, current.ExportID)
				if err != nil {
					return 0, err
				}
				current = next
			}
		}
	}
	if current.DownloadURI == nil {
		return 0, invalidResponse("package download URL is missing", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, current.DownloadURI.String(), nil)
	if err != nil {
		return 0, &Error{Code: ErrorInvalidResponse, Message: "package download request is invalid"}
	}
	return c.streamDownloadRequest(req, dst, onProgress)
}

func (c *Client) streamDownloadRequest(req *http.Request, dst io.Writer, onProgress func(written, total int64)) (int64, error) {
	streamClient := &http.Client{
		Transport: c.httpClient.Transport,
		Timeout:   0,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := streamClient.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return 0, req.Context().Err()
		}
		return 0, &Error{Code: ErrorTransport, Message: "download stream request failed"}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		switch response.StatusCode {
		case http.StatusUnauthorized:
			return 0, &Error{Code: ErrorUnauthorized, Status: response.StatusCode, Message: "download session is unauthorized"}
		case http.StatusForbidden:
			return 0, &Error{Code: ErrorForbidden, Status: response.StatusCode, Message: "download permission denied"}
		case http.StatusNotFound:
			return 0, &Error{Code: ErrorNotFound, Status: response.StatusCode, Message: "download resource not found"}
		default:
			return 0, &Error{Code: ErrorServer, Status: response.StatusCode, Message: "download server returned an error"}
		}
	}

	buffer := make([]byte, 128<<10)
	var written int64
	total := response.ContentLength
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			nw, writeErr := dst.Write(buffer[:n])
			written += int64(nw)
			if writeErr != nil {
				return written, writeErr
			}
			if nw != n {
				return written, io.ErrShortWrite
			}
			if onProgress != nil {
				onProgress(written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if req.Context().Err() != nil {
				return written, req.Context().Err()
			}
			return written, &Error{Code: ErrorTransport, Message: "download stream interrupted"}
		}
	}
	return written, nil
}

func parseDownloadURL(raw string, allowHTTP bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	schemeAllowed := parsed != nil && (parsed.Scheme == "https" || (allowHTTP && parsed.Scheme == "http"))
	if err != nil || !schemeAllowed || parsed.Host == "" || parsed.User != nil {
		return nil, &Error{Code: ErrorInvalidResponse, Message: "download URL is invalid"}
	}
	return parsed, nil
}

func parseDownloadPackage(envelope json.RawMessage, allowHTTP bool) (DownloadPackage, error) {
	var raw struct {
		Mode        string `json:"mode"`
		ExportID    string `json:"export_id"`
		Status      string `json:"status"`
		Name        string `json:"name"`
		MimeType    string `json:"mime_type"`
		DownloadURL string `json:"download_url"`
		Manifest    string `json:"manifest"`
		ExpiresAt   int64  `json:"expires_at"`
	}
	if err := json.Unmarshal(envelope, &raw); err != nil {
		return DownloadPackage{}, invalidResponse("material download package has an invalid shape", err)
	}
	pkg := DownloadPackage{
		Mode:      strings.TrimSpace(raw.Mode),
		ExportID:  strings.TrimSpace(raw.ExportID),
		Status:    strings.ToLower(strings.TrimSpace(raw.Status)),
		FileName:  strings.TrimSpace(raw.Name),
		MimeType:  strings.TrimSpace(raw.MimeType),
		Manifest:  raw.Manifest,
		ExpiresAt: raw.ExpiresAt,
	}
	if strings.TrimSpace(raw.DownloadURL) != "" {
		parsed, err := parseDownloadURL(raw.DownloadURL, allowHTTP)
		if err != nil {
			return DownloadPackage{}, err
		}
		pkg.DownloadURI = parsed
	}
	if pkg.Mode == "" {
		if pkg.Manifest != "" {
			pkg.Mode = "mediahub_stream"
		} else {
			pkg.Mode = "mediahub_export"
		}
	}
	if pkg.DownloadURI == nil && pkg.ExportID == "" {
		return DownloadPackage{}, invalidResponse("material download package is missing download URL and export ID", nil)
	}
	return pkg, nil
}
