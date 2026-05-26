package schemaapi

import (
	"fmt"
	"regexp"
	"strings"
)

const DefaultPrefix = "v1"

var (
	providerSegmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	versionPattern         = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]*$`)
	objectNamePattern      = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]*$`)
)

// NormalizeProviderSource returns Terraform's canonical three-part source form.
// For example, "hashicorp/aws" becomes "registry.terraform.io/hashicorp/aws".
func NormalizeProviderSource(source string) (string, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	source = strings.Trim(source, "/")
	if source == "" {
		return "", fmt.Errorf("provider source is required")
	}

	parts := strings.Split(source, "/")
	switch len(parts) {
	case 2:
		parts = append([]string{"registry.terraform.io"}, parts...)
	case 3:
	default:
		return "", fmt.Errorf("provider source %q must be namespace/name or host/namespace/name", source)
	}

	for _, part := range parts {
		if !providerSegmentPattern.MatchString(part) {
			return "", fmt.Errorf("provider source segment %q contains unsupported characters", part)
		}
	}

	return strings.Join(parts, "/"), nil
}

func providerVersionPrefix(prefix, providerSource, version string) (string, error) {
	providerSource, err := NormalizeProviderSource(providerSource)
	if err != nil {
		return "", err
	}
	if err := validateVersion(version); err != nil {
		return "", err
	}

	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		prefix = DefaultPrefix
	}
	return strings.Join([]string{prefix, "providers", providerSource, version}, "/"), nil
}

func validateVersion(version string) error {
	if !versionPattern.MatchString(strings.TrimSpace(version)) {
		return fmt.Errorf("provider version %q contains unsupported characters", version)
	}
	return nil
}

func validateObjectName(name string) error {
	if !objectNamePattern.MatchString(strings.TrimSpace(name)) {
		return fmt.Errorf("schema object name %q contains unsupported characters", name)
	}
	return nil
}

func fieldPathElement(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "_", "-")
}
