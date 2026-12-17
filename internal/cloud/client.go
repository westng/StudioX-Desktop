package cloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultPageSize = 100
	maxPageCount    = 10000
)

// Client is a small, transport-only Cloud API client. Domain and UI packages
// depend on its interfaces and models, never on HTTP details.
type Client struct {
	baseURL      *url.URL
	httpClient   *http.Client
	tokens       TokenSource
	now          func() time.Time
	refreshMu    sync.Mutex
	store        CredentialsStore
	networkMu    sync.Mutex
	probeMu      sync.Mutex
	networkCtx   string
	networkToken string
	networkUntil time.Time
}

func NewClient(baseURL string, httpClient *http.Client, tokens TokenSource) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || !validCloudBaseURL(parsed) {
		return nil, &Error{Code: ErrorInvalidConfig, Message: "base URL must be HTTPS or loopback HTTP", Cause: err}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	var contextBytes [16]byte
	if _, err := rand.Read(contextBytes[:]); err != nil {
		return nil, &Error{Code: ErrorInvalidConfig, Message: "network context could not be initialized", Cause: err}
	}
	return &Client{baseURL: parsed, httpClient: httpClient, tokens: tokens, now: time.Now, networkCtx: hex.EncodeToString(contextBytes[:])}, nil
}

func validCloudBaseURL(parsed *url.URL) bool {
	if parsed == nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	if parsed.Scheme != "http" {
		return false
	}

	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

type LoginResult struct {
	Credentials Credentials
	Session     Session
}

func (LoginResult) String() string   { return "[login result redacted]" }
func (LoginResult) GoString() string { return "[login result redacted]" }

func (c *Client) Login(ctx context.Context, request LoginRequest) (LoginResult, error) {
	if strings.TrimSpace(request.Username) == "" || request.Secret == "" {
		return LoginResult{}, &Error{Code: ErrorInvalidRequest, Message: "username and credential are required"}
	}
	var data json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, "admin/passport/login", request, false, &data); err != nil {
		return LoginResult{}, err
	}
	credentials, err := parseCredentials(data)
	if err != nil {
		return LoginResult{}, err
	}
	// Login only establishes credentials. The account identity comes from the
	// authenticated getInfo endpoint and is intentionally fetched separately.
	return LoginResult{Credentials: credentials}, nil
}

// ConfigureSession connects the client to the mutable in-memory credential
// holder and its platform-backed persistence interface. Call it before use.
func (c *Client) ConfigureSession(tokens SessionTokenSource, store CredentialsStore) {
	c.tokens = tokens
	c.store = store
}

func (c *Client) CurrentUser(ctx context.Context) (Session, error) {
	var data json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "admin/passport/getInfo", nil, true, &data); err != nil {
		return Session{}, err
	}
	return parseSession(data)
}

func (c *Client) Logout(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "admin/passport/logout", nil, true, &struct{}{})
}

func (c *Client) ListMaterialsPage(ctx context.Context, query ListQuery) (MaterialPage, error) {
	query, err := query.normalized()
	if err != nil {
		return MaterialPage{}, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(query.Page))
	params.Set("page_size", strconv.Itoa(query.PageSize))
	if query.OrderBy != "" && query.OrderByDirection != "" {
		params.Set("order_by", query.OrderBy)
		params.Set("order_by_direction", query.OrderByDirection)
	}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		params.Set("keyword", keyword)
	}
	if len(query.TagIDs) > 0 {
		ids := make([]string, 0, len(query.TagIDs))
		seen := make(map[string]struct{}, len(query.TagIDs))
		for _, id := range query.TagIDs {
			id = strings.TrimSpace(id)
			if id == "" {
				return MaterialPage{}, &Error{Code: ErrorInvalidRequest, Message: "tag id cannot be empty"}
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		params.Set("tag_ids", strings.Join(ids, ","))
	}
	if query.UploadTimeStart != "" && query.UploadTimeEnd != "" {
		params.Add("upload_time[]", query.UploadTimeStart)
		params.Add("upload_time[]", query.UploadTimeEnd)
	}
	path := "admin/library/material/list?" + params.Encode()
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, path, nil, true, &envelope); err != nil {
		return MaterialPage{}, err
	}
	return parseMaterialPage(envelope, query)
}

