package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// columnConfigMaxBodyBytes caps the body of the column and waterfall group create/update
// routes, which carry column configs (prompts, JSON schemas, HTTP bodies) and no cell data.
const columnConfigMaxBodyBytes int64 = 4 << 20

// bindJSONRejectingDuplicateKeys binds a request body that carries column configs. A body
// in which one object has the same key twice is rejected with 400: encoding/json keeps the
// last value silently, and the workflow service decodes stored configs the same way. The body
// is read once (capped at columnConfigMaxBodyBytes), checked, then decoded from the same bytes
// and validated as ShouldBindJSON would.
func bindJSONRejectingDuplicateKeys(ctx *gin.Context, obj interface{}) error {
	tooLargeErr := backenderr.NewValidationError(fmt.Sprintf("request body is larger than %d MiB", columnConfigMaxBodyBytes>>20), nil)
	// A token request's body was read and checked by the auth middleware with the same check
	// (middleware.CtxCheckedJSONBody): bind those bytes rather than read and scan them again.
	if checked, ok := ctx.Get(middleware.CtxCheckedJSONBody); ok {
		body, _ := checked.([]byte)
		if int64(len(body)) > columnConfigMaxBodyBytes {
			return tooLargeErr
		}
		return bindCheckedJSON(body, obj)
	}
	if ctx.Request == nil || ctx.Request.Body == nil {
		return errors.New("invalid request")
	}
	body, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, columnConfigMaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return tooLargeErr
		}
		return err
	}
	if err := columncfg.CheckDuplicateKeys(body); err != nil {
		return backenderr.NewValidationError(err.Error(), nil)
	}
	return bindCheckedJSON(body, obj)
}

// bindCheckedJSON decodes a body already checked for repeated keys and validates it as
// ShouldBindJSON would.
func bindCheckedJSON(body []byte, obj interface{}) error {
	if err := json.Unmarshal(body, obj); err != nil {
		return err
	}
	return binding.Validator.ValidateStruct(obj)
}
