package domain

import "strings"

// ToolLabel formats the value of the Tool meta slot (T-0263, GitHub #57):
// the program name plus the writer binary's version. A release version
// carries its "v" prefix exactly once — "2.2.0" and "v2.2.0" both render
// as "ticket v2.2.0"; a dev build renders "ticket dev". An empty version
// renders "", and callers treat that as "no slot": the slot is optional
// and Render emits no Tool line for an empty Ticket.Tool.
func ToolLabel(version string) string {
	switch version {
	case "":
		return ""
	case "dev":
		return "ticket dev"
	default:
		return "ticket v" + strings.TrimPrefix(version, "v")
	}
}
