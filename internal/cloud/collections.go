package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// Collection is the read-only summary exposed by the existing Cloud library
// collection endpoint. The client does not infer media authorization from it.
type Collection struct {
	ID          string
	Name        string
	Description string
	OwnerLabel  string
	ItemCount   int
	ShareCount  int
	UpdatedAt   string
}

// CollectionItem is a redacted summary of a material entry inside a collection.
// Media reads and previews remain governed by Cloud authorization and ticket leases.
type CollectionItem struct {
	ID               string
	ResourceID       string
	Name             string
	RelativePath     string
	Status           string
	SizeBytes        int64
	Category         string
	Tags             []string
	OwnerLabel       string
	UploadTime       string
	DownloadCount    int
	HasDownloadCount bool
	Missing          bool
}

func (CollectionItem) String() string   { return "[collection item redacted]" }
func (CollectionItem) GoString() string { return "[collection item redacted]" }

// CollectionDetail holds the selected collection summary and its ordered items.
type CollectionDetail struct {
	Collection Collection
	Items      []CollectionItem
}

// ListOwnCollections reads collections owned by the authenticated employee.
// Collection items remain governed by the material list endpoint.
func (c *Client) ListOwnCollections(ctx context.Context) ([]Collection, error) {
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "admin/library/material/collections?scope=own", nil, true, &envelope); err != nil {
		return nil, err
	}
	return parseCollections(envelope)
}

// GetCollectionDetail reads the detail and ordered items for a single accessible collection.
func (c *Client) GetCollectionDetail(ctx context.Context, collectionID string) (CollectionDetail, error) {
	idNumber, err := strconv.ParseInt(strings.TrimSpace(collectionID), 10, 64)
	if err != nil || idNumber <= 0 {
		return CollectionDetail{}, &Error{Code: ErrorInvalidRequest, Message: "collection ID must be numeric", Cause: err}
	}
	var envelope json.RawMessage
	endpoint := "admin/library/material/collections/" + strconv.FormatInt(idNumber, 10)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &envelope); err != nil {
		return CollectionDetail{}, err
	}
	return parseCollectionDetail(envelope)
}

type rawCollectionSummary struct {
	ID          json.RawMessage `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	OwnerLabel  string          `json:"owner_label"`
	ItemCount   int             `json:"item_count"`
	ShareCount  int             `json:"share_count"`
	UpdatedAt   string          `json:"updated_at"`
}

func parseCollections(data json.RawMessage) ([]Collection, error) {
	var raw struct {
		Total int                    `json:"total"`
		List  []rawCollectionSummary `json:"list"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, invalidResponse("collection list data has an invalid shape", err)
	}
	if raw.Total < 0 || raw.Total != len(raw.List) {
		return nil, invalidResponse("collection list is incomplete", nil)
	}
	collections := make([]Collection, 0, len(raw.List))
	seen := make(map[string]struct{}, len(raw.List))
	for _, item := range raw.List {
		collection, err := parseCollectionSummary(item)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[collection.ID]; exists {
			return nil, invalidResponse("collection list contains duplicate identities", nil)
		}
		seen[collection.ID] = struct{}{}
		collections = append(collections, collection)
	}
	return collections, nil
}

func parseCollectionSummary(item rawCollectionSummary) (Collection, error) {
	id, err := parseNumericIdentity(item.ID)
	if err != nil || strings.TrimSpace(item.Name) == "" || item.ItemCount < 0 {
		return Collection{}, invalidResponse("collection summary is incomplete", err)
	}
	shareCount := item.ShareCount
	if shareCount < 0 {
		shareCount = 0
	}
	return Collection{
		ID:          id,
		Name:        strings.TrimSpace(item.Name),
		Description: strings.TrimSpace(item.Description),
		OwnerLabel:  strings.TrimSpace(item.OwnerLabel),
		ItemCount:   item.ItemCount,
		ShareCount:  shareCount,
		UpdatedAt:   strings.TrimSpace(item.UpdatedAt),
	}, nil
}

