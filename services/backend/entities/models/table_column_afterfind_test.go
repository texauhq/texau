package models

import (
	"database/sql/driver"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/internal/testutil/fakepg"
)

const legacyVariantConfig = `{"Http_Endpoint":{"URL":"https://a.example","headers":{"Authorization":"secret"}},"Prompt_Config":{"Model_ID":"m-1"}}`

// columnRows answers every query on "TableColumn" with two columns holding cfg, and any
// other query (the table) with one row.
func columnRows(cfg driver.Value) fakepg.Responder {
	return func(q string) fakepg.Rows {
		if strings.Contains(q, `"TableColumn"`) {
			return fakepg.Rows{
				Columns: []string{"id", "tableInstanceId", "columnType", "processorConfig", "outConfig"},
				Data: [][]driver.Value{
					{"c1", "t1", "processor", cfg, nil},
					{"c2", "t1", "processor", cfg, []byte(`{"Type":"OUTGOING"}`)},
				},
			}
		}
		return fakepg.Rows{Columns: []string{"id"}, Data: [][]driver.Value{{"t1"}}}
	}
}

// loadedConfig decodes a config field as loaded, whatever its Go shape.
func loadedConfig(t *testing.T, v interface{}) map[string]interface{} {
	t.Helper()
	for {
		p, ok := v.(*interface{})
		if !ok || p == nil {
			break
		}
		v = *p
	}
	var raw []byte
	switch x := v.(type) {
	case []byte:
		raw = x
	case string:
		raw = []byte(x)
	case map[string]interface{}:
		return x
	default:
		t.Fatalf("unexpected config shape %T", v)
	}
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &m))
	return m
}

func assertCanonicalLoad(t *testing.T, c TableColumn) {
	t.Helper()
	cfg := loadedConfig(t, c.ProcessorConfig)
	ep, ok := cfg["http_endpoint"].(map[string]interface{})
	require.True(t, ok, "http_endpoint canonical after load, got %v", cfg)
	assert.Equal(t, "https://a.example", ep["url"])
	pc, ok := cfg["prompt_config"].(map[string]interface{})
	require.True(t, ok, "prompt_config canonical after load")
	assert.Equal(t, "m-1", pc["model_id"])
	assert.NotContains(t, cfg, "Http_Endpoint")
}

// AfterFind must canonicalize configs on real GORM loads, where a jsonb column scanned into
// an interface{} field arrives as a *interface{}.
func TestTableColumnAfterFind_RealGORMLoads(t *testing.T) {
	for name, cfg := range map[string]driver.Value{
		"bytes":  []byte(legacyVariantConfig),
		"string": legacyVariantConfig,
	} {
		t.Run(name, func(t *testing.T) {
			db := fakepg.Open(t, columnRows(cfg))

			var one TableColumn
			require.NoError(t, db.First(&one).Error)
			assertCanonicalLoad(t, one)

			var many []TableColumn
			require.NoError(t, db.Find(&many).Error)
			require.Len(t, many, 2)
			for _, c := range many {
				assertCanonicalLoad(t, c)
			}
			assert.Equal(t, "OUTGOING", loadedConfig(t, many[1].OutConfig)["type"])

			var tbl TableInstance
			require.NoError(t, db.Preload("Columns").First(&tbl).Error)
			require.Len(t, tbl.Columns, 2)
			for _, c := range tbl.Columns {
				assertCanonicalLoad(t, c)
			}
		})
	}
}

// A canonical config is left exactly as loaded.
func TestTableColumnAfterFind_CanonicalUntouched(t *testing.T) {
	inner := interface{}([]byte(`{"http_endpoint":{"url":"https://a.example"}}`))
	c := TableColumn{ProcessorConfig: &inner}
	require.NoError(t, c.AfterFind(nil))
	assert.Same(t, &inner, c.ProcessorConfig.(*interface{}))

	var nilPtr *interface{}
	c = TableColumn{ProcessorConfig: nilPtr}
	require.NoError(t, c.AfterFind(nil))
	assert.Equal(t, nilPtr, c.ProcessorConfig)
}

// A stored config with two keys for one field is left as stored and the column is marked.
func TestTableColumnAfterFind_TwinsLeftAndMarked(t *testing.T) {
	twins := []byte(`{"Http_Endpoint":{"url":"a","headers":{"A":"x"}},"http_endpoint":{"url":"b"}}`)
	db := fakepg.Open(t, columnRows(twins))
	var c TableColumn
	require.NoError(t, db.First(&c).Error)
	assert.Equal(t, string(twins), string(unwrapBytes(t, c.ProcessorConfig)))
	assert.Equal(t, []string{"processorConfig"}, c.ConfigKeyConflicts)

	db = fakepg.Open(t, columnRows([]byte(legacyVariantConfig)))
	require.NoError(t, db.First(&c).Error)
	assert.Empty(t, c.ConfigKeyConflicts)
}

func unwrapBytes(t *testing.T, v interface{}) []byte {
	t.Helper()
	for {
		p, ok := v.(*interface{})
		if !ok {
			break
		}
		v = *p
	}
	b, ok := v.([]byte)
	require.True(t, ok, "%T", v)
	return b
}
