package handlers

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingReader counts how many bytes the handler pulled from the request body.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func multipartCSV(t *testing.T, size int) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "upload.csv")
	require.NoError(t, err)
	_, err = part.Write([]byte(strings.Repeat("a", size)))
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	return &body, mw.FormDataContentType()
}

// A file at exactly the 10 MB limit must still fit under the body cap.
func TestUploadBodyCapLeavesRoomForMaxFile(t *testing.T) {
	body, contentType := multipartCSV(t, maxUploadFileSize)
	req := httptest.NewRequest(http.MethodPost, "/", body)
	req.Header.Set("Content-Type", contentType)
	req.Body = http.MaxBytesReader(httptest.NewRecorder(), req.Body, maxUploadBodyBytes)

	_, header, err := req.FormFile("file")
	require.NoError(t, err)
	assert.Equal(t, int64(maxUploadFileSize), header.Size)
}

func TestUploadCSVRejectsOversizedBodyBeforeParsing(t *testing.T) {
	gin.SetMode(gin.TestMode)

	body, contentType := multipartCSV(t, 20*1024*1024)
	src := &countingReader{r: body}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws/imports/upload", src)
	req.Header.Set("Content-Type", contentType)

	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = req
	ctx.Set("workspace_id", "ws")
	ctx.Set("max_rows_per_table", 1000)

	(&handler{}).UploadCSV(ctx)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.Contains(t, w.Body.String(), "10MB")
	assert.LessOrEqual(t, src.n, int64(maxUploadBodyBytes+64*1024), "handler read past the body cap")
}
