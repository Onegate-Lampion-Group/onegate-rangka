package storage

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const MaxUploadBytes int64 = 25 * 1024 * 1024 // 25 MB

var allowedMIMEs = map[string]bool{
	"image/png":                true,
	"image/jpeg":               true,
	"image/gif":                true,
	"image/webp":               true,
	"image/svg+xml":            true,
	"application/pdf":          true,
	"text/plain":               true,
	"text/markdown":            true,
	"text/html":                true,
	"application/json":         true,
	"application/zip":          true,
	"application/octet-stream": false,
}

var (
	ErrUnsupportedMIME = errors.New("tipe file tidak diizinkan")
	ErrFileTooLarge    = errors.New("ukuran file melebihi batas maksimal 25 MB")
)

type S3Config struct {
	Endpoint  string
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
	UseSSL    bool
}

// ParseS3URL parses s3://accessKey:secretKey@host[:port]/bucket?region=us-east-1&ssl=false.
func ParseS3URL(raw string) (S3Config, error) {
	if raw == "" {
		return S3Config{}, errors.New("S3_URL kosong")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return S3Config{}, err
	}
	if u.Scheme != "s3" {
		return S3Config{}, fmt.Errorf("skema S3_URL tidak valid: %s", u.Scheme)
	}
	q := u.Query()
	region := q.Get("region")
	if region == "" {
		region = "us-east-1"
	}
	useSSL := q.Get("ssl") != "false"
	scheme := "https"
	if !useSSL {
		scheme = "http"
	}
	secret, _ := u.User.Password()
	return S3Config{
		Endpoint:  fmt.Sprintf("%s://%s", scheme, u.Host),
		Bucket:    strings.TrimPrefix(u.Path, "/"),
		Region:    region,
		AccessKey: u.User.Username(),
		SecretKey: secret,
		UseSSL:    useSSL,
	}, nil
}

type Attachment struct {
	ID         uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	UploaderID uuid.UUID  `json:"uploader_id"`
	EntityType *string    `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	Status     string     `json:"status"`
	StorageKey string     `json:"storage_key"`
	Filename   string     `json:"filename"`
	MIMEType   string     `json:"mime_type"`
	SizeBytes  int64      `json:"size_bytes"`
	CreatedAt  time.Time  `json:"created_at"`
	UploadURL  string     `json:"upload_url,omitempty"`
}

type Service struct {
	pool     *pgxpool.Pool
	rdb      *redis.Client
	s3Client *s3.Client
	presign  *s3.PresignClient
	bucket   string
}

func NewService(pool *pgxpool.Pool, rdb *redis.Client, s3URL string) (*Service, error) {
	svc := &Service{pool: pool, rdb: rdb}
	if s3URL == "" {
		return svc, nil
	}
	cfg, err := ParseS3URL(s3URL)
	if err != nil {
		return nil, err
	}
	awsCfg := aws.Config{
		Region:      cfg.Region,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true
	})
	svc.s3Client = client
	svc.presign = s3.NewPresignClient(client)
	svc.bucket = cfg.Bucket
	return svc, nil
}

// ValidateUpload checks MIME allowlist and 25 MB limit.
func ValidateUpload(mimeType string, sizeBytes int64) error {
	if sizeBytes <= 0 || sizeBytes > MaxUploadBytes {
		return ErrFileTooLarge
	}
	baseMIME := strings.TrimSpace(strings.Split(mimeType, ";")[0])
	if !allowedMIMEs[baseMIME] {
		return ErrUnsupportedMIME
	}
	return nil
}

// ContentDispositionFor returns forced attachment header for .svg and .html to prevent XSS.
func ContentDispositionFor(filename, mimeType string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".svg" || ext == ".html" || ext == ".htm" || strings.Contains(mimeType, "svg") || strings.Contains(mimeType, "html") {
		return fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(filename))
	}
	return fmt.Sprintf(`inline; filename="%s"`, filepath.Base(filename))
}

func (s *Service) CreatePendingAttachment(ctx context.Context, workspaceID, uploaderID uuid.UUID, filename, mimeType string, sizeBytes int64) (Attachment, error) {
	if err := ValidateUpload(mimeType, sizeBytes); err != nil {
		return Attachment{}, err
	}
	id := uuid.New()
	key := fmt.Sprintf("workspaces/%s/%s-%s", workspaceID.String(), id.String(), filepath.Base(filename))

	var att Attachment
	err := s.pool.QueryRow(ctx, `
		INSERT INTO attachments (id, workspace_id, uploader_id, status, storage_key, filename, mime_type, size_bytes)
		VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7)
		RETURNING id, workspace_id, uploader_id, entity_type, entity_id, status, storage_key, filename, mime_type, size_bytes, created_at
	`, id, workspaceID, uploaderID, key, filepath.Base(filename), mimeType, sizeBytes).Scan(
		&att.ID, &att.WorkspaceID, &att.UploaderID, &att.EntityType, &att.EntityID,
		&att.Status, &att.StorageKey, &att.Filename, &att.MIMEType, &att.SizeBytes, &att.CreatedAt,
	)
	if err != nil {
		return Attachment{}, err
	}

	if s.presign != nil {
		out, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(s.bucket),
			Key:         aws.String(key),
			ContentType: aws.String(mimeType),
		}, s3.WithPresignExpires(15*time.Minute))
		if err == nil {
			att.UploadURL = out.URL
		}
	}
	return att, nil
}

func (s *Service) MarkAttached(ctx context.Context, attachmentID, workspaceID uuid.UUID, entityType string, entityID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE attachments
		SET status = 'attached', entity_type = $1, entity_id = $2
		WHERE id = $3 AND workspace_id = $4
	`, entityType, entityID, attachmentID, workspaceID)
	return err
}

