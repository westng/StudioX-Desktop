package cloud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxUploadDirDepth        = 32
	uploadControlTimeout     = 30 * time.Second
	uploadContentTimeout     = 2 * time.Minute
	uploadHealthTimeout      = 2500 * time.Millisecond
	uploadRetryBaseDelay     = 800 * time.Millisecond
	uploadMaxAdmissionDelay  = 10 * time.Second
	uploadMaxChunkRetries    = 3
	uploadLANChunkSize       = 128 << 20
	uploadLANMediumChunkSize = 64 << 20
	uploadWANChunkSize       = 16 << 20
	uploadResultPollInterval = 1 * time.Second
	uploadResultPollMaxWait  = 2 * time.Minute
)

// UploadDirectory represents a directory node in the Cloud ingest directory tree.
type UploadDirectory struct {
	ID             int64
	Name           string
	RelativePath   string
	CanCreateChild bool
	CanUpload      bool
	Children       []UploadDirectory
}

// UploadRoute describes the resolved Cloud/MediaHub upload route.
type UploadRoute struct {
	AccessMode     string
	NodeID         string
	GatewayID      string
	GatewayBaseURL string
}

// UploadTicketRequest carries the parameters for reserving a MediaHub Upload V3 ticket.
type UploadTicketRequest struct {
	Route            UploadRoute
	BusinessType     string
	ParentID         int64
	FileName         string
	FileSize         int64
	RelativePath     string
	TagIDs           []int64
	BatchID          string
	ItemNo           int
	ExpectedSHA256   string
	UploadSessionID  string
	RetryOfOperation string
}

// UploadGrant is a signed single-action MediaHub Upload V3 grant.
type UploadGrant struct {
	URL           string `json:"url"`
	Method        string `json:"method"`
	Authorization string `json:"authorization"`
	ExpiresAt     int64  `json:"expires_at"`
	BodyJSON      string `json:"body_json"`
}

// UploadGrants holds the action grants issued for a MediaHub Upload V3 session.
type UploadGrants struct {
	Create  *UploadGrant `json:"create"`
	Status  *UploadGrant `json:"status"`
	Content *UploadGrant `json:"content"`
	Cancel  *UploadGrant `json:"cancel"`
}

// UploadIngressCandidate is a MediaHub ingress endpoint candidate.
type UploadIngressCandidate struct {
	Kind              string `json:"kind"`
	BaseURL           string `json:"base_url"`
	HealthURL         string `json:"health_url"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailable_reason"`
}

// UploadV3Ticket describes a Cloud-issued MediaHub Upload V3 ticket.
type UploadV3Ticket struct {
	OperationID         string
	UploadSessionID     string
	TargetNodeID        string
	TargetStorageRootID string
	TransferMode        string
	ProtocolVersion     string
	Generation          int64
	MaxChunkSize        int64
	ExpiresAt           int64
	IngressCandidates   []UploadIngressCandidate
	Grants              UploadGrants
}

// UploadTicketResult captures the three possible outcomes of upload-ticket reservation.
type UploadTicketResult struct {
	DigestRequired      bool
	DuplicateExisting   bool
	DuplicateResourceID int64
	Ticket              *UploadV3Ticket
}

// UploadV3Session is the session state returned by MediaHub Upload V3 endpoints.
type UploadV3Session struct {
	SchemaVersion       string `json:"schema_version"`
	ProtocolVersion     string `json:"protocol_version"`
	SessionID           string `json:"session_id"`
	OperationID         string `json:"operation_id"`
	TargetNodeID        string `json:"target_node_id"`
	TargetStorageRootID string `json:"target_storage_root_id"`
	Generation          int64  `json:"generation"`
	TotalSize           int64  `json:"total_size"`
	MaxChunkSize        int64  `json:"max_chunk_size"`
	CommittedOffset     int64  `json:"committed_offset"`
	State               string `json:"state"`
	SealedSHA256        string `json:"sealed_sha256"`
	PrefixSHA256        string `json:"prefix_sha256"`
	FailureCode         string `json:"failure_code"`
	FailureMessage      string `json:"failure_message"`
}

// UploadProjection describes the Cloud registration status of an upload operation.
type UploadProjection struct {
	OperationID         string
	BusinessType        string
	Status              string
	RegisteredAssetID   int64
	ItemID              int64
	ReservationReleased bool
	FailureMessage      string
	ProjectionCursor    string
}

// UploadProgress reports chunked transfer progress and phase transitions.
type UploadProgress struct {
	Stage         string
	UploadedBytes int64
	TotalBytes    int64
}

// ListVideoUploadDirectories reads the finished-video ingest directory tree.
func (c *Client) ListVideoUploadDirectories(ctx context.Context) ([]UploadDirectory, error) {
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "admin/ingest/videos/tree", nil, true, &envelope); err != nil {
		return nil, err
	}
	var raw struct {
		Items []rawUploadDirectory `json:"items"`
	}
	if err := json.Unmarshal(envelope, &raw); err != nil {
		return nil, invalidResponse("video upload directory tree has an invalid shape", err)
	}
	if raw.Items == nil {
		return nil, invalidResponse("video upload directory tree is missing items", nil)
	}
	return parseUploadDirectories(raw.Items, 1)
}

