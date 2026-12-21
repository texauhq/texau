package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// clerkAPIBaseURL is the Clerk Backend API root.
const clerkAPIBaseURL = "https://api.clerk.com/v1"

// ClerkClient provides Clerk API interactions
type ClerkClient struct {
	config *entities.Config
	client *http.Client
	logger *Logger
	// BaseURL overrides the Clerk Backend API root. Empty means api.clerk.com. Tests set it.
	BaseURL string
}

// ClerkUser represents a Clerk user response
type ClerkUser struct {
	ID                    string              `json:"id"`
	PrimaryEmailAddressID string              `json:"primary_email_address_id"`
	FirstName             string              `json:"first_name"`
	LastName              string              `json:"last_name"`
	EmailAddresses        []ClerkEmailAddress `json:"email_addresses"`
	ExternalID            string              `json:"external_id"`
	Username              string              `json:"username"`
	ProfileImageURL       string              `json:"profile_image_url"`
}

// ClerkEmailAddress represents an email address from Clerk
type ClerkEmailAddress struct {
	ID           string `json:"id"`
	EmailAddress string `json:"email_address"`
	Verification struct {
		Status string `json:"status"`
	} `json:"verification"`
}

// VerifiedPrimaryEmail returns the user's primary email address, or the first
// verified one when no primary is set. Unverified addresses are never returned,
// because domain-based workspace discovery treats the address as proof of ownership.
func (u *ClerkUser) VerifiedPrimaryEmail() (string, bool) {
	var fallback string
	for _, e := range u.EmailAddresses {
		if e.Verification.Status != "verified" || e.EmailAddress == "" {
			continue
		}
		if u.PrimaryEmailAddressID != "" && e.ID == u.PrimaryEmailAddressID {
			return e.EmailAddress, true
		}
		if fallback == "" {
			fallback = e.EmailAddress
		}
	}
	if u.PrimaryEmailAddressID != "" {
		return "", false
	}
	return fallback, fallback != ""
}

// NewClerkClient creates a new Clerk client
func NewClerkClient(config *entities.Config, logger *Logger) *ClerkClient {
	return &ClerkClient{
		config: config,
		client: &http.Client{},
		logger: logger,
	}
}

