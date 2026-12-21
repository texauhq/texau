package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func legacyEncForTest(t *testing.T, plaintext, key string) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(key))
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	require.NoError(t, err)
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return "enc:" + base64.StdEncoding.EncodeToString(ct)
}

func TestRotateProcessorConfigHeaders_BackfillAndKeyRotation(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	legacyV0 := legacyEncForTest(t, "Bearer legacy-token", oldKey)
	oldV1, err := utils.EncryptV1WithKey("Bearer old-v1-token", oldKey)
	require.NoError(t, err)
	alreadyNew, err := utils.EncryptV1WithKey("Bearer already-new", newKey)
	require.NoError(t, err)

	raw, err := json.Marshal(map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":    "https://api.example.com",
			"method": "POST",
			"headers": map[string]interface{}{
				"X-Plain-Static":   "plain-api-key",
				"X-Plain-Template": "Bearer {{col-uuid-1}}",
				"X-Legacy-V0":      legacyV0,
				"X-Old-V1":         oldV1,
				"X-Already-New":    alreadyNew,
				"X-Empty":          "",
			},
		},
	})
	require.NoError(t, err)

	changed, updatedRaw, stats, err := RotateProcessorConfigHeaders(raw, newKey, oldKey)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 2, stats.BackfilledPlaintext)
	assert.Equal(t, 2, stats.RotatedCiphertext)
	assert.Equal(t, 1, stats.SkippedCurrent)

	var updated map[string]interface{}
	require.NoError(t, json.Unmarshal(updatedRaw, &updated))
	headers := updated["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})

	for _, keyName := range []string{"X-Plain-Static", "X-Plain-Template", "X-Legacy-V0", "X-Old-V1", "X-Already-New"} {
		val := headers[keyName].(string)
		assert.True(t, utils.IsEncryptedWithCurrentKey(val, newKey), "%s must be enc:v1:<newKeyID>:, got %q", keyName, val)
	}
	assert.Equal(t, "", headers["X-Empty"])
	assert.Equal(t, alreadyNew, headers["X-Already-New"], "current-key ciphertext must not be re-encrypted")

	ptStatic, err := utils.DecryptStrictWithKeys(headers["X-Plain-Static"].(string), newKey)
	require.NoError(t, err)
	assert.Equal(t, "plain-api-key", ptStatic)

	ptTpl, err := utils.DecryptStrictWithKeys(headers["X-Plain-Template"].(string), newKey)
	require.NoError(t, err)
	assert.Equal(t, "Bearer {{col-uuid-1}}", ptTpl)

	ptV0, err := utils.DecryptStrictWithKeys(headers["X-Legacy-V0"].(string), newKey)
	require.NoError(t, err)
	assert.Equal(t, "Bearer legacy-token", ptV0)

	ptV1, err := utils.DecryptStrictWithKeys(headers["X-Old-V1"].(string), newKey)
	require.NoError(t, err)
	assert.Equal(t, "Bearer old-v1-token", ptV1)

	// Re-running is idempotent.
	changedAgain, _, statsAgain, err := RotateProcessorConfigHeaders(updatedRaw, newKey, oldKey)
	require.NoError(t, err)
	assert.False(t, changedAgain)
	assert.Equal(t, 0, statsAgain.BackfilledPlaintext)
	assert.Equal(t, 0, statsAgain.RotatedCiphertext)
	assert.Equal(t, 5, statsAgain.SkippedCurrent)
}

func TestRotateProcessorConfigHeaders_FailsWhenPreviousKeyMissing(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	oldV1, err := utils.EncryptV1WithKey("Bearer old-v1-token", oldKey)
	require.NoError(t, err)

	raw, _ := json.Marshal(map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"headers": map[string]interface{}{"Authorization": oldV1},
		},
	})

	_, _, _, err = RotateProcessorConfigHeaders(raw, newKey)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Authorization")
}

