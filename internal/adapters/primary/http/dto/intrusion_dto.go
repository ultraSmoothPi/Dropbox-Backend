package dto

import (
	"fmt"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"time"
)

type CreateIntrusionEventRequestDTO struct {
	EventID     string  `json:"eventId"`
	DropBoxID   string  `json:"dropBoxId"`
	CapturedAt  string  `json:"capturedAt"`
	Detector    string  `json:"detector"`
	MotionScore float64 `json:"motionScore"`
}

func (d CreateIntrusionEventRequestDTO) ToModel(images []*models.EventImage) (*models.CreateIntrusionEventInput, error) {
	captured, err := time.Parse(time.RFC3339Nano, d.CapturedAt)
	if err != nil {
		return nil, err
	}
	return &models.CreateIntrusionEventInput{ID: &d.EventID, DropBoxID: &d.DropBoxID, CapturedAt: &captured, Detector: &d.Detector, MotionScore: &d.MotionScore, Images: images}, nil
}

type IntrusionEventResponseDTO struct {
	ID             *string    `json:"id"`
	DropBoxID      *string    `json:"dropBoxId"`
	CapturedAt     *time.Time `json:"capturedAt"`
	Detector       *string    `json:"detector"`
	MotionScore    *float64   `json:"motionScore"`
	ImageURLs      []string   `json:"imageUrls"`
	ImageKeys      []string   `json:"imageKeys"`
	Status         *string    `json:"status"`
	PersonDetected *bool      `json:"personDetected"`
	Suspicious     *bool      `json:"suspicious"`
	Action         *string    `json:"action"`
	Confidence     *float64   `json:"confidence"`
	Summary        *string    `json:"summary"`
	Model          *string    `json:"model,omitempty"`
	LastError      *string    `json:"lastError,omitempty"`
}

func (d *IntrusionEventResponseDTO) FromModel(m *models.IntrusionEvent) {
	d.ID = m.ID
	d.DropBoxID = m.DropBoxID
	d.CapturedAt = m.CapturedAt
	d.Detector = m.Detector
	d.MotionScore = m.MotionScore
	d.Status = m.Status
	d.PersonDetected = m.PersonDetected
	d.Suspicious = m.Suspicious
	d.Action = m.Action
	d.Confidence = m.Confidence
	d.Summary = m.Summary
	d.Model = m.Model
	d.LastError = m.LastError
	d.ImageURLs = make([]string, 0)
	d.ImageKeys = make([]string, 0)
	if m.ImagePaths != nil {
		for index, key := range *m.ImagePaths {
			d.ImageURLs = append(d.ImageURLs, fmt.Sprintf("/api/v1/events/%s/images/%d", *m.ID, index))
			d.ImageKeys = append(d.ImageKeys, key)
		}
	}
}
