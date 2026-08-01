package api

// Entry is a single hostname → IP mapping.
type Entry struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
}

// VersionResponse is returned by GET /api/v1/version.
type VersionResponse struct {
	Version int64 `json:"version"`
}

// EntriesResponse is returned by GET /api/v1/entries.
type EntriesResponse struct {
	Version int64   `json:"version"`
	Entries []Entry `json:"entries"`
}

// CreateEntryRequest is the body for POST /api/v1/entries.
type CreateEntryRequest struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
}

// UpdateEntryRequest is the body for PUT /api/v1/entries/{hostname}.
type UpdateEntryRequest struct {
	IP string `json:"ip"`
}

// VersionEvent is pushed over the WebSocket when the list changes.
type VersionEvent struct {
	Version int64 `json:"version"`
}

// ErrorResponse is a generic JSON error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
