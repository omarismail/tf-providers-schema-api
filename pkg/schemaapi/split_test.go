package schemaapi

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestBuildObjectsSplitsProviderSchema(t *testing.T) {
	generatedAt := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	objects, err := BuildObjects([]byte(sampleSchemaJSON), "hashicorp/test", "1.2.3", "v1", generatedAt)
	if err != nil {
		t.Fatalf("BuildObjects() error = %v", err)
	}

	keys := objectKeys(objects)
	expectedKeys := []string{
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/categories/action-schemas/test_action.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/categories/notes.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/data-sources/test_data.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/full.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/functions/test_func.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/index.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/provider-meta.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/provider.json",
		"v1/providers/registry.terraform.io/hashicorp/test/1.2.3/resources/test_resource.json",
	}
	if !slices.Equal(keys, expectedKeys) {
		t.Fatalf("keys = %#v, want %#v", keys, expectedKeys)
	}

	resourceObject := findObject(t, objects, "v1/providers/registry.terraform.io/hashicorp/test/1.2.3/resources/test_resource.json")
	var resourceDoc envelope
	if err := json.Unmarshal(resourceObject.Body, &resourceDoc); err != nil {
		t.Fatalf("resource object JSON: %v", err)
	}
	if resourceDoc.Metadata.ProviderSource != "registry.terraform.io/hashicorp/test" {
		t.Fatalf("provider source = %q", resourceDoc.Metadata.ProviderSource)
	}
	if resourceDoc.Metadata.ProviderVersion != "1.2.3" {
		t.Fatalf("provider version = %q", resourceDoc.Metadata.ProviderVersion)
	}
	if resourceDoc.Metadata.Kind != "resource" {
		t.Fatalf("kind = %q", resourceDoc.Metadata.Kind)
	}
	if resourceDoc.Metadata.Type != "test_resource" {
		t.Fatalf("type = %q", resourceDoc.Metadata.Type)
	}
	if resourceDoc.Metadata.SourceSchemaPath != `$.provider_schemas["registry.terraform.io/hashicorp/test"].resource_schemas["test_resource"]` {
		t.Fatalf("source schema path = %q", resourceDoc.Metadata.SourceSchemaPath)
	}
	if !resourceDoc.Metadata.GeneratedAt.Equal(generatedAt) {
		t.Fatalf("generated_at = %s", resourceDoc.Metadata.GeneratedAt)
	}

	indexObject := findObject(t, objects, "v1/providers/registry.terraform.io/hashicorp/test/1.2.3/index.json")
	var indexDoc struct {
		Metadata Metadata    `json:"metadata"`
		Schema   IndexSchema `json:"schema"`
	}
	if err := json.Unmarshal(indexObject.Body, &indexDoc); err != nil {
		t.Fatalf("index object JSON: %v", err)
	}
	if indexDoc.Metadata.Kind != "index" {
		t.Fatalf("index kind = %q", indexDoc.Metadata.Kind)
	}
	if len(indexDoc.Schema.Objects) != len(expectedKeys)-1 {
		t.Fatalf("index object count = %d, want %d", len(indexDoc.Schema.Objects), len(expectedKeys)-1)
	}
	assertCategoryCount(t, indexDoc.Schema.Categories, "ephemeral_resource_schemas", 0)
	assertCategoryCount(t, indexDoc.Schema.Categories, "resource_schemas", 1)
	assertCategoryCount(t, indexDoc.Schema.Categories, "action_schemas", 1)
}

func TestBuildObjectsRejectsMissingProvider(t *testing.T) {
	_, err := BuildObjects([]byte(sampleSchemaJSON), "hashicorp/missing", "1.2.3", "v1", time.Now())
	if err == nil {
		t.Fatal("BuildObjects() error = nil, want missing provider error")
	}
}

func TestNormalizeProviderSource(t *testing.T) {
	tests := map[string]string{
		"hashicorp/aws":                          "registry.terraform.io/hashicorp/aws",
		"registry.terraform.io/hashicorp/random": "registry.terraform.io/hashicorp/random",
		"Example.COM/NameSpace/Thing":            "example.com/namespace/thing",
	}
	for input, want := range tests {
		got, err := NormalizeProviderSource(input)
		if err != nil {
			t.Fatalf("NormalizeProviderSource(%q) error = %v", input, err)
		}
		if got != want {
			t.Fatalf("NormalizeProviderSource(%q) = %q, want %q", input, got, want)
		}
	}
}

func objectKeys(objects []Object) []string {
	keys := make([]string, 0, len(objects))
	for _, object := range objects {
		keys = append(keys, object.Key)
	}
	return keys
}

func findObject(t *testing.T, objects []Object, key string) Object {
	t.Helper()
	for _, object := range objects {
		if object.Key == key {
			return object
		}
	}
	t.Fatalf("object %s not found", key)
	return Object{}
}

func assertCategoryCount(t *testing.T, categories []IndexCategory, field string, want int) {
	t.Helper()
	for _, category := range categories {
		if category.Field == field {
			if category.Count != want {
				t.Fatalf("%s count = %d, want %d", field, category.Count, want)
			}
			return
		}
	}
	t.Fatalf("category %s not found", field)
}

const sampleSchemaJSON = `{
  "format_version": "1.0",
  "provider_schemas": {
    "registry.terraform.io/hashicorp/test": {
      "provider": {
        "version": 0,
        "block": {
          "attributes": {
            "region": {
              "type": "string",
              "optional": true
            }
          }
        }
      },
      "provider_meta_schema": {
        "version": 0,
        "block": {}
      },
      "resource_schemas": {
        "test_resource": {
          "version": 0,
          "block": {
            "attributes": {
              "name": {
                "type": "string",
                "required": true
              }
            }
          }
        }
      },
      "data_source_schemas": {
        "test_data": {
          "version": 0,
          "block": {}
        }
      },
      "ephemeral_resource_schemas": {},
      "functions": {
        "test_func": {
          "description": "test function"
        }
      },
      "action_schemas": {
        "test_action": {
          "version": 0,
          "block": {}
        }
      },
      "notes": [
        "unknown singleton category"
      ]
    }
  }
}`
