package requests

// PaginationQuery represents common query parameters for paginated list endpoints.
type PaginationQuery struct {
	Page   int    `form:"page,default=1" binding:"omitempty,min=1"`
	Limit  int    `form:"limit,default=20" binding:"omitempty,min=1,max=100"`
	Search string `form:"search"`
}

// SortQuery represents common query parameters for sorted list endpoints.
type SortQuery struct {
	SortBy    string `form:"sortBy,default=createdAt"`
	SortOrder string `form:"sortOrder,default=desc" binding:"omitempty,oneof=asc desc"`
}
