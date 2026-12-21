package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

// Admin account recovery: reset a user's password and change a user's email.
// Local accounts (ClerkUserID "local:<id>") are handled in the database; every other
// account is a Clerk user and is changed in Clerk as well. The routes are admin-only.

func isLocalAccount(user *models.User) bool {
	return strings.HasPrefix(user.ClerkUserID, "local:")
}

// adminTargetUser loads a live user for an admin action. Missing and deleted users are a 404.
func (s *service) adminTargetUser(ctx context.Context, userID string) (*models.User, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, backendErrors.NewDomainError(backendErrors.CodeMissingField, "userId is required", http.StatusBadRequest, nil)
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil || user == nil || user.DeletedAt != nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeNotFound, "User not found", http.StatusNotFound, nil)
	}
	return user, nil
}

// clerkFor returns the Clerk client for a Clerk account, or a 501 when this server has none.
func (s *service) clerkFor(user *models.User) (*clients.ClerkClient, error) {
	if user.ClerkUserID == "" || s.clerkClient == nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeFeatureNotAvailable, "This account is not managed by a sign-in provider this server can reach", http.StatusNotImplemented, nil)
	}
	return s.clerkClient, nil
}

// clerkDomainError turns Clerk's answers about the request itself (400, 404, 422) into client
// errors with Clerk's message. Anything else, such as a 401 from a bad secret key, passes through as a 500.
func clerkDomainError(err error, fallback string) error {
	apiErr, ok := clients.AsClerkAPIError(err)
	if !ok {
		return err
	}
	switch apiErr.StatusCode {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
	default:
		return err
	}
	msg := apiErr.Message
	if msg == "" {
		msg = fallback
	}
	if apiErr.Code == "form_identifier_exists" {
		return backendErrors.NewDomainError(backendErrors.CodeEmailTaken, msg, http.StatusConflict, nil)
	}
	if apiErr.StatusCode == http.StatusNotFound {
		return backendErrors.NewDomainError(backendErrors.CodeNotFound, "User not found in sign-in provider", http.StatusNotFound, nil)
	}
	return backendErrors.NewDomainError(backendErrors.CodeValidationFailed, msg, http.StatusBadRequest, nil)
}

// AdminResetUserPassword resets a user's password on behalf of an admin.
//
// With a password: it is set directly and the user's other sessions are signed out.
// Without one: a local account is emailed a one-time reset link; a Clerk account is a 400,
// since Clerk has no API that sends a reset email.
func (s *service) AdminResetUserPassword(ctx context.Context, userID, password string) (*responses.AdminResetPasswordResponse, error) {
	user, err := s.adminTargetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	fields := logrus.Fields{"user_id": user.ID, "action": "admin_reset_password"}

	if isLocalAccount(user) {
		if password == "" {
			if err := s.emailOff(); err != nil {
				return nil, err
			}
			if err := s.sendLocalResetLink(ctx, user.ID, user.Email); err != nil {
				return nil, fmt.Errorf("admin reset password: %w", err)
			}
			s.auditAdminUserAction(ctx, models.EventTypeAdminPasswordReset, user, map[string]interface{}{"method": responses.AdminPasswordResetEmailSent})
			s.logger.WithContext(ctx).WithFields(fields).WithField("method", responses.AdminPasswordResetEmailSent).Info("Admin sent password reset link")
			return &responses.AdminResetPasswordResponse{UserID: user.ID, Method: responses.AdminPasswordResetEmailSent}, nil
		}
		if err := validateLocalPassword(password); err != nil {
			return nil, err
		}
		hash, err := localauth.HashPassword(password)
		if err != nil {
			return nil, backendErrors.NewDomainError(backendErrors.CodeValidationFailed, err.Error(), http.StatusBadRequest, nil)
		}
		if err := s.repo.SetUserPassword(ctx, user.ID, hash); err != nil {
			return nil, fmt.Errorf("admin reset password: %w", err)
		}
		if err := s.endLocalSessions(ctx, user.ID); err != nil {
			return nil, err
		}
		s.auditAdminUserAction(ctx, models.EventTypeAdminPasswordReset, user, map[string]interface{}{"method": responses.AdminPasswordResetSet})
		s.logger.WithContext(ctx).WithFields(fields).WithField("method", responses.AdminPasswordResetSet).Info("Admin set user password")
		return &responses.AdminResetPasswordResponse{UserID: user.ID, Method: responses.AdminPasswordResetSet}, nil
	}

	if password == "" {
		return nil, backendErrors.NewDomainError(backendErrors.CodeMissingField, "password is required for this account", http.StatusBadRequest, nil)
	}
	clerk, err := s.clerkFor(user)
	if err != nil {
		return nil, err
	}
	if err := clerk.SetUserPassword(ctx, user.ClerkUserID, password); err != nil {
		return nil, clerkDomainError(err, "Password was rejected")
	}
	s.auditAdminUserAction(ctx, models.EventTypeAdminPasswordReset, user, map[string]interface{}{"method": responses.AdminPasswordResetSet})
	s.logger.WithContext(ctx).WithFields(fields).WithField("method", responses.AdminPasswordResetSet).Info("Admin set user password")
	return &responses.AdminResetPasswordResponse{UserID: user.ID, Method: responses.AdminPasswordResetSet}, nil
}

