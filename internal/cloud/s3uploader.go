package cloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type Uploader interface {
	UploadFile(ctx context.Context, filePath, roomName, sessionID string) error
	IsReachable() bool
}

// S3Uploader is responsible for uploading files to an S3 bucket.
type S3Uploader struct {
	s3     *config.S3Config
	client *s3.Client
	bucket string
	logger logger.Logger
}

// NewS3Uploader creates a new S3Uploader using configuration from cfg.
func NewS3Uploader(cfg *config.Config, l logger.Logger) (*S3Uploader, error) {
	if !cfg.Output.S3.Enable {
		l.Errorw("S3 configuration is missing or output mode is not set to 's3'", nil)
		return nil, errors.New("S3 configuration is missing or output mode is not set to 's3'")
	}

	// Validate required fields
	if cfg.Output.S3.AccessKey == "" {
		l.Errorw("S3 AccessKey is empty", nil)
		return nil, errors.New("S3 AccessKey is required")
	}
	if cfg.Output.S3.SecretKey == "" {
		l.Errorw("S3 SeccretKey is empty", nil)
		return nil, errors.New("S3 SeccretKey is required")
	}
	if cfg.Output.S3.Bucket == "" {
		l.Errorw("S3 bucket name is empty", nil)
		return nil, errors.New("S3 bucket name is required")
	}
	if cfg.Output.S3.Region == "" {
		l.Errorw("S3 region is empty", nil)
		return nil, errors.New("S3 region is required")
	}

	// Create a static credentials provider with the provided AccessKey and SecretKey
	creds := credentials.NewStaticCredentialsProvider(cfg.Output.S3.AccessKey, cfg.Output.S3.SecretKey, "")

	// Load AWS configuration with the static credentials
	awsCfg, err := awsConfig.LoadDefaultConfig(
		context.TODO(),
		awsConfig.WithRegion(cfg.Output.S3.Region),
		awsConfig.WithCredentialsProvider(creds),
	)
	if err != nil {
		l.Errorw("Failed to load AWS configuration", err, "region", cfg.Output.S3.Region)
		return nil, err
	}

	client := s3.NewFromConfig(awsCfg)
	// Basic validation of bucket existence
	l.Infow("Connecting to S3...")
	_, err = client.HeadBucket(context.TODO(), &s3.HeadBucketInput{
		Bucket: aws.String(cfg.Output.S3.Bucket),
	})
	if err != nil {
		var noSuchBucket *types.NoSuchBucket
		if errors.As(err, &noSuchBucket) {
			l.Errorw("S3 bucket does not exist", err, "bucket", cfg.Output.S3.Bucket)
			return nil, err
		}
		l.Warnw("Failed to validate S3 bucket existence", err, "bucket", cfg.Output.S3.Bucket)
	}

	return &S3Uploader{
		s3:     &cfg.Output.S3,
		client: client,
		bucket: cfg.Output.S3.Bucket,
		logger: l,
	}, nil
}

// IsReachable checks if the S3 client can reach the configured bucket.
func (u *S3Uploader) IsReachable() bool {
	_, err := u.client.HeadBucket(context.TODO(), &s3.HeadBucketInput{
		Bucket: aws.String(u.bucket),
	})
	return err == nil
}

// UploadFile uploads the file located at filePath to the configured S3 bucket.
func (u *S3Uploader) UploadFile(ctx context.Context, filePath, roomName, sessionID string) error {
	file, err := os.Open(filePath)
	if err != nil {
		u.logger.Errorw("Failed to open file for upload", err, "file", filePath)
		return err
	}
	defer func() {
		if err := file.Close(); err != nil {
			u.logger.Errorw("Failed to close file", err, "file", filePath)
		}
	}()

	uploader := manager.NewUploader(u.client)

	// Build S3 key with room name and session ID
	fileName := filepath.Base(filePath)
	s3Key := fmt.Sprintf("%s/%s/%s", roomName, sessionID, fileName)

	result, err := uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket: aws.String(u.bucket),
		Key:    aws.String(s3Key),
		Body:   file,
	})
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "no such host"):
			u.logger.Errorw("S3 endpoint resolution failed", err, "file", filePath, "bucket", u.bucket, "region", u.s3.Region)
			return err
		case errors.As(err, new(*types.NoSuchBucket)):
			u.logger.Errorw("S3 bucket does not exist", err, "file", filePath, "bucket", u.bucket)
			return err
		case strings.Contains(err.Error(), "AccessDenied"):
			u.logger.Errorw("S3 permission denied", err, "file", filePath, "bucket", u.bucket)
			return err
		case errors.Is(err, context.DeadlineExceeded):
			u.logger.Errorw("S3 upload timeout", err, "file", filePath, "bucket", u.bucket)
			return err
		default:
			u.logger.Errorw("Failed to upload file to S3", err, "file", filePath, "bucket", u.bucket)
			return err
		}
	}

	u.logger.Infow("File uploaded successfully", "file", filePath, "s3_key", s3Key, "location", result.Location, "bucket", u.bucket)
	return nil
}
