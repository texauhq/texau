package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// NotificationType constants (re-exported for backward compatibility)
const (
	NotificationTypeInvite                = events.NotificationTypeInvite
	NotificationTypeInviteReminder        = events.NotificationTypeInviteReminder
	NotificationTypeInviteFinal           = events.NotificationTypeInviteFinal
	NotificationTypeScheduler             = events.NotificationTypeScheduler
	NotificationTypeJob                   = events.NotificationTypeJob
	NotificationTypeAccessGranted         = events.NotificationTypeAccessGranted
	NotificationTypeCreditsWarning        = events.NotificationTypeCreditsWarning
	NotificationTypeCreditsLow            = events.NotificationTypeCreditsLow
	NotificationTypeCreditsExhausted      = events.NotificationTypeCreditsExhausted
	NotificationTypeTableLimitReached     = events.NotificationTypeTableLimitReached
	NotificationTypeIntegrationDisconnect = events.NotificationTypeIntegrationDisconnect
	NotificationTypeIntegrationReminder   = events.NotificationTypeIntegrationReminder
	NotificationTypeOwnershipTransferred  = events.NotificationTypeOwnershipTransferred
	NotificationTypeMemberJoined          = events.NotificationTypeMemberJoined
)

// NotificationPayload is an alias to events.NotificationPayload for backward compatibility
type NotificationPayload = events.NotificationPayload

// NotificationHandler handles different types of notifications
type NotificationHandler struct {
	emailProvider  clients.EmailProvider
	slackClient    *clients.SlackClient
	teamsClient    *clients.TeamsClient
	logger         *clients.Logger
	frontendURL    string
	repo           data.RepositoryManager
	secretsManager secretsmanager.Client
	config         *entities.Config
}

// NewNotificationHandler creates a new notification handler
func NewNotificationHandler(emailProvider clients.EmailProvider, slackClient *clients.SlackClient, teamsClient *clients.TeamsClient, logger *clients.Logger, frontendURL string, repo data.RepositoryManager, secretsManager secretsmanager.Client, config *entities.Config) *NotificationHandler {
	return &NotificationHandler{
		emailProvider:  withEditionLogo(emailProvider, config, frontendURL),
		slackClient:    slackClient,
		teamsClient:    teamsClient,
		logger:         logger,
		frontendURL:    frontendURL,
		repo:           repo,
		secretsManager: secretsManager,
		config:         config,
	}
}

// appLink returns hostedDefault when appURL is empty. Otherwise it joins
// path onto appURL with one slash between them.
func appLink(appURL, path, hostedDefault string) string {
	if appURL == "" {
		return hostedDefault
	}
	return strings.TrimRight(appURL, "/") + path
}

func (h *NotificationHandler) appURL() string {
	if h == nil || h.config == nil {
		return ""
	}
	return h.config.AppURL
}

func (h *NotificationHandler) supportEmail() string {
	if h == nil || h.config == nil || h.config.SupportEmail == "" {
		return "support@texau.com"
	}
	return h.config.SupportEmail
}

