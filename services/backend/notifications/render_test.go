package notifications

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestDescriptorRenderSupportsLowerCamelAndExportedKeys(t *testing.T) {
	desc := Descriptor{
		TitleTpl: `Table '{{if .TableName}}{{.TableName}}{{else}}Unnamed{{end}}' finished running`,
		BodyTpl:  `Your table {{if .TableName}}'{{.TableName}}'{{else}}run{{end}} has completed.`,
	}

	reg := NewRegistry()
	if err := reg.Register(desc); err != nil {
		t.Fatalf("register descriptor: %v", err)
	}

	registered, ok := reg.Get("")
	if !ok {
		t.Fatal("expected descriptor to be registered")
	}

	tests := []struct {
		name    string
		details interface{}
	}{
		{
			name:    "exported key",
			details: map[string]interface{}{"TableName": "noti tesst"},
		},
		{
			name:    "lower camel key",
			details: map[string]interface{}{"tableName": "noti tesst"},
		},
		{
			name:    "json string payload",
			details: `{"tableName":"noti tesst"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rendered := registered.Render(&models.AuditLog{Details: tt.details})
			if rendered.Title != "Table 'noti tesst' finished running" {
				t.Fatalf("unexpected title: %q", rendered.Title)
			}
			if rendered.Body != "Your table 'noti tesst' has completed." {
				t.Fatalf("unexpected body: %q", rendered.Body)
			}
		})
	}
}
