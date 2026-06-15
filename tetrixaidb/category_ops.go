package tetrixaidb

import (
	"context"
	"encoding/json"
)

func (c *Client) CreateCategory(ctx context.Context, req *CreateCategoryRequest) (*Category, error) {
	raw, err := c.request(ctx, "CREATE_CATEGORY", req)
	if err != nil {
		return nil, err
	}
	var resp Category
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode CREATE_CATEGORY response: "+err.Error(), false)
	}
	return &resp, nil
}

func (c *Client) GetCategory(ctx context.Context, categoryID string) (*Category, error) {
	raw, err := c.request(ctx, "GET_CATEGORY", map[string]string{"categoryId": categoryID})
	if err != nil {
		return nil, err
	}
	var resp GetCategoryResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_CATEGORY response: "+err.Error(), false)
	}
	return &resp.Category, nil
}

func (c *Client) UpdateCategory(ctx context.Context, req *UpdateCategoryRequest) (*Category, error) {
	raw, err := c.request(ctx, "UPDATE_CATEGORY", req)
	if err != nil {
		return nil, err
	}
	var resp Category
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode UPDATE_CATEGORY response: "+err.Error(), false)
	}
	return &resp, nil
}

func (c *Client) DeleteCategory(ctx context.Context, categoryID string) error {
	_, err := c.request(ctx, "DELETE_CATEGORY", map[string]string{"categoryId": categoryID})
	return err
}

func (c *Client) ListCategories(ctx context.Context, req *ListCategoriesRequest) (*ListCategoriesResponse, error) {
	if req == nil {
		req = &ListCategoriesRequest{}
	}
	raw, err := c.request(ctx, "LIST_CATEGORIES", req)
	if err != nil {
		return nil, err
	}
	var resp ListCategoriesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_CATEGORIES response: "+err.Error(), false)
	}
	return &resp, nil
}

func (c *Client) AssignEntityCategory(ctx context.Context, entityID, categoryID string) error {
	_, err := c.request(ctx, "ASSIGN_ENTITY_CATEGORY", map[string]string{
		"entityId":   entityID,
		"categoryId": categoryID,
	})
	return err
}

func (c *Client) UnassignEntityCategory(ctx context.Context, entityID, categoryID string) error {
	_, err := c.request(ctx, "UNASSIGN_ENTITY_CATEGORY", map[string]string{
		"entityId":   entityID,
		"categoryId": categoryID,
	})
	return err
}

func (c *Client) ListEntityCategories(ctx context.Context, entityID string) (*ListEntityCategoriesResponse, error) {
	raw, err := c.request(ctx, "LIST_ENTITY_CATEGORIES", map[string]string{"entityId": entityID})
	if err != nil {
		return nil, err
	}
	var resp ListEntityCategoriesResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_ENTITY_CATEGORIES response: "+err.Error(), false)
	}
	return &resp, nil
}
