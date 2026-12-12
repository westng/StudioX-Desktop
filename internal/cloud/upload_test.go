package cloud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestVideoUploadTreeTagsRouteAndV3ChunkedTransfer(t *testing.T) {
	fileContent := []byte(strings.Repeat("MP4-VIDEO-CHUNK-", 32))
	sum := sha256.Sum256(fileContent)
	wantSHA := hex.EncodeToString(sum[:])

	var uploaded bytes.Buffer
	var gotFinalSHA string
	var putCount int
	var pollCount int
	var gotBatchType string

	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "access-token", RefreshToken: "refresh-token"}); err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("https://cloud.example.invalid", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/admin/ingest/videos/tree":
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"items":[{"id":-10,"name":"成片库","type":"directory","relative_path":"资源库/成片库","permissions":{"can_create_child":true,"can_upload":true},"children":[{"id":-11,"name":"四月成片","type":"directory","relative_path":"资源库/成片库/四月成片","permissions":{"can_create_child":true,"can_upload":true},"children":[]}]}]}}`), nil
			case "/admin/ingest/videos/create":
				var body struct {
					ParentID int64  `json:"parent_id"`
					Name     string `json:"name"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body.ParentID != -10 || body.Name != "新建目录" {
					t.Fatalf("unexpected create dir body: %+v", body)
				}
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"id":-12,"name":"新建目录","type":"directory","relative_path":"资源库/成片库/新建目录","permissions":{"can_create_child":true,"can_upload":true},"children":[]}}`), nil
			case "/admin/tags/videos/list":
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"set":{"business_type":"videos"},"items":[{"id":201,"name":"产品名称","full_name":"产品名称","children":[{"id":202,"name":"血糖","full_name":"产品名称/血糖","children":[]}]}]}}`), nil
			case "/admin/library/material/status":
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"recommended_mode":"external_fallback","external_upload_available":true,"external_upload_node_id":"node-wan-01"}}`), nil
			case "/admin/video-collab/network/upload-batch":
				var body struct {
					BusinessType string `json:"business_type"`
					ItemCount    int    `json:"item_count"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				gotBatchType = body.BusinessType
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"batch_id":"batch-001"}}`), nil
			case "/admin/video-collab/network/upload-ticket":
				expires := time.Now().Add(5 * time.Minute).Unix()
				payload, _ := json.Marshal(map[string]any{
					"code": 200,
					"data": map[string]any{
						"upload_mode":            "mediahub",
						"upload_session_id":      "op-001",
						"operation_id":           "op-001",
						"target_node_id":         "node-wan-01",
						"target_storage_root_id": "root-01",
						"transfer_mode":          "wan",
						"protocol_version":       "offset_v3",
						"upload_protocol":        "offset_v3",
						"generation":             1,
						"max_chunk_size":         128,
						"expires_at":             expires,
						"ingress_candidates": []map[string]any{
							{
								"kind":       "public_ingress",
								"base_url":   "https://media.example.invalid",
								"health_url": "https://media.example.invalid/healthz",
								"available":  true,
							},
						},
						"create":  map[string]any{"url": "https://orig.example.invalid/api/v3/uploads", "authorization": "Bearer create-grant", "expires_at": expires, "body_json": `{"session_id":"op-001"}`},
						"status":  map[string]any{"url": "https://orig.example.invalid/api/v3/uploads/op-001", "authorization": "Bearer status-grant", "expires_at": expires},
						"content": map[string]any{"url": "https://orig.example.invalid/api/v3/uploads/op-001/content", "authorization": "Bearer content-grant", "expires_at": expires},
						"cancel":  map[string]any{"url": "https://orig.example.invalid/api/v3/uploads/op-001/cancel", "authorization": "Bearer cancel-grant", "expires_at": expires},
					},
				})
				return jsonResponse(http.StatusOK, string(payload)), nil
			case "/healthz":
				return jsonResponse(http.StatusOK, `{"ok":true}`), nil
			case "/api/v3/uploads":
				if req.Header.Get("Authorization") != "Bearer create-grant" {
					t.Fatalf("unexpected create auth: %q", req.Header.Get("Authorization"))
				}
				return jsonResponse(http.StatusCreated, sessionJSON("op-001", int64(len(fileContent)), 0, "receiving")), nil
			case "/api/v3/uploads/op-001/content":
				putCount++
				chunk, _ := io.ReadAll(req.Body)
				uploaded.Write(chunk)
				state := "receiving"
				if uploaded.Len() == len(fileContent) {
					gotFinalSHA = req.Header.Get("Upload-File-SHA256")
					state = "sealing"
				}
				return jsonResponse(http.StatusOK, sessionJSON("op-001", int64(len(fileContent)), int64(uploaded.Len()), state)), nil
			case "/admin/video-collab/network/upload-result/op-001":
				pollCount++
				if pollCount == 1 {
					return jsonResponse(http.StatusOK, `{"code":200,"data":{"operation":{"operation_id":"op-001","business_type":"videos","status":"validating"},"item":null,"projection_cursor":"cur-1"}}`), nil
				}
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"operation":{"operation_id":"op-001","business_type":"videos","status":"registered","registered_asset_id":888},"item":{"id":888,"business_type":"videos"},"projection_cursor":"cur-2"}}`), nil
			default:
				return jsonResponse(http.StatusNotFound, `{"code":404,"message":"not found"}`), nil
			}
		}),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}

	dirs, err := client.ListVideoUploadDirectories(context.Background())
	if err != nil || len(dirs) != 1 || dirs[0].ID != -10 || len(dirs[0].Children) != 1 {
		t.Fatalf("unexpected video upload directories: %+v err=%v", dirs, err)
	}
	createdDir, err := client.CreateVideoUploadDirectory(context.Background(), -10, "新建目录")
	if err != nil || createdDir.ID != -12 {
		t.Fatalf("unexpected created video directory: %+v err=%v", createdDir, err)
	}
	tags, err := client.ListVideoTags(context.Background())
	if err != nil || len(tags) != 1 || len(tags[0].Children) != 1 || tags[0].Children[0].ID != "202" {
		t.Fatalf("unexpected video tags: %+v err=%v", tags, err)
	}
	route, err := client.GetUploadRoute(context.Background())
	if err != nil || route.AccessMode != "external_fallback" || route.NodeID != "node-wan-01" {
		t.Fatalf("unexpected upload route: %+v err=%v", route, err)
	}
	batchID, err := client.CreateUploadBatch(context.Background(), "videos", 1)
	if err != nil || batchID != "batch-001" || gotBatchType != "videos" {
		t.Fatalf("unexpected batch result: id=%q type=%q err=%v", batchID, gotBatchType, err)
	}
	ticketRes, err := client.ReserveUploadTicket(context.Background(), UploadTicketRequest{
		Route:        route,
		BusinessType: "videos",
		ParentID:     -10,
		FileName:     "final.mp4",
		FileSize:     int64(len(fileContent)),
		RelativePath: "final.mp4",
		TagIDs:       []int64{202},
		BatchID:      batchID,
		ItemNo:       1,
	})
	if err != nil || ticketRes.Ticket == nil {
		t.Fatalf("ReserveUploadTicket failed: %+v err=%v", ticketRes, err)
	}

	var stages []string
	err = client.ExecuteUploadV3(context.Background(), bytes.NewReader(fileContent), int64(len(fileContent)), ticketRes.Ticket, func(p UploadProgress) {
		stages = append(stages, p.Stage)
	})
	if err != nil {
		t.Fatalf("ExecuteUploadV3 failed: %v", err)
	}
	if putCount != 4 || !bytes.Equal(uploaded.Bytes(), fileContent) || gotFinalSHA != wantSHA {
		t.Fatalf("unexpected uploaded content: puts=%d len=%d sha=%q want=%q", putCount, uploaded.Len(), gotFinalSHA, wantSHA)
	}
	if len(stages) == 0 || stages[len(stages)-1] != "validating" {
		t.Fatalf("unexpected progress stages: %v", stages)
	}

	proj, err := client.WaitUploadRegistration(context.Background(), "op-001", "videos")
	if err != nil || proj.ItemID != 888 || proj.Status != "registered" {
		t.Fatalf("unexpected upload projection: %+v err=%v", proj, err)
	}
}

