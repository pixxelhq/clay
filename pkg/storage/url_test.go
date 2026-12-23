package storage

import (
	"path/filepath"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func s3ClientConfig(t *testing.T, provider Provider) *aws.Config {
	t.Helper()
	s3Provider, ok := provider.(*S3Provider)
	require.True(t, ok, "provider is %T, want *S3Provider", provider)
	client, ok := s3Provider.client.(*s3.S3)
	require.True(t, ok, "client is %T, want *s3.S3", s3Provider.client)
	return &client.Config
}

func TestProviderFromURL_Forms(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL", "")
	tests := []struct {
		url        string
		wantBucket string
		wantPrefix string
		wantRegion string
	}{
		{"s3://my-bucket/my-block/v1/", "my-bucket", "my-block/v1/", ""},
		{"s3://my-bucket/my-block/v1/file.ext", "my-bucket", "my-block/v1/file.ext", ""},
		{"s3://my-bucket", "my-bucket", "", ""},
		{"S3://my.dotted.bucket/prefix", "my.dotted.bucket", "prefix", ""},
		{"https://my-bucket.s3.us-east-1.amazonaws.com/my-block/v1/", "my-bucket", "my-block/v1/", "us-east-1"},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			provider, prefix, err := ProviderFromURL(tt.url)
			require.NoError(t, err)
			assert.Equal(t, tt.wantBucket, provider.(*S3Provider).bucket)
			assert.Equal(t, tt.wantPrefix, prefix)
			if tt.wantRegion != "" {
				assert.Equal(t, tt.wantRegion, aws.StringValue(s3ClientConfig(t, provider).Region))
			}
		})
	}
}

func TestProviderFromURL_S3UsesTheEndpointFromTheEnvironment(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL", "http://localhost:9000")

	provider, _, err := ProviderFromURL("s3://my-bucket/prefix")
	require.NoError(t, err)

	cfg := s3ClientConfig(t, provider)
	assert.Equal(t, "http://localhost:9000", aws.StringValue(cfg.Endpoint))
	assert.True(t, aws.BoolValue(cfg.S3ForcePathStyle))
}

func withoutARegion(t *testing.T) {
	t.Helper()
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))
}

func TestProviderFromURL_S3WithAnEndpointAndNoRegionUsesUSEast1(t *testing.T) {
	withoutARegion(t)
	t.Setenv("AWS_ENDPOINT_URL", "http://localhost:9000")

	provider, _, err := ProviderFromURL("s3://my-bucket/prefix")
	require.NoError(t, err)

	assert.Equal(t, "us-east-1", aws.StringValue(s3ClientConfig(t, provider).Region))
}

func TestProviderFromURL_S3WithAnEndpointKeepsTheRegionFromTheEnvironment(t *testing.T) {
	withoutARegion(t)
	t.Setenv("AWS_ENDPOINT_URL", "http://localhost:9000")
	t.Setenv("AWS_REGION", "eu-west-1")

	provider, _, err := ProviderFromURL("s3://my-bucket/prefix")
	require.NoError(t, err)

	assert.Equal(t, "eu-west-1", aws.StringValue(s3ClientConfig(t, provider).Region))
}

func TestProviderFromURL_S3WithoutAnEndpointSetsNoRegion(t *testing.T) {
	withoutARegion(t)
	t.Setenv("AWS_ENDPOINT_URL", "")

	provider, _, err := ProviderFromURL("s3://my-bucket/prefix")
	require.NoError(t, err)

	assert.Empty(t, aws.StringValue(s3ClientConfig(t, provider).Region))
}

func TestProviderFromURL_S3WithoutAnEndpointUsesAWS(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL", "")

	provider, _, err := ProviderFromURL("s3://my-bucket/prefix")
	require.NoError(t, err)

	cfg := s3ClientConfig(t, provider)
	assert.Empty(t, aws.StringValue(cfg.Endpoint))
	assert.False(t, aws.BoolValue(cfg.S3ForcePathStyle))
}

func TestProviderFromURL_HTTPSIgnoresTheEndpointFromTheEnvironment(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL", "http://localhost:9000")

	provider, _, err := ProviderFromURL("https://my-bucket.s3.us-east-1.amazonaws.com/prefix")
	require.NoError(t, err)

	assert.Empty(t, aws.StringValue(s3ClientConfig(t, provider).Endpoint))
}

func TestProviderFromURL_Errors(t *testing.T) {
	tests := []struct {
		url     string
		wantErr string
	}{
		{"s3:///prefix", "has no bucket"},
		{"s3://my-bucket/prefix?versionId=1", "must not include a query string"},
		{"s3://my-bucket/prefix#frag", "must not include a fragment"},
		{"https://my-bucket.s3.us-east-1.amazonaws.com/prefix?x=1", "must not include a query string"},
		{"https://example.com/prefix", "unsupported storage URL host"},
		{"gs://my-bucket/prefix", `unsupported storage URL scheme "gs" (expected s3 or https)`},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			_, _, err := ProviderFromURL(tt.url)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}
