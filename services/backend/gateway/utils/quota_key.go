package utils

import "fmt"

// MetricCredits is the quota metric key used for workspace credits
const MetricCredits = "credits"

// QuotaBaseKey builds the Redis hash key for a quota window:
// quota:{orgId}:{workspaceId}:{metricKey}:{anchor}.
// The gateway, billing credits and the credit sync consumer must agree on this format.
func QuotaBaseKey[A ~int | ~int64 | ~string](orgID, workspaceID, metricKey string, anchor A) string {
	return fmt.Sprintf("quota:%s:%s:%s:%v", orgID, workspaceID, metricKey, anchor)
}
