package client

import (
	"encoding/json"
	"fmt"
	"net/url"
)

// EntityShareRequest is the whole desired sharing map accepted by Graylog.
// The API does not expose CRUD for a single grant: callers must read the
// active shares, change one entry, and submit the complete map.
type EntityShareRequest struct {
	SelectedGranteeCapabilities map[string]string `json:"selected_grantee_capabilities"`
	SelectedCollections         []string          `json:"selected_collections,omitempty"`
}

type ActiveShare struct {
	Grant      string `json:"grant"`
	Grantee    string `json:"grantee"`
	Capability string `json:"capability"`
}

type EntityShareResponse struct {
	Entity                      string            `json:"entity"`
	ActiveShares                []ActiveShare     `json:"active_shares"`
	SelectedGranteeCapabilities map[string]string `json:"selected_grantee_capabilities"`
}

func entitySharesPath(entityGRN, suffix string) string {
	return fmt.Sprintf("/api/authz/shares/entities/%s%s", url.PathEscape(entityGRN), suffix)
}

// PrepareEntityShares returns the currently active shares for an entity.
// Graylog reports those in active_shares; selected_grantee_capabilities is
// only an echo of the request and is therefore deliberately not used as the
// source of truth.
func (c *Client) PrepareEntityShares(entityGRN string) (*EntityShareResponse, error) {
	body := EntityShareRequest{SelectedGranteeCapabilities: map[string]string{}}
	raw, err := c.doRequest("POST", entitySharesPath(entityGRN, "/prepare"), &body)
	if err != nil {
		return nil, err
	}
	var out EntityShareResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode shares for %q: %w", entityGRN, err)
	}
	return &out, nil
}

// UpdateEntityShares replaces the entity's complete sharing map.
func (c *Client) UpdateEntityShares(entityGRN string, capabilities map[string]string) (*EntityShareResponse, error) {
	body := EntityShareRequest{SelectedGranteeCapabilities: capabilities}
	raw, err := c.doRequest("POST", entitySharesPath(entityGRN, ""), &body)
	if err != nil {
		return nil, err
	}
	var out EntityShareResponse
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("decode updated shares for %q: %w", entityGRN, err)
		}
	}
	return &out, nil
}
