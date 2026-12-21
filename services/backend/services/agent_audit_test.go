package services

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// M5 leftover: an audit row a token request writes carries source agent and the grant id,
// whatever shape the call site gives Details.
func TestWithAgentAudit_StampsGrant(t *testing.T) {
	type custom struct {
		Table string `json:"table"`
	}
	m := map[string]interface{}{"a": 1}
	system := models.AuditSourceSystem
	for name, details := range map[string]interface{}{
		"nil": nil, "map": map[string]interface{}{"a": 1}, "map pointer": &m, "struct": custom{Table: "t"},
	} {
		entry := withAgentAudit(agentCtx(), models.AuditLog{Details: details, Source: &system})
		require.NotNil(t, entry.Source, name)
		assert.Equal(t, models.AuditSourceAgent, *entry.Source, name)
		got, ok := entry.Details.(map[string]interface{})
		require.True(t, ok, name)
		assert.Equal(t, "grant-1", got["agentGrantId"], name)
	}

	session := withAgentAudit(context.Background(), models.AuditLog{Details: map[string]interface{}{"a": 1}, Source: &system})
	assert.Equal(t, models.AuditSourceSystem, *session.Source)
	assert.NotContains(t, session.Details.(map[string]interface{}), "agentGrantId")
}

// Every audit write in the service layer goes through withAgentAudit, so a token path cannot
// write an audit row without the grant id.
func TestAuditWrites_GoThroughWithAgentAudit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	// Any call, whatever the receiver or context variable is named.
	direct := regexp.MustCompile(`\.CreateAuditLog\(`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		for i, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "CreateAuditLog(") && !strings.Contains(line, "withAgentAudit(") && direct.MatchString(line) {
				t.Errorf("%s:%d writes an audit row without withAgentAudit", f, i+1)
			}
		}
	}
}
