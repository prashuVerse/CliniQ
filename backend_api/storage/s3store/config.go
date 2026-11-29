package s3store

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Bucket          string
	Region          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	UsePathStyle    bool
}

// ConfigFromEnv returns enabled=false when no object-storage settings are set.
// A partially configured store is an error, so deployment mistakes fail early.
func ConfigFromEnv() (config Config, enabled bool, err error) {
	config = Config{
		Bucket:          strings.TrimSpace(os.Getenv("OBJECT_STORAGE_BUCKET")),
		Region:          strings.TrimSpace(os.Getenv("OBJECT_STORAGE_REGION")),
		Endpoint:        strings.TrimSpace(os.Getenv("OBJECT_STORAGE_ENDPOINT")),
		AccessKeyID:     strings.TrimSpace(os.Getenv("OBJECT_STORAGE_ACCESS_KEY_ID")),
		SecretAccessKey: strings.TrimSpace(os.Getenv("OBJECT_STORAGE_SECRET_ACCESS_KEY")),
	}

	pathStyleValue := strings.TrimSpace(os.Getenv("OBJECT_STORAGE_USE_PATH_STYLE"))
	enabled = config.Bucket != "" || config.Region != "" || config.Endpoint != "" ||
		config.AccessKeyID != "" || config.SecretAccessKey != "" || pathStyleValue != ""
	if !enabled {
		return config, false, nil
	}
	if config.Bucket == "" {
		return Config{}, true, fmt.Errorf("OBJECT_STORAGE_BUCKET is required when object storage is configured")
	}
	if config.Region == "" {
		return Config{}, true, fmt.Errorf("OBJECT_STORAGE_REGION is required when object storage is configured")
	}
	if (config.AccessKeyID == "") != (config.SecretAccessKey == "") {
		return Config{}, true, fmt.Errorf("OBJECT_STORAGE_ACCESS_KEY_ID and OBJECT_STORAGE_SECRET_ACCESS_KEY must be set together")
	}
	if pathStyleValue != "" {
		config.UsePathStyle, err = strconv.ParseBool(pathStyleValue)
		if err != nil {
			return Config{}, true, fmt.Errorf("OBJECT_STORAGE_USE_PATH_STYLE must be a boolean")
		}
	}
	return config, true, nil
}
