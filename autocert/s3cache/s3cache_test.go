package s3cache

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"golang.org/x/crypto/acme/autocert"
)

func TestGetCacheMiss(t *testing.T) {
	for _, tc := range []struct {
		code    string
		status  int
		missing bool
	}{
		{"NoSuchKey", 404, true}, {"AccessDenied", 403, false}, {"NoSuchBucket", 404, false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, "<Error><Code>%s</Code></Error>", tc.code)
			}))
			defer srv.Close()
			cache := impl{bucket: "example", cli: s3.New(s3.Options{BaseEndpoint: aws.String(srv.URL), Region: "us-east-1", UsePathStyle: true, Credentials: aws.AnonymousCredentials{}})}
			_, err := cache.Get(t.Context(), "example.org")
			if err == nil || (err == autocert.ErrCacheMiss) != tc.missing {
				t.Fatalf("Get error: %v", err)
			}
		})
	}
}