func TestRotateOutConfigAndWebhookAuth(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	oldSecret, err := utils.EncryptV1WithKey("whsec_old_secret_1234", oldKey)
	require.NoError(t, err)

	outRaw, _ := json.Marshal(map[string]interface{}{
		"webhookId": "wh-1",
		"auth": map[string]interface{}{
			"type":   "hmac",
			"secret": oldSecret,
		},
	})
	changed, updatedOutRaw, stats, err := RotateOutConfigAuth(outRaw, newKey, oldKey)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 1, stats.RotatedCiphertext)

	var updatedOut map[string]interface{}
	require.NoError(t, json.Unmarshal(updatedOutRaw, &updatedOut))
	newOutSecret := updatedOut["auth"].(map[string]interface{})["secret"].(string)
	assert.True(t, strings.HasPrefix(newOutSecret, "enc:v1:"+utils.KeyID(newKey)+":"))
	pt, err := utils.DecryptStrictWithKeys(newOutSecret, newKey)
	require.NoError(t, err)
	assert.Equal(t, "whsec_old_secret_1234", pt)

	whChanged, whNext, whStats, err := RotateWebhookAuth(models.Base64JSONB{
		"type":   "bearer",
		"secret": "plaintext-webhook-secret-123",
	}, newKey, oldKey)
	require.NoError(t, err)
	assert.True(t, whChanged)
	assert.Equal(t, 1, whStats.BackfilledPlaintext)
	ptWh, err := utils.DecryptStrictWithKeys(whNext["secret"].(string), newKey)
	require.NoError(t, err)
	assert.Equal(t, "plaintext-webhook-secret-123", ptWh)
}

func TestRotateProcessorConfigHeaders_PreservesLarge64BitIntegers(t *testing.T) {
	const key = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	raw := []byte(`{"large_id":9007199254740993,"http_endpoint":{"headers":{"Authorization":"Bearer plain"}}}`)
	changed, updatedRaw, stats, err := RotateProcessorConfigHeaders(raw, key)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, 1, stats.BackfilledPlaintext)
	assert.Contains(t, string(updatedRaw), "9007199254740993", "64-bit integer >2^53 must not be rounded")
}

type fakeRotateCol struct {
	id              string
	processorConfig []byte
	outConfig       []byte
}

type fakeRotateWebhook struct {
	id   string
	auth []byte
}

type recordedRotateQuery struct {
	query string
	inTx  bool
	args  []driver.Value
}

type fakeRotateDBState struct {
	mu              sync.Mutex
	columns         map[string]fakeRotateCol
	webhooks        map[string]fakeRotateWebhook
	queries         []recordedRotateQuery
	updates         []recordedRotateQuery
	txStarts        int
	txCommits       int
	onBatchSelected func(table string)
}

func (s *fakeRotateDBState) openGormDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&fakeRotateConnector{state: s})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	return db
}

type fakeRotateConnector struct{ state *fakeRotateDBState }

func (c *fakeRotateConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeRotateConn{state: c.state}, nil
}
func (c *fakeRotateConnector) Driver() driver.Driver { return &fakeRotateDriver{state: c.state} }

type fakeRotateDriver struct{ state *fakeRotateDBState }

func (d *fakeRotateDriver) Open(string) (driver.Conn, error) {
	return &fakeRotateConn{state: d.state}, nil
}

type fakeRotateConn struct {
	state *fakeRotateDBState
	inTx  bool
}

func (c *fakeRotateConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *fakeRotateConn) Close() error                        { return nil }
func (c *fakeRotateConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *fakeRotateConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.state.mu.Lock()
	c.state.txStarts++
	c.state.mu.Unlock()
	c.inTx = true
	return &fakeRotateTx{conn: c}, nil
}

func (c *fakeRotateConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.updates = append(c.state.updates, recordedRotateQuery{query: query, inTx: c.inTx, args: vals})
	return driver.RowsAffected(1), nil
}