// HandleInvite handles invite type notifications
func (h *NotificationHandler) HandleInvite(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling invite notification")

	// HTML escape all user-supplied fields to prevent XSS (only use in HTML body, not plain-text subject)
	escapedInviterName := html.EscapeString(notification.InviterName)
	escapedWorkspaceName := html.EscapeString(notification.WorkspaceName)
	escapedInviterEmail := html.EscapeString(notification.InviterEmail)
	escapedRole := html.EscapeString(notification.Role)

	// Fetch organization-specific webhook URLs from SSM
	var slackWebhookURL, teamsWebhookURL string
	slackWebhookURL, teamsWebhookURL = h.fetchWebhookURLsFromSSM(ctx, notification.WorkspaceID)

	// Build personalized subject and message (use raw values — subject is plain text, not HTML)
	subject := fmt.Sprintf("%s invited you to join %s on TexAu", notification.InviterName, notification.WorkspaceName)
	if notification.InviterName == "" {
		subject = fmt.Sprintf("You've been invited to join %s on TexAu", notification.WorkspaceName)
	}

	// Build invite URL with query parameters. Local mode puts the acceptance
	// secret in inviteId; hosted keeps the invite id. An empty secret is a no-op.
	linkID := notification.InviteID
	if notification.AcceptanceToken != "" {
		linkID = notification.AcceptanceToken
	}
	inviteURL := fmt.Sprintf("%s/invite?sender=%s&workspace=%s&inviteId=%s",
		h.frontendURL,
		url.QueryEscape(notification.InviterName),
		url.QueryEscape(notification.WorkspaceName),
		url.QueryEscape(linkID))

	daysUntilExpiry := notification.DaysUntilExpiry
	if daysUntilExpiry <= 0 {
		daysUntilExpiry = 7 // default expiry
	}

	declineURL := fmt.Sprintf("%s/invite/decline?inviteId=%s", h.frontendURL, url.QueryEscape(linkID))

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TexAu Workspace Invitation</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #ffffff;">
    <table role="presentation" style="width: 100%%; border-collapse: collapse; background: linear-gradient(180deg, #f8f9fa 0%%, #ffffff 100%%);">
        <tr>
            <td style="padding: 60px 20px;">
                <table role="presentation" style="max-width: 600px; margin: 0 auto; background-color: #FFFFFF; border: 1px solid #e5e7eb; border-radius: 8px; overflow: hidden;">
                    <tr>
                        <td style="padding: 40px 40px 24px; text-align: center; background-color: #ffffff;">
                            <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px;">
                            <div style="height: 3px; background: linear-gradient(90deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); border-radius: 2px;"></div>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 36px 40px 24px; text-align: center;">
                            <h1 style="margin: 0; font-size: 24px; font-weight: 600; color: #111827; letter-spacing: -0.3px;">
                                You've been invited to join a workspace
                            </h1>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px 16px;">
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                Hi there,
                            </p>
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                <strong style="color: #111827;">%s</strong> has invited you to join the <strong style="color: #111827;">%s</strong> workspace as a <strong style="color: #111827;">%s</strong>.
                            </p>
                            <p style="margin: 0 0 28px; font-size: 14px; line-height: 1.6; color: #6b7280;">
                                This invitation expires in <strong>%d days</strong>.
                            </p>
                            <table role="presentation" style="margin: 0 auto;">
                                <tr>
                                    <td style="text-align: center; padding: 4px 8px;">
                                        <a href="%s" style="display: inline-block; padding: 13px 32px; background: linear-gradient(135deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); color: #FFFFFF; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; letter-spacing: 0.5px; box-shadow: 0 2px 12px rgba(159, 54, 212, 0.3);">
                                            Accept Invitation
                                        </a>
                                    </td>
                                    <td style="text-align: center; padding: 4px 8px;">
                                        <a href="%s" style="display: inline-block; padding: 13px 32px; background: #ffffff; color: #6b7280; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; border: 1px solid #d1d5db;">
                                            Decline
                                        </a>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 24px 40px; background-color: #f9fafb; border-top: 1px solid #e5e7eb;">
                            <p style="margin: 0; font-size: 12px; line-height: 1.6; color: #9ca3af; text-align: center;">
                                If you didn't expect this invite, you can safely ignore this email.
                            </p>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 16px 40px; text-align: center; background-color: #f9fafb;">
                            <p style="margin: 0; font-size: 11px; color: #d1d5db;">
                                &copy; %d TexAu. All rights reserved.
                            </p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`, escapedInviterName, escapedWorkspaceName, escapedRole, daysUntilExpiry, inviteURL, declineURL, time.Now().Year())

	// Send notification based on channel preference
	var emailErr, slackErr, teamsErr error

	switch notification.Channel {
	case events.NotificationChannelEmail, "":
		// Default to email if no channel specified
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
	case events.NotificationChannelSlack:
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendInviteNotification(ctx, channel,
				escapedWorkspaceName, escapedInviterName, escapedInviterEmail, escapedRole, inviteURL)
		})
	case events.NotificationChannelTeams:
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendInviteNotificationToWebhook(ctx, webhookURL,
				escapedWorkspaceName, escapedInviterName, escapedInviterEmail, escapedRole, inviteURL)
		})
	case events.NotificationChannelAll:
		// Send to all channels: email, slack, and teams
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendInviteNotification(ctx, channel,
				escapedWorkspaceName, escapedInviterName, escapedInviterEmail, escapedRole, inviteURL)
		})
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendInviteNotificationToWebhook(ctx, webhookURL,
				escapedWorkspaceName, escapedInviterName, escapedInviterEmail, escapedRole, inviteURL)
		})
	}

	// Return error if any notification failed
	if emailErr != nil {
		return fmt.Errorf("email notification failed: %w", emailErr)
	}
	if slackErr != nil {
		return fmt.Errorf("slack notification failed: %w", slackErr)
	}
	if teamsErr != nil {
		return fmt.Errorf("teams notification failed: %w", teamsErr)
	}

	return nil
}

// HandleInviteReminder handles invite reminder notifications (48h and 5-day final)
func (h *NotificationHandler) HandleInviteReminder(ctx context.Context, notification *NotificationPayload, isFinal bool) error {
	h.logger.Info(ctx, "Handling invite reminder notification")

	escapedInviterName := html.EscapeString(notification.InviterName)
	escapedWorkspaceName := html.EscapeString(notification.WorkspaceName)

	linkID := notification.InviteID
	if notification.AcceptanceToken != "" {
		linkID = notification.AcceptanceToken
	}
	inviteURL := fmt.Sprintf("%s/invite?sender=%s&workspace=%s&inviteId=%s",
		h.frontendURL,
		url.QueryEscape(notification.InviterName),
		url.QueryEscape(notification.WorkspaceName),
		url.QueryEscape(linkID))

	var subject, bodyText string
	if isFinal {
		subject = fmt.Sprintf("Your invite to %s expires tomorrow", notification.WorkspaceName)
		bodyText = fmt.Sprintf("This is your final reminder. Your invitation to join <strong>%s</strong> on TexAu expires tomorrow.", escapedWorkspaceName)
	} else {
		subject = fmt.Sprintf("Reminder: You have a pending invite to %s", notification.WorkspaceName)
		bodyText = fmt.Sprintf("<strong>%s</strong> is waiting for you to accept your invitation to the <strong>%s</strong> workspace on TexAu.", escapedInviterName, escapedWorkspaceName)
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TexAu Invitation Reminder</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #ffffff;">
    <table role="presentation" style="width: 100%%; border-collapse: collapse; background: linear-gradient(180deg, #f8f9fa 0%%, #ffffff 100%%);">
        <tr>
            <td style="padding: 60px 20px;">
                <table role="presentation" style="max-width: 600px; margin: 0 auto; background-color: #FFFFFF; border: 1px solid #e5e7eb; border-radius: 8px; overflow: hidden;">
                    <tr>
                        <td style="padding: 40px 40px 24px; text-align: center; background-color: #ffffff;">
                            <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px;">
                            <div style="height: 3px; background: linear-gradient(90deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); border-radius: 2px;"></div>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 36px 40px 28px;">
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">Hi there,</p>
                            <p style="margin: 0 0 28px; font-size: 15px; line-height: 1.7; color: #4b5563;">%s</p>
                            <table role="presentation" style="margin: 0 auto;">
                                <tr>
                                    <td style="text-align: center;">
                                        <a href="%s" style="display: inline-block; padding: 13px 40px; background: linear-gradient(135deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); color: #FFFFFF; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; letter-spacing: 0.5px; box-shadow: 0 2px 12px rgba(159, 54, 212, 0.3);">
                                            Accept Invitation
                                        </a>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 24px 40px; background-color: #f9fafb; border-top: 1px solid #e5e7eb;">
                            <p style="margin: 0; font-size: 12px; line-height: 1.6; color: #9ca3af; text-align: center;">
                                If you didn't expect this invite, you can safely ignore this email.
                            </p>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 16px 40px; text-align: center; background-color: #f9fafb;">
                            <p style="margin: 0; font-size: 11px; color: #d1d5db;">&copy; %d TexAu. All rights reserved.</p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`, bodyText, inviteURL, time.Now().Year())

	err := h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
	if err != nil {
		return fmt.Errorf("email notification failed: %w", err)
	}
	return nil
}

