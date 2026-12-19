package common

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// ExecutionOptions controls networking and external build tools independently.
type ExecutionOptions struct {
	TLSVerify *bool       `json:"tls,omitempty"`
	Proxy     string      `json:"proxy"`
	Dynamic   DynamicMode `json:"dynamic,omitempty"`
}

// Repositories lists ordered, task-local dependency metadata repositories.
type Repositories struct {
	Maven    []RepoConfig `json:"maven"`
	Npm      []RepoConfig `json:"npm"`
	Composer []RepoConfig `json:"composer"`
}

// VerifyTLS defaults to certificate verification when tls is omitted.
func (o ExecutionOptions) VerifyTLS() bool { return o.TLSVerify == nil || *o.TLSVerify }

// DynamicMode controls external build tools independently of built-in networking.
// Its zero value disables builds; auto explicitly enables Maven/NuGet attempts.
type DynamicMode string

const (
	DynamicAuto        DynamicMode = "auto"
	DynamicOn          DynamicMode = "on"
	DynamicOff         DynamicMode = "off"
	invalidDynamic                 = "invalid dynamic mode %q (expected auto, on, or off)"
	invalidDynamicJSON             = "dynamic must be auto, on, off, or a legacy boolean"
)

// Enabled reports whether opt-in dynamic parsers may run.
func (m DynamicMode) Enabled() bool { return m == DynamicOn }

// Validate rejects unsupported execution modes, accepting the default zero value.
func (m DynamicMode) Validate() error {
	switch m {
	case "", DynamicAuto, DynamicOn, DynamicOff:
		return nil
	default:
		return fmt.Errorf(invalidDynamic, m)
	}
}

// UnmarshalJSON accepts the established string and boolean configuration forms.
func (m *DynamicMode) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err == nil {
		switch DynamicMode(value) {
		case DynamicAuto, DynamicOn, DynamicOff:
			*m = DynamicMode(value)
			return nil
		default:
			return fmt.Errorf(invalidDynamic, value)
		}
	}
	var enabled bool
	if err := json.Unmarshal(data, &enabled); err == nil {
		*m = DynamicOff
		if enabled {
			*m = DynamicOn
		}
		return nil
	}
	return fmt.Errorf(invalidDynamicJSON)
}

// TaskRuntime contains scan resources assembled by the execution entry point.
// Its configuration slices and pointers must be treated as read-only.
type TaskRuntime struct {
	Offline    bool
	CacheDir   string
	Optional   ExecutionOptions
	Repo       Repositories
	HTTPClient *http.Client
}
type runtimeKey struct{}

// WithRuntime binds already assembled resources to a context without globals.
func WithRuntime(ctx context.Context, resources TaskRuntime) context.Context {
	return context.WithValue(ctx, runtimeKey{}, resources)
}

// Execution returns the current task's read-only execution resources.
func Execution(ctx context.Context) TaskRuntime {
	if ctx != nil {
		if value, ok := ctx.Value(runtimeKey{}).(TaskRuntime); ok {
			return value
		}
	}
	return TaskRuntime{}
}

// Client returns the task client or the standalone parser default.
func Client(ctx context.Context) *http.Client {
	if client := Execution(ctx).HTTPClient; client != nil {
		return client
	}
	return HttpDownloadClient
}
