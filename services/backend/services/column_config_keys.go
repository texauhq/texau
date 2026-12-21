package services

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// columnConfigRef names one client-supplied column config of a write request.
type columnConfigRef struct {
	field  string // processorConfig, derivedConfig, datasourceConfig, outConfig
	cfg    *map[string]interface{}
	stored interface{} // the column's stored config of the same name on update; nil on create
}

func columnConfigRefs(processor, derived, datasource, out *map[string]interface{}) []columnConfigRef {
	return []columnConfigRef{
		{field: "processorConfig", cfg: processor},
		{field: "derivedConfig", cfg: derived},
		{field: "datasourceConfig", cfg: datasource},
		{field: "outConfig", cfg: out},
	}
}

// canonicalizeColumnConfigWrite prepares the configs of a column create or update before any
// other step reads them:
//   - every config is put in canonical key spelling (pkg/columncfg); two keys that set one
//     field are rejected;
//   - run_settings is accepted only in the config the workflow service reads for the column
//     type, so the backend and the engine cannot read different run settings;
//   - a config-level account_id must be a connection of the workspace, and a config-level
//     action_id is accepted only when the column has an actionId of its own (the engine runs
//     the config one only when the column has none, without the checks keyed on actionId).
//
// columnType is the column's type; actionID is the column's effective actionId after the
// write (empty when it has none). On update, an account_id, action_id or misplaced
// run_settings equal to the one already stored in the same config is not re-checked: edit
// forms send the stored config back.
func (s *service) canonicalizeColumnConfigWrite(ctx context.Context, workspaceID, columnType, actionID string, refs []columnConfigRef) error {
	typeField := columncfg.ConfigFieldForColumnType(columnType)
	for _, ref := range refs {
		if ref.cfg == nil || *ref.cfg == nil {
			continue
		}
		canon, err := columncfg.Canonicalize(*ref.cfg)
		if err != nil {
			var ke *columncfg.KeyError
			if errors.As(err, &ke) {
				return backenderr.NewValidationError(fmt.Sprintf("%s: %v", ref.field, err), nil)
			}
			return err
		}
		*ref.cfg = canon

		var stored map[string]interface{}
		if ref.stored != nil && !columncfg.IsJSONString(ref.stored) {
			stored, _ = columncfg.CanonicalizeStored(normalizeConfigMap(ref.stored))
		}
		unchanged := func(key string) bool {
			return stored != nil && reflect.DeepEqual(stored[key], canon[key])
		}
		if _, has := canon["run_settings"]; has && typeField != "" && ref.field != typeField && !unchanged("run_settings") {
			return backenderr.NewValidationError(fmt.Sprintf(
				"%s.run_settings is not used for a %s column; send run_settings in %s", ref.field, columnType, typeField), nil)
		}
		if acct, _ := canon["account_id"].(string); acct != "" && !unchanged("account_id") {
			if err := s.requireAccountInWorkspace(ctx, workspaceID, &acct); err != nil {
				return err
			}
		}
		if act, _ := canon["action_id"].(string); act != "" && actionID == "" && !unchanged("action_id") {
			return backenderr.NewValidationError(fmt.Sprintf(
				"%s.action_id needs the column's actionId; set actionId instead", ref.field), nil)
		}
	}
	return nil
}

// requireFullConfigForStoredConflicts refuses an update of a column whose stored config has
// two keys for one field, unless the request sends that config (which then replaces it whole,
// see mergeConfig). The backend does not pick one of the two keys: the workflow used both.
func requireFullConfigForStoredConflicts(refs []columnConfigRef) error {
	for _, ref := range refs {
		ke := columncfg.StoredConflict(ref.stored)
		if ke == nil || (ref.cfg != nil && *ref.cfg != nil) {
			continue
		}
		return backenderr.NewValidationError(fmt.Sprintf(
			"%s as stored has two keys for one field (%q and %q); this column cannot be saved until %s is sent again in full, with each key once",
			ref.field, ke.First, ke.Second, ref.field), nil)
	}
	return nil
}

// columnTypeConfig returns the config the workflow service reads for the column's type,
// canonicalized, or nil.
func columnTypeConfig(col *models.TableColumn) map[string]interface{} {
	if readings := columnTypeConfigReadings(col); len(readings) > 0 {
		return readings[0]
	}
	return nil
}

// columnTypeConfigReadings returns columncfg.StoredReadings of the column's type config: one
// reading, or three when the stored config has two keys for one field. A config stored as a
// JSON string has none (the workflow ignores it).
func columnTypeConfigReadings(col *models.TableColumn) []map[string]interface{} {
	var raw interface{}
	switch columncfg.ConfigFieldForColumnType(col.ColumnType) {
	case "processorConfig":
		raw = col.ProcessorConfig
	case "derivedConfig":
		raw = col.DerivedConfig
	case "datasourceConfig":
		raw = col.DatasourceConfig
	case "outConfig":
		raw = col.OutConfig
	}
	return columncfg.StoredReadings(normalizeConfigMap(raw))
}

// columnRunSettings returns a column's run_settings as the workflow service reads them: from
// the config of the column's type only (extractColumnConfigAndRunSettings there), in
// canonical key spelling. Run planning, dependency checks and auto-trigger use it.
func columnRunSettings(col *models.TableColumn) map[string]interface{} {
	cfg := columnTypeConfig(col)
	if cfg == nil {
		return nil
	}
	return normalizeConfigMap(cfg["run_settings"])
}

// columnRunSettingsReadings is columnRunSettings for every reading of the type config.
func columnRunSettingsReadings(col *models.TableColumn) []map[string]interface{} {
	var out []map[string]interface{}
	for _, cfg := range columnTypeConfigReadings(col) {
		if rs := normalizeConfigMap(cfg["run_settings"]); rs != nil {
			out = append(out, rs)
		}
	}
	return out
}
