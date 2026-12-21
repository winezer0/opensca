package java

import "context"

// configuredJavaVersion uses only an explicit target JDK. The audit server's
// JAVA_VERSION, PATH and installed Java runtime are not target evidence.
func configuredJavaVersion(ctx context.Context) string {
	return ConfigFrom(ctx).JDK
}
