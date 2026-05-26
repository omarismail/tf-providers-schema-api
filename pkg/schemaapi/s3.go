package schemaapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

type AWSCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

func CredentialsFromEnv() (AWSCredentials, error) {
	creds := AWSCredentials{
		AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		SessionToken:    os.Getenv("AWS_SESSION_TOKEN"),
	}
	if creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
		return AWSCredentials{}, errors.New("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required for publishing")
	}
	return creds, nil
}

type S3Uploader struct {
	Bucket      string
	Region      string
	EndpointURL string
	Credentials AWSCredentials
	Client      *http.Client
	Now         func() time.Time
}

func (u S3Uploader) PutObject(ctx context.Context, object Object) error {
	if strings.TrimSpace(u.Bucket) == "" {
		return errors.New("S3 bucket is required")
	}
	if strings.TrimSpace(u.Region) == "" {
		return errors.New("AWS region is required")
	}
	if u.Credentials.AccessKeyID == "" || u.Credentials.SecretAccessKey == "" {
		return errors.New("AWS credentials are required")
	}
	if object.Key == "" {
		return errors.New("object key is required")
	}
	client := u.Client
	if client == nil {
		client = http.DefaultClient
	}
	now := time.Now().UTC()
	if u.Now != nil {
		now = u.Now().UTC()
	}

	requestURL, err := u.objectURL(object.Key)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, requestURL, bytes.NewReader(object.Body))
	if err != nil {
		return err
	}
	if object.ContentType != "" {
		req.Header.Set("Content-Type", object.ContentType)
	}
	if object.CacheControl != "" {
		req.Header.Set("Cache-Control", object.CacheControl)
	}
	req.Header.Set("X-Amz-Content-Sha256", sha256Hex(object.Body))
	req.Header.Set("X-Amz-Date", now.Format("20060102T150405Z"))
	if u.Credentials.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", u.Credentials.SessionToken)
	}

	signS3Request(req, u.Region, u.Credentials, now)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("put s3://%s/%s failed: %s: %s", u.Bucket, object.Key, resp.Status, strings.TrimSpace(string(body)))
}

func (u S3Uploader) objectURL(key string) (string, error) {
	escapedKey := escapeKey(key)
	if u.EndpointURL != "" {
		base, err := url.Parse(strings.TrimRight(u.EndpointURL, "/"))
		if err != nil {
			return "", fmt.Errorf("parse endpoint URL: %w", err)
		}
		base.Path = strings.TrimRight(base.Path, "/") + "/" + u.Bucket + "/" + escapedKey
		return base.String(), nil
	}
	return "https://" + u.Bucket + ".s3." + u.Region + ".amazonaws.com/" + escapedKey, nil
}

func UploadObjects(ctx context.Context, uploader S3Uploader, objects []Object) error {
	for _, object := range objects {
		if err := uploader.PutObject(ctx, object); err != nil {
			return err
		}
	}
	return nil
}

func signS3Request(req *http.Request, region string, creds AWSCredentials, now time.Time) {
	date := now.Format("20060102")
	scope := date + "/" + region + "/s3/aws4_request"

	signedHeaders, canonicalHeaders := canonicalHeaders(req.Header, requestHost(req))
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signedHeaders,
		req.Header.Get("X-Amz-Content-Sha256"),
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		now.Format("20060102T150405Z"),
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signature := hex.EncodeToString(hmacSHA256(signingKey(creds.SecretAccessKey, date, region), []byte(stringToSign)))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+creds.AccessKeyID+"/"+scope+", SignedHeaders="+signedHeaders+", Signature="+signature)
}

func requestHost(req *http.Request) string {
	if req.Host != "" {
		return req.Host
	}
	return req.URL.Host
}

func canonicalHeaders(headers http.Header, host string) (string, string) {
	lower := map[string]string{"host": host}
	for key, values := range headers {
		name := strings.ToLower(strings.TrimSpace(key))
		cleaned := make([]string, 0, len(values))
		for _, value := range values {
			cleaned = append(cleaned, strings.Join(strings.Fields(value), " "))
		}
		lower[name] = strings.Join(cleaned, ",")
	}

	names := make([]string, 0, len(lower))
	for name := range lower {
		names = append(names, name)
	}
	sort.Strings(names)

	var builder strings.Builder
	for _, name := range names {
		builder.WriteString(name)
		builder.WriteByte(':')
		builder.WriteString(lower[name])
		builder.WriteByte('\n')
	}
	return strings.Join(names, ";"), builder.String()
}

func signingKey(secret, date, region string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(date))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