// ListAllMaterials walks every page and refuses an inconsistent response.
func (c *Client) ListAllMaterials(ctx context.Context, query ListQuery) ([]Material, error) {
	if strings.TrimSpace(query.OrderBy) == "" && strings.TrimSpace(query.OrderByDirection) == "" {
		query.OrderBy = "id"
		query.OrderByDirection = "asc"
	}
	query, err := query.normalized()
	if err != nil {
		return nil, err
	}
	query.Page = 1
	var result []Material
	expectedTotal := -1
	seen := make(map[string]struct{})
	for page := 1; page <= maxPageCount; page++ {
		query.Page = page
		current, err := c.ListMaterialsPage(ctx, query)
		if err != nil {
			return nil, err
		}
		if current.Page != page || current.PageSize != query.PageSize {
			return nil, invalidResponse("material page identity changed", nil)
		}
		if expectedTotal < 0 {
			expectedTotal = current.Total
		} else if current.Total != expectedTotal {
			return nil, invalidResponse("material total changed during pagination", nil)
		}
		if current.Total < len(result) || current.Total < len(result)+len(current.Items) && len(current.Items) > 0 {
			return nil, invalidResponse("material total is inconsistent", nil)
		}
		for _, item := range current.Items {
			if _, exists := seen[item.ID]; exists {
				return nil, invalidResponse("material page sequence repeated an item", nil)
			}
			seen[item.ID] = struct{}{}
		}
		result = append(result, current.Items...)
		if len(result) >= current.Total || len(current.Items) == 0 {
			if len(result) != current.Total {
				return nil, invalidResponse("material page sequence is incomplete", nil)
			}
			return result, nil
		}
	}
	return nil, invalidResponse("material page count exceeded limit", nil)
}

func (c *Client) IssueMediaTicket(ctx context.Context, request TicketRequest) (MediaTicket, error) {
	return c.issueMediaTicket(ctx, request, "preview")
}

type officeNetworkCandidate struct {
	URL    string `json:"url"`
	NodeID string `json:"node_id"`
	Ticket string `json:"ticket"`
}

type officeNetworkRound struct {
	ProbeRequired *bool                    `json:"probe_required"`
	Challenge     string                   `json:"challenge"`
	Candidates    []officeNetworkCandidate `json:"candidates"`
}

func (c *Client) detectOfficeNetwork(ctx context.Context) error {
	c.probeMu.Lock()
	defer c.probeMu.Unlock()

	token := c.accessToken()
	now := c.now()
	c.networkMu.Lock()
	if c.networkToken == token && token != "" && now.Before(c.networkUntil) {
		c.networkMu.Unlock()
		return nil
	}
	c.networkMu.Unlock()

	var round officeNetworkRound
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/probe", map[string]bool{"reset": true}, true, &round); err != nil {
		return err
	}
	if round.ProbeRequired != nil && !*round.ProbeRequired {
		c.cacheOfficeNetworkProbe(token, now)
		return nil
	}
	if round.Challenge == "" || round.Candidates == nil {
		return invalidResponse("office network probe response is incomplete", nil)
	}

	proofs := make([]map[string]any, 0, 1)
	for _, candidate := range round.Candidates {
		proof, err := c.probeOfficeNode(ctx, candidate)
		if err == nil {
			proofs = append(proofs, proof)
		}
	}
	outcome := "unreachable"
	var proof map[string]any
	if len(proofs) == 1 {
		outcome = "reachable"
		proof = proofs[0]
	} else if len(proofs) > 1 || len(round.Candidates) == 0 {
		outcome = "unknown"
	}
	var result struct {
		Accepted bool `json:"accepted"`
	}
	payload := map[string]any{"challenge": round.Challenge, "outcome": outcome}
	if proof != nil {
		payload["proof"] = proof
	}
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/probe/result", payload, true, &result); err != nil {
		return err
	}
	if !result.Accepted {
		return &Error{Code: ErrorConflict, Message: "office network probe was not accepted", Retryable: true}
	}
	c.cacheOfficeNetworkProbe(token, now)
	return nil
}

