package config

import "testing"

func TestAutocertStorage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cfg   Autocert
		valid bool
	}{
		{"local", Autocert{CacheDir: "/var/lib/sakurajima/acme"}, true},
		{"s3", Autocert{S3Bucket: "bucket", S3Prefix: "test"}, true},
		{"neither", Autocert{}, false},
		{"both", Autocert{CacheDir: "/tmp/test", S3Bucket: "bucket"}, false},
		{"relative", Autocert{CacheDir: "relative"}, false},
		{"unused prefix", Autocert{CacheDir: "/tmp/test", S3Prefix: "test"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Valid(); (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
}
