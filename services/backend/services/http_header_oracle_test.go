package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

func headerCfg(v string) map[string]interface{} {
	return map[string]interface{}{"http_endpoint": map[string]interface{}{"headers": map[string]interface{}{"Authorization": v}}}
}

func headerOf(cfg map[string]interface{}) string {
	return cfg["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})["Authorization"].(string)
}

// A client must not store another column's ciphertext: the run would decrypt it into the
// client's own outbound request.
func TestHTTPHeaderClientCiphertextIsNotTrusted(t *testing.T) {
	s := &service{config: &entities.Config{EncryptionKey: cfgKeysEncKey}}
	stolen, err := utils.Encrypt("Bearer victim-secret", cfgKeysEncKey)
	if err != nil {
		t.Fatal(err)
	}

	created := headerCfg(stolen)
	if err := s.encryptHTTPEndpointHeaders(created, false); err != nil {
		t.Fatal(err)
	}
	if plain, _ := utils.Decrypt(headerOf(created), cfgKeysEncKey); plain != stolen {
		t.Fatalf("create: client ciphertext must be stored as literal text, got %q", plain)
	}

	own, _ := utils.Encrypt("Bearer mine", cfgKeysEncKey)
	updated := headerCfg(stolen)
	if err := s.handleHTTPEndpointHeadersOnUpdate(context.Background(), headerCfg(own), updated); err != nil {
		t.Fatal(err)
	}
	if plain, _ := utils.Decrypt(headerOf(updated), cfgKeysEncKey); plain != stolen {
		t.Fatalf("update: foreign ciphertext must be stored as literal text, got %q", plain)
	}

	kept := headerCfg(own)
	if err := s.handleHTTPEndpointHeadersOnUpdate(context.Background(), headerCfg(own), kept); err != nil {
		t.Fatal(err)
	}
	if headerOf(kept) != own {
		t.Fatal("update: the column's own stored value must be kept")
	}
}

func TestHTTPHeaderTemplateRefsEncryptedAtRest(t *testing.T) {
	s := &service{config: &entities.Config{EncryptionKey: cfgKeysEncKey}}
	const dynVal = "Bearer {{11111111-1111-4111-8111-111111111111}}"

	created := headerCfg(dynVal)
	if err := s.encryptHTTPEndpointHeaders(created, false); err != nil {
		t.Fatal(err)
	}
	stored := headerOf(created)
	if !strings.HasPrefix(stored, "enc:v1:") {
		t.Fatalf("create: {{uuid}} header must be encrypted with enc:v1:, got %q", stored)
	}
	if plain, err := utils.Decrypt(stored, cfgKeysEncKey); err != nil || plain != dynVal {
		t.Fatalf("create: decrypted header mismatch: plain=%q err=%v", plain, err)
	}

	updated := headerCfg("Token {{22222222-2222-4222-8222-222222222222}}")
	if err := s.handleHTTPEndpointHeadersOnUpdate(context.Background(), created, updated); err != nil {
		t.Fatal(err)
	}
	updatedStored := headerOf(updated)
	if !strings.HasPrefix(updatedStored, "enc:v1:") {
		t.Fatalf("update: {{uuid}} header must be encrypted with enc:v1:, got %q", updatedStored)
	}
}

func TestCloneAndRemapProcessorConfig_DecryptsRemapsAndReencryptsHeaders(t *testing.T) {
	s := &service{config: &entities.Config{EncryptionKey: cfgKeysEncKey}}
	const oldColID = "11111111-1111-4111-8111-111111111111"
	const newColID = "22222222-2222-4222-8222-222222222222"

	srcCfg := headerCfg("Bearer {{" + oldColID + "}}")
	if err := s.encryptHTTPEndpointHeaders(srcCfg, false); err != nil {
		t.Fatal(err)
	}

	colMap := map[string]string{oldColID: newColID}
	replacer := buildColumnIDReplacer(colMap)

	remapped, err := s.cloneAndRemapProcessorConfig(srcCfg, colMap, replacer)
	if err != nil {
		t.Fatalf("cloneAndRemapProcessorConfig failed: %v", err)
	}
	remappedMap := remapped.(map[string]interface{})
	newCiphertext := headerOf(remappedMap)
	if !strings.HasPrefix(newCiphertext, "enc:v1:") {
		t.Fatalf("expected enc:v1: ciphertext after remap, got %q", newCiphertext)
	}
	plain, err := utils.DecryptStrictWithKeys(newCiphertext, cfgKeysEncKey)
	if err != nil {
		t.Fatalf("DecryptStrictWithKeys failed: %v", err)
	}
	want := "Bearer {{" + newColID + "}}"
	if plain != want {
		t.Fatalf("remapped decrypted header = %q, want %q", plain, want)
	}
}

func TestExtractProcessorConfig_DecryptsTemplateRefsAndStripsStaticSecrets(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY", cfgKeysEncKey)
	const colID = "11111111-1111-4111-8111-111111111111"

	encDyn, err := utils.EncryptV1("Bearer {{" + colID + "}}")
	if err != nil {
		t.Fatal(err)
	}
	encStatic, err := utils.EncryptV1("static-header-fixture")
	if err != nil {
		t.Fatal(err)
	}

	procCfg := map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":    "https://api.example.com",
			"method": "GET",
			"headers": map[string]interface{}{
				"X-Dynamic": encDyn,
				"X-Static":  encStatic,
			},
		},
	}

	keyMap := map[string]string{colID: "api_key_col"}
	colCfg, _, err := extractProcessorConfig(context.Background(), nil, procCfg, keyMap, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("extractProcessorConfig failed: %v", err)
	}
	if colCfg.HTTPEndpoint == nil {
		t.Fatal("expected HTTPEndpoint config")
	}
	if got := colCfg.HTTPEndpoint.Headers["X-Dynamic"]; got != "Bearer {{api_key_col}}" {
		t.Fatalf("X-Dynamic = %q, want %q", got, "Bearer {{api_key_col}}")
	}
	if got := colCfg.HTTPEndpoint.Headers["X-Static"]; got != "" {
		t.Fatalf("X-Static must be cleared in template export, got %q", got)
	}
}