func (c *Client) probeOfficeNode(ctx context.Context, candidate officeNetworkCandidate) (map[string]any, error) {
	target, err := url.Parse(strings.TrimSpace(candidate.URL))
	if err != nil || target.Scheme != "https" || target.Port() != "9443" || target.Path != "/office-network/proof" || target.RawQuery != "" || target.Fragment != "" || target.User != nil || candidate.NodeID == "" || candidate.Ticket == "" {
		return nil, invalidResponse("office network candidate is invalid", nil)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+candidate.Ticket)
	probeClient := *c.httpClient
	probeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := probeClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &Error{Code: ErrorTransport, Status: response.StatusCode, Message: "office network node did not accept its probe ticket", Retryable: true}
	}
	var receipt struct {
		SchemaVersion string         `json:"schema_version"`
		Proof         map[string]any `json:"proof"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&receipt); err != nil || receipt.SchemaVersion != "mediahub.office-network-proof.v1" {
		return nil, invalidResponse("office network proof response is invalid", err)
	}
	if receipt.Proof["schema_version"] != "mediahub.request-signature.v1" || receipt.Proof["node_id"] != candidate.NodeID {
		return nil, invalidResponse("office network proof identity is invalid", nil)
	}
	return receipt.Proof, nil
}

func (c *Client) cacheOfficeNetworkProbe(token string, now time.Time) {
	c.networkMu.Lock()
	c.networkToken = token
	c.networkUntil = now.Add(60 * time.Second)
	c.networkMu.Unlock()
}

// FetchMaterialPoster returns a bounded, in-memory image for an authorized
// material. Images use the preview purpose and videos use their poster.
func (c *Client) FetchMaterialPoster(ctx context.Context, request TicketRequest, purpose string) ([]byte, error) {
	if purpose != "preview" && purpose != "poster" {
		return nil, &Error{Code: ErrorInvalidRequest, Message: "unsupported material poster purpose"}
	}
	ticket, err := c.issueMediaTicket(ctx, request, purpose)
	if err != nil {
		return nil, err
	}
	if ticket.ReadURI == nil || ticket.ReadURI.Scheme != "https" {
		return nil, invalidResponse("material poster URL is invalid", nil)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ticket.ReadURI.String(), nil)
	if err != nil {
		return nil, &Error{Code: ErrorInvalidResponse, Message: "material poster request is invalid"}
	}
	posterClient := *c.httpClient
	posterClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := posterClient.Do(req)
	if err != nil {
		return nil, &Error{Code: ErrorTransport, Message: "material poster request failed", Cause: err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &Error{Code: ErrorPreviewUnavailable, Status: response.StatusCode, Message: "material poster is unavailable"}
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(response.Header.Get("Content-Type"), ";", 2)[0]))
	if !strings.HasPrefix(contentType, "image/") {
		return nil, invalidResponse("material poster response is not an image", nil)
	}
	const maxPosterBytes = 5 << 20
	if response.ContentLength > maxPosterBytes {
		return nil, invalidResponse("material poster exceeds the size limit", nil)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxPosterBytes+1))
	if err != nil {
		clear(data)
		return nil, &Error{Code: ErrorTransport, Message: "material poster could not be read", Cause: err}
	}
	if len(data) == 0 || len(data) > maxPosterBytes {
		clear(data)
		return nil, invalidResponse("material poster has an invalid size", nil)
	}
	return data, nil
}

func (c *Client) issueMediaTicket(ctx context.Context, request TicketRequest, purpose string) (MediaTicket, error) {
	if err := c.detectOfficeNetwork(ctx); err != nil {
		return MediaTicket{}, err
	}
	if err := validateTicketRequest(request); err != nil {
		return MediaTicket{}, err
	}
	numericID, err := strconv.ParseInt(request.MaterialID, 10, 64)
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
		SourceType: "resource", Purpose: purpose, BusinessType: "material",
		ID: numericID, RoutePreference: "auto",
	}
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, "admin/video-collab/network/media-ticket", body, true, &envelope); err != nil {
		return MediaTicket{}, err
	}
	ticket, err := parseTicket(envelope)
	if err != nil {
		return MediaTicket{}, err
	}
	// The API returns a URL and status only. Bind the data-plane response to
	// the identity that was already validated against the current local catalog.
	ticket.SubjectID = request.SubjectID
	ticket.MaterialID = request.MaterialID
	ticket.VersionID = request.VersionID
	ticket.SizeBytes = request.SizeBytes
	ticket.ContentDigest = request.ContentDigest
	ticket.ReadBinding = request.ReadBinding
	if ticket.ExpiresAt <= c.now().Unix() {
		return MediaTicket{}, &Error{Code: ErrorTicketExpired, Message: "media ticket is expired"}
	}
	return ticket, nil
}

type responseEnvelope struct {
	Code    json.RawMessage `json:"code"`
	Message string          `json:"message"`
	Msg     string          `json:"msg"`
	Data    json.RawMessage `json:"data"`
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, authorized bool, output any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	endpoint, err := c.endpoint(path)
	if err != nil {
		return err
	}
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return &Error{Code: ErrorInvalidRequest, Message: "request could not be encoded"}
		}
	}

	accessToken := ""
	if authorized {
		accessToken = c.accessToken()
		if strings.TrimSpace(accessToken) == "" {
			return unauthorizedError("access token is unavailable")
		}
	}

	envelope, status, err := c.sendJSONOnce(ctx, endpoint, method, payload, accessToken)
	if err != nil {
		return err
	}
	if authorized && isUnauthorizedResponse(status, envelope.Code) {
		if err := c.refreshCredentials(ctx, accessToken); err != nil {
			return err
		}
		accessToken = c.accessToken()
		if strings.TrimSpace(accessToken) == "" {
			return unauthorizedError("session credentials are unavailable")
		}
		envelope, status, err = c.sendJSONOnce(ctx, endpoint, method, payload, accessToken)
		if err != nil {
			return err
		}
		if isUnauthorizedResponse(status, envelope.Code) {
			c.clearSession()
			return unauthorizedError("cloud session is unauthorized")
		}
	}

	if err := validateResponse(status, envelope); err != nil {
		return err
	}
	if output != nil && len(envelope.Data) != 0 && string(envelope.Data) != "null" {
		if err := json.Unmarshal(envelope.Data, output); err != nil {
			return &Error{Code: ErrorInvalidResponse, Status: status, Message: "cloud data has an invalid shape"}
		}
	}
	return nil
}

func (c *Client) endpoint(path string) (*url.URL, error) {
	endpoint := *c.baseURL
	basePath := strings.TrimSuffix(endpoint.Path, "/")
	relative, err := url.Parse(strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, &Error{Code: ErrorInvalidRequest, Message: "request path is invalid"}
	}
	endpoint.Path = basePath + "/" + strings.TrimPrefix(relative.Path, "/")
	endpoint.RawQuery = relative.RawQuery
	return &endpoint, nil
}

func (c *Client) sendJSONOnce(ctx context.Context, endpoint *url.URL, method string, payload []byte, accessToken string) (responseEnvelope, int, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return responseEnvelope{}, 0, &Error{Code: ErrorInvalidConfig, Message: "request could not be created"}
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
		if strings.HasPrefix(endpoint.Path, "/admin/") {
			c.networkMu.Lock()
			networkContext := c.networkCtx
			c.networkMu.Unlock()
			req.Header.Set("X-StudioX-Network-Context", networkContext)
		}
	}
	response, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return responseEnvelope{}, 0, err
		}
		if errors.Is(err, context.DeadlineExceeded) || (response == nil && strings.Contains(strings.ToLower(err.Error()), "timeout")) {
			return responseEnvelope{}, 0, &Error{Code: ErrorTimeout, Message: "cloud request timed out", Retryable: true}
		}
		return responseEnvelope{}, 0, &Error{Code: ErrorTransport, Message: "cloud request failed", Retryable: true}
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return responseEnvelope{}, response.StatusCode, nil
	}
	limited := io.LimitReader(response.Body, 2<<20)
	var envelope responseEnvelope
	if err := json.NewDecoder(limited).Decode(&envelope); err != nil {
		return responseEnvelope{}, response.StatusCode, &Error{Code: ErrorInvalidResponse, Status: response.StatusCode, Message: "cloud response was not valid JSON"}
	}
	return envelope, response.StatusCode, nil
}

func (c *Client) refreshCredentials(ctx context.Context, failedAccessToken string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	sessionTokens, ok := c.tokens.(SessionTokenSource)
	if !ok {
		return unauthorizedError("session cannot refresh credentials")
	}
	if currentAccess := sessionTokens.AccessToken(); currentAccess != "" && currentAccess != failedAccessToken {
		return nil
	}
	refreshToken := sessionTokens.RefreshToken()
	if strings.TrimSpace(refreshToken) == "" {
		c.clearSession()
		return unauthorizedError("refresh credential is unavailable")
	}

	endpoint, err := c.endpoint("admin/passport/refresh")
	if err != nil {
		c.clearSession()
		return unauthorizedError("session refresh failed")
	}
	envelope, status, err := c.sendJSONOnce(ctx, endpoint, http.MethodPost, nil, refreshToken)
	if err != nil {
		return err
	}
	if isUnauthorizedResponse(status, envelope.Code) {
		c.clearSession()
		return unauthorizedError("session refresh failed")
	}
	if err := validateResponse(status, envelope); err != nil {
		return err
	}
	credentials, err := parseCredentials(envelope.Data)
	if err != nil {
		return err
	}
	if err := sessionTokens.Update(credentials); err != nil {
		return &Error{Code: ErrorInvalidResponse, Message: "refreshed session credentials are invalid"}
	}
	if c.store != nil {
		if err := c.store.Save(ctx, credentials); err != nil {
			return &Error{Code: ErrorInvalidConfig, Message: "refreshed session credentials could not be saved"}
		}
	}
	return nil
}

func (c *Client) accessToken() string {
	if c.tokens == nil {
		return ""
	}
	return c.tokens.AccessToken()
}

func (c *Client) clearSession() {
	if sessionTokens, ok := c.tokens.(SessionTokenSource); ok {
		_ = sessionTokens.Clear()
	}
	if c.store != nil {
		_ = c.store.Clear(context.Background())
	}
	var contextBytes [16]byte
	if _, err := rand.Read(contextBytes[:]); err == nil {
		c.networkMu.Lock()
		c.networkCtx = hex.EncodeToString(contextBytes[:])
		c.networkToken = ""
		c.networkUntil = time.Time{}
		c.networkMu.Unlock()
	}
}

func isUnauthorizedResponse(status int, code json.RawMessage) bool {
	if status == http.StatusUnauthorized {
		return true
	}
	var number int
	if json.Unmarshal(code, &number) == nil {
		return number == http.StatusUnauthorized
	}
	var text string
	return json.Unmarshal(code, &text) == nil && text == "401"
}

func validateResponse(status int, envelope responseEnvelope) error {
	if status >= 200 && status < 300 && !successCode(envelope.Code) {
		if code, ok := responseCode(envelope.Code); ok {
			status = code
		}
	}

	if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
		return &Error{Code: ErrorInvalidRequest, Status: status, Message: "cloud rejected request parameters"}
	}
	if status == http.StatusUnauthorized {
		return unauthorizedError("cloud rejected the session")
	}
	if status == http.StatusForbidden {
		return &Error{Code: ErrorForbidden, Status: status, Message: "cloud request is forbidden"}
	}
	if status == http.StatusNotFound {
		return &Error{Code: ErrorNotFound, Status: status, Message: "cloud resource was not found"}
	}
	if status == http.StatusConflict {
		return &Error{Code: ErrorConflict, Status: status, Message: "cloud request conflicted"}
	}
	if status == http.StatusTooManyRequests {
		return &Error{Code: ErrorRateLimited, Status: status, Message: "cloud request was rate limited", Retryable: true}
	}
	if status < 200 || status >= 300 {
		return &Error{Code: ErrorServer, Status: status, Message: "cloud request failed", Retryable: status >= 500}
	}
	if !successCode(envelope.Code) {
		return &Error{Code: ErrorServer, Status: status, Message: "cloud rejected request"}
	}
	return nil
}

func responseCode(raw json.RawMessage) (int, bool) {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return number, true
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, false
	}
	number, err := strconv.Atoi(text)
	return number, err == nil
}

func unauthorizedError(message string) *Error {
	return &Error{Code: ErrorUnauthorized, Status: http.StatusUnauthorized, Message: message}
}

func successCode(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return true
	}
	var number int
	if json.Unmarshal(raw, &number) == nil {
		return number == 0 || number == 200
	}
	var text string
	return json.Unmarshal(raw, &text) == nil && (text == "0" || text == "200" || strings.EqualFold(text, "ok"))
}

func parseCredentials(data json.RawMessage) (Credentials, error) {
	var raw struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Credentials{}, invalidResponse("login data has an invalid shape", err)
	}
	if strings.TrimSpace(raw.AccessToken) == "" || strings.TrimSpace(raw.RefreshToken) == "" {
		return Credentials{}, invalidResponse("login data is missing credentials", nil)
	}
	return Credentials{AccessToken: raw.AccessToken, RefreshToken: raw.RefreshToken}, nil
}

func parseSession(data json.RawMessage) (Session, error) {
	var raw struct {
		SubjectID json.RawMessage `json:"subject_id"`
		ID        json.RawMessage `json:"id"`
		UserID    json.RawMessage `json:"user_id"`
		Username  string          `json:"username"`
		Nickname  string          `json:"nickname"`
		Name      string          `json:"name"`
		Email     string          `json:"email"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Session{}, invalidResponse("session data has an invalid shape", err)
	}
	subjectID, err := parseSessionIdentity(raw.SubjectID)
	if err != nil {
		return Session{}, invalidResponse("session subject identity is invalid", err)
	}
	userID, err := parseSessionIdentity(raw.UserID)
	if err != nil {
		return Session{}, invalidResponse("session user identity is invalid", err)
	}
	id, err := parseSessionIdentity(raw.ID)
	if err != nil {
		return Session{}, invalidResponse("session id is invalid", err)
	}
	subject := firstNonEmpty(subjectID, userID, raw.Username, id)
	if subject == "" {
		return Session{}, invalidResponse("session data has no subject identity", nil)
	}
	return Session{SubjectID: subject, Name: firstNonEmpty(raw.Name, raw.Nickname), Email: raw.Email}, nil
}

