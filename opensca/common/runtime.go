package common

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// ExecutionOptions controls networking and external build tools independently.
type ExecutionOptions struct {
	TLSVerify *bool     `json:"tls,omitempty"`
	Proxy     string    `json:"proxy"`
	Build     BuildMode `json:"build,omitempty"`
}

// Repositories lists ordered, task-local dependency metadata repositories.
type Repositories struct {
	Maven    []RepoConfig `json:"maven"`
	Npm      []RepoConfig `json:"npm"`
	Composer []RepoConfig `json:"composer"`
}

// VerifyTLS defaults to certificate verification when tls is omitted.
func (o ExecutionOptions) VerifyTLS() bool { return o.TLSVerify == nil || *o.TLSVerify }

// BuildMode controls external build tools independently of built-in networking.
// Its zero value selects auto. Offline only controls built-in networking.
type BuildMode string

const (
	BuildAuto        BuildMode = "auto"
	BuildOn          BuildMode = "on"
	BuildOff         BuildMode = "off"
	invalidBuild               = "invalid build mode %q (expected auto, on, or off)"
	invalidBuildJSON           = "build must be a string: auto, on, or off"
)

// Enabled reports whether opt-in build parsers may run.
func (m BuildMode) Enabled() bool { return m == "" || m == BuildAuto || m == BuildOn }

// Validate rejects unsupported execution modes, accepting the default zero value.
func (m BuildMode) Validate() error {
	switch m {
	case "", BuildAuto, BuildOn, BuildOff:
		return nil
	default:
		return fmt.Errorf(invalidBuild, m)
	}
}

// UnmarshalJSON accepts only explicit mode strings; booleans are not supported.
func (m *BuildMode) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err == nil {
		switch BuildMode(value) {
		case BuildAuto, BuildOn, BuildOff:
			*m = BuildMode(value)
			return nil
		default:
			return fmt.Errorf(invalidBuild, value)
		}
	}
	return fmt.Errorf(invalidBuildJSON)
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
