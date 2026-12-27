package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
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
	PosterURL        string `json:"-"`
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

type CollectionUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
}

type CollectionDetail struct {
	CanShare    bool
	SharedUsers []CollectionUser
	Collection  Collection
	Items       []CollectionItem
}

// ListOwnCollections reads collections owned by the authenticated employee.
// Collection items remain governed by the material list endpoint.
func (c *Client) ListOwnCollections(ctx context.Context) ([]Collection, error) {
	return c.listCollections(ctx, "own")
}

func (c *Client) ListSharedCollections(ctx context.Context) ([]Collection, error) {
	return c.listCollections(ctx, "shared")
}

func (c *Client) listCollections(ctx context.Context, scope string) ([]Collection, error) {
	var envelope json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "admin/library/material/collections?scope="+scope, nil, true, &envelope); err != nil {
		return nil, err
	}
	return parseCollections(envelope)
}

// CreateCollection sends a single authenticated command. Cloud may omit
// resources that became unavailable after selection, so use its actual count.
func (c *Client) CreateCollection(ctx context.Context, name string, resourceIDs []string) (Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 120 || len(resourceIDs) == 0 {
		return Collection{}, &Error{Code: ErrorInvalidRequest, Message: "invalid collection name or empty selection"}
	}
	ids := make([]int64, 0, len(resourceIDs))
	seen := make(map[int64]bool, len(resourceIDs))
	for _, raw := range resourceIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 {
			return Collection{}, &Error{Code: ErrorInvalidRequest, Message: "invalid collection resource"}
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	var response struct {
		Collection rawCollectionSummary `json:"collection"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "admin/library/material/collections", map[string]any{"name": name, "resource_ids": ids}, true, &response); err != nil {
		return Collection{}, err
	}
	return parseCollectionSummary(response.Collection)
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
	detail, err := parseCollectionDetail(envelope)
	if err == nil && detail.Collection.ID != strconv.FormatInt(idNumber, 10) {
		return CollectionDetail{}, invalidResponse("unexpected collection identity", nil)
	}
	return detail, err
}

type rawCollectionSummary struct {
	CanEdit     bool            `json:"can_edit"`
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
	if raw.List == nil || raw.Total < 0 || raw.Total != len(raw.List) {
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
		Collection   rawCollectionSummary `json:"collection"`
		ShareUserIDs []int64              `json:"share_user_ids"`
		ShareUsers   []CollectionUser     `json:"share_users"`
		Items        []struct {
			ID                   json.RawMessage `json:"id"`
			ResourceID           json.RawMessage `json:"resource_id"`
			SnapshotName         string          `json:"snapshot_name"`
			SnapshotRelativePath string          `json:"snapshot_relative_path"`
			Resource             *struct {
				PosterURL       string          `json:"poster_url"`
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
			posterURL        string
			status           string
			sizeBytes        int64
			category         string
			tags             []string
			ownerLabel       string
			uploadTime       string
			downloadCount    int
			hasDownloadCount bool
			missing          = entry.Resource == nil
		)
		if entry.Resource != nil {
			if len(entry.Resource.ID) > 0 {
				id, idErr := parseNumericIdentity(entry.Resource.ID)
				if idErr != nil || id != resourceID {
					return CollectionDetail{}, invalidResponse("collection resource identity mismatch", nil)
				}
			}
			if trimmed := strings.TrimSpace(entry.Resource.Name); trimmed != "" {
				name = trimmed
			}
			if trimmed := strings.TrimSpace(entry.Resource.RelativePath); trimmed != "" {
				relativePath = trimmed
			}
			status = strings.TrimSpace(entry.Resource.Status)
			posterURL = entry.Resource.PosterURL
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
			PosterURL:        posterURL,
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
	// Older responses may lack recipients. Keep them readable but never
	// use a partial recipient list as the baseline for a replacement write.
	canShare := raw.Collection.CanEdit && raw.ShareUserIDs != nil && raw.ShareUsers != nil &&
		raw.Collection.ShareCount == len(raw.ShareUserIDs) && sameRecipients(raw.ShareUsers, raw.ShareUserIDs)
	return CollectionDetail{
		CanShare: canShare, SharedUsers: raw.ShareUsers,
		Collection: collection,
		Items:      items,
	}, nil
}

func sameRecipients(users []CollectionUser, ids []int64) bool {
	if len(users) != len(ids) {
		return false
	}
	wanted := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || wanted[id] {
			return false
		}
		wanted[id] = true
	}
	for _, user := range users {
		if !wanted[user.ID] {
			return false
		}
		delete(wanted, user.ID)
	}
	return true
}

func (c *Client) CollectionShareableUsers(ctx context.Context, keyword string) ([]CollectionUser, error) {
	var data struct {
		List []CollectionUser `json:"list"`
	}
	endpoint := "admin/library/material/collection-shareable-users?keyword=" + url.QueryEscape(strings.TrimSpace(keyword))
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &data); err != nil {
		return nil, err
	}
	if data.List == nil {
		return nil, invalidResponse("missing collection user list", nil)
	}
	seen := make(map[int64]bool, len(data.List))
	for _, user := range data.List {
		if user.ID <= 0 || seen[user.ID] {
			return nil, invalidResponse("invalid collection user", nil)
		}
		seen[user.ID] = true
	}
	return data.List, nil
}

// ShareCollection replaces all recipients. Check for changes made by another
// client while the editor was open before submitting a replacement.
func (c *Client) ShareCollection(ctx context.Context, id string, original, selected []int64) error {
	ids := append([]int64{}, selected...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 0 && ids[0] <= 0 {
		return &Error{Code: ErrorInvalidRequest, Message: "invalid recipient"}
	}
	current, err := c.GetCollectionDetail(ctx, id)
	if err != nil {
		return err
	}
	if !current.CanShare || !sameRecipients(current.SharedUsers, original) {
		return &Error{Code: ErrorInvalidRequest, Message: "collection sharing has changed"}
	}
	endpoint := "admin/library/material/collections/" + current.Collection.ID + "/share"
	var data json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, endpoint, map[string]any{"user_ids": ids}, true, &data); err != nil {
		return err
	}
	saved, err := parseCollectionDetail(data)
	if err != nil {
		return err
	}
	if saved.Collection.ID != current.Collection.ID || !saved.CanShare || !sameRecipients(saved.SharedUsers, ids) {
		return invalidResponse("collection recipients not confirmed", nil)
	}
	return nil
}
