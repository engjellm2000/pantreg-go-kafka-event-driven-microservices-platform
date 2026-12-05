// Package s3 is a small client for S3-compatible object storage (Amazon S3,
// Cloudflare R2, SeaweedFS locally): put, get, delete and create the bucket,
// signed with AWS Signature Version 4. Addresses are path-style
// (endpoint/bucket/key), which every one of those accepts. No SDK: the four
// calls the media store needs are a few dozen lines of the standard library.
package s3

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

// Client talks to one bucket.
type Client struct {
	Endpoint  *url.URL // e.g. http://media-storage:8333 or https://<account>.r2.cloudflarestorage.com
	Region    string   // "us-east-1" for SeaweedFS, "auto" for R2
	Bucket    string
	AccessKey string
	SecretKey string
	HTTP      *http.Client
	now       func() time.Time
}

// ErrNotFound is returned by Get and Delete for a missing object.
var ErrNotFound = errors.New("s3: object not found")

// FromEnv reads S3_ENDPOINT, S3_REGION, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY.
func FromEnv() (*Client, error) {
	endpoint, err := url.Parse(strings.TrimRight(os.Getenv("S3_ENDPOINT"), "/"))
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" {
		return nil, fmt.Errorf("S3_ENDPOINT must be an http(s) URL")
	}
	c := &Client{
		Endpoint: endpoint, Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"),
		AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"),
		HTTP: &http.Client{Timeout: 30 * time.Second},
	}
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	if c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, fmt.Errorf("S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	return c, nil
}

// EnsureBucket creates the bucket unless it exists.
func (c *Client) EnsureBucket(ctx context.Context) error {
	response, err := c.do(ctx, http.MethodHead, "", nil, nil)
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	response, err = c.do(ctx, http.MethodPut, "", nil, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusConflict {
		return statusError("create bucket", response)
	}
	return nil
}

// Put stores body under key.
func (c *Client) Put(ctx context.Context, key, contentType string, body []byte) error {
	response, err := c.do(ctx, http.MethodPut, key, body, http.Header{"Content-Type": {contentType}})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return statusError("put", response)
	}
	return nil
}

// Get returns the object; the caller closes its Body. ErrNotFound when missing.
func (c *Client) Get(ctx context.Context, key string) (*http.Response, error) {
	response, err := c.do(ctx, http.MethodGet, key, nil, nil)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotFound {
		response.Body.Close()
		return nil, ErrNotFound
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		return nil, statusError("get", response)
	}
	return response, nil
}

// Delete removes the object; deleting a missing one is not an error.
func (c *Client) Delete(ctx context.Context, key string) error {
	response, err := c.do(ctx, http.MethodDelete, key, nil, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent && response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNotFound {
		return statusError("delete", response)
	}
	return nil
}

func statusError(operation string, response *http.Response) error {
	detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
	return fmt.Errorf("s3 %s: %s %s", operation, response.Status, strings.TrimSpace(string(detail)))
}

func (c *Client) do(ctx context.Context, method, key string, body []byte, header http.Header) (*http.Response, error) {
	target := *c.Endpoint
	target.Path = c.Endpoint.Path + "/" + c.Bucket
	if key != "" {
		target.Path += "/" + key
	}
	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		request.Header[name] = values
	}
	request.ContentLength = int64(len(body))
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	c.sign(request, body, now().UTC())
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return httpClient.Do(request)
}

// sign adds AWS Signature Version 4 headers for service "s3".
func (c *Client) sign(request *http.Request, body []byte, at time.Time) {
	amzDate := at.Format("20060102T150405Z")
	day := at.Format("20060102")
	payloadHash := sha256Hex(body)
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)

	names := []string{"host"}
	values := map[string]string{"host": request.URL.Host}
	for name, value := range request.Header {
		lower := strings.ToLower(name)
		if lower == "authorization" || lower == "user-agent" {
			continue
		}
		names = append(names, lower)
		values[lower] = strings.TrimSpace(strings.Join(value, ","))
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + values[name] + "\n")
	}
	signedHeaders := strings.Join(names, ";")
	canonicalRequest := strings.Join([]string{
		request.Method,
		canonicalPath(request.URL.Path),
		canonicalQuery(request.URL.Query()),
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := day + "/" + c.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	key := hmacSHA256([]byte("AWS4"+c.SecretKey), day)
	key = hmacSHA256(key, c.Region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(key, stringToSign))
	request.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.AccessKey+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+signature)
}

// canonicalPath URI-encodes each path segment the way SigV4 requires for S3.
func canonicalPath(path string) string {
	if path == "" {
		return "/"
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = uriEncode(segment)
	}
	return strings.Join(segments, "/")
}

func canonicalQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{}
	for _, key := range keys {
		for _, value := range values[key] {
			parts = append(parts, uriEncode(key)+"="+uriEncode(value))
		}
	}
	return strings.Join(parts, "&")
}

// uriEncode keeps only unreserved characters (A-Z a-z 0-9 - _ . ~).
func uriEncode(value string) string {
	var out strings.Builder
	for _, b := range []byte(value) {
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-' || b == '_' || b == '.' || b == '~' {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}
