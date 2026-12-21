// Import each type file to trigger its registerNotificationRenderer() side effects.
// This barrel is imported once (inside NotificationDrawer) so registrations happen
// before the first render.
import "./workspace_member_invited";
import "./workspace_member_joined";
import "./table_ran";
import "./workspace_member_role_change";
import "./scheduled_job_failed";
import "./credits_threshold";