// AdminChangeUserEmail moves a user to a new email address on behalf of an admin.
//
// Clerk accounts: the new address is added in Clerk as verified, made primary, saved in the
// database, and then the old addresses are removed. A failure before the database write is
// rolled back in Clerk.
// Local accounts: the address is saved unverified and a verify link is emailed to it.
func (s *service) AdminChangeUserEmail(ctx context.Context, userID, rawEmail string) (*responses.AdminChangeEmailResponse, error) {
	user, err := s.adminTargetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	email, err := normalizeLocalEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(user.Email, email) {
		return nil, backendErrors.NewDomainError(backendErrors.CodeInvalidInput, "User already has this email", http.StatusBadRequest, nil)
	}
	existing, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("admin change email: %w", err)
	}
	if existing != nil && existing.ID != user.ID {
		return nil, emailTakenError()
	}

	resp := &responses.AdminChangeEmailResponse{UserID: user.ID, Email: email, PreviousEmail: user.Email}
	fields := logrus.Fields{"user_id": user.ID, "action": "admin_change_email"}

	if isLocalAccount(user) {
		if err := s.saveUserEmail(ctx, user.ID, email, nil); err != nil {
			return nil, err
		}
		if err := s.endLocalSessions(ctx, user.ID); err != nil {
			// The email write has already succeeded. Close streams even if Redis revocation fails.
			disconnectUserStreams(user.ID)
			return nil, fmt.Errorf("admin change email: %w", err)
		}
		if err := s.SendLocalVerifyEmail(ctx, user.ID); err != nil {
			s.logger.WithError(ctx, err).WithFields(fields).Warn("Failed to send verify email after admin email change")
		}
		s.auditAdminUserAction(ctx, models.EventTypeAdminEmailChanged, user, map[string]interface{}{"previousEmail": user.Email, "newEmail": email})
		s.logger.WithContext(ctx).WithFields(fields).Info("Admin changed user email")
		return resp, nil
	}

	clerk, err := s.clerkFor(user)
	if err != nil {
		return nil, err
	}
	clerkUser, err := clerk.GetUser(ctx, user.ClerkUserID)
	if err != nil {
		return nil, clerkDomainError(err, "Could not load user from sign-in provider")
	}
	added, err := clerk.CreateEmailAddress(ctx, user.ClerkUserID, email, true, false)
	if err != nil {
		return nil, clerkDomainError(err, "Email address was rejected")
	}
	if err := clerk.SetPrimaryEmailAddress(ctx, user.ClerkUserID, added.ID); err != nil {
		s.dropClerkEmail(ctx, clerk, added.ID, fields)
		return nil, clerkDomainError(err, "Could not make the new email primary")
	}

	now := time.Now()
	if err := s.saveUserEmail(ctx, user.ID, email, &now); err != nil {
		// Put Clerk back the way it was so sign-in still matches the database.
		if clerkUser.PrimaryEmailAddressID != "" {
			if rbErr := clerk.SetPrimaryEmailAddress(ctx, user.ClerkUserID, clerkUser.PrimaryEmailAddressID); rbErr != nil {
				s.logger.WithError(ctx, rbErr).WithFields(fields).Error("Failed to restore Clerk primary email after database error")
			}
		}
		s.dropClerkEmail(ctx, clerk, added.ID, fields)
		return nil, err
	}
	resp.EmailVerified = true
	s.auditAdminUserAction(ctx, models.EventTypeAdminEmailChanged, user, map[string]interface{}{"previousEmail": user.Email, "newEmail": email})

	// Sign-in reads the first Clerk address, so the old ones must go.
	for _, old := range clerkUser.EmailAddresses {
		if old.ID == added.ID {
			continue
		}
		if err := clerk.DeleteEmailAddress(ctx, old.ID); err != nil {
			s.logger.WithError(ctx, err).WithFields(fields).WithField("email_address_id", old.ID).Warn("Failed to remove old Clerk email address")
		}
	}

	disconnectUserStreams(user.ID)
	s.logger.WithContext(ctx).WithFields(fields).Info("Admin changed user email")
	return resp, nil
}

// auditAdminUserAction records an admin changing another user's sign-in details. The actor is
// the admin in ctx; the affected user is the account that was changed.
func (s *service) auditAdminUserAction(ctx context.Context, eventType string, target *models.User, details map[string]interface{}) {
	source := models.AuditSourceAdminAction
	s.recordAudit(ctx, models.AuditLog{
		EventType:         eventType,
		AffectedUserID:    stringPtr(target.ID),
		AffectedUserEmail: stringPtr(target.Email),
		InitiatedByUserID: stringPtr(actorFromContext(ctx)),
		Source:            &source,
		Details:           details,
	})
}

func (s *service) saveUserEmail(ctx context.Context, userID, email string, verifiedAt *time.Time) error {
	if err := s.repo.UpdateUserEmail(ctx, userID, email, verifiedAt); err != nil {
		if errors.Is(err, data.ErrUserEmailTaken) {
			return emailTakenError()
		}
		return fmt.Errorf("admin change email: %w", err)
	}
	return nil
}

func (s *service) dropClerkEmail(ctx context.Context, clerk *clients.ClerkClient, emailAddressID string, fields logrus.Fields) {
	if err := clerk.DeleteEmailAddress(ctx, emailAddressID); err != nil {
		s.logger.WithError(ctx, err).WithFields(fields).Error("Failed to roll back new Clerk email address")
	}
}

func emailTakenError() error {
	return backendErrors.NewDomainError(backendErrors.CodeEmailTaken, "Another account already uses this email", http.StatusConflict, nil)
}