// CreateVideoUploadDirectory creates a subdirectory under parentID in the finished-video tree.
func (c *Client) CreateVideoUploadDirectory(ctx context.Context, parentID int64, name string) (UploadDirectory, error) {
	if parentID >= 0 {
		return UploadDirectory{}, &Error{Code: ErrorInvalidRequest, Message: "target upload directory is required"}
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 255 || strings.ContainsAny(trimmed, "/\\\x00") || trimmed == "." || trimmed == ".." {
		return UploadDirectory{}, &Error{Code: ErrorInvalidRequest, Message: "upload directory name is invalid"}
	}
	body := struct {
		ParentID int64  `json:"parent_id"`
		Name     string `json:"name"`
	}{
		ParentID: parentID,
		Name:     trimmed,
	}
	var raw rawUploadDirectory
	if err := c.doJSON(ctx, http.MethodPost, "admin/ingest/videos/create", body, true, &raw); err != nil {
		return UploadDirectory{}, err
	}
	return parseSingleUploadDirectory(raw, 1)
}

type rawUploadDirectory struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	RelativePath string `json:"relative_path"`
	Permissions  struct {
		CanCreateChild bool `json:"can_create_child"`
		CanUpload      bool `json:"can_upload"`
	} `json:"permissions"`
	Children []rawUploadDirectory `json:"children"`
}

func parseUploadDirectories(items []rawUploadDirectory, depth int) ([]UploadDirectory, error) {
	if depth > maxUploadDirDepth {
		return nil, invalidResponse("upload directory tree exceeds depth limit", nil)
	}
	out := make([]UploadDirectory, 0, len(items))
	for _, item := range items {
		parsed, err := parseSingleUploadDirectory(item, depth)
		if err != nil {
			return nil, err
		}
		out = append(out, parsed)
	}
	return out, nil
}

func parseSingleUploadDirectory(item rawUploadDirectory, depth int) (UploadDirectory, error) {
	if item.ID >= 0 {
		return UploadDirectory{}, invalidResponse("upload directory identity must be negative", nil)
	}
	name := strings.TrimSpace(item.Name)
	if name == "" {
		return UploadDirectory{}, invalidResponse("upload directory name is empty", nil)
	}
	var children []UploadDirectory
	if len(item.Children) > 0 {
		var err error
		children, err = parseUploadDirectories(item.Children, depth+1)
		if err != nil {
			return UploadDirectory{}, err
		}
	}
	return UploadDirectory{
		ID:             item.ID,
		Name:           name,
		RelativePath:   strings.TrimSpace(item.RelativePath),
		CanCreateChild: item.Permissions.CanCreateChild,
		CanUpload:      item.Permissions.CanUpload,
		Children:       children,
	}, nil
}

// GetUploadRoute reads the current Cloud network status and selects the MediaHub upload route.
func (c *Client) GetUploadRoute(ctx context.Context) (UploadRoute, error) {
	var raw struct {
		RecommendedMode         string `json:"recommended_mode"`
		AccessMode              string `json:"access_mode"`
		NodeID                  string `json:"node_id"`
		GatewayID               string `json:"gateway_id"`
		GatewayBaseURL          string `json:"gateway_base_url"`
		ExternalUploadAvailable bool   `json:"external_upload_available"`
		ExternalUploadNodeID    string `json:"external_upload_node_id"`
		Candidates              []struct {
			Mode      string `json:"mode"`
			GatewayID string `json:"gateway_id"`
			BaseURL   string `json:"base_url"`
		} `json:"candidates"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "admin/library/material/status", nil, true, &raw); err != nil {
		return UploadRoute{}, err
	}
	mode := strings.TrimSpace(raw.RecommendedMode)
	if mode == "" {
		mode = strings.TrimSpace(raw.AccessMode)
	}
	if mode == "" {
		mode = "external_fallback"
	}
	if mode == "external_fallback" {
		nodeID := strings.TrimSpace(raw.ExternalUploadNodeID)
		if !raw.ExternalUploadAvailable || nodeID == "" {
			return UploadRoute{}, &Error{Code: ErrorTransport, Message: "external upload node is unavailable"}
		}
		return UploadRoute{
			AccessMode: mode,
			NodeID:     nodeID,
		}, nil
	}
	gatewayID := strings.TrimSpace(raw.GatewayID)
	baseURL := strings.TrimSpace(raw.GatewayBaseURL)
	for _, candidate := range raw.Candidates {
		if strings.TrimSpace(candidate.Mode) == mode {
			if gatewayID == "" {
				gatewayID = strings.TrimSpace(candidate.GatewayID)
			}
			if baseURL == "" {
				baseURL = strings.TrimSpace(candidate.BaseURL)
			}
			break
		}
	}
	nodeID := strings.TrimSpace(raw.NodeID)
	if !strings.HasSuffix(mode, "_local") || gatewayID == "" || baseURL == "" || nodeID == "" {
		return UploadRoute{}, invalidResponse("upload route metadata is incomplete", nil)
	}
	return UploadRoute{
		AccessMode:     mode,
		NodeID:         nodeID,
		GatewayID:      gatewayID,
		GatewayBaseURL: baseURL,
	}, nil
}

// CreateUploadBatch creates a Cloud MediaHub upload batch identifier.
func (c *Client) CreateUploadBatch(ctx context.Context, businessType string, itemCount int) (string, error) {
	if businessType == "" || itemCount < 1 {
		return "", &Error{Code: ErrorInvalidRequest, Message: "upload batch business type and item count are required"}
	}
	body := struct {
		BusinessType string `json:"business_type"`
		ItemCount    int    `json:"item_count"`
	}{
		BusinessType: businessType,
		ItemCount:    itemCount,
	}
	var raw struct {
		BatchID string `json:"batch_id"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/upload-batch", body, true, &raw); err != nil {
		return "", err
	}
	batchID := strings.TrimSpace(raw.BatchID)
	if batchID == "" {
		return "", invalidResponse("upload batch response is missing batch_id", nil)
	}
	return batchID, nil
}

