package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"github.com/fatih/color"
)

// Level represents the logging level.
type Level int

const (
	DEBUG Level = iota // 0
	INFO               // 1
	WARN               // 2
	ERROR              // 3
)

// ANSI color codes for terminal output
var (
	colorDebug = color.New(color.FgCyan)
	colorInfo  = color.New(color.FgGreen)
	colorWarn  = color.New(color.FgYellow)
	colorError = color.New(color.FgRed)
)

// String converts a Level to its string representation.
func (l Level) String() string {
	switch l {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO"
	case WARN:
		return "WARN"
	case ERROR:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// ParseLevel converts a string to a Level, defaulting to INFO if invalid.
func ParseLevel(s string) Level {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return DEBUG
	case "INFO":
		return INFO
	case "WARN":
		return WARN
	case "ERROR":
		return ERROR
	default:
		return INFO
	}
}

// Logger defines the interface compatible with LiveKit's logger.
type Logger interface {
	Debugw(msg string, keysAndValues ...interface{})
	Infow(msg string, keysAndValues ...interface{})
	Warnw(msg string, err error, keysAndValues ...interface{})
	Errorw(msg string, err error, keysAndValues ...interface{})
	WithValues(keysAndValues ...interface{}) Logger
	WithUnlikelyValues(keysAndValues ...interface{}) UnlikelyLogger
	WithName(name string) Logger
	WithComponent(component string) Logger
	WithCallDepth(depth int) Logger
	WithItemSampler() Logger
	WithoutSampler() Logger
	WithDeferredValues() (Logger, DeferredFieldResolver)
}

// DeferredFieldResolver is a placeholder for deferred field resolution.
type DeferredFieldResolver func(args ...interface{})

// loggerImpl implements the Logger interface.
type loggerImpl struct {
	name         string
	component    string
	level        Level
	json         bool
	depth        int
	values       []interface{}
	sampler      bool
	mu           sync.Mutex
	prefixWidth  int
	contextField string
	format       string
}

// NewLogger creates a new logger instance with the given configuration.
func NewLogger(cfg *config.LoggingConfig, name string) Logger {
	l := &loggerImpl{
		name:         name,
		component:    "",
		level:        ParseLevel(cfg.Level),
		json:         cfg.Mode == "production",
		depth:        0,
		values:       nil,
		sampler:      false,
		prefixWidth:  15,
		contextField: "room",
		format:       "verbose",
	}
	if cfg.Format != "" {
		l.format = cfg.Format
	}
	return l
}

// logEntry represents a log entry for JSON output.
type logEntry struct {
	Timestamp string                 `json:"timestamp"`
	Level     string                 `json:"level"`
	Module    string                 `json:"module"`
	File      string                 `json:"file"`
	Line      int                    `json:"line"`
	Component string                 `json:"component,omitempty"`
	Message   string                 `json:"msg"`
	Fields    map[string]interface{} `json:"fields,omitempty"`
	Error     string                 `json:"error,omitempty"`
}

// log writes a message with appropriate formatting and color.
func (l *loggerImpl) log(level Level, msg string, err error, keysAndValues ...interface{}) {
	if level < l.level {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	_, file, line, ok := runtime.Caller(2 + l.depth)
	if !ok {
		file = "unknown"
		line = 0
	} else {
		file = filepath.Base(file)
	}

	timestamp := time.Now().Format("04-10 15:04:05.000")
	fields := l.buildFields(keysAndValues)
	prefix := l.buildPrefix()

	// Adjust prefix width dynamically (up to a max of 20)
	if len(prefix) > l.prefixWidth && len(prefix) <= 20 {
		l.prefixWidth = len(prefix)
	}

	if l.json {
		l.logJSON(timestamp, level, prefix, file, line, msg, err, fields)
	} else {
		l.logText(timestamp, level, prefix, file, line, msg, err, fields)
	}
}

// buildFields constructs the fields map from values and keysAndValues
func (l *loggerImpl) buildFields(keysAndValues []interface{}) map[string]interface{} {
	fields := make(map[string]interface{})
	for i := 0; i < len(l.values)-1; i += 2 {
		fields[fmt.Sprint(l.values[i])] = l.values[i+1]
	}
	for i := 0; i < len(keysAndValues)-1; i += 2 {
		fields[fmt.Sprint(keysAndValues[i])] = keysAndValues[i+1]
	}
	return fields
}

// buildPrefix constructs the module/component prefix
func (l *loggerImpl) buildPrefix() string {
	if l.component != "" {
		return fmt.Sprintf("%s/%s", l.name, l.component)
	}
	return l.name
}

// logJSON handles JSON formatted logging
func (l *loggerImpl) logJSON(timestamp string, level Level, prefix, file string, line int,
	msg string, err error, fields map[string]interface{}) {
	entry := logEntry{
		Timestamp: timestamp,
		Level:     level.String(),
		Module:    prefix,
		File:      file,
		Line:      line,
		Component: l.component,
		Message:   msg,
		Fields:    fields,
	}
	if err != nil {
		entry.Error = err.Error()
	}
	data, err := json.Marshal(entry)
	if err != nil {
		l.log(ERROR, "Failed to marshal log entry to JSON", err, "original_msg", msg)
		return
	}
	_, writeErr := fmt.Fprintln(os.Stdout, string(data))
	if writeErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Failed to write log entry: %v\n", writeErr)
	}
}

// logText handles colored text logging with enhanced structure
func (l *loggerImpl) logText(timestamp string, level Level, prefix, file string, line int,
	msg string, err error, fields map[string]interface{}) {
	var levelColor *color.Color
	switch level {
	case DEBUG:
		levelColor = colorDebug
	case INFO:
		levelColor = colorInfo
	case WARN:
		levelColor = colorWarn
	case ERROR:
		levelColor = colorError
	}

	// Context prefix (e.g., room name)
	var contextPrefix string
	if ctx, ok := fields[l.contextField]; ok && l.format == "verbose" {
		contextPrefix = fmt.Sprintf("[%s] ", color.CyanString("%v", ctx))
	}

	// Sort and categorize fields
	sortedFields := make([]string, 0, len(fields))
	for k := range fields {
		sortedFields = append(sortedFields, k)
	}
	sort.Strings(sortedFields)

	// Categorize fields: identifiers, metadata, others
	var idFields, metaFields, otherFields []string
	for _, k := range sortedFields {
		v := fields[k]
		switch k {
		case "room", "trackID", "sessionID", "identity":
			idFields = append(idFields, fmt.Sprintf("%s=%s", k, color.MagentaString("%v", v)))
		case "event", "eventID":
			metaFields = append(metaFields, fmt.Sprintf("%s=%s", k, color.YellowString("%v", v)))
		default:
			otherFields = append(otherFields, fmt.Sprintf("%s=%v", k, v))
		}
	}

	// Build formatted fields string
	var formattedFields string
	if l.format == "compact" {
		// Compact: all fields in one line
		allFields := append(append(idFields, metaFields...), otherFields...)
		if len(allFields) > 0 {
			formattedFields = " " + strings.Join(allFields, " ")
		}
	} else {
		// Verbose: grouped with separators
		sections := []string{}
		if len(idFields) > 0 {
			sections = append(sections, strings.Join(idFields, " "))
		}
		if len(metaFields) > 0 {
			sections = append(sections, strings.Join(metaFields, " "))
		}
		if len(otherFields) > 0 {
			sections = append(sections, strings.Join(otherFields, " "))
		}
		if len(sections) > 0 {
			formattedFields = " | " + strings.Join(sections, " | ")
		}
	}

	// Format log line
	logLine := fmt.Sprintf("%s[%s] %-5s %-*s %s:%-4d %s",
		contextPrefix,
		timestamp,
		levelColor.Sprintf("%-5s", level.String()),
		l.prefixWidth, prefix,
		file,
		line,
		msg,
	)

	if err != nil {
		logLine += fmt.Sprintf(" error=%s", color.New(color.FgRed, color.Bold).Sprint(err))
	}

	logLine += formattedFields

	_, writeErr := fmt.Fprintln(os.Stdout, logLine)
	if writeErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Failed to write log entry: %v\n", writeErr)
	}
}

