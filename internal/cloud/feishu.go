package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type FeishuLoginConnection struct {
	ID   int
	Name string
}

type FeishuAuthorizeResult struct {
	URL   string
	State string
}

func (FeishuAuthorizeResult) String() string   { return "[feishu authorize result redacted]" }
func (FeishuAuthorizeResult) GoString() string { return "[feishu authorize result redacted]" }

type FeishuLoginResult struct {
	ResultCode  string
	PhoneTicket string
	Credentials Credentials
}

func (FeishuLoginResult) String() string   { return "[feishu login result redacted]" }
func (FeishuLoginResult) GoString() string { return "[feishu login result redacted]" }

func (c *Client) ListFeishuLoginConnections(ctx context.Context) ([]FeishuLoginConnection, error) {
	var raw []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "admin/passport/feishu/connections/list", nil, false, &raw); err != nil {
		return nil, err
	}
	out := make([]FeishuLoginConnection, 0, len(raw))
	for _, item := range raw {
		if item.ID <= 0 || strings.TrimSpace(item.Name) == "" {
			continue
		}
		out = append(out, FeishuLoginConnection{
			ID:   item.ID,
			Name: strings.TrimSpace(item.Name),
		})
	}
	return out, nil
}

func (c *Client) FeishuAuthorizeURL(ctx context.Context, connectionID int) (FeishuAuthorizeResult, error) {
	if connectionID <= 0 {
		return FeishuAuthorizeResult{}, &Error{Code: ErrorInvalidRequest, Message: "feishu connection id is required"}
	}
	var raw struct {
		URL   string `json:"url"`
		State string `json:"state"`
	}
	path := fmt.Sprintf("admin/passport/feishu/%d/authorize", connectionID)
	if err := c.doJSON(ctx, http.MethodGet, path, nil, false, &raw); err != nil {
		return FeishuAuthorizeResult{}, err
	}
	if strings.TrimSpace(raw.URL) == "" {
		return FeishuAuthorizeResult{}, invalidResponse("feishu authorize url is empty", nil)
	}
	return FeishuAuthorizeResult{
		URL:   strings.TrimSpace(raw.URL),
		State: strings.TrimSpace(raw.State),
	}, nil
}

func (c *Client) ExchangeFeishuLoginTicket(ctx context.Context, ticket string) (FeishuLoginResult, error) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return FeishuLoginResult{}, &Error{Code: ErrorInvalidRequest, Message: "feishu login ticket is required"}
	}
	var data json.RawMessage
	payload := map[string]string{"ticket": ticket}
	if err := c.doJSON(ctx, http.MethodPost, "admin/passport/feishu/exchange", payload, false, &data); err != nil {
		return FeishuLoginResult{}, err
	}
	return parseFeishuLoginResult(data)
}

func (c *Client) CompleteFeishuPhone(ctx context.Context, ticket, phone string) (FeishuLoginResult, error) {
	ticket = strings.TrimSpace(ticket)
	phone = strings.TrimSpace(phone)
	if ticket == "" || phone == "" {
		return FeishuLoginResult{}, &Error{Code: ErrorInvalidRequest, Message: "feishu ticket and phone are required"}
	}
	var data json.RawMessage
	payload := map[string]string{"ticket": ticket, "phone": phone}
	if err := c.doJSON(ctx, http.MethodPost, "admin/passport/feishu/phone", payload, false, &data); err != nil {
		return FeishuLoginResult{}, err
	}
	return parseFeishuLoginResult(data)
}

func parseFeishuLoginResult(data json.RawMessage) (FeishuLoginResult, error) {
	var raw struct {
		ResultCode  string          `json:"result_code"`
		PhoneTicket string          `json:"phone_ticket"`
		Tokens      json.RawMessage `json:"tokens"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return FeishuLoginResult{}, invalidResponse("feishu login result has an invalid shape", err)
	}
	result := FeishuLoginResult{
		ResultCode:  strings.TrimSpace(raw.ResultCode),
		PhoneTicket: strings.TrimSpace(raw.PhoneTicket),
	}
	if len(raw.Tokens) > 0 && string(raw.Tokens) != "null" {
		creds, err := parseCredentials(raw.Tokens)
		if err != nil {
			return FeishuLoginResult{}, err
		}
		result.Credentials = creds
	}
	return result, nil
}
