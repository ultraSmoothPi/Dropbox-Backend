package models

import "time"

type IntrusionEvent struct {
	ID                  *string
	DropBoxID           *string
	CapturedAt          *time.Time
	Detector            *string
	MotionScore         *float64
	ImagePaths          *[]string
	Status              *string
	PersonDetected      *bool
	Suspicious          *bool
	Action              *string
	Confidence          *float64
	Summary             *string
	Model               *string
	Attempts            *int
	LastError           *string
	NextAttemptAt       *time.Time
	ProcessingStartedAt *time.Time
	CreatedAt           *time.Time
	UpdatedAt           *time.Time
}

type EventImage struct {
	ContentType *string
	Data        *[]byte
}

type CreateIntrusionEventInput struct {
	ID          *string
	DropBoxID   *string
	CapturedAt  *time.Time
	Detector    *string
	MotionScore *float64
	Images      []*EventImage
}

type IntrusionAnalysis struct {
	PersonDetected *bool
	Suspicious     *bool
	Action         *string
	Confidence     *float64
	Summary        *string
}
