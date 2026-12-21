package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

func TestWorkbookMemberMiddleware_RequireRole(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("denies non-member when workbook has explicit members", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(nil, nil)
		repo.On("CountWorkbookMembers", context.Background(), "wb-1").Return(int64(1), nil)

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.GET("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/workbooks/wb-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("allows explicit workbook editor for editor route", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(&models.WorkbookMember{
			WorkbookID: "wb-1",
			UserID:     "user-1",
			Role:       models.WorkspaceRoleEditor,
		}, nil)

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleViewer))
			c.Next()
		})
		r.PATCH("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleEditor), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPatch, "/workbooks/wb-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("denies workbook viewer on editor route", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(&models.WorkbookMember{
			WorkbookID: "wb-1",
			UserID:     "user-1",
			Role:       models.WorkspaceRoleViewer,
		}, nil)

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.PATCH("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleEditor), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPatch, "/workbooks/wb-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})
}

func TestWorkbookMemberMiddleware_RequireTableRole(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("denies excluded workspace editor on table belonging to restricted workbook", func(t *testing.T) {
		wbID := "wb-1"
		repo := &mocks.RepositoryManager{}
		repo.On("GetTableByID", context.Background(), "tbl-1", "ws-1").Return(&models.TableInstance{
			ID:          "tbl-1",
			WorkspaceID: "ws-1",
			WorkbookID:  &wbID,
		}, nil)
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(nil, nil)
		repo.On("CountWorkbookMembers", context.Background(), "wb-1").Return(int64(1), nil)

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.GET("/tables/:tableId", mw.RequireTableRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/tables/tbl-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("allows promoted workbook editor on table editor route", func(t *testing.T) {
		wbID := "wb-1"
		repo := &mocks.RepositoryManager{}
		repo.On("GetTableByID", context.Background(), "tbl-1", "ws-1").Return(&models.TableInstance{
			ID:          "tbl-1",
			WorkspaceID: "ws-1",
			WorkbookID:  &wbID,
		}, nil)
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(&models.WorkbookMember{
			WorkbookID: "wb-1",
			UserID:     "user-1",
			Role:       models.WorkspaceRoleEditor,
		}, nil)

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleViewer))
			c.Next()
		})
		r.PATCH("/tables/:tableId", mw.RequireTableRole(models.WorkspaceRoleEditor), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodPatch, "/tables/tbl-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("fails closed on GetTableByID DB error", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetTableByID", context.Background(), "tbl-1", "ws-1").Return(nil, errors.New("db connection lost"))

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.GET("/tables/:tableId", mw.RequireTableRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/tables/tbl-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("fails closed on CountWorkbookMembers DB error", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(nil, nil)
		repo.On("CountWorkbookMembers", context.Background(), "wb-1").Return(int64(0), errors.New("db timeout"))

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.GET("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/workbooks/wb-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("fails closed on GetWorkbookMember DB error", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(&models.Workbook{ID: "wb-1", WorkspaceID: "ws-1"}, nil)
		repo.On("GetWorkbookMember", context.Background(), "wb-1", "user-1").Return(nil, errors.New("db timeout"))

		mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-1")
			c.Set("workspace_id", "ws-1")
			c.Set("membership_role", string(models.WorkspaceRoleEditor))
			c.Next()
		})
		r.GET("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/workbooks/wb-1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusForbidden, w.Code)
	})
}

func runTableRoleWithRepoErr(t *testing.T, repoErr error) (int, bool) {
	t.Helper()
	repo := &mocks.RepositoryManager{}
	repo.On("GetTableByID", context.Background(), "tbl-1", "ws-1").Return(nil, repoErr)

	mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", "user-1")
		c.Set("workspace_id", "ws-1")
		c.Set("membership_role", string(models.WorkspaceRoleEditor))
		c.Next()
	})
	ran := false
	r.GET("/tables/:tableId", mw.RequireTableRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
		ran = true
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tables/tbl-1", nil))
	return w.Code, ran
}

func TestRequireTableRole_DeletedTableReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	code, ran := runTableRoleWithRepoErr(t, data.ErrTableNotFound)
	assert.Equal(t, http.StatusNotFound, code)
	assert.False(t, ran)
}

func TestRequireTableRole_RepoErrorStill403(t *testing.T) {
	gin.SetMode(gin.TestMode)
	code, ran := runTableRoleWithRepoErr(t, errors.New("db connection lost"))
	assert.Equal(t, http.StatusForbidden, code)
	assert.False(t, ran)
}

func runWorkbookRoleWithRepoErr(t *testing.T, repoErr error) (int, bool) {
	t.Helper()
	repo := &mocks.RepositoryManager{}
	repo.On("GetWorkbookByID", context.Background(), "wb-1", "ws-1").Return(nil, repoErr)

	mw := NewWorkbookMember(repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", "user-1")
		c.Set("workspace_id", "ws-1")
		c.Set("membership_role", string(models.WorkspaceRoleEditor))
		c.Next()
	})
	ran := false
	r.GET("/workbooks/:workbookId", mw.RequireRole(models.WorkspaceRoleViewer), func(c *gin.Context) {
		ran = true
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/workbooks/wb-1", nil))
	return w.Code, ran
}

func TestRequireWorkbookRole_DeletedWorkbookReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	code, ran := runWorkbookRoleWithRepoErr(t, gorm.ErrRecordNotFound)
	assert.Equal(t, http.StatusNotFound, code)
	assert.False(t, ran)
}

func TestRequireWorkbookRole_RepoErrorStill403(t *testing.T) {
	gin.SetMode(gin.TestMode)
	code, ran := runWorkbookRoleWithRepoErr(t, errors.New("db connection lost"))
	assert.Equal(t, http.StatusForbidden, code)
	assert.False(t, ran)
}
