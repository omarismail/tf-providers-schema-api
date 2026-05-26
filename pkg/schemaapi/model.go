package schemaapi

import "time"

type ProviderVersion struct {
	Source  string `json:"source"`
	Version string `json:"version"`
}

type Metadata struct {
	ProviderSource         string    `json:"provider_source"`
	ProviderVersion        string    `json:"provider_version"`
	Kind                   string    `json:"kind"`
	Type                   string    `json:"type,omitempty"`
	SourceSchemaPath       string    `json:"source_schema_path"`
	TerraformFormatVersion string    `json:"terraform_format_version,omitempty"`
	GeneratedAt            time.Time `json:"generated_at"`
}

type Object struct {
	Key          string
	ContentType  string
	CacheControl string
	Body         []byte
}

type envelope struct {
	Metadata Metadata `json:"metadata"`
	Schema   any      `json:"schema"`
}

type IndexSchema struct {
	ProviderSource         string          `json:"provider_source"`
	ProviderVersion        string          `json:"provider_version"`
	TerraformFormatVersion string          `json:"terraform_format_version,omitempty"`
	Categories             []IndexCategory `json:"categories"`
	Objects                []IndexObject   `json:"objects"`
}

type IndexCategory struct {
	Kind  string `json:"kind"`
	Field string `json:"field"`
	Path  string `json:"path"`
	Count int    `json:"count"`
}

type IndexObject struct {
	Kind             string `json:"kind"`
	Type             string `json:"type,omitempty"`
	Key              string `json:"key"`
	Path             string `json:"path"`
	SourceSchemaPath string `json:"source_schema_path"`
}
