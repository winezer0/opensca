package logs

import (
	"context"
	"fmt"
)

// Sink receives task-local formatted log events. Implementations must support
// concurrent calls because parsers may execute concurrently within a task.
type Sink func(Level, string, ...any)

type sinkKey struct{}

// WithSink binds a sink to this task and its derived contexts. Nil selects the
// standalone logger. It never installs a process-wide callback.
func WithSink(ctx context.Context, sink Sink) context.Context {
	return context.WithValue(ctx, sinkKey{}, sink)
}

// Logger routes parser events to the owning execution context.
type Logger struct{ sink Sink }

// From returns the context's logger, falling back to the standalone logger.
func From(ctx context.Context) Logger {
	if ctx != nil {
		if sink, ok := ctx.Value(sinkKey{}).(Sink); ok && sink != nil {
			return Logger{sink: sink}
		}
	}
	return Logger{sink: emit}
}

func (l Logger) Trace(v ...any)            { l.sink(TRACE, "%s", fmt.Sprint(v...)) }
func (l Logger) Tracef(f string, v ...any) { l.sink(TRACE, f, v...) }
func (l Logger) Debug(v ...any)            { l.sink(DEBUG, "%s", fmt.Sprint(v...)) }
func (l Logger) Debugf(f string, v ...any) { l.sink(DEBUG, f, v...) }
func (l Logger) Info(v ...any)             { l.sink(INFO, "%s", fmt.Sprint(v...)) }
func (l Logger) Infof(f string, v ...any)  { l.sink(INFO, f, v...) }
func (l Logger) Warn(v ...any)             { l.sink(WARN, "%s", fmt.Sprint(v...)) }
func (l Logger) Warnf(f string, v ...any)  { l.sink(WARN, f, v...) }
func (l Logger) Error(v ...any)            { l.sink(ERROR, "%s", fmt.Sprint(v...)) }
func (l Logger) Errorf(f string, v ...any) { l.sink(ERROR, f, v...) }
