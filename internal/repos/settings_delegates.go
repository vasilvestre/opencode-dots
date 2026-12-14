package repos

import (
	"fmt"
	"regexp"
	"strings"
)

// loginRE is a GitHub login: letters, digits and hyphens, no hyphen at either end.
var loginRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

// checkDelegates refuses an entry of settings.delegates that is not a login. The
// list decides whose `/dots take` may push a branch, so a typo must not pass
// silently (ADR 0067).
func checkDelegates(s Settings) error {
	for _, login := range s.Delegates {
		if !loginRE.MatchString(login) {
			return fmt.Errorf("settings: delegates: %q is not a GitHub login", login)
		}
	}
	return nil
}

// delegates is the `delegates` input of a review-pr rule: the logins joined by
// commas, empty when the settings name none.
func (s Settings) delegates() string { return strings.Join(s.Delegates, ",") }
