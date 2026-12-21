package clients

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/fieldenc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type fakeBackfillCol struct {
	id              string
	processorConfig []byte
	outConfig       []byte
}

type fakeBackfillWebhook struct {
	id   string
	auth []byte
}

type recordedBackfillExec struct {
	query string
	args  []driver.Value
}

type fakeBackfillState struct {
	mu       sync.Mutex
	columns  map[string]fakeBackfillCol
	webhooks map[string]fakeBackfillWebhook
	queries  []string
	updates  []recordedBackfillExec
	queryErr error
}

func (s *fakeBackfillState) openGormDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&fakeBackfillConnector{state: s})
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

type fakeBackfillConnector struct{ state *fakeBackfillState }

func (c *fakeBackfillConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeBackfillConn{state: c.state}, nil
}
func (c *fakeBackfillConnector) Driver() driver.Driver { return &fakeBackfillDriver{state: c.state} }

type fakeBackfillDriver struct{ state *fakeBackfillState }

func (d *fakeBackfillDriver) Open(string) (driver.Conn, error) {
	return &fakeBackfillConn{state: d.state}, nil
}

type fakeBackfillConn struct{ state *fakeBackfillState }

func (c *fakeBackfillConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *fakeBackfillConn) Close() error                        { return nil }
func (c *fakeBackfillConn) Begin() (driver.Tx, error)           { return &fakeBackfillTx{}, nil }
func (c *fakeBackfillConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &fakeBackfillTx{}, nil
}

