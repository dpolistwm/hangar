package auth

import (
	"context"
	"fmt"
	"io"

	"github.com/hangar-hub/hangar/internal/audit"
	"github.com/hangar-hub/hangar/internal/avatar"
	"github.com/hangar-hub/hangar/internal/model"
)

// Avatars returns the profile picture store, or nil when the Instance has
// none.
func (s *Service) Avatars() *avatar.Service { return s.avatars }

// SetAvatar sets the signed-in user's profile picture from r, a PNG or
// JPEG image (avatar.Process). An import from an OIDC provider never
// replaces it.
func (s *Service) SetAvatar(ctx context.Context, p model.Principal, r io.Reader, ip, userAgent string) error {
	if !p.IsUser() {
		return fmt.Errorf("%w: not signed in", ErrInvalidCredentials)
	}
	if s.avatars == nil {
		return fmt.Errorf("%w: this Instance does not keep profile pictures", ErrInvalid)
	}
	u, err := s.Users.Get(ctx, p.UserID)
	if err != nil {
		return err
	}
	img, err := avatar.Process(ctx, r)
	if err != nil {
		return err
	}
	if _, err := s.avatars.Set(ctx, u.NamespaceID, img, avatar.SourceUpload); err != nil {
		return err
	}
	s.record(ctx, audit.Event{Action: audit.UserProfileChanged, Actor: p, TargetType: "user", TargetID: u.Username,
		IP: ip, UserAgent: userAgent, Data: map[string]any{"fields": []string{"avatar"}}})
	return nil
}

// RemoveAvatar takes the signed-in user's profile picture away.
func (s *Service) RemoveAvatar(ctx context.Context, p model.Principal, ip, userAgent string) error {
	if !p.IsUser() {
		return fmt.Errorf("%w: not signed in", ErrInvalidCredentials)
	}
	if s.avatars == nil {
		return nil
	}
	u, err := s.Users.Get(ctx, p.UserID)
	if err != nil {
		return err
	}
	if err := s.avatars.Remove(ctx, u.NamespaceID); err != nil {
		return err
	}
	s.record(ctx, audit.Event{Action: audit.UserProfileChanged, Actor: p, TargetType: "user", TargetID: u.Username,
		IP: ip, UserAgent: userAgent, Data: map[string]any{"fields": []string{"avatar"}, "removed": true}})
	return nil
}