// ReserveUploadTicket requests a MediaHub Upload V3 reservation ticket from Cloud.
func (c *Client) ReserveUploadTicket(ctx context.Context, req UploadTicketRequest) (UploadTicketResult, error) {
	if req.ParentID >= 0 || strings.TrimSpace(req.BusinessType) == "" || strings.TrimSpace(req.FileName) == "" || req.FileSize < 1 {
		return UploadTicketResult{}, &Error{Code: ErrorInvalidRequest, Message: "upload ticket request parameters are invalid"}
	}
	payload := map[string]any{
		"access_mode":   req.Route.AccessMode,
		"business_type": req.BusinessType,
		"parent_id":     req.ParentID,
		"file_name":     req.FileName,
		"file_size":     req.FileSize,
		"relative_path": req.RelativePath,
		"tag_ids":       req.TagIDs,
	}
	if req.Route.NodeID != "" {
		payload["node_id"] = req.Route.NodeID
	}
	if req.Route.GatewayID != "" {
		payload["gateway_id"] = req.Route.GatewayID
	}
	if req.Route.GatewayBaseURL != "" {
		payload["gateway_base_url"] = req.Route.GatewayBaseURL
	}
	if req.BatchID != "" {
		payload["batch_id"] = req.BatchID
		payload["item_no"] = req.ItemNo
	}
	if req.ExpectedSHA256 != "" {
		payload["expected_sha256"] = req.ExpectedSHA256
	}
	if req.UploadSessionID != "" {
		payload["upload_session_id"] = req.UploadSessionID
	}
	if req.RetryOfOperation != "" {
		payload["retry_of_operation_id"] = req.RetryOfOperation
	}

	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/upload-ticket", payload, true, &envelope); err != nil {
		return UploadTicketResult{}, err
	}

	var raw struct {
		DigestRequired    bool `json:"digest_required"`
		DuplicateExisting bool `json:"duplicate_existing"`
		Item              *struct {
			ID           int64  `json:"id"`
			BusinessType string `json:"business_type"`
		} `json:"item"`
		UploadMode          string                   `json:"upload_mode"`
		UploadSessionID     string                   `json:"upload_session_id"`
		OperationID         string                   `json:"operation_id"`
		TargetNodeID        string                   `json:"target_node_id"`
		TargetStorageRootID string                   `json:"target_storage_root_id"`
		TransferMode        string                   `json:"transfer_mode"`
		ProtocolVersion     string                   `json:"protocol_version"`
		UploadProtocol      string                   `json:"upload_protocol"`
		Generation          int64                    `json:"generation"`
		MaxChunkSize        int64                    `json:"max_chunk_size"`
		ExpiresAt           int64                    `json:"expires_at"`
		IngressCandidates   []UploadIngressCandidate `json:"ingress_candidates"`
		Create              *UploadGrant             `json:"create"`
		Status              *UploadGrant             `json:"status"`
		Content             *UploadGrant             `json:"content"`
		Cancel              *UploadGrant             `json:"cancel"`
	}
	if err := json.Unmarshal(envelope, &raw); err != nil {
		return UploadTicketResult{}, invalidResponse("upload ticket response has an invalid shape", err)
	}
	if raw.DigestRequired {
		return UploadTicketResult{DigestRequired: true}, nil
	}
	if raw.DuplicateExisting {
		if raw.Item == nil || raw.Item.ID < 1 {
			return UploadTicketResult{}, invalidResponse("duplicate upload ticket response is missing item identity", nil)
		}
		if raw.Item.BusinessType != "" && raw.Item.BusinessType != req.BusinessType {
			return UploadTicketResult{}, invalidResponse("duplicate upload item business type does not match", nil)
		}
		return UploadTicketResult{
			DuplicateExisting:   true,
			DuplicateResourceID: raw.Item.ID,
		}, nil
	}

	if raw.ProtocolVersion != "offset_v3" ||
		(raw.UploadProtocol != "" && raw.UploadProtocol != "offset_v3") ||
		strings.TrimSpace(raw.OperationID) == "" ||
		raw.UploadSessionID != raw.OperationID ||
		strings.TrimSpace(raw.TargetNodeID) == "" ||
		strings.TrimSpace(raw.TargetStorageRootID) == "" ||
		raw.Generation < 1 ||
		raw.MaxChunkSize < 1 ||
		raw.Create == nil || raw.Status == nil || raw.Content == nil || raw.Cancel == nil {
		return UploadTicketResult{}, invalidResponse("MediaHub Upload V3 ticket is incomplete", nil)
	}
	allowHTTP := c.baseURL != nil && c.baseURL.Scheme == "http"
	for _, candidate := range raw.IngressCandidates {
		if !candidate.Available {
			continue
		}
		if _, err := parseUploadEndpointURL(candidate.BaseURL, allowHTTP); err != nil {
			return UploadTicketResult{}, err
		}
		if _, err := parseUploadEndpointURL(candidate.HealthURL, allowHTTP); err != nil {
			return UploadTicketResult{}, err
		}
	}
	for _, grant := range []*UploadGrant{raw.Create, raw.Status, raw.Content, raw.Cancel} {
		if strings.TrimSpace(grant.Authorization) == "" {
			return UploadTicketResult{}, invalidResponse("MediaHub Upload V3 grant is missing authorization", nil)
		}
		if _, err := parseUploadEndpointURL(grant.URL, allowHTTP); err != nil {
			return UploadTicketResult{}, err
		}
	}
	if strings.TrimSpace(raw.Create.BodyJSON) == "" {
		return UploadTicketResult{}, invalidResponse("MediaHub Upload V3 create grant is missing signed body", nil)
	}
	return UploadTicketResult{
		Ticket: &UploadV3Ticket{
			OperationID:         strings.TrimSpace(raw.OperationID),
			UploadSessionID:     strings.TrimSpace(raw.UploadSessionID),
			TargetNodeID:        strings.TrimSpace(raw.TargetNodeID),
			TargetStorageRootID: strings.TrimSpace(raw.TargetStorageRootID),
			TransferMode:        strings.TrimSpace(raw.TransferMode),
			ProtocolVersion:     raw.ProtocolVersion,
			Generation:          raw.Generation,
			MaxChunkSize:        raw.MaxChunkSize,
			ExpiresAt:           raw.ExpiresAt,
			IngressCandidates:   raw.IngressCandidates,
			Grants: UploadGrants{
				Create:  raw.Create,
				Status:  raw.Status,
				Content: raw.Content,
				Cancel:  raw.Cancel,
			},
		},
	}, nil
}

