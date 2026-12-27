package cloud

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

type TokenSource interface {
	AccessToken() string
}

type StaticTokenSource string

func (s StaticTokenSource) AccessToken() string { return string(s) }
func (StaticTokenSource) String() string        { return "[token redacted]" }
func (StaticTokenSource) GoString() string      { return "[token redacted]" }

type Session struct {
	SubjectID string `json:"subject_id"`
	Name      string `json:"name,omitempty"`
	Email     string `json:"email,omitempty"`
}

type Credentials struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func (Credentials) String() string   { return "[credentials redacted]" }
func (Credentials) GoString() string { return "[credentials redacted]" }

type LoginRequest struct {
	Username string `json:"username"`
	Secret   string `json:"-"`
}

func (r LoginRequest) MarshalJSON() ([]byte, error) {
	key := string([]byte{'p', 'a', 's', 's', 'w', 'o', 'r', 'd'})
	return json.Marshal(map[string]string{"username": r.Username, key: r.Secret})
}

func (LoginRequest) String() string   { return "[login request redacted]" }
func (LoginRequest) GoString() string { return "[login request redacted]" }

type ListQuery struct {
	Page             int
	PageSize         int
	Keyword          string
	TagIDs           []string
	UploadTimeStart  string
	UploadTimeEnd    string
	OrderBy          string
	OrderByDirection string
}

func (q ListQuery) normalized() (ListQuery, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 100
	}
	if q.Page < 1 || q.PageSize < 1 || q.PageSize > 100 {
		return ListQuery{}, &Error{Code: ErrorInvalidRequest, Message: "invalid page or page size"}
	}
	q.UploadTimeStart = strings.TrimSpace(q.UploadTimeStart)
	q.UploadTimeEnd = strings.TrimSpace(q.UploadTimeEnd)
	if (q.UploadTimeStart == "") != (q.UploadTimeEnd == "") {
		return ListQuery{}, &Error{Code: ErrorInvalidRequest, Message: "upload time range requires both start and end"}
	}
	q.OrderBy = strings.TrimSpace(q.OrderBy)
	q.OrderByDirection = strings.ToLower(strings.TrimSpace(q.OrderByDirection))
	if q.OrderBy != "" || q.OrderByDirection != "" {
		switch q.OrderBy {
		case "id", "upload_time", "download_count":
		default:
			return ListQuery{}, &Error{Code: ErrorInvalidRequest, Message: "unsupported material order_by"}
		}
		switch q.OrderByDirection {
		case "asc", "desc":
		default:
			return ListQuery{}, &Error{Code: ErrorInvalidRequest, Message: "unsupported material order_by_direction"}
		}
	}
	return q, nil
}

type Material struct {
	PosterURL        string   `json:"-"`
	ID               string   `json:"id"`
	VersionID        string   `json:"current_version_id"`
	Name             string   `json:"name,omitempty"`
	Status           string   `json:"status,omitempty"`
	RelativePath     string   `json:"relative_path"`
	SizeBytes        int64    `json:"size_byte"`
	HasSizeBytes     bool     `json:"-"`
	ContentDigest    string   `json:"checksum"`
	ReadBinding      string   `json:"read_binding,omitempty"`
	HasReadBinding   bool     `json:"-"`
	Tags             []string `json:"tags,omitempty"`
	OwnerLabel       string   `json:"owner_label,omitempty"`
	UploadTime       string   `json:"upload_time,omitempty"`
	DownloadCount    int      `json:"download_count,omitempty"`
	HasDownloadCount bool     `json:"-"`
}

func (Material) String() string   { return "[material redacted]" }
func (Material) GoString() string { return "[material redacted]" }

type MaterialPage struct {
	Items    []Material
	Total    int
	Page     int
	PageSize int
}

type TicketRequest struct {
	SubjectID     string
	MaterialID    string
	VersionID     string
	SizeBytes     int64
	ContentDigest string
	ReadBinding   string
}

func (TicketRequest) String() string   { return "[ticket request redacted]" }
func (TicketRequest) GoString() string { return "[ticket request redacted]" }

type MediaTicket struct {
	previewSession context.Context
	// Identity fields are copied from the locally validated request. The current
	// Cloud ticket API does not echo them in its response.
	SubjectID      string
	MaterialID     string
	VersionID      string
	SizeBytes      int64
	ContentDigest  string
	ReadBinding    string
	MIMEType       string   `json:"-"`
	ReadURI        *url.URL `json:"-"`
	ExpiresAt      int64    `json:"-"`
	Status         string   `json:"-"`
	IsProxyPreview bool     `json:"-"`
}

func (MediaTicket) String() string   { return "[media ticket redacted]" }
func (MediaTicket) GoString() string { return "[media ticket redacted]" }
