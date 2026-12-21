package data

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func userStatus(t *testing.T, db *gorm.DB, userID string) (status string, reason, before *string) {
	t.Helper()
	row := db.Raw(`SELECT status::text, "suspendedReason", "statusBeforeSuspension"::text FROM "User" WHERE id = ?`, userID).Row()
	require.NoError(t, row.Scan(&status, &reason, &before))
	return status, reason, before
}

func setStatus(t *testing.T, db *gorm.DB, userID, status string) {
	t.Helper()
	require.NoError(t, db.Exec(`UPDATE "User" SET status = ?::"UserStatus" WHERE id = ?`, status, userID).Error)
}

// at returns a Clerk event time n seconds after a fixed start.
func at(n int) time.Time { return time.Date(2026, 12, 1, 0, 0, n, 0, time.UTC) }

// N2: a Clerk ban suspends the user and remembers the status it replaced; lifting the ban
// restores exactly that status.
func TestUserClerkBanSuspension_RestoresPreviousStatus(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()

	for _, previous := range []string{"ACTIVE", "PENDING"} {
		userID, _ := seedAgentOwner(t, db)
		setStatus(t, db, userID, previous)
		clerkID := "local_" + userID

		require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(1)))
		status, reason, before := userStatus(t, db, userID)
		assert.Equal(t, "SUSPENDED", status)
		require.NotNil(t, reason)
		assert.Equal(t, ClerkBanSuspensionReason, *reason)
		require.NotNil(t, before)
		assert.Equal(t, previous, *before)

		// A repeated ban event keeps the recorded previous status.
		require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(2)))
		_, _, before = userStatus(t, db, userID)
		require.NotNil(t, before)
		assert.Equal(t, previous, *before)

		require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(3)))
		status, reason, before = userStatus(t, db, userID)
		assert.Equal(t, previous, status)
		assert.Nil(t, reason)
		assert.Nil(t, before)
	}
}

// N2: a user suspended for another reason (soft delete, an operator) is not touched by a
// Clerk ban or unban.
func TestUserClerkBanSuspension_OtherSuspensionsStay(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()

	userID, _ := seedAgentOwner(t, db)
	setStatus(t, db, userID, "SUSPENDED")
	clerkID := "local_" + userID

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(1)))
	_, reason, _ := userStatus(t, db, userID)
	assert.Nil(t, reason, "a ban on an already suspended user does not claim the suspension")

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(2)))
	status, _, _ := userStatus(t, db, userID)
	assert.Equal(t, "SUSPENDED", status, "an unban does not reactivate a user suspended for another reason")

	// Banned, then soft-deleted: the unban must not bring the user back.
	other, _ := seedAgentOwner(t, db)
	otherClerk := "local_" + other
	require.NoError(t, repo.ApplyClerkBan(ctx, otherClerk, true, at(1)))
	require.NoError(t, db.Exec(`UPDATE "User" SET "deletedAt" = now() WHERE id = ?`, other).Error)
	require.NoError(t, repo.ApplyClerkBan(ctx, otherClerk, false, at(2)))
	status, _, _ = userStatus(t, db, other)
	assert.Equal(t, "SUSPENDED", status)
}

// R4-m1: Clerk deliveries can arrive out of order (a retried event is re-sent later). An event
// older than the last one applied for the user changes nothing, in either direction.
func TestUserClerkBanSuspension_IgnoresOlderEvents(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	userID, _ := seedAgentOwner(t, db)
	setStatus(t, db, userID, "ACTIVE")
	clerkID := "local_" + userID

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(10)))
	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(5)), "a stale unban")
	status, _, _ := userStatus(t, db, userID)
	assert.Equal(t, "SUSPENDED", status, "a stale unban does not lift a newer ban")
	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(10)), "a replay of the same instant")
	status, _, _ = userStatus(t, db, userID)
	assert.Equal(t, "SUSPENDED", status)

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(20)))
	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(15)), "a stale ban")
	status, _, _ = userStatus(t, db, userID)
	assert.Equal(t, "ACTIVE", status, "a stale ban does not suspend after a newer unban")

	var stamp time.Time
	require.NoError(t, db.Raw(`SELECT "clerkBanEventAt" FROM "User" WHERE id = ?`, userID).Row().Scan(&stamp))
	assert.True(t, stamp.Equal(at(20)), "the stored stamp is the newest event applied")
}

// R4-m2: leaving SUSPENDED by any path clears the recorded reason, so a stale clerk_ban reason
// cannot later lift a suspension made for another reason.
func TestUserClerkBanSuspension_StaleReasonCannotLiftLaterSuspension(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	userID, _ := seedAgentOwner(t, db)
	setStatus(t, db, userID, "ACTIVE")
	clerkID := "local_" + userID

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, true, at(1)))
	setStatus(t, db, userID, "ACTIVE")    // an operator reactivates the user by hand
	setStatus(t, db, userID, "SUSPENDED") // later suspended for another reason
	_, reason, before := userStatus(t, db, userID)
	assert.Nil(t, reason)
	assert.Nil(t, before)

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(2)))
	status, _, _ := userStatus(t, db, userID)
	assert.Equal(t, "SUSPENDED", status)
}

// A Clerk email change is written only by an event that is not older than the last one applied,
// and never to a deleted user.
func TestUpdateUserEmailFromClerk_IgnoresOlderEventsAndDeletedUsers(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	userID, _ := seedAgentOwner(t, db)
	clerkID := "local_" + userID
	email := func() (e string) {
		require.NoError(t, db.Raw(`SELECT email FROM "User" WHERE id = ?`, userID).Row().Scan(&e))
		return e
	}
	write := func(address string, eventAt time.Time) {
		require.NoError(t, repo.UpdateUserEmailFromClerk(ctx, userID, address+userID+"@example.com", time.Now(), eventAt))
	}

	write("first-", at(1))
	assert.Equal(t, "first-"+userID+"@example.com", email(), "no event applied yet")

	require.NoError(t, repo.ApplyClerkBan(ctx, clerkID, false, at(10)))
	write("stale-", at(5))
	assert.Equal(t, "first-"+userID+"@example.com", email(), "an older event does not bring an address back")
	write("same-", at(10))
	assert.Equal(t, "same-"+userID+"@example.com", email(), "the event that set the stamp is applied")
	write("unstamped-", time.Time{})
	assert.Equal(t, "unstamped-"+userID+"@example.com", email(), "an event without a time is not ordered")

	require.NoError(t, repo.SoftDeleteUser(ctx, userID, "deleted_1_"+userID))
	write("back-", at(20))
	assert.Equal(t, "deleted_1_"+userID, email(), "a deleted user keeps the tombstone address")
}
