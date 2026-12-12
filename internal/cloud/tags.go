package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

const maxTagTreeDepth = 16

// TagNode is a node in the active Cloud material tag tree used for filtering.
type TagNode struct {
	ID       string
	Name     string
	FullName string
	Children []TagNode
}

// ListMaterialTags reads the active material tag tree from Cloud.
func (c *Client) ListMaterialTags(ctx context.Context) ([]TagNode, error) {
	return c.listTags(ctx, "material")
}

// ListVideoTags reads the active finished-video tag tree from Cloud.
func (c *Client) ListVideoTags(ctx context.Context) ([]TagNode, error) {
	return c.listTags(ctx, "videos")
}

func (c *Client) listTags(ctx context.Context, businessType string) ([]TagNode, error) {
	var envelope json.RawMessage
	endpoint := "admin/tags/" + businessType + "/list?business_type=" + businessType + "&scene=select"
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, true, &envelope); err != nil {
		return nil, err
	}
	return parseTagTreeForBusiness(envelope, businessType)
}

type rawTagNode struct {
	ID       json.RawMessage `json:"id"`
	Name     string          `json:"name"`
	FullName string          `json:"full_name"`
	Children []rawTagNode    `json:"children"`
}

func parseMaterialTagTree(data json.RawMessage) ([]TagNode, error) {
	return parseTagTreeForBusiness(data, "material")
}

func parseTagTreeForBusiness(data json.RawMessage, expectedBusiness string) ([]TagNode, error) {
	var raw struct {
		Set *struct {
			BusinessType string `json:"business_type"`
		} `json:"set"`
		Items []rawTagNode `json:"items"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, invalidResponse(expectedBusiness+" tag tree data has an invalid shape", err)
	}
	if raw.Set != nil {
		if businessType := strings.TrimSpace(raw.Set.BusinessType); businessType != "" && businessType != expectedBusiness {
			return nil, invalidResponse(expectedBusiness+" tag tree business type does not match", nil)
		}
	}
	if raw.Items == nil {
		return nil, invalidResponse(expectedBusiness+" tag tree is missing items", nil)
	}
	seen := make(map[string]struct{})
	return parseTagNodes(raw.Items, 1, seen)
}

func parseTagNodes(items []rawTagNode, depth int, seen map[string]struct{}) ([]TagNode, error) {
	if depth > maxTagTreeDepth {
		return nil, invalidResponse("material tag tree exceeds depth limit", nil)
	}
	nodes := make([]TagNode, 0, len(items))
	for _, item := range items {
		id, err := parseNumericIdentity(item.ID)
		if err != nil {
			return nil, invalidResponse("material tag identity is invalid", err)
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			return nil, invalidResponse("material tag name is empty", nil)
		}
		if _, exists := seen[id]; exists {
			return nil, invalidResponse("material tag tree contains duplicate identities", nil)
		}
		seen[id] = struct{}{}
		fullName := strings.TrimSpace(item.FullName)
		if fullName == "" {
			fullName = name
		}
		var children []TagNode
		if len(item.Children) > 0 {
			children, err = parseTagNodes(item.Children, depth+1, seen)
			if err != nil {
				return nil, err
			}
		}
		nodes = append(nodes, TagNode{
			ID:       id,
			Name:     name,
			FullName: fullName,
			Children: children,
		})
	}
	return nodes, nil
}