func TestReserveUploadTicketHandlesDigestRequiredAndDuplicateExisting(t *testing.T) {
	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "access-token", RefreshToken: "refresh-token"}); err != nil {
		t.Fatal(err)
	}
	var calls int
	client, err := NewClient("https://cloud.example.invalid", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"digest_required":true}}`), nil
			}
			return jsonResponse(http.StatusOK, `{"code":200,"data":{"duplicate_existing":true,"item":{"id":905,"business_type":"videos"}}}`), nil
		}),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	first, err := client.ReserveUploadTicket(context.Background(), UploadTicketRequest{
		Route:        UploadRoute{AccessMode: "external_fallback", NodeID: "node-1"},
		BusinessType: "videos",
		ParentID:     -10,
		FileName:     "dup.mp4",
		FileSize:     1024,
		RelativePath: "dup.mp4",
		TagIDs:       []int64{1},
	})
	if err != nil || !first.DigestRequired {
		t.Fatalf("expected digest_required, got %+v err=%v", first, err)
	}
	second, err := client.ReserveUploadTicket(context.Background(), UploadTicketRequest{
		Route:          UploadRoute{AccessMode: "external_fallback", NodeID: "node-1"},
		BusinessType:   "videos",
		ParentID:       -10,
		FileName:       "dup.mp4",
		FileSize:       1024,
		RelativePath:   "dup.mp4",
		TagIDs:         []int64{1},
		ExpectedSHA256: strings.Repeat("a", 64),
	})
	if err != nil || !second.DuplicateExisting || second.DuplicateResourceID != 905 {
		t.Fatalf("expected duplicate_existing item 905, got %+v err=%v", second, err)
	}
}

func sessionJSON(opID string, totalSize, committed int64, state string) string {
	raw, _ := json.Marshal(map[string]any{
		"schema_version":         "mediahub.upload-session.v3",
		"protocol_version":       "offset_v3",
		"session_id":             opID,
		"operation_id":           opID,
		"target_node_id":         "node-wan-01",
		"target_storage_root_id": "root-01",
		"generation":             1,
		"total_size":             totalSize,
		"max_chunk_size":         128,
		"committed_offset":       committed,
		"state":                  state,
	})
	return string(raw)
}