func parseSessionIdentity(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text), nil
	}
	return parseNumericIdentity(raw)
}

func parseMaterialPage(data json.RawMessage, query ListQuery) (MaterialPage, error) {
	var raw struct {
		Total int               `json:"total"`
		List  []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return MaterialPage{}, invalidResponse("material page data has an invalid shape", err)
	}
	if raw.Total < 0 || len(raw.List) > query.PageSize {
		return MaterialPage{}, invalidResponse("material page has an invalid total or size", nil)
	}
	items := make([]Material, 0, len(raw.List))
	for _, encoded := range raw.List {
		material, err := parseMaterial(encoded)
		if err != nil {
			return MaterialPage{}, err
		}
		items = append(items, material)
	}
	return MaterialPage{Items: items, Total: raw.Total, Page: query.Page, PageSize: query.PageSize}, nil
}

func parseMaterial(data json.RawMessage) (Material, error) {
	var raw struct {
		ID            json.RawMessage `json:"id"`
		VersionID     json.RawMessage `json:"current_version_id"`
		Name          string          `json:"name"`
		Status        string          `json:"status"`
		RelativePath  string          `json:"relative_path"`
		SizeBytes     json.RawMessage `json:"size_byte"`
		ContentDigest string          `json:"checksum"`
		ReadBinding   json.RawMessage `json:"read_binding"`
		Tags          json.RawMessage `json:"tags"`
		OwnerLabel    json.RawMessage `json:"owner_label"`
		UploadTime    json.RawMessage `json:"upload_time"`
		DownloadCount json.RawMessage `json:"download_count"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Material{}, invalidResponse("material data has an invalid shape", err)
	}
	id, err := parseNumericIdentity(raw.ID)
	if err != nil {
		return Material{}, invalidResponse("material id is invalid", err)
	}
	version := ""
	if len(raw.VersionID) > 0 && string(raw.VersionID) != "null" {
		var textVersion string
		if json.Unmarshal(raw.VersionID, &textVersion) == nil && strings.TrimSpace(textVersion) == "" {
			version = ""
		} else {
			version, err = parseNumericIdentity(raw.VersionID)
			if err != nil {
				return Material{}, invalidResponse("material current version is invalid", err)
			}
		}
	}
	sizeBytes, hasSizeBytes, err := parseSizeBytes(raw.SizeBytes)
	if err != nil {
		return Material{}, invalidResponse("material size is invalid", err)
	}
	readBinding, hasReadBinding := parseOptionalString(raw.ReadBinding)
	if len(raw.ReadBinding) > 0 && string(raw.ReadBinding) != "null" && !hasReadBinding {
		return Material{}, invalidResponse("material read binding has an invalid shape", nil)
	}
	tags, err := parseMaterialTags(raw.Tags)
	if err != nil {
		return Material{}, invalidResponse("material tags have an invalid shape", err)
	}
	ownerLabel, _ := parseOptionalString(raw.OwnerLabel)
	uploadTime, _ := parseOptionalString(raw.UploadTime)
	downloadCount, hasDownloadCount := parseOptionalInt(raw.DownloadCount)
	material := Material{
		ID:               id,
		VersionID:        version,
		Name:             raw.Name,
		Status:           raw.Status,
		RelativePath:     raw.RelativePath,
		SizeBytes:        sizeBytes,
		HasSizeBytes:     hasSizeBytes,
		ContentDigest:    raw.ContentDigest,
		ReadBinding:      readBinding,
		HasReadBinding:   hasReadBinding,
		Tags:             tags,
		OwnerLabel:       strings.TrimSpace(ownerLabel),
		UploadTime:       strings.TrimSpace(uploadTime),
		DownloadCount:    downloadCount,
		HasDownloadCount: hasDownloadCount,
	}
	if material.RelativePath == "" || material.SizeBytes < 0 {
		return Material{}, invalidResponse("material data has an invalid path or size", nil)
	}
	return material, nil
}

func parseMaterialTags(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err == nil {
		return names, nil
	}
	var tags []struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	}
	if err := json.Unmarshal(raw, &tags); err != nil {
		return nil, err
	}
	values := make([]string, 0, len(tags))
	for _, tag := range tags {
		name := firstNonEmpty(tag.FullName, tag.Name)
		if name != "" {
			values = append(values, name)
		}
	}
	return values, nil
}

func parseSizeBytes(raw json.RawMessage) (int64, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false, nil
	}
	var size int64
	if err := json.Unmarshal(raw, &size); err != nil {
		return 0, true, err
	}
	return size, true, nil
}

func parseOptionalString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func parseOptionalInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var value int
	if err := json.Unmarshal(raw, &value); err == nil {
		if value < 0 {
			return 0, true
		}
		return value, true
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if parsed, convErr := strconv.Atoi(strings.TrimSpace(text)); convErr == nil {
			if parsed < 0 {
				return 0, true
			}
			return parsed, true
		}
	}
	return 0, false
}

func parseNumericIdentity(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", errors.New("missing numeric identity")
	}
	var number int64
	if json.Unmarshal(raw, &number) == nil && number > 0 {
		return strconv.FormatInt(number, 10), nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err == nil && n > 0 {
			return strconv.FormatInt(n, 10), nil
		}
	}
	return "", errors.New("identity is not a positive integer")
}

func validateTicketRequest(request TicketRequest) error {
	if request.SubjectID == "" || request.MaterialID == "" || request.VersionID == "" || request.SizeBytes < 0 || request.ContentDigest == "" || request.ReadBinding == "" {
		return &Error{Code: ErrorInvalidRequest, Message: "authorized media identity is incomplete"}
	}
	if _, err := strconv.ParseInt(request.MaterialID, 10, 64); err != nil {
		return &Error{Code: ErrorInvalidRequest, Message: "material ID must be numeric", Cause: err}
	}
	return nil
}

func parseTicket(data json.RawMessage) (MediaTicket, error) {
	var raw struct {
		URL            string `json:"url"`
		ExpiresAt      int64  `json:"expires_at"`
		Status         string `json:"status"`
		IsProxyPreview bool   `json:"is_proxy_preview"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return MediaTicket{}, invalidResponse("media ticket data has an invalid shape", err)
	}
	status := strings.ToLower(strings.TrimSpace(raw.Status))
	if status == "preview_preparing" || status == "preparing" {
		return MediaTicket{}, &Error{Code: ErrorPreviewPreparing, Message: "media preview is still preparing"}
	}
	if status == "preview_unavailable" || status == "unavailable" {
		return MediaTicket{}, &Error{Code: ErrorPreviewUnavailable, Message: "media preview is unavailable"}
	}
	if raw.IsProxyPreview {
		return MediaTicket{}, &Error{Code: ErrorTicketProxyPreview, Message: "proxy preview is not an editing source"}
	}
	parsed, err := url.Parse(strings.TrimSpace(raw.URL))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return MediaTicket{}, &Error{Code: ErrorInvalidResponse, Message: "media ticket URL is not a safe HTTPS URL"}
	}
	if raw.ExpiresAt <= 0 {
		return MediaTicket{}, invalidResponse("media ticket is missing expiry", nil)
	}
	return MediaTicket{ReadURI: parsed, ExpiresAt: raw.ExpiresAt, Status: status, IsProxyPreview: raw.IsProxyPreview}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
