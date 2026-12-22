package config

import (
	"fmt"
	"net/http"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

type Autocert struct {
	CacheDir         string
	S3Bucket         string
	S3Prefix         string
	Email            string
	DirectoryURL     string
	HTTPRedirectCode int
}

var autocertSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "cache_dir"},
		{Name: "s3_bucket"},
		{Name: "s3_prefix"},
		{Name: "email"},
		{Name: "directory_url"},
		{Name: "http_redirect_code"},
	},
}

func decodeAutocert(block *hcl.Block) (Autocert, hcl.Diagnostics) {
	var result Autocert
	content, diags := block.Body.Content(autocertSchema)

	// An omitted attribute can participate in defaulting. A failed one cannot.
	decode := func(name string, dst any) bool {
		attr := content.Attributes[name]
		if attr == nil {
			return true
		}
		d := gohcl.DecodeExpression(attr.Expr, nil, dst)
		diags = append(diags, d...)
		return !d.HasErrors()
	}

	cacheOK := decode("cache_dir", &result.CacheDir)
	bucketOK := decode("s3_bucket", &result.S3Bucket)
	prefixOK := decode("s3_prefix", &result.S3Prefix)
	decode("email", &result.Email)
	decode("directory_url", &result.DirectoryURL)
	redirectOK := decode("http_redirect_code", &result.HTTPRedirectCode)

	if cacheOK && bucketOK {
		switch {
		case result.CacheDir == "" && result.S3Bucket == "":
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Missing autocert storage",
				Detail:   "Set cache_dir or s3_bucket to store certificates.",
				Subject:  block.Body.MissingItemRange().Ptr(),
			})
		case result.CacheDir != "" && result.S3Bucket != "":
			attr := content.Attributes["s3_bucket"]
			if cache := content.Attributes["cache_dir"]; cache.Range.Start.Byte > attr.Range.Start.Byte {
				attr = cache
			}
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Conflicting autocert storage",
				Detail:   "Set only one of cache_dir and s3_bucket.",
				Subject:  attr.Range.Ptr(),
			})
		}
	}

	if cacheOK && result.CacheDir != "" && !filepath.IsAbs(result.CacheDir) {
		attr := content.Attributes["cache_dir"]
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Invalid cache directory",
			Detail:   "cache_dir must be an absolute path.",
			Subject:  attr.Expr.Range().Ptr(),
			Context:  attr.Range.Ptr(),
		})
	}
	if prefixOK && bucketOK && result.S3Prefix != "" && result.S3Bucket == "" {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Missing S3 bucket",
			Detail:   "Set s3_bucket to use s3_prefix.",
			Subject:  content.Attributes["s3_prefix"].Range.Ptr(),
		})
	}
	if redirectOK {
		switch result.HTTPRedirectCode {
		case 0:
			result.HTTPRedirectCode = http.StatusMovedPermanently
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		default:
			attr := content.Attributes["http_redirect_code"]
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Invalid HTTP redirect code",
				Detail:   fmt.Sprintf("HTTP status %d is unsupported. Use 301, 302, 303, 307, or 308.", result.HTTPRedirectCode),
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
		}
	}
	return result, diags
}