// GetUser retrieves a user from Clerk by user ID
func (c *ClerkClient) GetUser(ctx context.Context, userID string) (*ClerkUser, error) {
	url := c.apiURL("/users/" + userID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to create Clerk API request")
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.ClerkSecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to call Clerk API")
		return nil, fmt.Errorf("failed to call Clerk API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		c.logger.WithContext(ctx).Error("Clerk API returned non-200 status")
		return nil, fmt.Errorf("clerk API returned status %d", resp.StatusCode)
	}

	var user ClerkUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to decode Clerk user response")
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &user, nil
}

// CreateUserRequest represents the request to create a user in Clerk
type CreateUserRequest struct {
	EmailAddress    []string `json:"email_address"`
	FirstName       string   `json:"first_name,omitempty"`
	LastName        string   `json:"last_name,omitempty"`
	LegalAcceptedAt string   `json:"legal_accepted_at,omitempty"`
}

// CreateUser creates a new user in Clerk
func (c *ClerkClient) CreateUser(ctx context.Context, email, firstName, lastName string) (*ClerkUser, error) {
	url := c.apiURL("/users")

	reqBody := CreateUserRequest{
		EmailAddress:    []string{email},
		FirstName:       firstName,
		LastName:        lastName,
		LegalAcceptedAt: time.Now().UTC().Format(time.RFC3339),
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to marshal Clerk user creation request")
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to create Clerk user creation request")
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.ClerkSecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to call Clerk API for user creation")
		return nil, fmt.Errorf("failed to call Clerk API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		c.logger.WithContext(ctx).WithField("status_code", resp.StatusCode).Error("Clerk API returned non-200/201 status")
		return nil, fmt.Errorf("clerk API returned status %d", resp.StatusCode)
	}

	var user ClerkUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to decode Clerk user creation response")
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &user, nil
}

// DeleteUser deletes a user from Clerk by user ID
func (c *ClerkClient) DeleteUser(ctx context.Context, userID string) error {
	url := c.apiURL("/users/" + userID)

	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to create Clerk delete user request")
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.ClerkSecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to call Clerk API for user deletion")
		return fmt.Errorf("failed to call Clerk API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		c.logger.WithContext(ctx).WithField("status_code", resp.StatusCode).Error("Clerk API returned non-200 status on delete")
		return fmt.Errorf("clerk API returned status %d", resp.StatusCode)
	}

	return nil
}

// ClerkAPIError is a non-2xx answer from the Clerk Backend API.
type ClerkAPIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *ClerkAPIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("clerk API returned status %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("clerk API returned status %d", e.StatusCode)
}

// AsClerkAPIError returns the Clerk API error inside err, if there is one.
func AsClerkAPIError(err error) (*ClerkAPIError, bool) {
	var apiErr *ClerkAPIError
	if errors.As(err, &apiErr) {
		return apiErr, true
	}
	return nil, false
}

func (c *ClerkClient) apiURL(path string) string {
	base := c.BaseURL
	if base == "" {
		base = clerkAPIBaseURL
	}
	return base + path
}

// call sends one Clerk Backend API request. body and out may be nil.
func (c *ClerkClient) call(ctx context.Context, method, path string, body, out interface{}) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.apiURL(path), reader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.config.ClerkSecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to call Clerk API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &ClerkAPIError{StatusCode: resp.StatusCode}
		var payload struct {
			Errors []struct {
				Code        string `json:"code"`
				Message     string `json:"message"`
				LongMessage string `json:"long_message"`
			} `json:"errors"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&payload) == nil && len(payload.Errors) > 0 {
			apiErr.Code = payload.Errors[0].Code
			apiErr.Message = payload.Errors[0].LongMessage
			if apiErr.Message == "" {
				apiErr.Message = payload.Errors[0].Message
			}
		}
		return apiErr
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}
	return nil
}

// SetUserPassword replaces a Clerk user's password and signs out their other sessions.
// Clerk applies its own password rules (length, breach check) and answers 422 when they fail.
func (c *ClerkClient) SetUserPassword(ctx context.Context, userID, password string) error {
	body := map[string]interface{}{
		"password":                   password,
		"sign_out_of_other_sessions": true,
	}
	if err := c.call(ctx, http.MethodPatch, "/users/"+userID, body, nil); err != nil {
		return fmt.Errorf("set clerk password: %w", err)
	}
	return nil
}

// CreateEmailAddress adds an email address to a Clerk user.
func (c *ClerkClient) CreateEmailAddress(ctx context.Context, userID, email string, verified, primary bool) (*ClerkEmailAddress, error) {
	body := map[string]interface{}{
		"user_id":       userID,
		"email_address": email,
		"verified":      verified,
		"primary":       primary,
	}
	var addr ClerkEmailAddress
	if err := c.call(ctx, http.MethodPost, "/email_addresses", body, &addr); err != nil {
		return nil, fmt.Errorf("create clerk email address: %w", err)
	}
	return &addr, nil
}

// SetPrimaryEmailAddress makes an existing address the user's primary one.
func (c *ClerkClient) SetPrimaryEmailAddress(ctx context.Context, userID, emailAddressID string) error {
	body := map[string]interface{}{"primary_email_address_id": emailAddressID}
	if err := c.call(ctx, http.MethodPatch, "/users/"+userID, body, nil); err != nil {
		return fmt.Errorf("set clerk primary email: %w", err)
	}
	return nil
}

// DeleteEmailAddress removes an email address. Clerk refuses to delete the primary one.
func (c *ClerkClient) DeleteEmailAddress(ctx context.Context, emailAddressID string) error {
	if err := c.call(ctx, http.MethodDelete, "/email_addresses/"+emailAddressID, nil, nil); err != nil {
		return fmt.Errorf("delete clerk email address: %w", err)
	}
	return nil
}
