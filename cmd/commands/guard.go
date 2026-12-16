package commands

import (
	"fmt"
	"strings"
)

// productionGuard makes schema and seed commands explicit: when APP_ENV is
// production they refuse to run unless --force is passed. A CLI cannot show
// Laravel's interactive confirmation, so the flag is the confirmation.
func productionGuard(appEnv string, force bool) error {
	if force {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(appEnv), "production") {
		return fmt.Errorf("refusing to run in production without --force")
	}
	return nil
}
