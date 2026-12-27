package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestGetCollectionDetailUsesAuthorizedCloudEndpoint(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/admin/library/material/collections/91" {
			t.Errorf("unexpected collection detail request %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("Authorization") != "Bearer access-fixture" {
			t.Error("collection detail request was not authenticated")
		}
		writeJSON(w, `{"code":200,"data":{"collection":{"id":91,"name":"项目素材","description":"春季宣传片精选","owner_label":"剪辑师A","item_count":2,"share_count":1,"updated_at":"2026-12-10 18:20:00"},"items":[{"id":1001,"resource_id":5001,"snapshot_name":"clip-a.mp4","snapshot_relative_path":"spring/clip-a.mp4","resource":{"id":5001,"name":"clip-a.mp4","relative_path":"spring/clip-a.mp4","status":"available","size_byte":10485760,"owner_label":"剪辑师A","upload_time":"2026-12-09 10:00:00","download_count":14,"display_tag_label":"宣传片 / 主镜头","tags":[{"name":"宣传片","full_name":"项目/宣传片"},{"name":"主镜头","full_name":"镜头/主镜头"}],"is_missing":false}},{"id":1002,"resource_id":5002,"snapshot_name":"missing.mov","snapshot_relative_path":"spring/missing.mov","resource":{"id":5002,"name":"missing.mov","relative_path":"spring/missing.mov","status":"missing","is_missing":true}}]}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	detail, err := client.GetCollectionDetail(context.Background(), "91")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Collection.ID != "91" || detail.Collection.Name != "项目素材" || detail.Collection.Description != "春季宣传片精选" || detail.Collection.ItemCount != 2 {
		t.Fatalf("unexpected collection summary: %#v", detail.Collection)
	}
	if len(detail.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(detail.Items))
	}
	if detail.Items[0].ResourceID != "5001" || detail.Items[0].Name != "clip-a.mp4" || detail.Items[0].SizeBytes != 10485760 || detail.Items[0].Category != "宣传片 / 主镜头" || detail.Items[0].Missing {
		t.Fatalf("unexpected first collection item: %#v", detail.Items[0])
	}
	if detail.Items[0].DownloadCount != 14 || !detail.Items[0].HasDownloadCount || len(detail.Items[0].Tags) != 2 || detail.Items[0].Tags[0] != "项目/宣传片" {
		t.Fatalf("unexpected first collection item metadata: %#v", detail.Items[0])
	}
	if detail.Items[1].ResourceID != "5002" || !detail.Items[1].Missing || detail.Items[1].Status != "missing" {
		t.Fatalf("unexpected missing collection item: %#v", detail.Items[1])
	}
}

func TestGetCollectionDetailRejectsNonNumericID(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("invalid collection id should not hit server: %s", r.URL.RequestURI())
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))

	_, err := client.GetCollectionDetail(context.Background(), "../91")
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorInvalidRequest {
		t.Fatalf("expected invalid request error, got %v", err)
	}
}

func TestCollectionCreationAndSharedList(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("unauthenticated collection request")
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /admin/library/material/collections":
			var body struct {
				Name string  `json:"name"`
				IDs  []int64 `json:"resource_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name != "剪辑" || !slices.Equal(body.IDs, []int64{7, 9}) {
				t.Error("unexpected collection request")
			}
			writeJSON(w, `{"code":200,"data":{"collection":{"id":44,"name":"剪辑","item_count":1},"items":[]}}`)
		case "GET /admin/library/material/collections":
			if r.URL.Query().Get("scope") != "shared" {
				t.Error("missing shared scope")
			}
			writeJSON(w, `{"code":200,"data":{"total":1,"list":[{"id":99,"name":"共享","owner_label":"A"}]}}`)
		case "GET /admin/library/material/collection-shareable-users":
			if r.URL.Query().Get("keyword") != "甲 & 乙" {
				t.Error("search keyword corrupted")
			}
			writeJSON(w, `{"code":200,"data":{"list":[{"id":3,"nickname":"甲"}]}}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	ctx := context.Background()
	got, err := client.CreateCollection(ctx, " 剪辑 ", []string{"7", "09", "7"})
	if err != nil || got.ID != "44" || got.ItemCount != 1 {
		t.Fatal("creation did not use server count", err)
	}
	for _, name := range []string{" ", strings.Repeat("字", 121)} {
		if _, err := client.CreateCollection(ctx, name, []string{"1"}); err == nil {
			t.Fatal("accepted invalid name")
		}
	}
	if _, err := client.CreateCollection(ctx, "剪辑", []string{"-1"}); err == nil {
		t.Fatal("accepted invalid resource")
	}
	list, err := client.ListSharedCollections(ctx)
	if err != nil || len(list) != 1 || list[0].OwnerLabel != "A" {
		t.Fatal("shared list", err)
	}
	users, err := client.CollectionShareableUsers(ctx, " 甲 & 乙 ")
	if err != nil || len(users) != 1 || users[0].ID != 3 {
		t.Fatal("user search", err)
	}
}

func TestCollectionSharingReplacesOnlyConfirmedRecipients(t *testing.T) {
	const current = `{"code":200,"data":{"collection":{"id":91,"name":"剪辑","share_count":1,"can_edit":true},"items":[],"share_user_ids":[7],"share_users":[{"id":7}]}}`
	const cleared = `{"code":200,"data":{"collection":{"id":91,"name":"剪辑","share_count":0,"can_edit":true},"items":[],"share_user_ids":[],"share_users":[]}}`
	for _, test := range []struct {
		name, detail, response string
		selected, want         []int64
		success                bool
	}{
		{"add", current, `{"code":200,"data":{"collection":{"id":91,"name":"剪辑","share_count":2,"can_edit":true},"items":[],"share_user_ids":[9,7],"share_users":[{"id":9},{"id":7}]}}`, []int64{9, 7, 9}, []int64{7, 9}, true},
		{"clear", current, cleared, nil, []int64{}, true},
		{"changed elsewhere", cleared, "", nil, nil, false},
		{"incomplete", strings.Replace(current, `"share_users":[{"id":7}]`, `"share_users":[]`, 1), "", nil, nil, false},
		{"wrong identity", strings.Replace(current, "91", "92", 1), "", nil, nil, false},
		{"read only", strings.Replace(current, "true", "false", 1), "", nil, nil, false},
		{"server omitted recipient", current, current, []int64{7, 9}, []int64{7, 9}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /admin/library/material/collections/91":
					writeJSON(w, test.detail)
				case "POST /admin/library/material/collections/91/share":
					var payload struct {
						IDs []int64 `json:"user_ids"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || test.want == nil || payload.IDs == nil || !slices.Equal(payload.IDs, test.want) {
						t.Error("unexpected share replacement")
					}
					writeJSON(w, test.response)
				default:
					t.Error("unexpected endpoint")
				}
			}))
			defer server.Close()
			client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
			err := client.ShareCollection(context.Background(), "91", []int64{7}, test.selected)
			if (err == nil) != test.success {
				t.Fatalf("sharing result: %v", err)
			}
		})
	}
}
