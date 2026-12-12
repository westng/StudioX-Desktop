package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestIssueDownloadTicketAndStreamSingleFile(t *testing.T) {
	var gotAuth string
	var gotPath string
	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "fixture-token", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("https://cloud.example.invalid", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/admin/library/material/download-ticket/101":
				gotAuth = req.Header.Get("Authorization")
				gotPath = req.URL.Path
				return jsonResponse(http.StatusOK, `{"code":200,"data":{"mode":"mediahub","download_url":"https://media.example.invalid/files/101?ticket=secret-download","name":"C3123.MP4","mime_type":"video/mp4"}}`), nil
			case "/files/101":
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"video/mp4"}},
					ContentLength: int64(len("video-stream-payload")),
					Body:          io.NopCloser(strings.NewReader("video-stream-payload")),
				}, nil
			default:
				return jsonResponse(http.StatusNotFound, `{"code":404,"message":"not found"}`), nil
			}
		}),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}

	ticket, err := client.IssueDownloadTicket(context.Background(), "101")
	if err != nil {
		t.Fatalf("IssueDownloadTicket failed: %v", err)
	}
	if gotAuth != "Bearer fixture-token" || gotPath != "/admin/library/material/download-ticket/101" {
		t.Fatalf("unexpected download ticket request: auth=%q path=%q", gotAuth, gotPath)
	}
	if ticket.FileName != "C3123.MP4" || ticket.MimeType != "video/mp4" {
		t.Fatalf("unexpected download ticket: %+v", ticket)
	}

	var out bytes.Buffer
	written, err := client.DownloadToWriter(context.Background(), ticket, &out, nil)
	if err != nil {
		t.Fatalf("DownloadToWriter failed: %v", err)
	}
	if written != int64(len("video-stream-payload")) || out.String() != "video-stream-payload" {
		t.Fatalf("unexpected streamed content: written=%d body=%q", written, out.String())
	}
}

func TestCreateResourcesDownloadPackageAndStreamZip(t *testing.T) {
	var gotResourceIDs []int64
	var gotDeliveryMode string
	var gotStreamManifest string
	const manifestJSON = `{"schema_version":"mediahub.export-stream.v1","filename":"已选素材.zip","entries":[{"archive_path":"C3122.MP4"}]}`

	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "fixture-token", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("https://cloud.example.invalid", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/admin/library/material/resources/download":
				var payload struct {
					ResourceIDs  []int64 `json:"resource_ids"`
					DeliveryMode string  `json:"delivery_mode"`
				}
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatalf("decode resources download payload: %v", err)
				}
				gotResourceIDs = payload.ResourceIDs
				gotDeliveryMode = payload.DeliveryMode
				respBody, _ := json.Marshal(map[string]any{
					"code": 200,
					"data": map[string]any{
						"mode":         "mediahub_stream",
						"export_id":    "exp-01",
						"status":       "stream_ready",
						"name":         "已选素材.zip",
						"mime_type":    "application/zip",
						"download_url": "https://media.example.invalid/api/v1/exports/exp-01/stream?ticket=secret-zip",
						"manifest":     manifestJSON,
						"expires_at":   4102444800,
					},
				})
				return jsonResponse(http.StatusOK, string(respBody)), nil
			case "/api/v1/exports/exp-01/stream":
				if req.Method != http.MethodPost {
					t.Fatalf("expected POST to stream export, got %s", req.Method)
				}
				rawBody, _ := io.ReadAll(req.Body)
				values, err := url.ParseQuery(string(rawBody))
				if err != nil {
					t.Fatalf("parse stream export form: %v", err)
				}
				gotStreamManifest = values.Get("manifest")
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"application/zip"}},
					ContentLength: int64(len("PK\x03\x04zip-bytes")),
					Body:          io.NopCloser(strings.NewReader("PK\x03\x04zip-bytes")),
				}, nil
			default:
				return jsonResponse(http.StatusNotFound, `{"code":404,"message":"not found"}`), nil
			}
		}),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}

	pkg, err := client.CreateResourcesDownloadPackage(context.Background(), []string{"101", "102", "101"})
	if err != nil {
		t.Fatalf("CreateResourcesDownloadPackage failed: %v", err)
	}
	if gotDeliveryMode != "stream" || len(gotResourceIDs) != 2 || gotResourceIDs[0] != 101 || gotResourceIDs[1] != 102 {
		t.Fatalf("unexpected batch download request: mode=%q ids=%v", gotDeliveryMode, gotResourceIDs)
	}

	var out bytes.Buffer
	written, err := client.DownloadPackageToWriter(context.Background(), pkg, &out, nil)
	if err != nil {
		t.Fatalf("DownloadPackageToWriter failed: %v", err)
	}
	if gotStreamManifest != manifestJSON {
		t.Fatalf("expected exact manifest form value, got %q", gotStreamManifest)
	}
	if written != int64(len("PK\x03\x04zip-bytes")) || out.String() != "PK\x03\x04zip-bytes" {
		t.Fatalf("unexpected streamed zip content: written=%d body=%q", written, out.String())
	}
}

func TestDownloadErrorsDoNotLeakSignedURLs(t *testing.T) {
	tokens := NewSessionCredentials()
	client, err := NewClient("https://cloud.example.invalid", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Body:       io.NopCloser(strings.NewReader("denied")),
			}, nil
		}),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse("https://media.example.invalid/files/101?ticket=super-secret-ticket")
	var out bytes.Buffer
	_, err = client.DownloadToWriter(context.Background(), DownloadTicket{DownloadURI: parsed}, &out, nil)
	if err == nil {
		t.Fatal("expected forbidden download error")
	}
	if strings.Contains(err.Error(), "super-secret-ticket") || strings.Contains(err.Error(), "media.example.invalid") {
		t.Fatalf("download error leaked signed URL: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func jsonResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
