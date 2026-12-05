package s3

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// The "GET Object" example of the AWS Signature Version 4 documentation
// (examplebucket, test.txt, a Range header): our signature must match it.
func TestSignatureMatchesTheAWSExample(t *testing.T) {
	c := &Client{Region: "us-east-1", AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	request, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	request.Header.Set("Range", "bytes=0-9")
	c.sign(request, nil, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, " +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := request.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization =\n%s\nwant\n%s", got, want)
	}
}

func TestCanonicalPathEncodesEachSegment(t *testing.T) {
	if got := canonicalPath("/bucket/products/seller 1/a+b.webp"); got != "/bucket/products/seller%201/a%2Bb.webp" {
		t.Fatalf("canonicalPath = %q", got)
	}
}

// Against a real S3-compatible server when S3_TEST_ENDPOINT is set (the
// Compose stack's SeaweedFS): create the bucket, put, get and delete.
func TestAgainstServer(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT is not set")
	}
	parsed, _ := url.Parse(endpoint)
	c := &Client{Endpoint: parsed, Region: "us-east-1", Bucket: "s3-client-test",
		AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("S3_TEST_SECRET_KEY"), HTTP: http.DefaultClient}
	ctx := context.Background()
	if err := c.EnsureBucket(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureBucket(ctx); err != nil {
		t.Fatalf("second EnsureBucket: %v", err)
	}
	key := "products/test seller/photo.webp"
	if err := c.Put(ctx, key, "image/webp", []byte("RIFF....WEBP")); err != nil {
		t.Fatal(err)
	}
	response, err := c.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "RIFF....WEBP" || !strings.HasPrefix(response.Header.Get("Content-Type"), "image/webp") {
		t.Fatalf("got %q (%s)", body, response.Header.Get("Content-Type"))
	}
	if err := c.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, key); err != ErrNotFound {
		t.Fatalf("Get after Delete: %v, want ErrNotFound", err)
	}
}