// RenewUploadGrants refreshes short-lived MediaHub Upload V3 action grants.
func (c *Client) RenewUploadGrants(ctx context.Context, operationID string, statusOnly bool) (UploadGrants, error) {
	trimmed := strings.TrimSpace(operationID)
	if trimmed == "" {
		return UploadGrants{}, &Error{Code: ErrorInvalidRequest, Message: "operation ID is required"}
	}
	segment := "upload-grants"
	if statusOnly {
		segment = "upload-status-grant"
	}
	endpoint := "admin/video-collab/network/" + segment + "/" + url.PathEscape(trimmed)
	var grants UploadGrants
	if err := c.doJSON(ctx, http.MethodPost, endpoint, nil, true, &grants); err != nil {
		return UploadGrants{}, err
	}
	return grants, nil
}

// GetUploadResult reads the Cloud registration projection for an upload operation.
func (c *Client) GetUploadResult(ctx context.Context, operationID, afterCursor string) (UploadProjection, error) {
	trimmed := strings.TrimSpace(operationID)
	if trimmed == "" {
		return UploadProjection{}, &Error{Code: ErrorInvalidRequest, Message: "operation ID is required"}
	}
	endpoint := "admin/video-collab/network/upload-result/" + url.PathEscape(trimmed) + "?wait_seconds=0"
	if strings.TrimSpace(afterCursor) != "" {
		endpoint += "&after_cursor=" + url.QueryEscape(strings.TrimSpace(afterCursor))
	}
	var raw struct {
		Operation struct {
			OperationID       string `json:"operation_id"`
			BusinessType      string `json:"business_type"`
			Status            string `json:"status"`
			RegisteredAssetID *int64 `json:"registered_asset_id"`
			FailureMessage    string `json:"failure_message"`
			Recovery          *struct {
				ReservationReleased bool `json:"reservation_released"`
			} `json:"recovery"`
		} `json:"operation"`
		Item *struct {
			ID           int64  `json:"id"`
			BusinessType string `json:"business_type"`
		} `json:"item"`
		ProjectionCursor string `json:"projection_cursor"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &raw); err != nil {
		return UploadProjection{}, err
	}
	projection := UploadProjection{
		OperationID:      strings.TrimSpace(raw.Operation.OperationID),
		BusinessType:     strings.TrimSpace(raw.Operation.BusinessType),
		Status:           strings.TrimSpace(raw.Operation.Status),
		FailureMessage:   strings.TrimSpace(raw.Operation.FailureMessage),
		ProjectionCursor: strings.TrimSpace(raw.ProjectionCursor),
	}
	if raw.Operation.RegisteredAssetID != nil {
		projection.RegisteredAssetID = *raw.Operation.RegisteredAssetID
	}
	if raw.Operation.Recovery != nil {
		projection.ReservationReleased = raw.Operation.Recovery.ReservationReleased
	}
	if raw.Item != nil {
		if raw.Item.BusinessType != "" && raw.Item.BusinessType != projection.BusinessType {
			return UploadProjection{}, invalidResponse("upload result asset business type mismatch", nil)
		}
		projection.ItemID = raw.Item.ID
	}
	return projection, nil
}

// WaitUploadRegistration polls Cloud until the upload operation registers an asset or releases its reservation.
func (c *Client) WaitUploadRegistration(ctx context.Context, operationID, businessType string) (UploadProjection, error) {
	deadline := time.NewTimer(uploadResultPollMaxWait)
	defer deadline.Stop()
	cursor := ""
	for {
		projection, err := c.GetUploadResult(ctx, operationID, cursor)
		if err != nil {
			return UploadProjection{}, err
		}
		if projection.OperationID != operationID || (businessType != "" && projection.BusinessType != businessType) {
			return UploadProjection{}, invalidResponse("upload result projection does not match operation", nil)
		}
		if projection.Status == "registered" {
			if projection.ItemID < 1 || (projection.RegisteredAssetID > 0 && projection.RegisteredAssetID != projection.ItemID) {
				return UploadProjection{}, invalidResponse("registered upload projection is missing matching asset ID", nil)
			}
			return projection, nil
		}
		if projection.ReservationReleased {
			return projection, &Error{Code: ErrorServer, Message: "upload reservation was released before registration"}
		}
		cursor = projection.ProjectionCursor
		select {
		case <-ctx.Done():
			return UploadProjection{}, ctx.Err()
		case <-deadline.C:
			return UploadProjection{}, &Error{Code: ErrorTransport, Message: "waiting for upload registration timed out"}
		case <-time.After(uploadResultPollInterval):
		}
	}
}

// ExecuteUploadV3 streams a local file to a MediaHub Upload V3 ingress node with incremental SHA-256 verification.
func (c *Client) ExecuteUploadV3(
	ctx context.Context,
	source io.ReadSeeker,
	totalSize int64,
	ticket *UploadV3Ticket,
	onProgress func(UploadProgress),
) error {
	if source == nil || totalSize < 1 || ticket == nil {
		return &Error{Code: ErrorInvalidRequest, Message: "upload source and ticket are required"}
	}
	report := func(stage string, uploaded int64) {
		if onProgress != nil {
			onProgress(UploadProgress{Stage: stage, UploadedBytes: uploaded, TotalBytes: totalSize})
		}
	}

	candidates := orderUploadCandidates(ticket.IngressCandidates, ticket.TransferMode)
	if len(candidates) == 0 {
		return &Error{Code: ErrorTransport, Message: "no available MediaHub upload ingress candidate"}
	}
	report("waiting_admission", 0)
	candidate, err := c.selectReachableUploadCandidate(ctx, candidates)
	if err != nil {
		return err
	}

	grants := ticket.Grants
	session, err := c.createUploadV3Session(ctx, ticket, &grants, candidate, func() {
		report("waiting_admission", 0)
	})
	if err != nil {
		return err
	}
	if err := validateUploadV3Session(session, ticket, totalSize); err != nil {
		return err
	}

	hasher := sha256.New()
	var hashedOffset int64
	if session.CommittedOffset > 0 {
		statusSession, statusErr := c.readUploadV3Status(ctx, ticket, &grants, candidate, true, false)
		if statusErr != nil {
			return statusErr
		}
		if err := validateUploadV3Session(statusSession, ticket, totalSize); err != nil {
			return err
		}
		session = statusSession
		prefixHash, err := hashFileRange(source, 0, session.CommittedOffset, hasher)
		if err != nil {
			return err
		}
		hashedOffset = session.CommittedOffset
		if session.PrefixSHA256 == "" || session.PrefixSHA256 != prefixHash {
			return &Error{Code: ErrorConflict, Message: "existing upload prefix digest does not match local file"}
		}
	}

	report("uploading", session.CommittedOffset)
	for session.State == "receiving" && session.CommittedOffset < totalSize {
		if err := ctx.Err(); err != nil {
			c.bestEffortCancelUploadV3(ticket, &grants, candidate)
			return err
		}
		offset := session.CommittedOffset
		chunkSize := chooseUploadChunkSize(ticket.MaxChunkSize, totalSize, candidate.Kind)
		end := offset + chunkSize
		if end > totalSize {
			end = totalSize
		}
		if hashedOffset != offset {
			hasher.Reset()
			if _, err := hashFileRange(source, 0, offset, hasher); err != nil {
				return err
			}
			hashedOffset = offset
		}
		finalDigest := ""
		if end == totalSize {
			digest, err := hashFileRange(source, offset, end, hasher)
			if err != nil {
				return err
			}
			hashedOffset = end
			finalDigest = digest
		} else {
			if _, err := hashFileRange(source, offset, end, hasher); err != nil {
				return err
			}
			hashedOffset = end
		}

		var accepted bool
		var lastErr error
		for attempt := 0; attempt <= uploadMaxChunkRetries; attempt++ {
			if err := ctx.Err(); err != nil {
				c.bestEffortCancelUploadV3(ticket, &grants, candidate)
				return err
			}
			nextSession, putErr := c.putUploadV3Chunk(ctx, ticket, &grants, candidate, session.Generation, source, offset, end-offset, finalDigest)
			if putErr == nil {
				if err := validateUploadV3Session(nextSession, ticket, totalSize); err != nil {
					return err
				}
				if nextSession.CommittedOffset < offset || nextSession.CommittedOffset > totalSize || (nextSession.State == "receiving" && nextSession.CommittedOffset != end) {
					return invalidResponse("MediaHub did not persist full uploaded chunk", nil)
				}
				session = nextSession
				accepted = true
				report("uploading", session.CommittedOffset)
				break
			}
			lastErr = putErr
			if ctx.Err() != nil {
				c.bestEffortCancelUploadV3(ticket, &grants, candidate)
				return ctx.Err()
			}
			var reqErr *uploadNodeRequestError
			if errors.As(putErr, &reqErr) && (reqErr.Status == http.StatusUnauthorized || reqErr.Status == http.StatusForbidden) {
				refreshed, renewErr := c.RenewUploadGrants(ctx, ticket.OperationID, false)
				if renewErr != nil {
					return renewErr
				}
				mergeUploadGrants(&grants, refreshed)
				continue
			}
			if errors.As(putErr, &reqErr) && !reqErr.Retryable && reqErr.Status != http.StatusTooManyRequests && reqErr.Status < 500 {
				return &Error{Code: ErrorInvalidRequest, Status: reqErr.Status, Message: "MediaHub rejected upload chunk"}
			}
			if attempt < uploadMaxChunkRetries {
				delay := uploadRetryBaseDelay << attempt
				if errors.As(putErr, &reqErr) && reqErr.RetryAfter > 0 {
					delay = reqErr.RetryAfter
				}
				if err := sleepWithContext(ctx, delay); err != nil {
					c.bestEffortCancelUploadV3(ticket, &grants, candidate)
					return err
				}
			}
		}
		if !accepted {
			return normalizeUploadNodeError(lastErr)
		}
	}

	if session.CommittedOffset != totalSize || (session.State != "sealing" && session.State != "committing" && session.State != "committed") {
		return &Error{Code: ErrorServer, Message: "MediaHub upload session did not enter validation phase"}
	}
	report("validating", totalSize)
	return nil
}

// ComputeFileSHA256 computes the lowercase hex SHA-256 digest of source from offset 0.
func ComputeFileSHA256(source io.ReadSeeker) (string, error) {
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, source); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

type uploadNodeRequestError struct {
	Status     int
	Code       string
	Retryable  bool
	RetryAfter time.Duration
}

func (e *uploadNodeRequestError) Error() string {
	return fmt.Sprintf("MediaHub upload request failed (%d %s)", e.Status, e.Code)
}

func (c *Client) uploadHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: c.httpClient.Transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func orderUploadCandidates(candidates []UploadIngressCandidate, transferMode string) []UploadIngressCandidate {
	preferred := "public_ingress"
	if transferMode == "lan" {
		preferred = "lan_direct"
	}
	var first, rest []UploadIngressCandidate
	for _, candidate := range candidates {
		if !candidate.Available || strings.TrimSpace(candidate.BaseURL) == "" || strings.TrimSpace(candidate.HealthURL) == "" {
			continue
		}
		if candidate.Kind == preferred {
			first = append(first, candidate)
		} else {
			rest = append(rest, candidate)
		}
	}
	return append(first, rest...)
}

func (c *Client) selectReachableUploadCandidate(ctx context.Context, candidates []UploadIngressCandidate) (UploadIngressCandidate, error) {
	healthClient := c.uploadHTTPClient(uploadHealthTimeout)
	for _, candidate := range candidates {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate.HealthURL, nil)
		if err != nil {
			continue
		}
		resp, err := healthClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return UploadIngressCandidate{}, ctx.Err()
			}
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return candidate, nil
		}
	}
	return UploadIngressCandidate{}, &Error{Code: ErrorTransport, Message: "no reachable MediaHub upload node"}
}

func (c *Client) createUploadV3Session(
	ctx context.Context,
	ticket *UploadV3Ticket,
	grants *UploadGrants,
	candidate UploadIngressCandidate,
	onWait func(),
) (UploadV3Session, error) {
	var attempt int
	authRefreshed := false
	var lastErr error
	deadline := time.Unix(ticket.ExpiresAt, 0)
	if ticket.ExpiresAt <= 0 {
		deadline = time.Now().Add(2 * time.Minute)
	}
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return UploadV3Session{}, err
		}
		grant := grants.Create
		if grant == nil || strings.TrimSpace(grant.BodyJSON) == "" {
			return UploadV3Session{}, invalidResponse("MediaHub create grant is missing", nil)
		}
		rebasedURL, err := rebaseUploadGrantURL(grant.URL, candidate.BaseURL)
		if err != nil {
			return UploadV3Session{}, err
		}
		session, reqErr := c.doUploadV3SessionRequest(ctx, http.MethodPost, rebasedURL, grant.Authorization, map[string]string{
			"Content-Type": "application/json",
		}, strings.NewReader(grant.BodyJSON), int64(len(grant.BodyJSON)), uploadControlTimeout)
		if reqErr == nil {
			return session, nil
		}
		lastErr = reqErr
		if ctx.Err() != nil {
			return UploadV3Session{}, ctx.Err()
		}
		var nodeErr *uploadNodeRequestError
		isAuthErr := errors.As(reqErr, &nodeErr) && (nodeErr.Status == http.StatusUnauthorized || nodeErr.Status == http.StatusForbidden)
		if isAuthErr && !authRefreshed {
			authRefreshed = true
			refreshed, renewErr := c.RenewUploadGrants(ctx, ticket.OperationID, false)
			if renewErr == nil {
				mergeUploadGrants(grants, refreshed)
			}
		}
		if existing, statusErr := c.readUploadV3Status(ctx, ticket, grants, candidate, false, false); statusErr == nil {
			return existing, nil
		}
		retryable := isAuthErr && authRefreshed
		if !retryable && errors.As(reqErr, &nodeErr) {
			retryable = nodeErr.Retryable || nodeErr.Status == http.StatusTooManyRequests || nodeErr.Status == http.StatusBadGateway || nodeErr.Status == http.StatusServiceUnavailable || nodeErr.Status == http.StatusGatewayTimeout
		}
		if !retryable && !errors.As(reqErr, &nodeErr) {
			retryable = true
		}
		if !retryable {
			return UploadV3Session{}, normalizeUploadNodeError(reqErr)
		}
		if onWait != nil {
			onWait()
		}
		delay := uploadRetryBaseDelay << min(attempt, 4)
		if errors.As(reqErr, &nodeErr) && nodeErr.RetryAfter > 0 {
			delay = nodeErr.RetryAfter
		}
		if delay > uploadMaxAdmissionDelay {
			delay = uploadMaxAdmissionDelay
		}
		if remaining := time.Until(deadline); remaining < delay {
			delay = max(remaining, 0)
		}
		if err := sleepWithContext(ctx, delay); err != nil {
			return UploadV3Session{}, err
		}
		attempt++
	}
	return UploadV3Session{}, normalizeUploadNodeError(lastErr)
}

func (c *Client) readUploadV3Status(
	ctx context.Context,
	ticket *UploadV3Ticket,
	grants *UploadGrants,
	candidate UploadIngressCandidate,
	includePrefix bool,
	forceRefresh bool,
) (UploadV3Session, error) {
	if forceRefresh || grants.Status == nil {
		refreshed, err := c.RenewUploadGrants(ctx, ticket.OperationID, true)
		if err != nil {
			return UploadV3Session{}, err
		}
		mergeUploadGrants(grants, refreshed)
	}
	if grants.Status == nil {
		return UploadV3Session{}, invalidResponse("MediaHub status grant is missing", nil)
	}
	rebasedURL, err := rebaseUploadGrantURL(grants.Status.URL, candidate.BaseURL)
	if err != nil {
		return UploadV3Session{}, err
	}
	if includePrefix {
		parsed, parseErr := url.Parse(rebasedURL)
		if parseErr != nil {
			return UploadV3Session{}, invalidResponse("MediaHub status URL is invalid", parseErr)
		}
		query := parsed.Query()
		query.Set("include_prefix_sha256", "1")
		parsed.RawQuery = query.Encode()
		rebasedURL = parsed.String()
	}
	return c.doUploadV3SessionRequest(ctx, http.MethodGet, rebasedURL, grants.Status.Authorization, nil, nil, 0, uploadControlTimeout)
}

func (c *Client) putUploadV3Chunk(
	ctx context.Context,
	ticket *UploadV3Ticket,
	grants *UploadGrants,
	candidate UploadIngressCandidate,
	generation int64,
	source io.ReadSeeker,
	offset int64,
	length int64,
	finalDigest string,
) (UploadV3Session, error) {
	if grants.Content == nil {
		return UploadV3Session{}, invalidResponse("MediaHub content grant is missing", nil)
	}
	rebasedURL, err := rebaseUploadGrantURL(grants.Content.URL, candidate.BaseURL)
	if err != nil {
		return UploadV3Session{}, err
	}
	if _, err := source.Seek(offset, io.SeekStart); err != nil {
		return UploadV3Session{}, err
	}
	headers := map[string]string{
		"Content-Type":      "application/octet-stream",
		"Upload-Offset":     strconv.FormatInt(offset, 10),
		"Upload-Generation": strconv.FormatInt(generation, 10),
	}
	if finalDigest != "" {
		headers["Upload-File-SHA256"] = finalDigest
	}
	return c.doUploadV3SessionRequest(ctx, http.MethodPut, rebasedURL, grants.Content.Authorization, headers, io.LimitReader(source, length), length, uploadContentTimeout)
}

func (c *Client) bestEffortCancelUploadV3(ticket *UploadV3Ticket, grants *UploadGrants, candidate UploadIngressCandidate) {
	if grants.Cancel == nil {
		return
	}
	rebasedURL, err := rebaseUploadGrantURL(grants.Cancel.URL, candidate.BaseURL)
	if err != nil {
		return
	}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = c.doUploadV3SessionRequest(cancelCtx, http.MethodPost, rebasedURL, grants.Cancel.Authorization, nil, nil, 0, 5*time.Second)
}

func (c *Client) doUploadV3SessionRequest(
	ctx context.Context,
	method string,
	targetURL string,
	authorization string,
	headers map[string]string,
	body io.Reader,
	contentLength int64,
	timeout time.Duration,
) (UploadV3Session, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, body)
	if err != nil {
		return UploadV3Session{}, &Error{Code: ErrorInvalidResponse, Message: "MediaHub upload request is invalid"}
	}
	if contentLength > 0 {
		req.ContentLength = contentLength
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", "application/json")
	for key, val := range headers {
		req.Header.Set(key, val)
	}
	resp, err := c.uploadHTTPClient(timeout).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return UploadV3Session{}, ctx.Err()
		}
		return UploadV3Session{}, &Error{Code: ErrorTransport, Message: "MediaHub upload request failed"}
	}
	defer resp.Body.Close()
	rawBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return UploadV3Session{}, &Error{Code: ErrorTransport, Message: "MediaHub upload response interrupted"}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errPayload struct {
			Error struct {
				Code      string `json:"code"`
				Retryable bool   `json:"retryable"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rawBody, &errPayload)
		code := strings.TrimSpace(errPayload.Error.Code)
		if code == "" {
			code = "mediahub_upload_v3_request_failed"
		}
		var retryAfter time.Duration
		if sec, parseErr := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); parseErr == nil && sec > 0 {
			retryAfter = time.Duration(sec) * time.Second
		}
		return UploadV3Session{}, &uploadNodeRequestError{
			Status:     resp.StatusCode,
			Code:       code,
			Retryable:  errPayload.Error.Retryable,
			RetryAfter: retryAfter,
		}
	}
	var session UploadV3Session
	if err := json.Unmarshal(bytes.TrimSpace(rawBody), &session); err != nil {
		return UploadV3Session{}, invalidResponse("MediaHub Upload V3 session payload is invalid", err)
	}
	if session.ProtocolVersion != "offset_v3" || session.SessionID == "" || session.OperationID == "" || session.State == "" {
		return UploadV3Session{}, invalidResponse("MediaHub Upload V3 session fields are incomplete", nil)
	}
	return session, nil
}

