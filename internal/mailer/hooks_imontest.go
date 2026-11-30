//go:build imontest

package mailer

import "os"

// Test builds only: fake Gmail / Microsoft Graph from the environment.
func init() {
	if u := os.Getenv("IMON_TEST_GMAIL_URL"); u != "" {
		GmailSendURL = u
	}
	if u := os.Getenv("IMON_TEST_GRAPH_URL"); u != "" {
		GraphSendURL = u
	}
}
