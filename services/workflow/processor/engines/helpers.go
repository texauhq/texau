package engines

// BuildCellID constructs the standard cell identifier used in credit messages and caches.
// Format: "rowID_columnID".
func BuildCellID(rowID, columnID string) string {
	return rowID + "_" + columnID
}