func rebaseUploadGrantURL(grantURL, candidateBaseURL string) (string, error) {
	orig, err := url.Parse(strings.TrimSpace(grantURL))
	if err != nil {
		return "", invalidResponse("MediaHub grant URL is invalid", err)
	}
	base, err := url.Parse(strings.TrimSpace(candidateBaseURL))
	if err != nil {
		return "", invalidResponse("MediaHub ingress base URL is invalid", err)
	}
	base.Path = strings.TrimRight(base.Path, "/") + orig.Path
	base.RawQuery = orig.RawQuery
	base.Fragment = ""
	return base.String(), nil
}

func parseUploadEndpointURL(raw string, allowHTTP bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	schemeAllowed := parsed != nil && (parsed.Scheme == "https" || (allowHTTP && parsed.Scheme == "http"))
	if err != nil || !schemeAllowed || parsed.Host == "" || parsed.User != nil {
		return nil, &Error{Code: ErrorInvalidResponse, Message: "MediaHub upload endpoint URL is invalid"}
	}
	return parsed, nil
}

func chooseUploadChunkSize(maxChunkSize, totalSize int64, ingressKind string) int64 {
	target := int64(uploadWANChunkSize)
	if ingressKind == "lan_direct" {
		if totalSize <= uploadLANChunkSize {
			target = uploadLANMediumChunkSize
		} else {
			target = uploadLANChunkSize
		}
	}
	if maxChunkSize > 0 && maxChunkSize < target {
		return maxChunkSize
	}
	return target
}

