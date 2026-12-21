package consumer

import (
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// newTestLogger creates a silent logger for use in unit tests
func newTestLogger() *clients.Logger {
	l := logrus.New()
	l.SetLevel(logrus.PanicLevel) // suppress all output during tests
	return &clients.Logger{Logger: l}
}
