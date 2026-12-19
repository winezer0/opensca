package model

// CycloneDX extension properties describe native analysis facts. Consumers own
// matching policy; project identity is retained regardless of matching options.
const (
	CycloneDXProjectProperty         = "opensca:project"
	CycloneDXDirectProperty          = "opensca:direct"
	CycloneDXDeclaredVersionProperty = "opensca:declared-version"
	CycloneDXVersionSourceProperty   = "opensca:version-source"
)