func parseCollectionDetail(data json.RawMessage) (CollectionDetail, error) {
	var raw struct {
		Collection rawCollectionSummary `json:"collection"`
		Items      []struct {
			ID                   json.RawMessage `json:"id"`
			ResourceID           json.RawMessage `json:"resource_id"`
			SnapshotName         string          `json:"snapshot_name"`
			SnapshotRelativePath string          `json:"snapshot_relative_path"`
			Resource             *struct {
				ID              json.RawMessage `json:"id"`
				Name            string          `json:"name"`
				RelativePath    string          `json:"relative_path"`
				Status          string          `json:"status"`
				SizeBytes       json.RawMessage `json:"size_byte"`
				OwnerLabel      string          `json:"owner_label"`
				UploadTime      string          `json:"upload_time"`
				DownloadCount   json.RawMessage `json:"download_count"`
				DisplayTagLabel string          `json:"display_tag_label"`
				Tags            json.RawMessage `json:"tags"`
				IsMissing       bool            `json:"is_missing"`
			} `json:"resource"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return CollectionDetail{}, invalidResponse("collection detail data has an invalid shape", err)
	}
	collection, err := parseCollectionSummary(raw.Collection)
	if err != nil {
		return CollectionDetail{}, err
	}
	items := make([]CollectionItem, 0, len(raw.Items))
	for _, entry := range raw.Items {
		resourceID, err := parseNumericIdentity(entry.ResourceID)
		if err != nil && entry.Resource != nil {
			resourceID, err = parseNumericIdentity(entry.Resource.ID)
		}
		if err != nil {
			return CollectionDetail{}, invalidResponse("collection item resource id is invalid", err)
		}
		itemID, itemErr := parseNumericIdentity(entry.ID)
		if itemErr != nil {
			itemID = resourceID
		}
		var (
			name             = strings.TrimSpace(entry.SnapshotName)
			relativePath     = strings.TrimSpace(entry.SnapshotRelativePath)
			status           string
			sizeBytes        int64
			category         string
			tags             []string
			ownerLabel       string
			uploadTime       string
			downloadCount    int
			hasDownloadCount bool
			missing          bool
		)
		if entry.Resource != nil {
			if trimmed := strings.TrimSpace(entry.Resource.Name); trimmed != "" {
				name = trimmed
			}
			if trimmed := strings.TrimSpace(entry.Resource.RelativePath); trimmed != "" {
				relativePath = trimmed
			}
			status = strings.TrimSpace(entry.Resource.Status)
			parsedSize, _, sizeErr := parseSizeBytes(entry.Resource.SizeBytes)
			if sizeErr != nil || parsedSize < 0 {
				return CollectionDetail{}, invalidResponse("collection item size is invalid", sizeErr)
			}
			sizeBytes = parsedSize
			ownerLabel = strings.TrimSpace(entry.Resource.OwnerLabel)
			uploadTime = strings.TrimSpace(entry.Resource.UploadTime)
			downloadCount, hasDownloadCount = parseOptionalInt(entry.Resource.DownloadCount)
			missing = entry.Resource.IsMissing || strings.EqualFold(status, "missing")
			if len(entry.Resource.Tags) > 0 && string(entry.Resource.Tags) != "null" {
				parsedTags, tagErr := parseMaterialTags(entry.Resource.Tags)
				if tagErr != nil {
					return CollectionDetail{}, invalidResponse("collection item tags have an invalid shape", tagErr)
				}
				tags = parsedTags
			}
			if trimmed := strings.TrimSpace(entry.Resource.DisplayTagLabel); trimmed != "" {
				category = trimmed
			} else if len(tags) > 0 {
				category = strings.Join(tags, " / ")
			}
		}
		if name == "" && relativePath != "" {
			name = path.Base(strings.ReplaceAll(relativePath, "\\", "/"))
		}
		if name == "" {
			name = resourceID
		}
		items = append(items, CollectionItem{
			ID:               itemID,
			ResourceID:       resourceID,
			Name:             name,
			RelativePath:     relativePath,
			Status:           status,
			SizeBytes:        sizeBytes,
			Category:         category,
			Tags:             tags,
			OwnerLabel:       ownerLabel,
			UploadTime:       uploadTime,
			DownloadCount:    downloadCount,
			HasDownloadCount: hasDownloadCount,
			Missing:          missing,
		})
	}
	if collection.ItemCount == 0 && len(items) > 0 {
		collection.ItemCount = len(items)
	}
	return CollectionDetail{
		Collection: collection,
		Items:      items,
	}, nil
}
