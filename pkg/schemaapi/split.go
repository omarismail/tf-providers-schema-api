package schemaapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const jsonContentType = "application/json; charset=utf-8"
const defaultCacheControl = "public, max-age=3600"

type mapCategory struct {
	Field string
	Kind  string
	Path  string
}

type singletonCategory struct {
	Field string
	Kind  string
	Path  string
}

var knownMapCategories = []mapCategory{
	{Field: "resource_schemas", Kind: "resource", Path: "resources"},
	{Field: "data_source_schemas", Kind: "data-source", Path: "data-sources"},
	{Field: "ephemeral_resource_schemas", Kind: "ephemeral-resource", Path: "ephemeral-resources"},
	{Field: "functions", Kind: "function", Path: "functions"},
}

var knownSingletonCategories = []singletonCategory{
	{Field: "provider", Kind: "provider", Path: "provider.json"},
	{Field: "provider_meta_schema", Kind: "provider-meta", Path: "provider-meta.json"},
}

type terraformSchemaRoot struct {
	FormatVersion   string                                `json:"format_version"`
	ProviderSchemas map[string]map[string]json.RawMessage `json:"provider_schemas"`
}

// BuildObjects splits one Terraform provider schema JSON document into the
// static JSON objects served by the API.
func BuildObjects(raw []byte, providerSource, version, prefix string, generatedAt time.Time) ([]Object, error) {
	if generatedAt.IsZero() {
		generatedAt = time.Now().UTC()
	}
	generatedAt = generatedAt.UTC()

	normalizedSource, err := NormalizeProviderSource(providerSource)
	if err != nil {
		return nil, err
	}
	if err := validateVersion(version); err != nil {
		return nil, err
	}

	var root terraformSchemaRoot
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("parse Terraform schema JSON: %w", err)
	}
	if len(root.ProviderSchemas) == 0 {
		return nil, fmt.Errorf("Terraform schema JSON does not contain provider_schemas")
	}

	providerSchema, ok := root.ProviderSchemas[normalizedSource]
	if !ok {
		available := make([]string, 0, len(root.ProviderSchemas))
		for source := range root.ProviderSchemas {
			available = append(available, source)
		}
		sort.Strings(available)
		return nil, fmt.Errorf("provider %q not found in schema JSON; available providers: %s", normalizedSource, strings.Join(available, ", "))
	}

	basePrefix, err := providerVersionPrefix(prefix, normalizedSource, version)
	if err != nil {
		return nil, err
	}

	builder := objectBuilder{
		basePrefix:     basePrefix,
		providerSource: normalizedSource,
		version:        version,
		formatVersion:  root.FormatVersion,
		generatedAt:    generatedAt,
	}

	var objects []Object
	var indexObjects []IndexObject
	var categories []IndexCategory
	seenFields := map[string]bool{}

	fullMeta := builder.metadata("full", "", "$")
	fullBody, err := marshalEnvelope(fullMeta, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	objects = append(objects, Object{
		Key:          basePrefix + "/full.json",
		ContentType:  jsonContentType,
		CacheControl: defaultCacheControl,
		Body:         fullBody,
	})
	indexObjects = append(indexObjects, builder.indexObject("full", "", "full.json", "$"))

	for _, category := range knownSingletonCategories {
		seenFields[category.Field] = true
		rawSchema, ok := providerSchema[category.Field]
		if !ok || isEmptyJSON(rawSchema) {
			categories = append(categories, IndexCategory{Kind: category.Kind, Field: category.Field, Path: category.Path, Count: 0})
			continue
		}
		sourcePath := providerSchemaPath(normalizedSource, category.Field, "")
		meta := builder.metadata(category.Kind, "", sourcePath)
		body, err := marshalEnvelope(meta, json.RawMessage(rawSchema))
		if err != nil {
			return nil, err
		}
		objects = append(objects, Object{
			Key:          basePrefix + "/" + category.Path,
			ContentType:  jsonContentType,
			CacheControl: defaultCacheControl,
			Body:         body,
		})
		categories = append(categories, IndexCategory{Kind: category.Kind, Field: category.Field, Path: category.Path, Count: 1})
		indexObjects = append(indexObjects, builder.indexObject(category.Kind, "", category.Path, sourcePath))
	}

	for _, category := range knownMapCategories {
		seenFields[category.Field] = true
		rawMap, ok := providerSchema[category.Field]
		if !ok || isEmptyJSON(rawMap) {
			categories = append(categories, IndexCategory{Kind: category.Kind, Field: category.Field, Path: category.Path + "/", Count: 0})
			continue
		}
		added, nextObjects, nextIndex, err := builder.objectsForMapCategory(category.Field, category.Kind, category.Path, rawMap)
		if err != nil {
			return nil, err
		}
		objects = append(objects, nextObjects...)
		indexObjects = append(indexObjects, nextIndex...)
		categories = append(categories, IndexCategory{Kind: category.Kind, Field: category.Field, Path: category.Path + "/", Count: added})
	}

	unknownFields := make([]string, 0)
	for field := range providerSchema {
		if !seenFields[field] {
			unknownFields = append(unknownFields, field)
		}
	}
	sort.Strings(unknownFields)

	for _, field := range unknownFields {
		rawField := providerSchema[field]
		if isEmptyJSON(rawField) {
			continue
		}
		if looksLikeObjectMap(rawField) {
			path := "categories/" + fieldPathElement(field)
			kind := fieldPathElement(strings.TrimSuffix(field, "_schemas"))
			added, nextObjects, nextIndex, err := builder.objectsForMapCategory(field, kind, path, rawField)
			if err != nil {
				return nil, err
			}
			objects = append(objects, nextObjects...)
			indexObjects = append(indexObjects, nextIndex...)
			categories = append(categories, IndexCategory{Kind: kind, Field: field, Path: path + "/", Count: added})
			continue
		}

		path := "categories/" + fieldPathElement(field) + ".json"
		kind := fieldPathElement(field)
		sourcePath := providerSchemaPath(normalizedSource, field, "")
		meta := builder.metadata(kind, "", sourcePath)
		body, err := marshalEnvelope(meta, json.RawMessage(rawField))
		if err != nil {
			return nil, err
		}
		objects = append(objects, Object{
			Key:          basePrefix + "/" + path,
			ContentType:  jsonContentType,
			CacheControl: defaultCacheControl,
			Body:         body,
		})
		indexObjects = append(indexObjects, builder.indexObject(kind, "", path, sourcePath))
		categories = append(categories, IndexCategory{Kind: kind, Field: field, Path: path, Count: 1})
	}

	sort.Slice(objects, func(i, j int) bool {
		return objects[i].Key < objects[j].Key
	})
	sort.Slice(indexObjects, func(i, j int) bool {
		return indexObjects[i].Key < indexObjects[j].Key
	})
	sort.Slice(categories, func(i, j int) bool {
		return categories[i].Field < categories[j].Field
	})

	indexSchema := IndexSchema{
		ProviderSource:         normalizedSource,
		ProviderVersion:        version,
		TerraformFormatVersion: root.FormatVersion,
		Categories:             categories,
		Objects:                indexObjects,
	}
	indexMeta := builder.metadata("index", "", `$.provider_schemas["`+normalizedSource+`"]`)
	indexBody, err := marshalEnvelope(indexMeta, indexSchema)
	if err != nil {
		return nil, err
	}
	objects = append(objects, Object{
		Key:          basePrefix + "/index.json",
		ContentType:  jsonContentType,
		CacheControl: defaultCacheControl,
		Body:         indexBody,
	})

	sort.Slice(objects, func(i, j int) bool {
		return objects[i].Key < objects[j].Key
	})
	return objects, nil
}

