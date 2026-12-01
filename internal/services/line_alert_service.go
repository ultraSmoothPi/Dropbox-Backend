package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

// LineAlertService formats event notifications and resolves the linked LINE
// recipient. Domain services call it only after an event is persisted.
type LineAlertService struct {
	users repositories.UserRepository
	boxes repositories.DropBoxRepository
	line  LineNotifier
}

func NewLineAlertService(users repositories.UserRepository, boxes repositories.DropBoxRepository, line LineNotifier) *LineAlertService {
	return &LineAlertService{users: users, boxes: boxes, line: line}
}

func (s *LineAlertService) NotifyBoxOffline(ctx context.Context, box *models.DropBox) error {
	if s == nil || box == nil || box.UserID == nil {
		return nil
	}
	name := boxDisplayName(box)
	return s.notify(ctx, *box.UserID, fmt.Sprintf("Your Smart Dropbox %q lost its connection. It may be powered off or disconnected from the network.", name))
}

func (s *LineAlertService) NotifyParcelStatus(ctx context.Context, parcel *models.Parcel, boxID, status string) error {
	if s == nil || parcel == nil || parcel.UserID == nil || parcel.TrackingID == nil {
		return nil
	}
	name := "your Smart Dropbox"
	if boxID != "" && s.boxes != nil {
		if box, err := s.boxes.GetClaimedByID(ctx, boxID); err == nil {
			name = boxDisplayName(box)
		}
	}

	var message string
	switch status {
	case models.ParcelStatusComplete:
		message = fmt.Sprintf("Parcel %s has been placed in %s and is ready for pickup.", *parcel.TrackingID, name)
	case models.ParcelStatusFail:
		message = fmt.Sprintf("%s could not store parcel %s. Please check the box.", name, *parcel.TrackingID)
	default:
		return nil
	}
	return s.notify(ctx, *parcel.UserID, message)
}

func (s *LineAlertService) notify(ctx context.Context, userID int64, message string) error {
	if s == nil || s.line == nil || s.users == nil || userID < 1 || strings.TrimSpace(message) == "" {
		return nil
	}
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil || user == nil || user.LineUserID == nil || strings.TrimSpace(*user.LineUserID) == "" {
		return err
	}
	return s.line.SendText(ctx, *user.LineUserID, message)
}

func boxDisplayName(box *models.DropBox) string {
	if box != nil && box.Name != nil && strings.TrimSpace(*box.Name) != "" {
		return strings.TrimSpace(*box.Name)
	}
	return "your Smart Dropbox"
}
