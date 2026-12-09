package config

import (
	"fmt"

	"github.com/go-playground/validator/v10"
)

// S3Config holds S3 storage configuration; empty keys fall back to IAM role credentials.
type S3Config struct {
	Endpoint  string `validate:"required,url"`
	AccessKey string // LocalStack only; empty uses the IAM role
	SecretKey string // LocalStack only; empty uses the IAM role
	UseSSL    bool
	Bucket    string // Bucket holding every file type
}

// NewS3Config loads S3 configuration from environment variables
func NewS3Config() S3Config {
	cfg := S3Config{
		Endpoint:  GetEnvRequired("S3_ENDPOINT"),
		AccessKey: GetEnv("S3_ACCESS_KEY", ""),
		SecretKey: GetEnv("S3_SECRET_KEY", ""),
		UseSSL:    GetEnvBool("S3_USE_SSL", false),
		Bucket:    GetEnvRequired("S3_BUCKET"),
	}

	validate := validator.New()
	if err := validate.Struct(cfg); err != nil {
		panic(fmt.Sprintf("Invalid S3 configuration: %v", err))
	}

	hasAccessKey := cfg.AccessKey != ""
	hasSecretKey := cfg.SecretKey != ""
	if hasAccessKey != hasSecretKey {
		panic("S3_ACCESS_KEY and S3_SECRET_KEY must both be provided or both be empty")
	}

	return cfg
}
