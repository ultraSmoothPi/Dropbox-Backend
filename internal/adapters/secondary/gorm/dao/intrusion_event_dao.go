package dao

import (
	"encoding/json"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"time"
)

type IntrusionEvent struct {
	ID                  *string    `gorm:"column:id;type:uuid;primaryKey"`
	DropBoxID           *string    `gorm:"column:drop_box_id;type:uuid;not null;index:idx_intrusion_device_time,priority:1"`
	CapturedAt          *time.Time `gorm:"column:captured_at;type:timestamptz;not null;index:idx_intrusion_device_time,priority:2"`
	Detector            *string    `gorm:"column:detector;type:varchar(32);not null"`
	MotionScore         *float64   `gorm:"column:motion_score;type:float4;not null;default:0"`
	ImagePathsJSON      *string    `gorm:"column:image_paths;type:jsonb;not null;default:'[]'"`
	Status              *string    `gorm:"column:status;type:varchar(24);not null;default:'uploading';index"`
	PersonDetected      *bool      `gorm:"column:person_detected;type:boolean"`
	Suspicious          *bool      `gorm:"column:suspicious;type:boolean"`
	Action              *string    `gorm:"column:action;type:varchar(40)"`
	Confidence          *float64   `gorm:"column:confidence;type:float4"`
	Summary             *string    `gorm:"column:summary;type:text"`
	Model               *string    `gorm:"column:model;type:varchar(100)"`
	Attempts            *int       `gorm:"column:attempts;type:int4;not null;default:0"`
	LastError           *string    `gorm:"column:last_error;type:text"`
	NextAttemptAt       *time.Time `gorm:"column:next_attempt_at;type:timestamptz;index"`
	ProcessingStartedAt *time.Time `gorm:"column:processing_started_at;type:timestamptz"`
	CreatedAt           *time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt           *time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (IntrusionEvent) TableName() string { return "intrusion_events" }

func (d IntrusionEvent) ToModel() *models.IntrusionEvent {
	var paths *[]string
	if d.ImagePathsJSON != nil {
		var values []string
		if json.Unmarshal([]byte(*d.ImagePathsJSON), &values) == nil {
			paths = &values
		}
	}
	return &models.IntrusionEvent{ID: d.ID, DropBoxID: d.DropBoxID, CapturedAt: d.CapturedAt, Detector: d.Detector, MotionScore: d.MotionScore, ImagePaths: paths, Status: d.Status, PersonDetected: d.PersonDetected, Suspicious: d.Suspicious, Action: d.Action, Confidence: d.Confidence, Summary: d.Summary, Model: d.Model, Attempts: d.Attempts, LastError: d.LastError, NextAttemptAt: d.NextAttemptAt, ProcessingStartedAt: d.ProcessingStartedAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

func (d *IntrusionEvent) FromModel(m *models.IntrusionEvent) {
	d.ID = m.ID
	d.DropBoxID = m.DropBoxID
	d.CapturedAt = m.CapturedAt
	d.Detector = m.Detector
	d.MotionScore = m.MotionScore
	if m.ImagePaths != nil {
		b, _ := json.Marshal(*m.ImagePaths)
		v := string(b)
		d.ImagePathsJSON = &v
	}
	d.Status = m.Status
	d.PersonDetected = m.PersonDetected
	d.Suspicious = m.Suspicious
	d.Action = m.Action
	d.Confidence = m.Confidence
	d.Summary = m.Summary
	d.Model = m.Model
	d.Attempts = m.Attempts
	d.LastError = m.LastError
	d.NextAttemptAt = m.NextAttemptAt
	d.ProcessingStartedAt = m.ProcessingStartedAt
	d.CreatedAt = m.CreatedAt
	d.UpdatedAt = m.UpdatedAt
}
