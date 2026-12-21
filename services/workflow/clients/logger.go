package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type Logger struct {
	*logrus.Logger
}

// LevelFieldHook adds the log level as a field to preserve it in OTel attributes
type LevelFieldHook struct{}

func (h *LevelFieldHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

func (h *LevelFieldHook) Fire(entry *logrus.Entry) error {
	// Add level as a regular field so it's preserved as an OTel attribute
	entry.Data["level"] = entry.Level.String()
	return nil
}

// jsonString returns s as a quoted, escaped JSON string so log content cannot
// break out of its field and forge other fields or lines.
func jsonString(s string) []byte {
	out, _ := json.Marshal(s)
	return out
}

// OrderedJSONFormatter formats logs as JSON with level and msg first
type OrderedJSONFormatter struct{}

func (f *OrderedJSONFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')

	// Write time, level, and msg first
	fmt.Fprintf(&b, `"time":"%s",`, entry.Time.Format("2006-01-02T15:04:05.000Z07:00"))
	fmt.Fprintf(&b, `"level":"%s",`, entry.Level.String())
	b.WriteString(`"msg":`)
	b.Write(jsonString(entry.Message))

	// Add caller information if available (file, line, function)
	if entry.HasCaller() {
		b.WriteByte(',')
		b.WriteString(`"file":`)
		b.Write(jsonString(entry.Caller.File))
		b.WriteByte(',')
		fmt.Fprintf(&b, `"line":%d,`, entry.Caller.Line)
		b.WriteString(`"func":`)
		b.Write(jsonString(entry.Caller.Function))
	}

	// Add all other fields
	for k, v := range entry.Data {
		b.WriteByte(',')
		b.Write(jsonString(k))
		b.WriteByte(':')

		// Special handling for error types to show the actual error message
		if err, ok := v.(error); ok && err != nil {
			jsonValue, _ := json.Marshal(err.Error())
			b.Write(jsonValue)
		} else {
			jsonValue, err := json.Marshal(v)
			if err != nil {
				jsonValue = jsonString("marshal_error: " + err.Error())
			}
			b.Write(jsonValue)
		}
	}

	b.WriteByte('}')
	b.WriteByte('\n')
	return b.Bytes(), nil
}

func NewLogger(config *entities.Config) *Logger {
	logger := logrus.New()

	// Set log level
	level, err := logrus.ParseLevel(config.LogLevel)
	if err != nil {
		level = logrus.InfoLevel
	}
	logger.SetLevel(level)

	// Enable caller reporting for file name, line number, and function name
	// This adds "file", "line", and "func" fields to each log entry
	logger.SetReportCaller(true)

	// Set formatter - use ordered JSON for better CloudWatch readability
	logger.SetFormatter(&OrderedJSONFormatter{})

	logger.SetOutput(os.Stdout)

	// Add hook to preserve level field as an attribute
	logger.AddHook(&LevelFieldHook{})

	return &Logger{Logger: logger}
}

func (l *Logger) WithContext(ctx context.Context) *logrus.Entry {
	entry := l.Logger.WithContext(ctx)

	// Add all common fields from context using centralized keys
	if workflowID, ok := GetValue(ctx, WorkflowIDKey); ok {
		entry = entry.WithField("workflow_instance_id", workflowID)
	}
	if executionID, ok := GetValue(ctx, ExecutionIDKey); ok {
		entry = entry.WithField("job_id", executionID)
	}
	if userID, ok := GetValue(ctx, UserIDKey); ok {
		entry = entry.WithField("user_id", userID)
	}
	if stepName, ok := GetValue(ctx, StepNameKey); ok {
		entry = entry.WithField("step_name", stepName)
	}
	if providerName, ok := GetValue(ctx, ProviderNameKey); ok {
		entry = entry.WithField("provider_name", providerName)
	}
	if workerID, ok := GetValue(ctx, WorkerIDKey); ok {
		entry = entry.WithField("worker_id", workerID)
	}
	if requestID, ok := GetValue(ctx, RequestIDKey); ok {
		entry = entry.WithField("request_id", requestID)
	}
	if correlationID, ok := GetValue(ctx, CorrelationIDKey); ok {
		entry = entry.WithField("correlation_id", correlationID)
	}

	return entry
}

func (l *Logger) WithWorkflowContext(ctx context.Context, workflowID, executionID, userID string) *logrus.Entry {
	return l.Logger.WithContext(ctx).WithFields(logrus.Fields{
		"workflow_instance_id": workflowID,
		"job_id":               executionID,
		"user_id":              userID,
	})
}

func (l *Logger) WithStepContext(ctx context.Context, workflowID, executionID, userID, stepName string) *logrus.Entry {
	return l.Logger.WithContext(ctx).WithFields(logrus.Fields{
		"workflow_instance_id": workflowID,
		"job_id":               executionID,
		"user_id":              userID,
		"step_name":            stepName,
	})
}

// Simplified contextual logging methods - use context by default
func (l *Logger) Info(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Info(args...)
}

func (l *Logger) Infof(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Infof(format, args...)
}

func (l *Logger) Warn(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Warn(args...)
}

func (l *Logger) Warnf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Warnf(format, args...)
}

