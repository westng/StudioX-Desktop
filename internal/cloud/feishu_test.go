package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFeishuLoginClientFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/admin/passport/feishu/connections/list":
			_, _ = w.Write([]byte(`{"code":200,"data":[{"id":3,"name":"杭州主体"},{"id":7,"name":"深圳主体"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/admin/passport/feishu/3/authorize":
			_, _ = w.Write([]byte(`{"code":200,"data":{"url":"https://open.feishu.cn/authen/v1/authorize?state=abc","state":"abc"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/admin/passport/feishu/exchange":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["ticket"] != "ticket-1" {
				t.Fatalf("unexpected exchange payload: %+v err=%v", body, err)
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"result_code":"FEISHU_LOGIN_PHONE_REQUIRED","phone_ticket":"phone-ticket-1"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/admin/passport/feishu/phone":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["ticket"] != "phone-ticket-1" || body["phone"] != "13800138000" {
				t.Fatalf("unexpected phone payload: %+v err=%v", body, err)
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"result_code":"FEISHU_LOGIN_SUCCESS","tokens":{"access_token":"feishu-access","refresh_token":"feishu-refresh","expire_at":3600}}}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}

	connections, err := client.ListFeishuLoginConnections(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(connections) != 2 || connections[0].ID != 3 || connections[0].Name != "杭州主体" {
		t.Fatalf("unexpected connections: %+v", connections)
	}

	authz, err := client.FeishuAuthorizeURL(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if authz.State != "abc" || authz.URL == "" {
		t.Fatalf("unexpected authorize result: %+v", authz)
	}

	exchangeRes, err := client.ExchangeFeishuLoginTicket(context.Background(), "ticket-1")
	if err != nil {
		t.Fatal(err)
	}
	if exchangeRes.ResultCode != "FEISHU_LOGIN_PHONE_REQUIRED" || exchangeRes.PhoneTicket != "phone-ticket-1" {
		t.Fatalf("unexpected exchange result: %+v", exchangeRes)
	}

	phoneRes, err := client.CompleteFeishuPhone(context.Background(), "phone-ticket-1", "13800138000")
	if err != nil {
		t.Fatal(err)
	}
	if phoneRes.ResultCode != "FEISHU_LOGIN_SUCCESS" || phoneRes.Credentials.AccessToken != "feishu-access" || phoneRes.Credentials.RefreshToken != "feishu-refresh" {
		t.Fatalf("unexpected phone result: %+v", phoneRes)
	}
}