func validateUploadV3Session(session UploadV3Session, ticket *UploadV3Ticket, totalSize int64) error {
	if session.SessionID != ticket.UploadSessionID ||
		session.OperationID != ticket.OperationID ||
		session.TargetNodeID != ticket.TargetNodeID ||
		session.TargetStorageRootID != ticket.TargetStorageRootID ||
		session.Generation != ticket.Generation ||
		session.TotalSize != totalSize {
		return invalidResponse("MediaHub Upload V3 session identity does not match ticket", nil)
	}
	switch session.State {
	case "canceled", "cancel_requested", "failed", "expired":
		return &Error{Code: ErrorServer, Message: "MediaHub upload session terminated"}
	}
	return nil
}

func hashFileRange(source io.ReadSeeker, start, end int64, hasher io.Writer) (string, error) {
	if end < start {
		return "", &Error{Code: ErrorInvalidRequest, Message: "invalid hash range"}
	}
	if _, err := source.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	if end > start {
		if _, err := io.CopyN(hasher, source, end-start); err != nil {
			return "", err
		}
	}
	type sumProvider interface {
		Sum([]byte) []byte
	}
	if sp, ok := hasher.(sumProvider); ok {
		return hex.EncodeToString(sp.Sum(nil)), nil
	}
	return "", nil
}

