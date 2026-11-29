package models

import (
	"time"

	"gorm.io/gorm"
)

type PatientOTPChallenge struct {
	gorm.Model
	ChallengeID string     `gorm:"size:36;uniqueIndex;not null"`
	PatientID   uint       `gorm:"index;not null"`
	CodeHash    string     `gorm:"size:64;not null"`
	ExpiresAt   time.Time  `gorm:"index;not null"`
	Attempts    int        `gorm:"not null;default:0"`
	UsedAt      *time.Time `gorm:"index"`
}