// HandleIntegrationDisconnected handles the integration disconnected email
func (h *NotificationHandler) HandleIntegrationDisconnected(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling integration disconnected notification")

	escapedProviderName := html.EscapeString(notification.ProviderName)

	subject := fmt.Sprintf("%s disconnected — your automations may be affected", escapedProviderName)

	reconnectURL := fmt.Sprintf("%s/settings/integrations", h.frontendURL)

	// Build affected tables list (show up to 3, then "and N more")
	affectedTablesHTML := ""
	for i, table := range notification.AffectedTables {
		if i >= 3 {
			remaining := len(notification.AffectedTables) - 3
			affectedTablesHTML += fmt.Sprintf(`
                            <li style="margin: 0 0 8px; font-size: 14px; color: #4b5563;">
                                <em>and %d more...</em>
                            </li>`, remaining)
			break
		}
		escapedTable := html.EscapeString(table)
		affectedTablesHTML += fmt.Sprintf(`
                            <li style="margin: 0 0 8px; font-size: 14px; color: #4b5563;">
                                <strong>%s</strong> — scheduled runs will fail
                            </li>`, escapedTable)
	}

	affectedSection := ""
	if affectedTablesHTML != "" {
		affectedSection = fmt.Sprintf(`
                    <tr>
                        <td style="padding: 0 40px 16px;">
                            <p style="margin: 0 0 8px; font-size: 14px; font-weight: 600; color: #374151;">This affects:</p>
                            <ul style="margin: 0; padding-left: 20px;">
                                %s
                            </ul>
                        </td>
                    </tr>`, affectedTablesHTML)
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TexAu Integration Disconnected</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #ffffff;">
    <table role="presentation" style="width: 100%%; border-collapse: collapse; background: linear-gradient(180deg, #fff7ed 0%%, #ffffff 100%%);">
        <tr>
            <td style="padding: 60px 20px;">
                <table role="presentation" style="max-width: 600px; margin: 0 auto; background-color: #FFFFFF; border: 1px solid #fed7aa; border-radius: 8px; overflow: hidden;">
                    <tr>
                        <td style="padding: 40px 40px 24px; text-align: center; background-color: #ffffff;">
                            <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px;">
                            <div style="height: 3px; background: linear-gradient(90deg, #f97316 0%%, #ea580c 100%%); border-radius: 2px;"></div>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 36px 40px 24px; text-align: center;">
                            <h1 style="margin: 0; font-size: 24px; font-weight: 600; color: #9a3412; letter-spacing: -0.3px;">
                                %s integration disconnected
                            </h1>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px 16px;">
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">Hi there,</p>
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                The <strong>%s</strong> integration has been disconnected. Automations using this integration will fail until you reconnect.
                            </p>
                        </td>
                    </tr>
                    %s
                    <tr>
                        <td style="padding: 0 40px 28px;">
                            <table role="presentation" style="margin: 0 auto;">
                                <tr>
                                    <td style="text-align: center; padding: 4px 8px;">
                                        <a href="%s" style="display: inline-block; padding: 13px 32px; background: linear-gradient(135deg, #f97316 0%%, #ea580c 100%%); color: #FFFFFF; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; letter-spacing: 0.5px;">
                                            Reconnect %s
                                        </a>
                                    </td>
                                    <td style="text-align: center; padding: 4px 8px;">
                                        <a href="%s" style="display: inline-block; padding: 13px 32px; background: #ffffff; color: #6b7280; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; border: 1px solid #d1d5db;">
                                            View All Integrations
                                        </a>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 16px 40px; text-align: center; background-color: #f9fafb; border-top: 1px solid #e5e7eb;">
                            <p style="margin: 0; font-size: 11px; color: #d1d5db;">&copy; %d TexAu. All rights reserved.</p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`, escapedProviderName, escapedProviderName, affectedSection, reconnectURL, escapedProviderName, reconnectURL, time.Now().Year())

	err := h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
	if err != nil {
		return fmt.Errorf("email notification failed: %w", err)
	}
	return nil
}

// HandleScheduler handles scheduler type notifications
func (h *NotificationHandler) HandleScheduler(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling scheduler notification")

	// Fetch organization-specific webhook URLs from SSM
	var slackWebhookURL, teamsWebhookURL string
	slackWebhookURL, teamsWebhookURL = h.fetchWebhookURLsFromSSM(ctx, notification.WorkspaceID)

	subject := "TexAU Workflow Scheduled Successfully"
	statusMessage := notification.Message
	if statusMessage == "" {
		statusMessage = "Your workflow has been scheduled and will run at the specified time."
	}

	// HTML escape all user-supplied fields to prevent XSS
	escapedStatusMessage := html.EscapeString(statusMessage)
	escapedJobID := html.EscapeString(notification.JobID)
	escapedStatus := html.EscapeString(notification.Status)
	jobLink := html.EscapeString(appLink(h.appURL(), "/jobs/"+notification.JobID, "https://app.texau.com/jobs/"+notification.JobID))

	body := fmt.Sprintf(`
		<!DOCTYPE html>
		<html>
		<head>
			<style>
				body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
				.container { max-width: 600px; margin: 0 auto; padding: 20px; }
				.header { background-color: #10B981; color: white; padding: 20px; text-align: center; border-radius: 5px 5px 0 0; }
				.content { background-color: #f9f9f9; padding: 30px; border-radius: 0 0 5px 5px; }
				.info-box { background-color: white; padding: 15px; border-left: 4px solid #10B981; margin: 20px 0; }
				.button { display: inline-block; padding: 12px 24px; background-color: #10B981; color: white; text-decoration: none; border-radius: 5px; margin: 20px 0; }
				.footer { text-align: center; margin-top: 20px; font-size: 12px; color: #666; }
			</style>
		</head>
		<body>
			<div class="container">
				<div class="header">
					<h1>Workflow Scheduled</h1>
				</div>
				<div class="content">
					<p>Hi there,</p>
					<p>%s</p>
					<div class="info-box">
						<strong>Job ID:</strong> %s<br>
						<strong>Status:</strong> %s
					</div>
					<div style="text-align: center;">
						<a href="%s" class="button">View Job Details</a>
					</div>
					<p>You will receive another notification when your workflow execution completes.</p>
					<p>Best regards,<br>The TexAU Team</p>
				</div>
				<div class="footer">
					<p>&copy; %d TexAU. All rights reserved.</p>
				</div>
			</div>
		</body>
		</html>
	`, escapedStatusMessage, escapedJobID, escapedStatus, jobLink, time.Now().Year())

	jobURL := fmt.Sprintf("%s/jobs/%s", h.frontendURL, escapedJobID)

	// Send notification based on channel preference
	var emailErr, slackErr, teamsErr error

	switch notification.Channel {
	case events.NotificationChannelEmail, "":
		// Default to email if no channel specified
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
	case events.NotificationChannelSlack:
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendSchedulerNotification(ctx, channel,
				escapedJobID, escapedStatus, escapedStatusMessage, jobURL)
		})
	case events.NotificationChannelTeams:
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendSchedulerNotificationToWebhook(ctx, webhookURL,
				escapedJobID, escapedStatus, escapedStatusMessage, jobURL)
		})
	case events.NotificationChannelAll:
		// Send to all channels: email, slack, and teams
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendSchedulerNotification(ctx, channel,
				escapedJobID, escapedStatus, escapedStatusMessage, jobURL)
		})
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendSchedulerNotificationToWebhook(ctx, webhookURL,
				escapedJobID, escapedStatus, escapedStatusMessage, jobURL)
		})
	}

	// Return error if any notification failed
	if emailErr != nil {
		return fmt.Errorf("email notification failed: %w", emailErr)
	}
	if slackErr != nil {
		return fmt.Errorf("slack notification failed: %w", slackErr)
	}
	if teamsErr != nil {
		return fmt.Errorf("teams notification failed: %w", teamsErr)
	}

	return nil
}

// HandleJob handles job type notifications
func (h *NotificationHandler) HandleJob(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling job notification")

	// Fetch organization-specific webhook URLs from SSM
	var slackWebhookURL, teamsWebhookURL string
	slackWebhookURL, teamsWebhookURL = h.fetchWebhookURLsFromSSM(ctx, notification.WorkspaceID)

	escapedJobID := html.EscapeString(notification.JobID)
	escapedStatus := html.EscapeString(notification.Status)
	escapedMessage := html.EscapeString(notification.Message)

	if escapedMessage == "" {
		escapedMessage = "Your workflow execution has completed."
	}

	jobURL := fmt.Sprintf("%s/jobs/%s", h.frontendURL, escapedJobID)

	// Send notification based on channel preference
	var slackErr, teamsErr error

	switch notification.Channel {
	case events.NotificationChannelEmail, "":
		// Default to email if no channel specified (can implement email template here)
		h.logger.Info(ctx, "Email notification for job completion not yet fully implemented")
	case events.NotificationChannelSlack:
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendJobNotification(ctx, channel,
				escapedJobID, escapedStatus, escapedMessage, jobURL)
		})
	case events.NotificationChannelTeams:
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendJobNotificationToWebhook(ctx, webhookURL,
				escapedJobID, escapedStatus, escapedMessage, jobURL)
		})
	case events.NotificationChannelAll:
		// Send to all channels: email, slack, and teams
		// Implement email notification here when ready
		slackErr = h.sendSlackNotifications(ctx, notification, slackWebhookURL, func(channel string) error {
			return h.slackClient.SendJobNotification(ctx, channel,
				escapedJobID, escapedStatus, escapedMessage, jobURL)
		})
		teamsErr = h.sendTeamsNotifications(ctx, notification, teamsWebhookURL, func(webhookURL string) error {
			return h.teamsClient.SendJobNotificationToWebhook(ctx, webhookURL,
				escapedJobID, escapedStatus, escapedMessage, jobURL)
		})
	}

	// Return error if Slack or Teams notification failed
	if slackErr != nil {
		return fmt.Errorf("slack notification failed: %w", slackErr)
	}
	if teamsErr != nil {
		return fmt.Errorf("teams notification failed: %w", teamsErr)
	}

	return nil
}

// HandleAccessGranted handles access_granted type notifications
func (h *NotificationHandler) HandleAccessGranted(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling access_granted notification")

	// Build personalized subject and message
	subject := "Your TexAu Access is Approved!"

	// Build the new email template
	body := `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TexAu Access Approved</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #FFFFFF;">
    <table role="presentation" style="width: 100%; border-collapse: collapse; background: linear-gradient(180deg, #F8F9FA 0%, #FFFFFF 100%);">
        <tr>
            <td style="padding: 60px 20px;">
                <table role="presentation" style="max-width: 600px; margin: 0 auto; background-color: #FFFFFF; border: 1px solid #E5E7EB; border-radius: 8px; overflow: hidden;">
                    <!-- Logo Section - Simple with line -->
                    <tr>
                        <td style="padding: 40px 40px 24px; text-align: center; background-color: #FFFFFF;">
                            <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/master-logo_main_outlined.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
                        </td>
                    </tr>

                    <!-- Gradient Line -->
                    <tr>
                        <td style="padding: 0 40px;">
                            <div style="height: 3px; background: linear-gradient(90deg, #C65373 0%, #9F36D4 50%, #3E63B6 100%); border-radius: 2px;"></div>
                        </td>
                    </tr>

                    <!-- Header Section -->
                    <tr>
                        <td style="padding: 36px 40px 24px; text-align: center;">
                            <h1 style="margin: 0; font-size: 28px; font-weight: 600; color: #111827; letter-spacing: -0.5px;">
                                Your access is approved!
                            </h1>
                        </td>
                    </tr>

                    <!-- Greeting Section -->
                    <tr>
                        <td style="padding: 0 40px 28px;">
                            <p style="margin: 0 0 28px; font-size: 15px; line-height: 1.7; color: #4B5563; text-align: center;">
                                Great news! Your access request has been approved. Your account is now active and ready to use. You can log in to TexAu and start running reliable data workflows for your team.
                            </p>

                            <!-- Primary Button -->
                            <table role="presentation" style="margin: 0 auto;">
                                <tr>
                                    <td style="text-align: center; padding: 12px 0;">
                                        <a href="{{WELCOME_URL}}" style="display: inline-block; padding: 13px 40px; background: linear-gradient(135deg, #C65373 0%, #9F36D4 50%, #3E63B6 100%); color: #FFFFFF; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; letter-spacing: 0.5px; box-shadow: 0 2px 12px rgba(159, 54, 212, 0.3); transition: all 0.2s;">
                                            Log In to TexAu »
                                        </a>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>

                    <!-- Getting Started Section - Clean card style -->
                    <tr>
                        <td style="padding: 24px 40px;">
                            <div style="background: #FFFFFF; border: 1px solid #E5E7EB; border-radius: 8px; padding: 24px; box-shadow: 0 1px 3px rgba(0,0,0,0.05);">
                                <h3 style="margin: 0 0 24px; font-size: 18px; font-weight: 600; color: #111827; text-align: center;">
                                    Next steps:
                                </h3>

                                <!-- Steps in a clean layout -->
                                <table role="presentation" style="width: 100%;">
                                    <tr>
                                        <td style="padding: 0 15px 0 0; width: 50%; vertical-align: top;">
                                            <div style="text-align: center; margin-bottom: 12px;">
                                                <span style="display: inline-block; width: 28px; height: 28px; background: #F3F4F6; color: #6B7280; border-radius: 6px; line-height: 28px; font-weight: 600; font-size: 14px;">1</span>
                                            </div>
                                            <p style="margin: 0; font-size: 14px; color: #374151; text-align: center; line-height: 1.4;">
                                                Visit TexAu Platform
                                            </p>
                                        </td>
                                        <td style="padding: 0 0 0 15px; width: 50%; vertical-align: top;">
                                            <div style="text-align: center; margin-bottom: 12px;">
                                                <span style="display: inline-block; width: 28px; height: 28px; background: #F3F4F6; color: #6B7280; border-radius: 6px; line-height: 28px; font-weight: 600; font-size: 14px;">2</span>
                                            </div>
                                            <p style="margin: 0; font-size: 14px; color: #374151; text-align: center; line-height: 1.4;">
                                                Log In with Your Email
                                            </p>
                                        </td>
                                    </tr>
                                </table>
                            </div>
                        </td>
                    </tr>

                    <!-- Support Section -->
                    <tr>
                        <td style="padding: 0 40px 36px;">
                            <p style="margin: 0; font-size: 14px; line-height: 1.6; color: #6B7280; text-align: center;">
                                Have questions? Our support team is here to help. Simply reply to this email or reach out to {{SUPPORT_EMAIL}}.
                            </p>
                        </td>
                    </tr>

                    <!-- Alternative Link Section -->
                    <tr>
                        <td style="padding: 20px 40px; background-color: #F9FAFB; border-top: 1px solid #E5E7EB;">
                            <p style="margin: 0; font-size: 12px; line-height: 1.6; color: #9CA3AF; text-align: center;">
                                Button not working? Paste the following link into your browser:<br>
                                <a href="{{WELCOME_URL}}" style="color: #1268C5; text-decoration: none; word-break: break-all;">
                                    {{WELCOME_URL}}
                                </a>
                            </p>
                        </td>
                    </tr>

                    <!-- Footer with Social Links -->
                    <tr>
                        <td style="padding: 24px 40px; background-color: #F9FAFB;">
                            <table role="presentation" style="width: 100%;">
                                <tr>
                                    <td style="text-align: center; padding-bottom: 16px;">
                                        <p style="margin: 0 0 12px; font-size: 12px; color: #6B7280; font-weight: 600;">Follow us:</p>
                                        <div style="text-align: center;">
                                            <a href="https://www.instagram.com/texau_hq/" style="display: inline-block; margin: 0 8px;">
                                                <img src="https://fzftxhj.stripocdn.email/content/assets/img/social-icons/circle-colored/instagram-circle-colored.png" alt="Instagram" width="24" height="24" style="border: 0;">
                                            </a>
                                            <a href="https://www.youtube.com/@TexAu" style="display: inline-block; margin: 0 8px;">
                                                <img src="https://fzftxhj.stripocdn.email/content/assets/img/social-icons/circle-colored/youtube-circle-colored.png" alt="YouTube" width="24" height="24" style="border: 0;">
                                            </a>
                                            <a href="https://www.linkedin.com/company/texauhq" style="display: inline-block; margin: 0 8px;">
                                                <img src="https://fzftxhj.stripocdn.email/content/assets/img/social-icons/circle-colored/linkedin-circle-colored.png" alt="LinkedIn" width="24" height="24" style="border: 0;">
                                            </a>
                                        </div>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="text-align: center; border-top: 1px solid #E5E7EB; padding-top: 16px;">
                                        <p style="margin: 0; font-size: 11px; color: #D1D5DB;">
                                            If you would not like to receive this email,
                                            <a href="#" style="color: #1268C5; text-decoration: none;">unsubscribe here</a>.
                                        </p>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`

	body = strings.NewReplacer(
		"{{WELCOME_URL}}", html.EscapeString(appLink(h.appURL(), "/", strings.TrimRight(h.frontendURL, "/")+"/")),
		"{{SUPPORT_EMAIL}}", html.EscapeString(h.supportEmail()),
	).Replace(body)

	// Send notification based on channel preference
	var emailErr error

	// For now, only email is implemented for access_granted notifications
	// Slack and Teams notifications can be added later when needed
	switch notification.Channel {
	case events.NotificationChannelEmail, "":
		// Default to email if no channel specified
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
	case events.NotificationChannelSlack:
		h.logger.Info(ctx, "Slack notification for access_granted not yet implemented")
	case events.NotificationChannelTeams:
		h.logger.Info(ctx, "Teams notification for access_granted not yet implemented")
	case events.NotificationChannelAll:
		// Send to email for now
		emailErr = h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
		h.logger.Info(ctx, "Slack and Teams notifications for access_granted not yet implemented")
	}

	// Return error if email notification failed
	if emailErr != nil {
		return fmt.Errorf("email notification failed: %w", emailErr)
	}

	return nil
}

// fetchWebhookURLsFromSSM fetches Slack and Teams webhook URLs from Secrets Manager
func (h *NotificationHandler) fetchWebhookURLsFromSSM(ctx context.Context, workspaceID string) (slackWebhookURL, teamsWebhookURL string) {
	if workspaceID == "" {
		return "", ""
	}

	// Fetch Slack webhook URL from Secrets Manager
	if h.config.SlackPackageID != "" {
		slackApiKey, err := h.repo.GetOrganizationApiKey(ctx, workspaceID, h.config.SlackPackageID)
		if err != nil {
			h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"workspace_id": workspaceID,
				"package_id":   h.config.SlackPackageID,
			}).Warn("Failed to fetch Slack OrganizationApiKey")
		} else if slackApiKey.ExternalSecretReference != nil && *slackApiKey.ExternalSecretReference != "" {
			// The external secret reference is in the format "workspaceID/packageID"
			// The orgID is stored in the OrganizationApiKey record
			value, err := h.secretsManager.Get(ctx, slackApiKey.OrganizationID, *slackApiKey.ExternalSecretReference)
			if err != nil {
				h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"workspace_id":     workspaceID,
					"org_id":           slackApiKey.OrganizationID,
					"secret_reference": *slackApiKey.ExternalSecretReference,
				}).Warn("Failed to fetch Slack webhook URL from Secrets Manager")
			} else if value != nil {
				// Convert the value to string
				if strValue, ok := value.(string); ok && strValue != "" {
					slackWebhookURL = strValue
					h.logger.WithFields(ctx, map[string]interface{}{
						"workspace_id": workspaceID,
					}).Info("Fetched Slack webhook URL from Secrets Manager")
				}
			}
		}
	}

	// Fetch Teams webhook URL from Secrets Manager
	if h.config.TeamsPackageID != "" {
		teamsApiKey, err := h.repo.GetOrganizationApiKey(ctx, workspaceID, h.config.TeamsPackageID)
		if err != nil {
			h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"workspace_id": workspaceID,
				"package_id":   h.config.TeamsPackageID,
			}).Warn("Failed to fetch Teams OrganizationApiKey")
		} else if teamsApiKey.ExternalSecretReference != nil && *teamsApiKey.ExternalSecretReference != "" {
			// The external secret reference is in the format "workspaceID/packageID"
			// The orgID is stored in the OrganizationApiKey record
			value, err := h.secretsManager.Get(ctx, teamsApiKey.OrganizationID, *teamsApiKey.ExternalSecretReference)
			if err != nil {
				h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"workspace_id":     workspaceID,
					"org_id":           teamsApiKey.OrganizationID,
					"secret_reference": *teamsApiKey.ExternalSecretReference,
				}).Warn("Failed to fetch Teams webhook URL from Secrets Manager")
			} else if value != nil {
				// Convert the value to string
				if strValue, ok := value.(string); ok && strValue != "" {
					teamsWebhookURL = strValue
					h.logger.WithFields(ctx, map[string]interface{}{
						"workspace_id": workspaceID,
					}).Info("Fetched Teams webhook URL from Secrets Manager")
				}
			}
		}
	}

	return slackWebhookURL, teamsWebhookURL
}

func (h *NotificationHandler) sendSlackNotifications(ctx context.Context, notification *NotificationPayload, ssmWebhookURL string, sendFunc func(channel string) error) error {
	// Use SSM webhook URL if provided
	if ssmWebhookURL != "" {
		return sendFunc(ssmWebhookURL)
	}

	h.logger.Warn(ctx, "No Slack webhook URL available from SSM")
	return nil
}

// HandleOwnershipTransferred notifies a user that they have been promoted to a new role
// because the previous owner's account was deleted.
func (h *NotificationHandler) HandleOwnershipTransferred(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling ownership transferred notification")

	escapedWorkspaceName := html.EscapeString(notification.WorkspaceName)
	escapedRole := html.EscapeString(notification.NewRole)
	escapedPreviousOwner := html.EscapeString(notification.PreviousOwnerName)

	subject := fmt.Sprintf("You're now the %s of %s on TexAu", escapedRole, notification.WorkspaceName)

	dashboardURL := fmt.Sprintf("%s/workspaces/%s", h.frontendURL, notification.WorkspaceID)

	previousOwnerLine := ""
	if escapedPreviousOwner != "" {
		previousOwnerLine = fmt.Sprintf(`<p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                The previous owner, <strong>%s</strong>, has left the workspace.
                            </p>`, escapedPreviousOwner)
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TexAu Role Update</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #ffffff;">
    <table role="presentation" style="width: 100%%; border-collapse: collapse; background: linear-gradient(180deg, #f8f9fa 0%%, #ffffff 100%%);">
        <tr>
            <td style="padding: 60px 20px;">
                <table role="presentation" style="max-width: 600px; margin: 0 auto; background-color: #FFFFFF; border: 1px solid #e5e7eb; border-radius: 8px; overflow: hidden;">
                    <tr>
                        <td style="padding: 40px 40px 24px; text-align: center; background-color: #ffffff;">
                            <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 0 40px;">
                            <div style="height: 3px; background: linear-gradient(90deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); border-radius: 2px;"></div>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 36px 40px 28px;">
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">Hi there,</p>
                            <p style="margin: 0 0 16px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                Your role in the <strong>%s</strong> workspace has been updated to <strong>%s</strong>.
                            </p>
                            %s
                            <p style="margin: 0 0 28px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                                You now have full access to manage this workspace. Head to your dashboard to get started.
                            </p>
                            <table role="presentation" style="margin: 0 auto;">
                                <tr>
                                    <td style="text-align: center;">
                                        <a href="%s" style="display: inline-block; padding: 13px 40px; background: linear-gradient(135deg, #C65373 0%%, #9F36D4 50%%, #3E63B6 100%%); color: #FFFFFF; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px; letter-spacing: 0.5px; box-shadow: 0 2px 12px rgba(159, 54, 212, 0.3);">
                                            Go to Workspace
                                        </a>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 24px 40px; background-color: #f9fafb; border-top: 1px solid #e5e7eb;">
                            <p style="margin: 0; font-size: 12px; line-height: 1.6; color: #9ca3af; text-align: center;">
                                If you have questions about this change, please contact your team administrator.
                            </p>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 16px 40px; text-align: center; background-color: #f9fafb;">
                            <p style="margin: 0; font-size: 11px; color: #d1d5db;">&copy; %d TexAu. All rights reserved.</p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`, escapedWorkspaceName, escapedRole, previousOwnerLine, dashboardURL, time.Now().Year())

	return h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, body)
}

// HandleMemberJoined tells a workspace owner that someone joined through the company domain.
func (h *NotificationHandler) HandleMemberJoined(ctx context.Context, notification *NotificationPayload) error {
	h.logger.Info(ctx, "Handling member joined notification")

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>New workspace member</title>
</head>
<body style="margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; background-color: #ffffff;">
    <table role="presentation" style="max-width: 600px; margin: 60px auto; background-color: #ffffff; border: 1px solid #e5e7eb; border-radius: 8px;">
        <tr>
            <td style="padding: 40px 40px 0; text-align: center;">
                <img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png" alt="TexAu Logo" style="max-width: 160px; height: auto;">
            </td>
        </tr>
        <tr>
            <td style="padding: 36px 40px; font-size: 15px; line-height: 1.7; color: #4b5563;">
                <p style="margin: 0 0 16px;"><strong>%s</strong> joined <strong>%s</strong>.</p>
                <p style="margin: 0 0 28px;">They have an email address on your company domain and joined as a Viewer. You can change their role or remove them.</p>
                <a href="%s" style="display: inline-block; padding: 13px 40px; background-color: #9F36D4; color: #ffffff; text-decoration: none; font-size: 14px; font-weight: 600; border-radius: 6px;">See members</a>
            </td>
        </tr>
    </table>
</body>
</html>`, html.EscapeString(notification.MemberName), html.EscapeString(notification.WorkspaceName),
		html.EscapeString(strings.TrimRight(h.frontendURL, "/")+"/settings/members"))

	return h.emailProvider.SendEmail(ctx, notification.RecipientIDs, *notificationSubject(notification), body)
}

// sendTeamsNotifications sends notification to Teams webhook from SSM
func (h *NotificationHandler) sendTeamsNotifications(ctx context.Context, notification *NotificationPayload, ssmWebhookURL string, sendFunc func(webhookURL string) error) error {
	// Use SSM webhook URL if provided
	if ssmWebhookURL != "" {
		return sendFunc(ssmWebhookURL)
	}

	h.logger.Warn(ctx, "No Teams webhook URL available from SSM")
	return nil
}

// PersistNotification stores a Notification record for every dispatched notification.
// It is fire-and-forget: it runs in the background and never blocks the caller.
// One record is created per recipient email; recipients not yet registered as users
// are stored with a nil userId.
func (h *NotificationHandler) PersistNotification(ctx context.Context, notification *NotificationPayload, deliveryErr error) {
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		notifType := notification.Type

		// Derive a human-readable subject from the notification type
		subject := notificationSubject(notification)

		// Map channel to DB enum values (NotificationChannel enum: email, slack, webhook, inApp)
		channels := notificationChannels(notification.Channel)

		// Build the per-channel delivery status array
		channelStatus := buildChannelStatus(notification.Channel, deliveryErr)

		// Determine aggregated status
		aggregatedStatus := models.NotificationAggregatedStatusSuccess
		if deliveryErr != nil {
			aggregatedStatus = models.NotificationAggregatedStatusFailed
		}

		// Optional fields
		var errMsg *string
		if deliveryErr != nil {
			s := deliveryErr.Error()
			errMsg = &s
		}

		var workspaceID *string
		if notification.WorkspaceID != "" {
			workspaceID = &notification.WorkspaceID
		}

		// Metadata: store contextual payload fields for debugging/audit
		metadata := notificationMetadata(notification)

		// Create one record per recipient email.
		// userId is set when the email resolves to a registered user;
		// it is left nil for external recipients (e.g. pending invites) —
		// the DB column is nullable so the row is still persisted for audit.
		for _, email := range notification.RecipientIDs {
			var userID *string

			user, err := h.repo.GetUserByEmail(bgCtx, email)
			if err != nil || user == nil {
				h.logger.WithFields(bgCtx, map[string]interface{}{
					"notification_type": notifType,
					"recipient_email":   email,
				}).Info("Notification recipient is not a registered user — persisting record without userId")
			} else {
				userID = &user.ID
			}

			record := &models.Notification{
				Type:             &notifType,
				UserID:           userID,
				Channels:         channels,
				AggregatedStatus: aggregatedStatus,
				ChannelStatus:    channelStatus,
				WorkspaceID:      workspaceID,
				Subject:          subject,
				ErrorMessage:     errMsg,
				Metadata:         metadata,
			}

			if err := h.repo.CreateNotification(bgCtx, record); err != nil {
				h.logger.WithError(bgCtx, err).WithFields(map[string]interface{}{
					"notification_type": notifType,
					"recipient_email":   email,
				}).Error("Failed to persist notification record")
			}
		}

		// If no recipients (e.g. Slack/Teams-only delivery), still write one audit
		// record with no userId — userId is nullable in the DB.
		if len(notification.RecipientIDs) == 0 {
			record := &models.Notification{
				Type:             &notifType,
				Channels:         channels,
				AggregatedStatus: aggregatedStatus,
				ChannelStatus:    channelStatus,
				WorkspaceID:      workspaceID,
				Subject:          subject,
				ErrorMessage:     errMsg,
				Metadata:         metadata,
			}
			if err := h.repo.CreateNotification(bgCtx, record); err != nil {
				h.logger.WithError(bgCtx, err).WithFields(map[string]interface{}{
					"notification_type": notifType,
				}).Error("Failed to persist notification record (no recipient)")
			}
		}
	}()
}

// HandleTableAlert dispatches an email alert when a zero-credit TableAlertRule triggers on the email channel.
func (h *NotificationHandler) HandleTableAlert(ctx context.Context, notification *NotificationPayload) error {
	if notification == nil || notification.Channel != events.NotificationChannelEmail {
		return nil
	}
	if h.emailProvider == nil || len(notification.RecipientIDs) == 0 {
		return nil
	}
	subject := "Table alert rule triggered"
	body := notification.Message
	if strings.TrimSpace(body) == "" {
		body = "A table alert rule was triggered."
	}
	return h.emailProvider.SendEmail(ctx, notification.RecipientIDs, subject, fmt.Sprintf("<p>%s</p>", html.EscapeString(body)))
}

// notificationSubject returns a short human-readable title for each notification type.
func notificationSubject(n *NotificationPayload) *string {
	var s string
	switch n.Type {
	case events.NotificationTypeInvite:
		s = fmt.Sprintf("Workspace invitation to %s", n.WorkspaceName)
	case events.NotificationTypeInviteReminder:
		s = fmt.Sprintf("Reminder: pending invite to %s", n.WorkspaceName)
	case events.NotificationTypeInviteFinal:
		s = fmt.Sprintf("Final reminder: invite to %s expires soon", n.WorkspaceName)
	case events.NotificationTypeScheduler:
		s = "Scheduled job alert"
	case events.NotificationTypeJob:
		s = fmt.Sprintf("Job %s status update", n.JobID)
	case events.NotificationTypeAccessGranted:
		s = fmt.Sprintf("Access granted to %s", n.WorkspaceName)
	case events.NotificationTypeIntegrationDisconnect:
		s = fmt.Sprintf("Integration disconnected: %s", n.ProviderName)
	case events.NotificationTypeIntegrationReminder:
		s = fmt.Sprintf("Reminder: %s integration still disconnected", n.ProviderName)
	case events.NotificationTypeOwnershipTransferred:
		s = fmt.Sprintf("You are now %s of %s", n.NewRole, n.WorkspaceName)
	case events.NotificationTypeMemberJoined:
		s = fmt.Sprintf("%s joined %s", n.MemberName, n.WorkspaceName)
	case "table_alert_triggered":
		s = "Table alert rule triggered"
	default:
		s = n.Type
	}
	return &s
}

// notificationChannels maps the application channel value to the DB enum array.
// The NotificationChannel DB enum supports: email, slack, webhook, inApp.
// Teams webhooks are mapped to "webhook".
func notificationChannels(ch events.NotificationChannel) pq.StringArray {
	switch ch {
	case events.NotificationChannelEmail, "":
		return pq.StringArray{"email"}
	case events.NotificationChannelSlack:
		return pq.StringArray{"slack"}
	case events.NotificationChannelTeams:
		return pq.StringArray{"webhook"} // Teams uses incoming webhooks
	case events.NotificationChannelAll:
		return pq.StringArray{"email", "slack", "webhook"}
	default:
		return pq.StringArray{"email"}
	}
}

// buildChannelStatus constructs the JSONB channelStatus array — one entry per
// channel the notification was dispatched to. For the "all" fanout, this emits
// three separate entries so per-channel success/failure remains inspectable.
func buildChannelStatus(ch events.NotificationChannel, deliveryErr error) []models.ChannelDeliveryStatus {
	var channelNames []string
	switch ch {
	case events.NotificationChannelEmail, "":
		channelNames = []string{"email"}
	case events.NotificationChannelSlack:
		channelNames = []string{"slack"}
	case events.NotificationChannelTeams:
		channelNames = []string{"webhook"}
	case events.NotificationChannelAll:
		channelNames = []string{"email", "slack", "webhook"}
	default:
		channelNames = []string{string(ch)}
	}

	success := deliveryErr == nil
	var errMsg *string
	if deliveryErr != nil {
		s := deliveryErr.Error()
		errMsg = &s
	}

	timestamp := time.Now().UTC().Format(time.RFC3339)
	status := make([]models.ChannelDeliveryStatus, 0, len(channelNames))
	for _, name := range channelNames {
		status = append(status, models.ChannelDeliveryStatus{
			Channel:      name,
			Success:      success,
			Timestamp:    timestamp,
			ErrorMessage: errMsg,
		})
	}
	return status
}

// notificationMetadata assembles extra contextual fields into a map for the metadata JSONB column.
func notificationMetadata(n *NotificationPayload) json.RawMessage {
	m := map[string]interface{}{
		"notification_id": n.NotificationID,
		"organization_id": n.OrganizationID,
		"recipient_count": len(n.RecipientIDs),
	}
	if n.WorkspaceName != "" {
		m["workspace_name"] = n.WorkspaceName
	}
	if n.InviterName != "" {
		m["inviter_name"] = n.InviterName
	}
	if n.InviterEmail != "" {
		m["inviter_email"] = n.InviterEmail
	}
	if n.Role != "" {
		m["role"] = n.Role
	}
	if n.JobID != "" {
		m["job_id"] = n.JobID
	}
	if n.Status != "" {
		m["status"] = n.Status
	}
	if n.ProviderName != "" {
		m["provider_name"] = n.ProviderName
	}
	if n.TotalAffected > 0 {
		m["total_affected"] = n.TotalAffected
	}
	if n.TotalCredits > 0 {
		m["total_credits"] = n.TotalCredits
		m["used_credits"] = n.UsedCredits
		m["available_credits"] = n.AvailableCredits
	}
	if n.NewRole != "" {
		m["new_role"] = n.NewRole
	}
	if n.MemberName != "" {
		m["member_name"] = n.MemberName
	}
	raw, _ := json.Marshal(m)
	return raw
}
