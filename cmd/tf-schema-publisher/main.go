package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/omarismail/tf-provider-schemas-api/pkg/schemaapi"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageError()
	}

	switch args[0] {
	case "generate":
		return runGenerate(ctx, args[1:])
	case "publish":
		return runPublish(ctx, args[1:])
	case "publish-manifest":
		return runPublishManifest(ctx, args[1:])
	case "-h", "--help", "help":
		printUsage()
		return nil
	default:
		return usageError()
	}
}

type providerFlags struct {
	provider     string
	version      string
	prefix       string
	terraformBin string
	schemaFile   string
	generatedAt  string
}

func addProviderFlags(fs *flag.FlagSet, flags *providerFlags) {
	fs.StringVar(&flags.provider, "provider", "", "Terraform provider source address, such as hashicorp/aws")
	fs.StringVar(&flags.version, "version", "", "Terraform provider version")
	fs.StringVar(&flags.prefix, "prefix", schemaapi.DefaultPrefix, "S3 key prefix for API objects")
	fs.StringVar(&flags.terraformBin, "terraform-bin", "terraform", "Terraform CLI binary")
	fs.StringVar(&flags.schemaFile, "schema-file", "", "Read Terraform providers schema JSON from this file instead of running Terraform")
	fs.StringVar(&flags.generatedAt, "generated-at", "", "Override generation timestamp as RFC3339, mainly for reproducible tests")
}

func runGenerate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var pf providerFlags
	var outDir string
	addProviderFlags(fs, &pf)
	fs.StringVar(&outDir, "out", "dist/schema-api", "Directory to write generated API objects")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if outDir == "" {
		return errors.New("-out is required")
	}

	objects, err := buildObjects(ctx, pf)
	if err != nil {
		return err
	}
	if err := writeObjects(outDir, objects); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "wrote %d objects to %s\n", len(objects), outDir)
	return nil
}

func runPublish(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var pf providerFlags
	var bucket, region, endpointURL string
	addProviderFlags(fs, &pf)
	fs.StringVar(&bucket, "bucket", "", "S3 bucket name")
	fs.StringVar(&region, "region", defaultRegion(), "AWS region")
	fs.StringVar(&endpointURL, "endpoint-url", "", "Optional S3-compatible endpoint URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if bucket == "" {
		return errors.New("-bucket is required")
	}

	objects, err := buildObjects(ctx, pf)
	if err != nil {
		return err
	}
	if err := publishObjects(ctx, objects, bucket, region, endpointURL); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "published %d objects to s3://%s\n", len(objects), bucket)
	return nil
}

func runPublishManifest(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("publish-manifest", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var manifestPath, bucket, region, prefix, terraformBin, endpointURL string
	fs.StringVar(&manifestPath, "manifest", "providers.manifest.json", "Provider manifest JSON path")
	fs.StringVar(&bucket, "bucket", "", "S3 bucket name")
	fs.StringVar(&region, "region", defaultRegion(), "AWS region")
	fs.StringVar(&prefix, "prefix", "", "Override manifest API prefix")
	fs.StringVar(&terraformBin, "terraform-bin", "terraform", "Terraform CLI binary")
	fs.StringVar(&endpointURL, "endpoint-url", "", "Optional S3-compatible endpoint URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if bucket == "" {
		return errors.New("-bucket is required")
	}

	manifest, err := schemaapi.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	if prefix == "" {
		prefix = manifest.Prefix
	}

	total := 0
	for _, provider := range manifest.Providers {
		pf := providerFlags{
			provider:     provider.Source,
			version:      provider.Version,
			prefix:       prefix,
			terraformBin: terraformBin,
		}
		objects, err := buildObjects(ctx, pf)
		if err != nil {
			return fmt.Errorf("%s %s: %w", provider.Source, provider.Version, err)
		}
		if err := publishObjects(ctx, objects, bucket, region, endpointURL); err != nil {
			return fmt.Errorf("%s %s: %w", provider.Source, provider.Version, err)
		}
		total += len(objects)
		fmt.Fprintf(os.Stdout, "published %s %s (%d objects)\n", provider.Source, provider.Version, len(objects))
	}
	fmt.Fprintf(os.Stdout, "published %d objects from %s to s3://%s\n", total, manifestPath, bucket)
	return nil
}

func buildObjects(ctx context.Context, pf providerFlags) ([]schemaapi.Object, error) {
	if pf.provider == "" {
		return nil, errors.New("-provider is required")
	}
	if pf.version == "" {
		return nil, errors.New("-version is required")
	}

	raw, err := loadSchema(ctx, pf)
	if err != nil {
		return nil, err
	}
	generatedAt, err := parseGeneratedAt(pf.generatedAt)
	if err != nil {
		return nil, err
	}
	return schemaapi.BuildObjects(raw, pf.provider, pf.version, pf.prefix, generatedAt)
}

func loadSchema(ctx context.Context, pf providerFlags) ([]byte, error) {
	if pf.schemaFile != "" {
		return os.ReadFile(pf.schemaFile)
	}
	fetcher := schemaapi.TerraformFetcher{Binary: pf.terraformBin}
	return fetcher.FetchProviderSchema(ctx, pf.provider, pf.version)
}

func parseGeneratedAt(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Now().UTC(), nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse -generated-at: %w", err)
	}
	return parsed.UTC(), nil
}

func writeObjects(root string, objects []schemaapi.Object) error {
	for _, object := range objects {
		path := filepath.Join(root, filepath.FromSlash(object.Key))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, object.Body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func publishObjects(ctx context.Context, objects []schemaapi.Object, bucket, region, endpointURL string) error {
	if region == "" {
		return errors.New("AWS region is required through -region, AWS_REGION, or AWS_DEFAULT_REGION")
	}
	creds, err := schemaapi.CredentialsFromEnv()
	if err != nil {
		return err
	}
	uploader := schemaapi.S3Uploader{
		Bucket:      bucket,
		Region:      region,
		EndpointURL: endpointURL,
		Credentials: creds,
	}
	return schemaapi.UploadObjects(ctx, uploader, objects)
}

func defaultRegion() string {
	if value := os.Getenv("AWS_REGION"); value != "" {
		return value
	}
	return os.Getenv("AWS_DEFAULT_REGION")
}

func usageError() error {
	printUsage()
	return errors.New("expected one of: generate, publish, publish-manifest")
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage:
  tf-schema-publisher generate -provider hashicorp/random -version 3.6.2 -out dist/schema-api
  tf-schema-publisher publish -provider hashicorp/random -version 3.6.2 -bucket BUCKET -region us-east-1
  tf-schema-publisher publish-manifest -manifest providers.manifest.json -bucket BUCKET -region us-east-1

Commands:
  generate          Fetch or read a Terraform provider schema and write static API JSON objects locally.
  publish           Fetch or read one provider schema and upload the generated objects to S3.
  publish-manifest  Publish every provider/version pair listed in the repo manifest.`)
}
