package processor

import "testing"

func TestSanitizeSheetsWriteBody(t *testing.T) {
	u := "https://sheets.googleapis.com/v4/spreadsheets/abc/values/A1:append?valueInputOption=USER_ENTERED"
	body := map[string]interface{}{"values": [][]interface{}{{"=HYPERLINK(\"x\")", " =1", "ok"}}}
	got := sanitizeSheetsWriteBody(u, body).(map[string]interface{})["values"].([][]interface{})[0]
	if got[0] != "'=HYPERLINK(\"x\")" || got[1] != "' =1" || got[2] != "ok" {
		t.Errorf("not sanitized: %v", got)
	}
	raw := map[string]interface{}{"values": [][]interface{}{{"=1"}}}
	if sanitizeSheetsWriteBody(u[:len(u)-12]+"RAW", raw).(map[string]interface{})["values"].([][]interface{})[0][0] != "=1" {
		t.Error("RAW must stay verbatim")
	}
	other := map[string]interface{}{"values": [][]interface{}{{"=1"}}}
	if sanitizeSheetsWriteBody("https://example.com/values/x", other).(map[string]interface{})["values"].([][]interface{})[0][0] != "=1" {
		t.Error("non-sheets URL must be untouched")
	}
}
