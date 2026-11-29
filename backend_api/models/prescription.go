package models

import (
	"gorm.io/gorm"
)

type Prescription struct {
	gorm.Model
	UserID          uint   `json:"user_id" gorm:"index"` // Link to patient (User)
	FileName        string `json:"file_name"`
	FilePath        string `json:"-"`
	StorageProvider string `json:"-" gorm:"size:16;not null;default:local"`
	FileType        string `json:"file_type"` // "pdf" or "txt"
	FileSize        int64  `json:"file_size"` // Size in bytes
	UploadDate      string `json:"upload_date"`
	Description     string `json:"description"` // Optional description
	User            User   `json:"-" gorm:"foreignKey:UserID"`
}
