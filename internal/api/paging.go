package api

import (
	"net/http"
	"strconv"
)

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

type pageParams struct {
	Page     int
	PageSize int
	Offset   int
}

type pageResult struct {
	Items    any `json:"items"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
}

func parsePage(r *http.Request) pageParams {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	return pageParams{Page: page, PageSize: size, Offset: (page - 1) * size}
}

func writePage(w http.ResponseWriter, p pageParams, total int, items any) {
	if items == nil {
		items = []any{}
	}
	writeJSON(w, 200, pageResult{
		Items:    items,
		Page:     p.Page,
		PageSize: p.PageSize,
		Total:    total,
	})
}
