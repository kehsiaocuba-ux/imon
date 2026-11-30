//go:build imontest

package oauth

import (
	"fmt"
	"net/http"
	"os"
	"strings"
)

// Test builds only (go build -tags imontest): fake providers from the
// environment, and a "browser" that allows at once, for end-to-end tests of
// the apps without real Google / Microsoft accounts.
func init() {
	for _, id := range []string{"google", "microsoft", "yahoo"} {
		env := "IMON_TEST_" + strings.ToUpper(id) + "_"
		if a := os.Getenv(env + "AUTH_URL"); a != "" {
			OverrideEndpoints(id, a, os.Getenv(env+"TOKEN_URL"))
		}
	}
	if os.Getenv("IMON_TEST_BROWSER") != "" {
		testBrowser = func(u string) error {
			resp, err := http.Get(u) //nolint:gosec,noctx
			if err != nil {
				return err
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("test browser: %s", resp.Status)
			}
			return nil
		}
	}
}