func TestRestorePreservedHTTPHeadersForUpdate_PreservesDepsOnSentinelAndOmit(t *testing.T) {
	s := &service{config: &entities.Config{EncryptionKey: cfgKeysEncKey}, logger: quietLogger()}
	const depColID = "11111111-1111-4111-8111-111111111111"

	storedCfg := headerCfg("Bearer {{" + depColID + "}}")
	if err := s.encryptHTTPEndpointHeaders(storedCfg, false); err != nil {
		t.Fatal(err)
	}
	rawStored, err := json.Marshal(storedCfg)
	if err != nil {
		t.Fatal(err)
	}
	var jsonb models.JSONB
	if err := json.Unmarshal(rawStored, &jsonb); err != nil {
		t.Fatal(err)
	}
	col := &models.TableColumn{
		ID:              "22222222-2222-4222-8222-222222222222",
		ProcessorConfig: &jsonb,
	}

	// Case 1: Client sends "__ENCRYPTED__" sentinel in http_endpoint.headers.
	reqWithSentinel := &requests.UpdateColumnRequest{
		ProcessorConfig: headerCfg("__ENCRYPTED__"),
	}
	s.restorePreservedHTTPHeadersForUpdate(col, reqWithSentinel)
	s.syncInputMappingForUpdate(context.Background(), col, reqWithSentinel)
	rs1, _ := reqWithSentinel.ProcessorConfig["run_settings"].(map[string]interface{})
	deps1, _ := rs1["depends_on"].([]interface{})
	if len(deps1) != 1 || deps1[0] != depColID {
		t.Fatalf("sentinel update depends_on = %v, want [%s]", deps1, depColID)
	}

	// Case 2: Client sends partial ProcessorConfig omitting http_endpoint.
	reqOmitHTTP := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"auto_trigger": true,
			},
		},
	}
	s.syncInputMappingForUpdate(context.Background(), col, reqOmitHTTP)
	rs2, _ := reqOmitHTTP.ProcessorConfig["run_settings"].(map[string]interface{})
	deps2, _ := rs2["depends_on"].([]interface{})
	if len(deps2) != 1 || deps2[0] != depColID {
		t.Fatalf("partial update omitting http_endpoint depends_on = %v, want [%s]", deps2, depColID)
	}
}
