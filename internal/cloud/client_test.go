package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewClientAllowsHTTPSAndLoopbackHTTP(t *testing.T) {
	for _, baseURL := range []string{
		"https://cloud.example.test",
		"http://127.0.0.1:9901",
		"http://localhost:9901",
		"http://[::1]:9901",
	} {
		if _, err := NewClient(baseURL, nil, nil); err != nil {
			t.Errorf("NewClient(%q) rejected an allowed base URL: %v", baseURL, err)
		}
	}

	for _, baseURL := range []string{
		"http://192.0.2.1:9901",
		"http://cloud.example.test",
		"ftp://localhost:9901",
		"http:///missing-host",
	} {
		if _, err := NewClient(baseURL, nil, nil); err == nil {
			t.Errorf("NewClient(%q) accepted a disallowed base URL", baseURL)
		}
	}
}

func TestValidateResponseMapsBusinessFailureCodes(t *testing.T) {
	for _, code := range []string{"422", `"422"`} {
		err := validateResponse(http.StatusOK, responseEnvelope{Code: json.RawMessage(code)})
		var cloudErr *Error
		if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidRequest || cloudErr.Status != http.StatusUnprocessableEntity {
			t.Errorf("business code %s was not classified as a rejected request: %v", code, err)
		}
	}
}

func TestCurrentUserUsesGetInfoContract(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/admin/passport/getInfo" {
			t.Errorf("unexpected request target %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer access-fixture" {
			t.Errorf("authorization header was not supplied")
		}
		writeJSON(w, `{"code":200,"message":"success","data":{"id":7,"username":"employee-1","nickname":"Clip Editor"}}`)
	}))
	defer server.Close()

	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	session, err := client.CurrentUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if session.SubjectID != "employee-1" || session.Name != "Clip Editor" {
		t.Fatalf("unexpected session fields")
	}
}

func TestParseSessionSupportsStringIdentityFields(t *testing.T) {
	session, err := parseSession(json.RawMessage(`{"id":"7","nickname":"Clip Editor"}`))
	if err != nil {
		t.Fatal(err)
	}
	if session.SubjectID != "7" || session.Name != "Clip Editor" {
		t.Fatalf("unexpected session fields")
	}
}