func (l *Logger) Error(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Error(args...)
}

func (l *Logger) Errorf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Errorf(format, args...)
}

func (l *Logger) Debug(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Debug(args...)
}

func (l *Logger) Debugf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Debugf(format, args...)
}

func (l *Logger) Fatal(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Fatal(args...)
}

func (l *Logger) Fatalf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Fatalf(format, args...)
}

// WithError adds error to context and logs
func (l *Logger) WithError(ctx context.Context, err error) *logrus.Entry {
	entry := l.WithContext(ctx)
	if err != nil {
		entry = entry.WithError(err)
	}
	return entry
}

// WithFields adds additional fields to contextual log
func (l *Logger) WithFields(ctx context.Context, fields logrus.Fields) *logrus.Entry {
	return l.WithContext(ctx).WithFields(fields)
}

// Context keys for logging and tracing
type contextKey string

const (
	WorkflowIDKey    contextKey = "workflow_instance_id"
	ExecutionIDKey   contextKey = "job_id"
	UserIDKey        contextKey = "user_id"
	StepNameKey      contextKey = "step_name"
	ProviderNameKey  contextKey = "provider_name"
	WorkerIDKey      contextKey = "worker_id"
	RequestIDKey     contextKey = "request_id"
	CorrelationIDKey contextKey = "correlation_id"
)

// WithValue adds a value to context only if it's non-empty
func WithValue(ctx context.Context, key contextKey, value string) context.Context {
	if value != "" {
		return context.WithValue(ctx, key, value)
	}
	return ctx
}

// GetValue gets a value from context, returns the value and whether it exists and is non-empty
func GetValue(ctx context.Context, key contextKey) (string, bool) {
	if value := ctx.Value(key); value != nil {
		if str, ok := value.(string); ok && str != "" {
			return str, true
		}
	}
	return "", false
}

// WithWorkflowExecution adds workflow execution context
func WithWorkflowExecution(ctx context.Context, workflowID, executionID, userID string) context.Context {
	ctx = WithValue(ctx, WorkflowIDKey, workflowID)
	ctx = WithValue(ctx, ExecutionIDKey, executionID)
	ctx = WithValue(ctx, UserIDKey, userID)
	return ctx
}

// WithStep adds step context
func WithStep(ctx context.Context, stepName string) context.Context {
	return WithValue(ctx, StepNameKey, stepName)
}

// WithProvider adds provider context
func WithProvider(ctx context.Context, providerName string) context.Context {
	return WithValue(ctx, ProviderNameKey, providerName)
}

// WithRequest adds request tracking context
func WithRequest(ctx context.Context, requestID, correlationID string) context.Context {
	ctx = WithValue(ctx, RequestIDKey, requestID)
	ctx = WithValue(ctx, CorrelationIDKey, correlationID)
	return ctx
}