// Debugw logs a debug message with key-value pairs.
func (l *loggerImpl) Debugw(msg string, keysAndValues ...interface{}) {
	l.log(DEBUG, msg, nil, keysAndValues...)
}

// Infow logs an info message with key-value pairs.
func (l *loggerImpl) Infow(msg string, keysAndValues ...interface{}) {
	l.log(INFO, msg, nil, keysAndValues...)
}

// Warnw logs a warning message with an error and key-value pairs.
func (l *loggerImpl) Warnw(msg string, err error, keysAndValues ...interface{}) {
	l.log(WARN, msg, err, keysAndValues...)
}

// Errorw logs an error message with an error and key-value pairs.
func (l *loggerImpl) Errorw(msg string, err error, keysAndValues ...interface{}) {
	l.log(ERROR, msg, err, keysAndValues...)
}

// WithValues returns a new logger with additional key-value pairs.
func (l *loggerImpl) WithValues(keysAndValues ...interface{}) Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	newValues := append(l.values, keysAndValues...)
	return &loggerImpl{
		name:         l.name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       newValues,
		sampler:      l.sampler,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// UnlikelyLogger wraps a logger with additional unlikely key-value pairs.
type UnlikelyLogger struct {
	logger Logger
	values []interface{}
}

// Debugw for UnlikelyLogger.
func (u UnlikelyLogger) Debugw(msg string, keysAndValues ...interface{}) {
	u.logger.Debugw(msg, append(u.values, keysAndValues...)...)
}

// Infow for UnlikelyLogger.
func (u UnlikelyLogger) Infow(msg string, keysAndValues ...interface{}) {
	u.logger.Infow(msg, append(u.values, keysAndValues...)...)
}

// Warnw for UnlikelyLogger.
func (u UnlikelyLogger) Warnw(msg string, err error, keysAndValues ...interface{}) {
	u.logger.Warnw(msg, err, append(u.values, keysAndValues...)...)
}

// Errorw for UnlikelyLogger.
func (u UnlikelyLogger) Errorw(msg string, err error, keysAndValues ...interface{}) {
	u.logger.Errorw(msg, err, append(u.values, keysAndValues...)...)
}

// WithValues for UnlikelyLogger.
func (u UnlikelyLogger) WithValues(keysAndValues ...interface{}) UnlikelyLogger {
	return UnlikelyLogger{
		logger: u.logger,
		values: append(u.values, keysAndValues...),
	}
}

// WithUnlikelyValues returns an UnlikelyLogger with additional key-value pairs.
func (l *loggerImpl) WithUnlikelyValues(keysAndValues ...interface{}) UnlikelyLogger {
	return UnlikelyLogger{
		logger: l,
		values: keysAndValues,
	}
}

// WithName returns a new logger with the specified name.
func (l *loggerImpl) WithName(name string) Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &loggerImpl{
		name:         name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       l.values,
		sampler:      l.sampler,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// WithComponent returns a new logger with the specified component.
func (l *loggerImpl) WithComponent(component string) Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &loggerImpl{
		name:         l.name,
		component:    component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       l.values,
		sampler:      l.sampler,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// WithCallDepth returns a new logger with the specified call depth.
func (l *loggerImpl) WithCallDepth(depth int) Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &loggerImpl{
		name:         l.name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        depth,
		values:       l.values,
		sampler:      l.sampler,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// WithItemSampler returns a new logger with sampling enabled (stubbed for simplicity).
func (l *loggerImpl) WithItemSampler() Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &loggerImpl{
		name:         l.name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       l.values,
		sampler:      true,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// WithoutSampler returns a new logger with sampling disabled.
func (l *loggerImpl) WithoutSampler() Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &loggerImpl{
		name:         l.name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       l.values,
		sampler:      false,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
}

// WithDeferredValues returns a new logger with deferred value resolution (stubbed for now).
func (l *loggerImpl) WithDeferredValues() (Logger, DeferredFieldResolver) {
	l.mu.Lock()
	defer l.mu.Unlock()
	newLogger := &loggerImpl{
		name:         l.name,
		component:    l.component,
		level:        l.level,
		json:         l.json,
		depth:        l.depth,
		values:       l.values,
		sampler:      l.sampler,
		prefixWidth:  l.prefixWidth,
		contextField: l.contextField,
		format:       l.format,
	}
	resolver := func(args ...interface{}) {}
	return newLogger, resolver
}

// Global logger instance
var globalLogger Logger
var once sync.Once

// InitLogger initializes the global logger with the provided configuration.
func InitLogger(cfg *config.LoggingConfig, name string) {
	once.Do(func() {
		globalLogger = NewLogger(cfg, name)
	})
}

// GetLogger returns the global logger instance.
func GetLogger() Logger {
	if globalLogger == nil {
		InitLogger(&config.LoggingConfig{Level: "INFO", Mode: "development", Format: "verbose"}, "default")
	}
	return globalLogger
}