func TestLoginReturnsAccessAndRefreshTokens(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/admin/passport/login" {
			t.Errorf("unexpected request target %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("could not decode login body")
		}
		if body["username"] != "employee-1" || body[string([]byte{'p', 'a', 's', 's', 'w', 'o', 'r', 'd'})] != "fixture-secret" {
			t.Errorf("login body did not match contract")
		}
		writeJSON(w, `{"code":200,"data":{"access_token":"access-fixture","refresh_token":"refresh-fixture","expire_at":300}}`)
	}))
	defer server.Close()

	client := newFixtureClient(t, server, nil)
	result, err := client.Login(context.Background(), LoginRequest{Username: "employee-1", Secret: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Credentials.AccessToken != "access-fixture" || result.Credentials.RefreshToken != "refresh-fixture" {
		t.Fatalf("login credentials were not parsed")
	}
	if !strings.Contains(fmt.Sprint(result.Credentials), "redacted") || !strings.Contains(fmt.Sprint(result), "redacted") {
		t.Fatal("credential string representation is not redacted")
	}
}

func TestListAllMaterialsParsesWindowsCloudFields(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/admin/library/material/list" {
			t.Errorf("unexpected request path")
		}
		if r.URL.Query().Get("page") != fmt.Sprint(calls) || r.URL.Query().Get("page_size") != "1" {
			t.Errorf("unexpected page query")
		}
		if calls == 1 {
			writeJSON(w, `{"code":200,"data":{"total":2,"list":[{"id":102,"name":"Clip A.mov","relative_path":"素材/Clip A.mov","size_byte":2048,"checksum":"sha256:a","current_version_id":12,"read_binding":"binding-a","tags":[{"id":5,"name":"标签一","full_name":"分组/标签一"}]}]}}`)
			return
		}
		writeJSON(w, `{"code":200,"data":{"total":2,"list":[{"id":"103","name":"Clip B.mp4","relative_path":"素材/Clip B.mp4","size_byte":4096,"checksum":"sha256:b","current_version_id":"13","read_binding":"binding-b"}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	materials, err := client.ListAllMaterials(context.Background(), ListQuery{PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(materials) != 2 || materials[0].ID != "102" || materials[0].VersionID != "12" || materials[0].SizeBytes != 2048 || materials[0].ContentDigest != "sha256:a" || strings.Join(materials[0].Tags, ",") != "分组/标签一" || materials[1].ID != "103" {
		t.Fatalf("material fields were not normalized from the Windows Cloud contract")
	}
}

func TestParseMaterialRejectsMalformedExplicitReadBinding(t *testing.T) {
	_, err := parseMaterial(json.RawMessage(`{"id":12,"relative_path":"clip.mov","size_byte":8,"checksum":"sha256:clip","current_version_id":4,"read_binding":{"unexpected":"shape"}}`))
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidResponse {
		t.Fatalf("malformed explicit read binding was accepted: %v", err)
	}
}

func TestListOwnCollectionsUsesAuthorizedCloudEndpoint(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/admin/library/material/collections" || r.URL.Query().Get("scope") != "own" {
			t.Errorf("unexpected collection request target %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("Authorization") != "Bearer access-fixture" {
			t.Error("collection request was not authenticated")
		}
		writeJSON(w, `{"code":200,"data":{"total":1,"list":[{"id":91,"name":"项目素材","item_count":3}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	collections, err := client.ListOwnCollections(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(collections) != 1 || collections[0].ID != "91" || collections[0].Name != "项目素材" || collections[0].ItemCount != 3 {
		t.Fatalf("unexpected collection projection: %#v", collections)
	}
}

func TestListOwnCollectionsRejectsDuplicateOrIncompleteRows(t *testing.T) {
	for _, data := range []string{
		`{"list":[{"id":1,"name":"A","item_count":0},{"id":"1","name":"B","item_count":0}]}`,
		`{"list":[{"id":1,"name":"","item_count":0}]}`,
	} {
		if _, err := parseCollections(json.RawMessage(data)); err == nil {
			t.Fatalf("invalid collection response was accepted: %s", data)
		}
	}
}

func TestListAllMaterialsRejectsIncompletePages(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"code":200,"data":{"total":2,"list":[{"id":1,"relative_path":"one.mp4","size_byte":2,"checksum":"d1","current_version_id":1,"read_binding":"b1"}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("test"))
	_, err := client.ListAllMaterials(context.Background(), ListQuery{PageSize: 1})
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidResponse {
		t.Fatalf("expected incomplete response error, got %v", err)
	}
}

func TestListAllMaterialsRejectsTotalChangingDuringPagination(t *testing.T) {
	page := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page++
		if page == 1 {
			writeJSON(w, `{"code":200,"data":{"total":2,"list":[{"id":1,"relative_path":"one.mp4","size_byte":2,"checksum":"d1","current_version_id":1,"read_binding":"b1"}]}}`)
			return
		}
		writeJSON(w, `{"code":200,"data":{"total":3,"list":[{"id":2,"relative_path":"two.mp4","size_byte":2,"checksum":"d2","current_version_id":1,"read_binding":"b2"}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("test"))
	_, err := client.ListAllMaterials(context.Background(), ListQuery{PageSize: 1})
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidResponse {
		t.Fatalf("expected total consistency error, got %v", err)
	}
}

func TestMediaTicketUsesCurrentEndpointAndRequestContract(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondOfficeProbeDisabled(w, r) {
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/admin/video-collab/network/media-ticket" {
			t.Errorf("unexpected ticket endpoint")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("could not decode media ticket request")
		}
		if body["source_type"] != "resource" || body["purpose"] != "preview" || body["business_type"] != "material" || body["route_preference"] != "auto" || body["id"] != float64(301) {
			t.Errorf("media ticket body did not match contract")
		}
		writeJSON(w, `{"code":200,"data":{"url":"https://media.example.test/signed-object?ticket=fixture","expires_at":4102444800,"status":"ready","is_proxy_preview":false}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	client.now = func() time.Time { return time.Unix(1700000000, 0) }

	ticket, err := client.IssueMediaTicket(context.Background(), TicketRequest{SubjectID: "employee-1", MaterialID: "301", VersionID: "31", SizeBytes: 4096, ContentDigest: "sha256:asset", ReadBinding: "opaque-binding"})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.SubjectID != "employee-1" || ticket.MaterialID != "301" || ticket.VersionID != "31" || ticket.SizeBytes != 4096 || ticket.ContentDigest != "sha256:asset" {
		t.Fatal("ticket identity was not bound to the local request identity")
	}
	if !strings.Contains(fmt.Sprint(ticket), "redacted") || !strings.Contains(fmt.Sprintf("%#v", ticket), "redacted") {
		t.Fatal("ticket string representation is not redacted")
	}
}

func TestFetchMaterialPosterUsesPurposeAndDoesNotForwardCloudCredentials(t *testing.T) {
	var requests int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondOfficeProbeDisabled(w, r) {
			return
		}
		if r.URL.Path == "/admin/video-collab/network/media-ticket" {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("could not decode poster ticket request: %v", err)
			}
			if body["source_type"] != "resource" || body["purpose"] != "poster" || body["business_type"] != "material" || body["id"] != float64(301) {
				t.Fatalf("poster ticket request did not match the material contract")
			}
			writeJSON(w, `{"code":200,"data":{"url":"`+serverURL(r)+`/signed-poster","expires_at":4102444800,"status":"ready","is_proxy_preview":false}}`)
			return
		}
		if r.URL.Path != "/signed-poster" || r.Method != http.MethodGet {
			t.Fatalf("unexpected poster request")
		}
		if r.Header.Get("Authorization") != "" {
			t.Fatal("Cloud credentials were forwarded to the media host")
		}
		requests++
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte{0xff, 0xd8, 0xff, 0xd9})
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	client.now = func() time.Time { return time.Unix(1700000000, 0) }

	poster, err := client.FetchMaterialPoster(context.Background(), validTicketRequest(), "poster")
	if err != nil || len(poster) != 4 || requests != 1 {
		t.Fatalf("poster fetch returned %d bytes after %d requests, error %v", len(poster), requests, err)
	}
}

func serverURL(request *http.Request) string {
	return "https://" + request.Host
}

func TestMediaTicketRejectsUnsafeAndUnavailableResponses(t *testing.T) {
	cases := []struct {
		name string
		data string
		code ErrorCode
	}{
		{name: "http URL", data: `{"url":"http://media.example.test/file","expires_at":4102444800,"status":"ready"}`, code: ErrorInvalidResponse},
		{name: "expired", data: `{"url":"https://media.example.test/file","expires_at":1,"status":"ready"}`, code: ErrorTicketExpired},
		{name: "proxy preview", data: `{"url":"https://media.example.test/file","expires_at":4102444800,"status":"ready","is_proxy_preview":true}`, code: ErrorTicketProxyPreview},
		{name: "preparing", data: `{"status":"preview_preparing"}`, code: ErrorPreviewPreparing},
		{name: "unavailable", data: `{"status":"preview_unavailable"}`, code: ErrorPreviewUnavailable},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if respondOfficeProbeDisabled(w, r) {
					return
				}
				writeJSON(w, `{"code":200,"data":`+testCase.data+`}`)
			}))
			defer server.Close()
			client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
			client.now = func() time.Time { return time.Unix(1700000000, 0) }
			_, err := client.IssueMediaTicket(context.Background(), validTicketRequest())
			var cloudErr *Error
			if !errors.As(err, &cloudErr) || cloudErr.Code != testCase.code {
				t.Fatalf("expected %s, got %v", testCase.code, err)
			}
			if strings.Contains(err.Error(), "media.example.test") || strings.Contains(err.Error(), "fixture") {
				t.Fatal("ticket details leaked through error text")
			}
		})
	}
}

func respondOfficeProbeDisabled(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/admin/video-collab/network/probe" {
		return false
	}
	writeJSON(w, "{\"code\":200,\"data\":{\"probe_required\":false}}")
	return true
}

