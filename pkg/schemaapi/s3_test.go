package schemaapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCanonicalHeadersUsesRequestHost(t *testing.T) {
	req, err := http.NewRequest(http.MethodPut, "https://bucket.s3.us-east-1.amazonaws.com/key", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Amz-Date", "20260526T120000Z")
	req.Header.Set("X-Amz-Content-Sha256", sha256Hex(nil))

	signedHeaders, headers := canonicalHeaders(req.Header, requestHost(req))
	if signedHeaders != "host;x-amz-content-sha256;x-amz-date" {
		t.Fatalf("signed headers = %q", signedHeaders)
	}
	if !strings.Contains(headers, "host:bucket.s3.us-east-1.amazonaws.com\n") {
		t.Fatalf("canonical headers missing host: %q", headers)
	}
}

func TestS3UploaderPutObjectWithEndpointURL(t *testing.T) {
	var gotPath string
	var gotContentType string
	var gotBody string
	var gotAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		gotAuthorization = r.Header.Get("Authorization")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		gotBody = string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	uploader := S3Uploader{
		Bucket:      "schema-bucket",
		Region:      "us-east-1",
		EndpointURL: server.URL,
		Credentials: AWSCredentials{
			AccessKeyID:     "AKIDEXAMPLE",
			SecretAccessKey: "secret",
		},
		Now: func() time.Time {
			return time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
		},
	}
	err := uploader.PutObject(context.Background(), Object{
		Key:         "v1/providers/registry.terraform.io/hashicorp/random/3.6.2/index.json",
		ContentType: jsonContentType,
		Body:        []byte(`{"ok":true}`),
	})
	if err != nil {
		t.Fatalf("PutObject() error = %v", err)
	}
	if gotPath != "/schema-bucket/v1/providers/registry.terraform.io/hashicorp/random/3.6.2/index.json" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotContentType != jsonContentType {
		t.Fatalf("content type = %q", gotContentType)
	}
	if gotBody != `{"ok":true}` {
		t.Fatalf("body = %q", gotBody)
	}
	if !strings.HasPrefix(gotAuthorization, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20260526/us-east-1/s3/aws4_request") {
		t.Fatalf("authorization = %q", gotAuthorization)
	}
}
