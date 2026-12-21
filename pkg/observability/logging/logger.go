package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/sirupsen/logrus"
)

// Logger wraps logrus.Logger with enhanced functionality
type Logger struct {
	*logrus.Logger
	config Config
}

// Config represents logger configuration
type Config struct {
	Level      logrus.Level
	StackTrace StackTraceConfig
}

// StackTraceConfig configures stack trace capture
type StackTraceConfig struct {
	Enabled    bool
	MinLevel   logrus.Level // Only capture for this level and above
	SkipFrames int          // Frames to skip (default: 3)
	MaxDepth   int          // Max stack depth (default: 32)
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
	b.WriteString(fmt.Sprintf(`"time":"%s",`, entry.Time.Format("2006-01-02T15:04:05.000Z07:00")))
	b.WriteString(fmt.Sprintf(`"level":"%s",`, entry.Level.String()))
	b.WriteString(`"msg":`)
	b.Write(jsonString(entry.Message))

	// Add all other fields
	for k, v := range entry.Data {
		b.WriteByte(',')
		b.Write(jsonString(k))
		b.WriteByte(':')

		// Special handling for error types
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

// NewLogger creates a new logger with the given configuration
func NewLogger(cfg Config) *Logger {
	logger := logrus.New()
	logger.SetLevel(cfg.Level)
	logger.SetFormatter(&OrderedJSONFormatter{})
	logger.SetOutput(os.Stdout)

	// Set defaults for stack trace
	if cfg.StackTrace.Enabled {
		if cfg.StackTrace.SkipFrames == 0 {
			cfg.StackTrace.SkipFrames = 3
		}
		if cfg.StackTrace.MaxDepth == 0 {
			cfg.StackTrace.MaxDepth = 32
		}
		if cfg.StackTrace.MinLevel == 0 {
			cfg.StackTrace.MinLevel = logrus.ErrorLevel
		}
	}

	return &Logger{
		Logger: logger,
		config: cfg,
	}
}

// WithContext adds context values to log entry
func (l *Logger) WithContext(ctx context.Context) *logrus.Entry {
	entry := l.Logger.WithContext(ctx)

	// Add all common fields from context
	if userID, ok := GetValue(ctx, KeyUserID); ok {
		entry = entry.WithField("user_id", userID)
	}
	if requestID, ok := GetValue(ctx, KeyRequestID); ok {
		entry = entry.WithField("request_id", requestID)
	}
	if correlationID, ok := GetValue(ctx, KeyCorrelationID); ok {
		entry = entry.WithField("correlation_id", correlationID)
	}
	if organizationID, ok := GetValue(ctx, KeyOrganizationID); ok {
		entry = entry.WithField("organization_id", organizationID)
	}

	return entry
}

// Info logs an info message with context
func (l *Logger) Info(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Info(args...)
}

// Infof logs a formatted info message with context
func (l *Logger) Infof(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Infof(format, args...)
}

// Warn logs a warning message with context
func (l *Logger) Warn(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Warn(args...)
}

// Warnf logs a formatted warning message with context
func (l *Logger) Warnf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Warnf(format, args...)
}

// Error logs an error message with context and optional stack trace
func (l *Logger) Error(ctx context.Context, args ...interface{}) {
	entry := l.WithContext(ctx)
	if l.shouldCaptureStack(logrus.ErrorLevel) {
		entry = entry.WithField("stack_trace", captureStackTrace(l.config.StackTrace))
	}
	entry.Error(args...)
}

// Errorf logs a formatted error message with context and optional stack trace
func (l *Logger) Errorf(ctx context.Context, format string, args ...interface{}) {
	entry := l.WithContext(ctx)
	if l.shouldCaptureStack(logrus.ErrorLevel) {
		entry = entry.WithField("stack_trace", captureStackTrace(l.config.StackTrace))
	}
	entry.Errorf(format, args...)
}

// Debug logs a debug message with context
func (l *Logger) Debug(ctx context.Context, args ...interface{}) {
	l.WithContext(ctx).Debug(args...)
}

// Debugf logs a formatted debug message with context
func (l *Logger) Debugf(ctx context.Context, format string, args ...interface{}) {
	l.WithContext(ctx).Debugf(format, args...)
}

// Fatal logs a fatal message with context and stack trace, then exits
func (l *Logger) Fatal(ctx context.Context, args ...interface{}) {
	entry := l.WithContext(ctx)
	if l.shouldCaptureStack(logrus.FatalLevel) {
		entry = entry.WithField("stack_trace", captureStackTrace(l.config.StackTrace))
	}
	entry.Fatal(args...)
}

// Fatalf logs a formatted fatal message with context and stack trace, then exits
func (l *Logger) Fatalf(ctx context.Context, format string, args ...interface{}) {
	entry := l.WithContext(ctx)
	if l.shouldCaptureStack(logrus.FatalLevel) {
		entry = entry.WithField("stack_trace", captureStackTrace(l.config.StackTrace))
	}
	entry.Fatalf(format, args...)
}

// WithError adds error to context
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

// WithStack creates a log entry with stack trace
func (l *Logger) WithStack(skip int) *logrus.Entry {
	cfg := l.config.StackTrace
	cfg.SkipFrames = skip
	return l.Logger.WithField("stack_trace", captureStackTrace(cfg))
}

// ErrorWithStack logs an error with stack trace regardless of configuration
func (l *Logger) ErrorWithStack(ctx context.Context, err error, msg string) {
	entry := l.WithContext(ctx).WithError(err)
	entry = entry.WithField("stack_trace", captureStackTrace(l.config.StackTrace))
	entry.Error(msg)
}

// shouldCaptureStack determines if stack trace should be captured for the given level
func (l *Logger) shouldCaptureStack(level logrus.Level) bool {
	return l.config.StackTrace.Enabled && level >= l.config.StackTrace.MinLevel
}

// StackFrame represents a single frame in a stack trace
type StackFrame struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

// captureStackTrace captures the current stack trace
func captureStackTrace(cfg StackTraceConfig) []StackFrame {
	skip := cfg.SkipFrames
	maxDepth := cfg.MaxDepth
	if maxDepth == 0 {
		maxDepth = 32
	}

	frames := make([]StackFrame, 0, maxDepth)
	pcs := make([]uintptr, maxDepth)

	// Get program counters
	n := runtime.Callers(skip, pcs)
	if n == 0 {
		return frames
	}

	// Get frames
	callersFrames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := callersFrames.Next()
		frames = append(frames, StackFrame{
			Function: frame.Function,
			File:     frame.File,
			Line:     frame.Line,
		})

		if !more {
			break
		}
	}

	return frames
}