func (c *fakeRotateConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}

	c.state.mu.Lock()
	c.state.queries = append(c.state.queries, recordedRotateQuery{query: query, inTx: c.inTx, args: vals})
	isForUpdate := strings.Contains(strings.ToUpper(query), "FOR UPDATE")

	switch {
	case strings.Contains(query, `"TableColumn"`):
		if isForUpdate {
			id := ""
			if len(vals) > 0 {
				id, _ = vals[0].(string)
			}
			var data [][]driver.Value
			if col, ok := c.state.columns[id]; ok {
				data = append(data, []driver.Value{col.id, col.processorConfig, col.outConfig})
			}
			c.state.mu.Unlock()
			return &fakeRotateRows{cols: []string{"id", "processorConfig", "outConfig"}, data: data}, nil
		}
		lastID := ""
		if strings.Contains(query, "id >") && len(vals) > 0 {
			lastID, _ = vals[0].(string)
		}
		ids := make([]string, 0, len(c.state.columns))
		for id := range c.state.columns {
			if lastID == "" || id > lastID {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		var data [][]driver.Value
		for _, id := range ids {
			col := c.state.columns[id]
			if len(col.processorConfig) > 0 || len(col.outConfig) > 0 {
				data = append(data, []driver.Value{col.id, col.processorConfig, col.outConfig})
			}
		}
		cb := c.state.onBatchSelected
		c.state.mu.Unlock()
		if cb != nil {
			cb("TableColumn")
		}
		return &fakeRotateRows{cols: []string{"id", "processorConfig", "outConfig"}, data: data}, nil

	case strings.Contains(query, `"WebhookConfig"`):
		if isForUpdate {
			id := ""
			if len(vals) > 0 {
				id, _ = vals[0].(string)
			}
			var data [][]driver.Value
			if wh, ok := c.state.webhooks[id]; ok {
				data = append(data, []driver.Value{wh.id, wh.auth})
			}
			c.state.mu.Unlock()
			return &fakeRotateRows{cols: []string{"id", "auth"}, data: data}, nil
		}
		lastID := ""
		if strings.Contains(query, "id >") && len(vals) > 0 {
			lastID, _ = vals[0].(string)
		}
		ids := make([]string, 0, len(c.state.webhooks))
		for id := range c.state.webhooks {
			if lastID == "" || id > lastID {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		var data [][]driver.Value
		for _, id := range ids {
			wh := c.state.webhooks[id]
			if len(wh.auth) > 0 {
				data = append(data, []driver.Value{wh.id, wh.auth})
			}
		}
		cb := c.state.onBatchSelected
		c.state.mu.Unlock()
		if cb != nil {
			cb("WebhookConfig")
		}
		return &fakeRotateRows{cols: []string{"id", "auth"}, data: data}, nil

	default:
		c.state.mu.Unlock()
		return &fakeRotateRows{}, nil
	}
}

type fakeRotateTx struct{ conn *fakeRotateConn }

func (t *fakeRotateTx) Commit() error {
	t.conn.state.mu.Lock()
	t.conn.state.txCommits++
	t.conn.state.mu.Unlock()
	t.conn.inTx = false
	return nil
}
func (t *fakeRotateTx) Rollback() error {
	t.conn.inTx = false
	return nil
}

type fakeRotateRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fakeRotateRows) Columns() []string { return r.cols }
func (r *fakeRotateRows) Close() error      { return nil }
func (r *fakeRotateRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func TestRunKeyRotation_ReSelectsRowsForUpdateAndPreservesConcurrentEdits(t *testing.T) {
	const currKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	alreadyCurr, err := utils.EncryptV1WithKey("Bearer rotation-fixture", currKey)
	require.NoError(t, err)

	col1Initial, err := json.Marshal(map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":     "https://old.example.com",
			"headers": map[string]interface{}{"Authorization": "Bearer old-plain"},
		},
	})
	require.NoError(t, err)

	col2Initial, err := json.Marshal(map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":     "https://old-col2.example.com",
			"headers": map[string]interface{}{"Authorization": "Bearer plain-col2"},
		},
	})
	require.NoError(t, err)

	wh1Initial, err := json.Marshal(map[string]interface{}{"type": "hmac", "secret": "wh-old-plain"})
	require.NoError(t, err)
	wh2Initial, err := json.Marshal(map[string]interface{}{"type": "hmac", "secret": "wh2-old-plain"})
	require.NoError(t, err)
	wh3Initial, err := json.Marshal(map[string]interface{}{"type": "hmac", "secret": "wh3-deleted"})
	require.NoError(t, err)

	state := &fakeRotateDBState{
		columns: map[string]fakeRotateCol{
			"col-1": {id: "col-1", processorConfig: col1Initial},
			"col-2": {id: "col-2", processorConfig: col2Initial},
		},
		webhooks: map[string]fakeRotateWebhook{
			"wh-1": {id: "wh-1", auth: wh1Initial},
			"wh-2": {id: "wh-2", auth: wh2Initial},
			"wh-3": {id: "wh-3", auth: wh3Initial},
		},
	}

	colHookFired := false
	whHookFired := false
	state.onBatchSelected = func(table string) {
		state.mu.Lock()
		defer state.mu.Unlock()
		if table == "TableColumn" && !colHookFired {
			colHookFired = true
			// Concurrent user edit 1: changed URL and added an already-encrypted header alongside an unencrypted one.
			col1Updated, _ := json.Marshal(map[string]interface{}{
				"http_endpoint": map[string]interface{}{
					"url": "https://concurrent-user-edit.example.com",
					"headers": map[string]interface{}{
						"Authorization": "Bearer user-updated-plain",
						"X-Extra":       alreadyCurr,
					},
				},
			})
			state.columns["col-1"] = fakeRotateCol{id: "col-1", processorConfig: col1Updated}

			// Concurrent user edit 2: updated URL and already encrypted Authorization under current key.
			col2Updated, _ := json.Marshal(map[string]interface{}{
				"http_endpoint": map[string]interface{}{
					"url":     "https://user-encrypted-col2.example.com",
					"headers": map[string]interface{}{"Authorization": alreadyCurr},
				},
			})
			state.columns["col-2"] = fakeRotateCol{id: "col-2", processorConfig: col2Updated}
		}
		if table == "WebhookConfig" && !whHookFired {
			whHookFired = true
			// Concurrent user edit 1: changed webhook auth type and secret (still plaintext).
			wh1Updated, _ := json.Marshal(map[string]interface{}{"type": "bearer", "secret": "wh-user-updated-plain"})
			state.webhooks["wh-1"] = fakeRotateWebhook{id: "wh-1", auth: wh1Updated}
			// Concurrent user edit 2: already encrypted secret + added header.
			wh2Updated, _ := json.Marshal(map[string]interface{}{"type": "hmac", "secret": alreadyCurr, "header": "X-Sig"})
			state.webhooks["wh-2"] = fakeRotateWebhook{id: "wh-2", auth: wh2Updated}
			// Concurrent delete of wh-3.
			delete(state.webhooks, "wh-3")
		}
	}

	db := state.openGormDB(t)
	summary, err := RunKeyRotation(context.Background(), db, RotateOptions{
		CurrentKey: currKey,
		BatchSize:  500,
	})
	require.NoError(t, err)

	// Only col-1 and wh-1 actually needed updates after re-selecting FOR UPDATE.
	assert.Equal(t, 2, summary.ColumnsScanned)
	assert.Equal(t, 1, summary.ColumnsUpdated)
	assert.Equal(t, 3, summary.WebhooksScanned)
	assert.Equal(t, 1, summary.WebhooksUpdated)

	// Verify FOR UPDATE SELECTs ran inside transactions for both tables.
	colForUpdateInTx := 0
	whForUpdateInTx := 0
	for _, q := range state.queries {
		if strings.Contains(strings.ToUpper(q.query), "FOR UPDATE") && q.inTx {
			if strings.Contains(q.query, `"TableColumn"`) {
				colForUpdateInTx++
			}
			if strings.Contains(q.query, `"WebhookConfig"`) {
				whForUpdateInTx++
			}
		}
	}
	assert.GreaterOrEqual(t, colForUpdateInTx, 2, "each candidate TableColumn row must be re-selected FOR UPDATE inside tx")
	assert.GreaterOrEqual(t, whForUpdateInTx, 3, "each candidate WebhookConfig row must be re-selected FOR UPDATE inside tx")

	// Verify only 2 UPDATEs executed (col-1 and wh-1) and concurrent edits were preserved.
	require.Len(t, state.updates, 2, "must not overwrite col-2, wh-2, or deleted wh-3")

	colUpdate := state.updates[0]
	assert.Contains(t, colUpdate.query, `"TableColumn"`)
	assert.True(t, colUpdate.inTx)
	assert.Equal(t, "col-1", colUpdate.args[len(colUpdate.args)-1])
	var col1Written map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(colUpdate.args[0].(string)), &col1Written))
	ep := col1Written["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "https://concurrent-user-edit.example.com", ep["url"], "concurrent URL edit must be preserved")
	hdrs := ep["headers"].(map[string]interface{})
	assert.Equal(t, alreadyCurr, hdrs["X-Extra"], "concurrent encrypted header must be preserved")
	ptAuth, decErr := utils.DecryptStrictWithKeys(hdrs["Authorization"].(string), currKey)
	require.NoError(t, decErr)
	assert.Equal(t, "Bearer user-updated-plain", ptAuth, "concurrent plaintext header update must be encrypted, not overwritten by stale value")

	whUpdate := state.updates[1]
	assert.Contains(t, whUpdate.query, `"WebhookConfig"`)
	assert.True(t, whUpdate.inTx)
	assert.Equal(t, "wh-1", whUpdate.args[len(whUpdate.args)-1])
	var wh1Written map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(whUpdate.args[0].(string)), &wh1Written))
	assert.Equal(t, "bearer", wh1Written["type"], "concurrent auth type edit must be preserved")
	ptWh, decErr := utils.DecryptStrictWithKeys(wh1Written["secret"].(string), currKey)
	require.NoError(t, decErr)
	assert.Equal(t, "wh-user-updated-plain", ptWh)
}