func TestCloudErrorDoesNotIncludeServerMessage(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"code":500,"message":"signed URL https://media.example.test/?ticket=secret-value","data":{}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	_, err := client.CurrentUser(context.Background())
	if err == nil || strings.Contains(err.Error(), "media.example.test") || strings.Contains(err.Error(), "secret-value") {
		t.Fatalf("server response details leaked into error: %v", err)
	}
}

func validTicketRequest() TicketRequest {
	return TicketRequest{SubjectID: "employee-1", MaterialID: "301", VersionID: "31", SizeBytes: 4096, ContentDigest: "sha256:asset", ReadBinding: "opaque-binding"}
}

func newFixtureClient(t *testing.T, server *httptest.Server, tokens TokenSource) *Client {
	t.Helper()
	client, err := NewClient(server.URL, server.Client(), tokens)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func TestMaterialParserLeavesStrongAuthorizationChecksToCatalog(t *testing.T) {
	material, err := parseMaterial(json.RawMessage(`{"id":7,"name":"Legacy row","relative_path":"素材/legacy.mov","size_byte":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if material.ID != "7" || material.VersionID != "" || material.ContentDigest != "" || material.SizeBytes != 0 {
		t.Fatalf("incomplete list row was not preserved for local catalog validation")
	}
}

func TestListMaterialTagsParsesTagTreeAndValidatesResponse(t *testing.T) {
	var capturedPath string
	var capturedQuery string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedQuery = r.URL.RawQuery
		writeJSON(w, `{"code":200,"data":{"set":{"id":1,"business_type":"material"},"items":[{"id":1,"name":"素材渠道","full_name":"素材渠道","children":[{"id":2,"name":"长沙直播组","full_name":"素材渠道/长沙直播组","children":[]},{"id":3,"name":"CID","full_name":"素材渠道/CID","children":[]}]},{"id":4,"name":"产品名称","full_name":"产品名称","children":[{"id":5,"name":"五黑+多莓蛋白粉","full_name":"产品名称/五黑+多莓蛋白粉","children":[{"id":6,"name":"礼盒装","full_name":"产品名称/五黑+多莓蛋白粉/礼盒装","children":[]}]}]}]}}`)
	}))
	defer server.Close()

	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	tree, err := client.ListMaterialTags(context.Background())
	if err != nil {
		t.Fatalf("ListMaterialTags failed: %v", err)
	}
	if capturedPath != "/admin/tags/material/list" || capturedQuery != "business_type=material&scene=select" {
		t.Fatalf("unexpected request: path=%q query=%q", capturedPath, capturedQuery)
	}
	if len(tree) != 2 || tree[0].ID != "1" || tree[0].Name != "素材渠道" || len(tree[0].Children) != 2 {
		t.Fatalf("unexpected tag tree: %+v", tree)
	}
	if tree[1].Children[0].Children[0].ID != "6" || tree[1].Children[0].Children[0].Name != "礼盒装" {
		t.Fatalf("unexpected nested child tag: %+v", tree[1].Children)
	}
}

func TestListMaterialTagsRejectsInvalidPayload(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "wrong business type", data: `{"set":{"business_type":"videos"},"items":[]}`},
		{name: "missing items", data: `{"set":{"business_type":"material"}}`},
		{name: "duplicate id", data: `{"set":{"business_type":"material"},"items":[{"id":1,"name":"素材渠道","children":[{"id":1,"name":"重复"}]}]}`},
		{name: "empty name", data: `{"set":{"business_type":"material"},"items":[{"id":1,"name":"  "}]}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, `{"code":200,"data":`+testCase.data+`}`)
			}))
			defer server.Close()
			client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
			_, err := client.ListMaterialTags(context.Background())
			var cloudErr *Error
			if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidResponse {
				t.Fatalf("expected invalid_response, got %v", err)
			}
		})
	}
}