func (s *Service) GetDownloadURL(ctx context.Context, attachmentID, workspaceID uuid.UUID) (string, string, error) {
	var key, filename, mimeType string
	err := s.pool.QueryRow(ctx, `
		SELECT storage_key, filename, mime_type FROM attachments
		WHERE id = $1 AND workspace_id = $2
	`, attachmentID, workspaceID).Scan(&key, &filename, &mimeType)
	if err != nil {
		return "", "", err
	}
	disp := ContentDispositionFor(filename, mimeType)
	if s.presign == nil {
		return "", disp, nil
	}
	out, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(disp),
	}, s3.WithPresignExpires(15*time.Minute))
	if err != nil {
		return "", disp, err
	}
	return out.URL, disp, nil
}

// CleanupOrphans deletes pending attachments older than 24h using a Redis distributed lock.
func (s *Service) CleanupOrphans(ctx context.Context) (int, error) {
	if s.rdb != nil {
		ok, err := s.rdb.SetNX(ctx, "lock:attachments:orphan_cleanup", "1", 10*time.Minute).Result()
		if err != nil || !ok {
			return 0, nil
		}
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, storage_key FROM attachments
		WHERE status = 'pending' AND created_at < NOW() - INTERVAL '24 hours'
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type orphan struct {
		id  uuid.UUID
		key string
	}
	var orphans []orphan
	for rows.Next() {
		var o orphan
		if err := rows.Scan(&o.id, &o.key); err != nil {
			return 0, err
		}
		orphans = append(orphans, o)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	deleted := 0
	for _, o := range orphans {
		if s.s3Client != nil {
			_, _ = s.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
				Bucket: aws.String(s.bucket),
				Key:    aws.String(o.key),
			})
		}
		if _, err := s.pool.Exec(ctx, `DELETE FROM attachments WHERE id = $1`, o.id); err == nil {
			deleted++
		}
	}
	return deleted, nil
}

// StartCleanupScheduler runs CleanupOrphans once per day in the background.
func (s *Service) StartCleanupScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if n, err := s.CleanupOrphans(ctx); err != nil {
					log.Printf("orphan cleanup error: %v", err)
				} else if n > 0 {
					log.Printf("orphan cleanup removed %d pending attachments", n)
				}
			}
		}
	}()
}
