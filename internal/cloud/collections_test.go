package cloud

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