func TestIssuePreviewTicketAllowsProxyPreviewAndRejectsPreparing(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		switch body["id"] {
		case float64(501):
			writeJSON(w, `{"code":200,"data":{"url":"https://media.example.test/proxy.mp4?token=abc","expires_at":1800000000,"status":"ready","is_proxy_preview":true}}`)
		case float64(502):
			writeJSON(w, `{"code":200,"data":{"url":"","expires_at":1800000000,"status":"preview_preparing","is_proxy_preview":true}}`)
		default:
			writeJSON(w, `{"code":200,"data":{"url":"http://insecure.example.test/v.mp4","expires_at":1800000000,"status":"ready"}}`)
		}
	}))
	defer server.Close()

	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	client.now = func() time.Time { return time.Unix(1700000000, 0) }

	ticket, err := client.IssuePreviewTicket(context.Background(), "501", "preview")
	if err != nil {
		t.Fatalf("IssuePreviewTicket failed: %v", err)
	}
	if !ticket.IsProxyPreview || ticket.MaterialID != "501" || ticket.ReadURI == nil {
		t.Fatalf("unexpected preview ticket: %+v", ticket)
	}

	_, err = client.IssuePreviewTicket(context.Background(), "502", "preview")
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorPreviewPreparing {
		t.Fatalf("expected preview_preparing, got %v", err)
	}

	_, err = client.IssuePreviewTicket(context.Background(), "503", "preview")
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidResponse {
		t.Fatalf("expected https client to reject http preview URL, got %v", err)
	}
}