type objectBuilder struct {
	basePrefix     string
	providerSource string
	version        string
	formatVersion  string
	generatedAt    time.Time
}

func (b objectBuilder) objectsForMapCategory(field, kind, path string, rawMap json.RawMessage) (int, []Object, []IndexObject, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(rawMap, &entries); err != nil {
		return 0, nil, nil, fmt.Errorf("parse %s: %w", field, err)
	}

	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)

	objects := make([]Object, 0, len(names))
	indexObjects := make([]IndexObject, 0, len(names))
	for _, name := range names {
		if err := validateObjectName(name); err != nil {
			return 0, nil, nil, err
		}
		sourcePath := providerSchemaPath(b.providerSource, field, name)
		relativePath := path + "/" + name + ".json"
		meta := b.metadata(kind, name, sourcePath)
		body, err := marshalEnvelope(meta, json.RawMessage(entries[name]))
		if err != nil {
			return 0, nil, nil, err
		}
		objects = append(objects, Object{
			Key:          b.basePrefix + "/" + relativePath,
			ContentType:  jsonContentType,
			CacheControl: defaultCacheControl,
			Body:         body,
		})
		indexObjects = append(indexObjects, b.indexObject(kind, name, relativePath, sourcePath))
	}
	return len(names), objects, indexObjects, nil
}

func (b objectBuilder) metadata(kind, objectType, sourcePath string) Metadata {
	return Metadata{
		ProviderSource:         b.providerSource,
		ProviderVersion:        b.version,
		Kind:                   kind,
		Type:                   objectType,
		SourceSchemaPath:       sourcePath,
		TerraformFormatVersion: b.formatVersion,
		GeneratedAt:            b.generatedAt,
	}
}

func (b objectBuilder) indexObject(kind, objectType, relativePath, sourcePath string) IndexObject {
	return IndexObject{
		Kind:             kind,
		Type:             objectType,
		Key:              b.basePrefix + "/" + relativePath,
		Path:             "/" + b.basePrefix + "/" + relativePath,
		SourceSchemaPath: sourcePath,
	}
}

func marshalEnvelope(meta Metadata, schema any) ([]byte, error) {
	out, err := json.MarshalIndent(envelope{
		Metadata: meta,
		Schema:   schema,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	return out, nil
}

func isEmptyJSON(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}"))
}

func looksLikeObjectMap(raw json.RawMessage) bool {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil || len(values) == 0 {
		return false
	}
	for _, value := range values {
		trimmed := bytes.TrimSpace(value)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			return false
		}
	}
	return true
}

func providerSchemaPath(providerSource, field, objectType string) string {
	if objectType == "" {
		return `$.provider_schemas["` + providerSource + `"].` + field
	}
	return `$.provider_schemas["` + providerSource + `"].` + field + `["` + objectType + `"]`
}
