package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"boundless-be/errs"
	"boundless-be/model"

	"cloud.google.com/go/storage"
	"github.com/google/uuid"
)

type GCSDocumentStorage struct {
	client        *storage.Client
	bucketName    string
	publicBaseURL string
}

func NewGCSDocumentStorage(ctx context.Context, bucketName, publicBaseURL string) (*GCSDocumentStorage, error) {
	if strings.TrimSpace(bucketName) == "" {
		return nil, fmt.Errorf("GCS_BUCKET_NAME is required")
	}

	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("create gcs client: %w", err)
	}

	return &GCSDocumentStorage{
		client:        client,
		bucketName:    bucketName,
		publicBaseURL: strings.TrimSuffix(publicBaseURL, "/"),
	}, nil
}

func (s *GCSDocumentStorage) Upload(ctx context.Context, input UploadInput) (StoredObject, error) {
	if input.Header == nil {
		return StoredObject{}, errs.ErrInvalidInput
	}

	src, err := input.Header.Open()
	if err != nil {
		return StoredObject{}, fmt.Errorf("open file: %w", err)
	}
	defer src.Close()

	ext := strings.ToLower(filepath.Ext(input.Header.Filename))
	if _, ok := allowedDocumentExtensions[ext]; !ok {
		return StoredObject{}, errs.ErrInvalidInput
	}

	objectName := fmt.Sprintf("%s/%s/%s%s", input.UserID, input.DocumentType, uuid.NewString(), ext)
	writer := s.client.Bucket(s.bucketName).Object(objectName).NewWriter(ctx)

	buffer := make([]byte, 512)
	n, err := src.Read(buffer)
	if err != nil && err != io.EOF {
		_ = writer.Close()
		return StoredObject{}, fmt.Errorf("read file header: %w", err)
	}

	contentType := detectContentType(buffer[:n])
	writer.ContentType = contentType

	if n > 0 {
		if _, err := writer.Write(buffer[:n]); err != nil {
			_ = writer.Close()
			return StoredObject{}, fmt.Errorf("write gcs header chunk: %w", err)
		}
	}

	limited := io.LimitReader(src, MaxDocumentSizeBytes+1)
	bufPtr := copyBufPool.Get().(*[]byte)
	copied, err := io.CopyBuffer(writer, limited, *bufPtr)
	copyBufPool.Put(bufPtr)
	if err != nil {
		_ = writer.Close()
		return StoredObject{}, fmt.Errorf("stream file to gcs: %w", err)
	}

	size := int64(n) + copied
	if size > MaxDocumentSizeBytes {
		_ = writer.Close()
		_ = s.client.Bucket(s.bucketName).Object(objectName).Delete(ctx)
		return StoredObject{}, errs.ErrInvalidInput
	}

	if err := writer.Close(); err != nil {
		return StoredObject{}, fmt.Errorf("finalize gcs upload: %w", err)
	}

	publicURL := fmt.Sprintf("https://storage.googleapis.com/%s/%s", s.bucketName, objectName)
	if s.publicBaseURL != "" {
		publicURL = s.publicBaseURL + "/" + objectName
	}

	return StoredObject{
		StoragePath: objectName,
		PublicURL:   publicURL,
		SizeBytes:   size,
		MIMEType:    contentType,
	}, nil
}

func (s *GCSDocumentStorage) Open(ctx context.Context, storagePath string) (io.ReadCloser, error) {
	objectName := strings.TrimSpace(storagePath)
	if objectName == "" {
		return nil, errs.ErrInvalidInput
	}
	objectName = strings.TrimPrefix(objectName, "/")

	reader, err := s.client.Bucket(s.bucketName).Object(objectName).NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("open gcs object %s: %w", objectName, err)
	}
	return reader, nil
}

func (s *GCSDocumentStorage) ResolveAIReviewURL(ctx context.Context, doc model.Document) (string, error) {
	_ = ctx
	objectName := strings.TrimSpace(doc.StoragePath)
	if objectName == "" {
		return "", nil
	}
	objectName = strings.TrimPrefix(objectName, "/")

	ttl := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("GCS_SIGNED_URL_TTL_SECONDS")); raw != "" {
		if sec, err := strconv.Atoi(raw); err == nil && sec > 0 {
			ttl = time.Duration(sec) * time.Second
		}
	}

	signedURL, err := s.client.Bucket(s.bucketName).SignedURL(objectName, &storage.SignedURLOptions{
		Method:  "GET",
		Expires: time.Now().Add(ttl),
		Scheme:  storage.SigningSchemeV4,
	})
	if err != nil {
		return "", fmt.Errorf("generate gcs signed url: %w", err)
	}
	return signedURL, nil
}