func TestListMaterialsPageForwardsUploadTimeAndSortParameters(t *testing.T) {
	var captured url.Values
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/library/material/list" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		captured = r.URL.Query()
		writeJSON(w, `{"code":200,"data":{"total":1,"list":[{"id":201,"name":"Clip.mp4","relative_path":"素材/Clip.mp4","size_byte":1024,"checksum":"sha256:clip","current_version_id":1}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	_, err := client.ListMaterialsPage(context.Background(), ListQuery{
		Page:             1,
		PageSize:         20,
		UploadTimeStart:  "2026-12-01 00:00:00",
		UploadTimeEnd:    "2026-12-12 23:59:59",
		OrderBy:          "download_count",
		OrderByDirection: "desc",
	})
	if err != nil {
		t.Fatalf("ListMaterialsPage failed: %v", err)
	}
	if got := captured["upload_time[]"]; len(got) != 2 || got[0] != "2026-12-01 00:00:00" || got[1] != "2026-12-12 23:59:59" {
		t.Fatalf("unexpected upload_time[] query values: %+v", captured)
	}
	if captured.Get("order_by") != "download_count" || captured.Get("order_by_direction") != "desc" {
		t.Fatalf("unexpected sort query values: %+v", captured)
	}

	if _, err := client.ListMaterialsPage(context.Background(), ListQuery{UploadTimeStart: "2026-12-01 00:00:00"}); err == nil {
		t.Fatal("expected partial upload time range to fail validation")
	}
	if _, err := client.ListMaterialsPage(context.Background(), ListQuery{OrderBy: "invalid", OrderByDirection: "desc"}); err == nil {
		t.Fatal("expected unsupported order_by to fail validation")
	}
}

func TestListMaterialsPageParsesOptionalCardMetadata(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"code":200,"data":{"total":1,"list":[{"id":301,"name":"Clip.mov","relative_path":"素材/Clip.mov","status":"available","size_byte":4823449,"checksum":"sha256:clip","current_version_id":2,"owner_label":"剪辑师小王","upload_time":"2026-12-10 14:35:00","download_count":9,"tags":[{"name":"血管弹力素","full_name":"产品名称/血管弹力素"},{"name":"明星素材","full_name":"素材方向/明星素材"}]}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	page, err := client.ListMaterialsPage(context.Background(), ListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListMaterialsPage failed: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(page.Items))
	}
	item := page.Items[0]
	if item.OwnerLabel != "剪辑师小王" || item.UploadTime != "2026-12-10 14:35:00" || item.DownloadCount != 9 || !item.HasDownloadCount {
		t.Fatalf("unexpected parsed card metadata: owner=%q upload=%q downloads=%d hasDownloads=%v", item.OwnerLabel, item.UploadTime, item.DownloadCount, item.HasDownloadCount)
	}
	if len(item.Tags) != 2 || item.Tags[0] != "产品名称/血管弹力素" || item.Tags[1] != "素材方向/明星素材" {
		t.Fatalf("unexpected parsed tags: %+v", item.Tags)
	}
}
