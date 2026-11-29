package models

import (
	"time"

	"gorm.io/gorm"
)

type statusType string

const (
	Pending  statusType = "Pending"
	Accepted statusType = "Accepted"
	Rejected statusType = "Rejected"
)

type ViewRequest struct {
	gorm.Model
	RequestId   string     `json:"requestid"`
	Requesterid string     `json:"requesterid"`
	DoctorID    uint       `json:"-" gorm:"index"`
	Target_id   string     `json:"targetid"`
	Status      statusType `json:"status"`
	AcceptedAt  *time.Time `json:"acceptedat"`
	RejectedAt  *time.Time `json:"rejectedat"`
}
