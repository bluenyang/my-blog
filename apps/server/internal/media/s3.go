package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Config는 S3 호환 저장소의 접속 정보다.
type S3Config struct {
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     string
}

// S3는 MinIO나 RustFS의 버킷 하나다.
type S3 struct {
	client *minio.Client
	bucket string
}

// OpenS3는 버킷이 있는지 확인하고 연다. 버킷은 공개 범위까지 정해 사람이 만들므로 없으면 만들지 않고 실패한다.
func OpenS3(ctx context.Context, cfg S3Config) (*S3, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, errors.New("open s3: invalid endpoint")
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:      credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:     endpoint.Scheme == "https",
		Region:     cfg.Region,
		MaxRetries: 3,
	})
	if err != nil {
		return nil, fmt.Errorf("open s3: %w", err)
	}
	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("open s3 bucket %q: %w", cfg.Bucket, err)
	}
	if !exists {
		return nil, fmt.Errorf("open s3 bucket %q: bucket does not exist", cfg.Bucket)
	}
	return &S3{client: client, bucket: cfg.Bucket}, nil
}

// Has는 그 키의 파일이 있는지 본다.
func (s *S3) Has(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", key, err)
	}
	return true, nil
}

// Put은 파일을 올린다. 키가 내용으로 정해져 바뀔 일이 없으므로 오래 캐시하게 한다.
func (s *S3) Put(ctx context.Context, key, mime string, data []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType:  mime,
		CacheControl: "public, max-age=31536000, immutable",
	})
	if err != nil {
		return fmt.Errorf("put %s: %w", key, err)
	}
	return nil
}
