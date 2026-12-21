package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

const inviteAcceptanceTokenBytes = 32

func newInviteAcceptanceToken() (string, error) {
	buf := make([]byte, inviteAcceptanceTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate invite token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func hashInviteAcceptanceToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isInviteAcceptanceToken(token string) bool {
	if len(token) != inviteAcceptanceTokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}

// localInviteLink is the URL an admin copies and the email carries. The inviteId
// query value is the acceptance secret, not the invite row id.
func localInviteLink(frontendURL, inviterName, workspaceName, token string) string {
	frontendURL = strings.TrimRight(strings.TrimSpace(frontendURL), "/")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}
	return fmt.Sprintf("%s/invite?sender=%s&workspace=%s&inviteId=%s",
		frontendURL,
		url.QueryEscape(inviterName),
		url.QueryEscape(workspaceName),
		url.QueryEscape(token))
}
