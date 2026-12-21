package clients

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

func TestOrderedJSONFormatterEscapes(t *testing.T) {
	e := &logrus.Entry{Time: time.Now(), Level: logrus.InfoLevel,
		Message: "a\",\"level\":\"forged\n{\"x\":1", Data: logrus.Fields{"k\":\"y": "v"}}
	out, err := (&OrderedJSONFormatter{}).Format(e)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("invalid JSON: %v: %s", err, out)
	}
	if m["level"] != "info" {
		t.Errorf("level forged: %v", m["level"])
	}
}
