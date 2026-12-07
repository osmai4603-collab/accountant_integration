package admin

import (
	adminport "github.com/osmai4603-collab/accountant_integration/internal/admin/port"
)

type EventSummary = adminport.EventSummary
type EventQuery = adminport.EventQuery
type EventPage = adminport.EventPage
type EventStore = adminport.EventStore
type ReplayRunner = adminport.ReplayRunner
type ConvoyUnblocker = adminport.ConvoyUnblocker

type eventListResponse struct {
	Events     []EventSummary `json:"events"`
	NextCursor string         `json:"next_cursor,omitempty"`
}
