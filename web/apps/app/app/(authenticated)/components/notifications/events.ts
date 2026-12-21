// Side-effect-free constants for notification UI events. Importing this module
// must not pull in any renderer registrations.

// Custom DOM event the InvitationNotificationWrapper subscribes to so that
// clicking an invitation in the notification drawer opens the accept/decline
// dialog instead of routing the user to /settings/members.
export const INVITATION_OPEN_EVENT = "texau:invitation:open";