func mergeUploadGrants(dst *UploadGrants, src UploadGrants) {
	if src.Create != nil {
		dst.Create = src.Create
	}
	if src.Status != nil {
		dst.Status = src.Status
	}
	if src.Content != nil {
		dst.Content = src.Content
	}
	if src.Cancel != nil {
		dst.Cancel = src.Cancel
	}
}

func normalizeUploadNodeError(err error) error {
	if err == nil {
		return &Error{Code: ErrorServer, Message: "MediaHub upload failed"}
	}
	var cloudErr *Error
	if errors.As(err, &cloudErr) {
		return cloudErr
	}
	var reqErr *uploadNodeRequestError
	if errors.As(err, &reqErr) {
		switch reqErr.Status {
		case http.StatusUnauthorized:
			return &Error{Code: ErrorUnauthorized, Status: reqErr.Status, Message: "MediaHub upload authorization expired"}
		case http.StatusForbidden:
			return &Error{Code: ErrorForbidden, Status: reqErr.Status, Message: "MediaHub upload permission denied"}
		case http.StatusTooManyRequests:
			return &Error{Code: ErrorRateLimited, Status: reqErr.Status, Message: "MediaHub upload node is busy"}
		case http.StatusServiceUnavailable:
			return &Error{Code: ErrorServer, Status: reqErr.Status, Message: "MediaHub upload node is temporarily unavailable"}
		default:
			return &Error{Code: ErrorServer, Status: reqErr.Status, Message: "MediaHub upload node rejected request"}
		}
	}
	return &Error{Code: ErrorTransport, Message: "MediaHub upload transfer failed"}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
