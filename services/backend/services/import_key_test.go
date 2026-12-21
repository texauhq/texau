package services

import "testing"

func TestIsImportUploadKey(t *testing.T) {
	ws := "ws1"
	cases := map[string]bool{
		"ws1/26/12/13/ab12_data.csv":     true,
		"ws1/exports/table-123.csv":      false,
		"ws1/26/12/13/ab12_a/b.csv":      false,
		"ws1/../ws2/26/12/13/ab12_x.csv": false,
		"ws1//26/12/13/ab12_x.csv":       false,
		"ws2/26/12/13/ab12_x.csv":        false,
		"ws1/26/12/13/ab12_..\\\\x.csv":  false,
		"ws1/./26/12/13/ab12_x.csv":      false,
	}
	for k, want := range cases {
		if got := IsImportUploadKey(ws, k); got != want {
			t.Errorf("%q: got %v want %v", k, got, want)
		}
	}
}