func (c *fakeBackfillConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.updates = append(c.state.updates, recordedBackfillExec{query: query, args: vals})
	if strings.Contains(query, `"TableColumn"`) && len(vals) >= 2 {
		id, _ := vals[len(vals)-1].(string)
		if col, ok := c.state.columns[id]; ok {
			if strings.Contains(query, `"processorConfig"`) && strings.Contains(query, `"outConfig"`) && len(vals) >= 3 {
				col.outConfig = []byte(vals[0].(string))
				col.processorConfig = []byte(vals[1].(string))
			} else if strings.Contains(query, `"processorConfig"`) {
				col.processorConfig = []byte(vals[0].(string))
			} else if strings.Contains(query, `"outConfig"`) {
				col.outConfig = []byte(vals[0].(string))
			}
			c.state.columns[id] = col
		}
	} else if strings.Contains(query, `"WebhookConfig"`) && len(vals) >= 2 {
		id, _ := vals[len(vals)-1].(string)
		if wh, ok := c.state.webhooks[id]; ok {
			wh.auth = []byte(vals[0].(string))
			c.state.webhooks[id] = wh
		}
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeBackfillConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.queries = append(c.state.queries, query)
	if c.state.queryErr != nil {
		return nil, c.state.queryErr
	}
	isForUpdate := strings.Contains(strings.ToUpper(query), "FOR UPDATE")

	switch {
	case strings.Contains(query, `"TableColumn"`):
		if isForUpdate && len(vals) > 0 {
			id, _ := vals[0].(string)
			var data [][]driver.Value
			if col, ok := c.state.columns[id]; ok {
				data = append(data, []driver.Value{col.id, col.processorConfig, col.outConfig})
			}
			return &fakeBackfillRows{cols: []string{"id", "processorConfig", "outConfig"}, data: data}, nil
		}
		ids := make([]string, 0, len(c.state.columns))
		for id := range c.state.columns {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var data [][]driver.Value
		for _, id := range ids {
			col := c.state.columns[id]
			data = append(data, []driver.Value{col.id, col.processorConfig, col.outConfig})
		}
		return &fakeBackfillRows{cols: []string{"id", "processorConfig", "outConfig"}, data: data}, nil

	case strings.Contains(query, `"WebhookConfig"`):
		if isForUpdate && len(vals) > 0 {
			id, _ := vals[0].(string)
			var data [][]driver.Value
			if wh, ok := c.state.webhooks[id]; ok {
				data = append(data, []driver.Value{wh.id, wh.auth})
			}
			return &fakeBackfillRows{cols: []string{"id", "auth"}, data: data}, nil
		}
		ids := make([]string, 0, len(c.state.webhooks))
		for id := range c.state.webhooks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var data [][]driver.Value
		for _, id := range ids {
			wh := c.state.webhooks[id]
			data = append(data, []driver.Value{wh.id, wh.auth})
		}
		return &fakeBackfillRows{cols: []string{"id", "auth"}, data: data}, nil

	default:
		return &fakeBackfillRows{}, nil
	}
}

type fakeBackfillTx struct{}

func (t *fakeBackfillTx) Commit() error   { return nil }
func (t *fakeBackfillTx) Rollback() error { return nil }

type fakeBackfillRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fakeBackfillRows) Columns() []string { return r.cols }
func (r *fakeBackfillRows) Close() error      { return nil }
func (r *fakeBackfillRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func testLoggerWithHook() (*Logger, *logtest.Hook) {
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	return &Logger{Logger: base}, hook
}

func TestBackfillPlaintextSecretsOnStartup_IdempotentAndNonFatal(t *testing.T) {
	const currKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const otherKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	otherEncrypted, err := fieldenc.EncryptV1WithKey("Bearer other-key-secret", otherKey)
	require.NoError(t, err)

	procPlain, err := json.Marshal(map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url": "https://api.example.com",
			"headers": map[string]interface{}{
				"Authorization": "Bearer legacy-plain-secret",
				"X-Already-Enc": otherEncrypted,
			},
		},
	})
	require.NoError(t, err)

	outPlain, err := json.Marshal(map[string]interface{}{
		"webhookId": "wh-1",
		"auth": map[string]interface{}{
			"type":   "hmac",
			"secret": "out-legacy-plain-secret",
		},
	})
	require.NoError(t, err)

	whPlain, err := json.Marshal(map[string]interface{}{
		"type":   "hmac",
		"secret": "whsec_legacy_plain",
	})
	require.NoError(t, err)

	t.Run("skips cleanly when ENCRYPTION_KEY is unconfigured", func(t *testing.T) {
		state := &fakeBackfillState{}
		db := state.openGormDB(t)
		logger, _ := testLoggerWithHook()
		BackfillPlaintextSecretsOnStartup(context.Background(), db, &entities.Config{EncryptionKey: ""}, logger)
		assert.Empty(t, state.queries)
	})

	t.Run("non-fatal when DB has 0 rows", func(t *testing.T) {
		state := &fakeBackfillState{}
		db := state.openGormDB(t)
		logger, hook := testLoggerWithHook()
		BackfillPlaintextSecretsOnStartup(context.Background(), db, &entities.Config{EncryptionKey: currKey}, logger)
		assert.Empty(t, state.updates)
		assert.NotEmpty(t, hook.AllEntries())
	})

	t.Run("backfills plaintext rows idempotently without touching existing ciphertexts", func(t *testing.T) {
		state := &fakeBackfillState{
			columns: map[string]fakeBackfillCol{
				"col-1": {id: "col-1", processorConfig: procPlain, outConfig: outPlain},
			},
			webhooks: map[string]fakeBackfillWebhook{
				"wh-1": {id: "wh-1", auth: whPlain},
			},
		}
		db := state.openGormDB(t)
		logger, _ := testLoggerWithHook()

		// First boot: encrypts plaintext Authorization, outConfig.auth.secret, and WebhookConfig.Auth secret, skips otherEncrypted.
		BackfillPlaintextSecretsOnStartup(context.Background(), db, &entities.Config{EncryptionKey: currKey}, logger)
		require.Len(t, state.updates, 2)

		var updatedCol map[string]interface{}
		require.NoError(t, json.Unmarshal(state.columns["col-1"].processorConfig, &updatedCol))
		hdrs := updatedCol["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, otherEncrypted, hdrs["X-Already-Enc"], "already-encrypted value from another key must not be touched during startup backfill")
		ptAuth, decErr := fieldenc.DecryptStrictWithKeys(hdrs["Authorization"].(string), currKey)
		require.NoError(t, decErr)
		assert.Equal(t, "Bearer legacy-plain-secret", ptAuth)

		var updatedOut map[string]interface{}
		require.NoError(t, json.Unmarshal(state.columns["col-1"].outConfig, &updatedOut))
		ptOut, decErr := fieldenc.DecryptStrictWithKeys(updatedOut["auth"].(map[string]interface{})["secret"].(string), currKey)
		require.NoError(t, decErr)
		assert.Equal(t, "out-legacy-plain-secret", ptOut)

		var updatedWh map[string]interface{}
		require.NoError(t, json.Unmarshal(state.webhooks["wh-1"].auth, &updatedWh))
		ptWh, decErr := fieldenc.DecryptStrictWithKeys(updatedWh["secret"].(string), currKey)
		require.NoError(t, decErr)
		assert.Equal(t, "whsec_legacy_plain", ptWh)

		// Second boot: idempotent (0 updates).
		state.updates = nil
		BackfillPlaintextSecretsOnStartup(context.Background(), db, &entities.Config{EncryptionKey: currKey}, logger)
		assert.Empty(t, state.updates, "second startup must be a no-op")
	})

	t.Run("logs error and stays non-fatal on DB failure", func(t *testing.T) {
		state := &fakeBackfillState{queryErr: errors.New("connection lost")}
		db := state.openGormDB(t)
		logger, hook := testLoggerWithHook()
		BackfillPlaintextSecretsOnStartup(context.Background(), db, &entities.Config{EncryptionKey: currKey}, logger)
		foundErr := false
		for _, entry := range hook.AllEntries() {
			if entry.Level == logrus.ErrorLevel {
				foundErr = true
				break
			}
		}
		assert.True(t, foundErr)
	})
}
