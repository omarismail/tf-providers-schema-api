package schemaapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type TerraformFetcher struct {
	Binary      string
	WorkDir     string
	KeepWorkDir bool
}

func (f TerraformFetcher) FetchProviderSchema(ctx context.Context, providerSource, version string) ([]byte, error) {
	source, err := NormalizeProviderSource(providerSource)
	if err != nil {
		return nil, err
	}
	if err := validateVersion(version); err != nil {
		return nil, err
	}

	binary := strings.TrimSpace(f.Binary)
	if binary == "" {
		binary = "terraform"
	}

	workDir := f.WorkDir
	tempDir := false
	if workDir == "" {
		workDir, err = os.MkdirTemp("", "tf-provider-schema-*")
		if err != nil {
			return nil, err
		}
		tempDir = true
	}
	if tempDir && !f.KeepWorkDir {
		defer os.RemoveAll(workDir)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}

	config := map[string]any{
		"terraform": map[string]any{
			"required_providers": map[string]any{
				"target": map[string]string{
					"source":  source,
					"version": version,
				},
			},
		},
	}
	configBody, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	configBody = append(configBody, '\n')
	if err := os.WriteFile(filepath.Join(workDir, "main.tf.json"), configBody, 0o644); err != nil {
		return nil, err
	}

	if output, err := runTerraform(ctx, binary, workDir, "init", "-backend=false", "-input=false", "-no-color"); err != nil {
		return nil, fmt.Errorf("terraform init failed: %w\n%s", err, output)
	}

	output, err := runTerraform(ctx, binary, workDir, "providers", "schema", "-json")
	if err != nil {
		return nil, fmt.Errorf("terraform providers schema failed: %w\n%s", err, output)
	}
	return output, nil
}

func runTerraform(ctx context.Context, binary, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}
