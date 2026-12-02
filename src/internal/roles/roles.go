// Package roles holds the roles gig ships and the rule every gig name follows.
package roles

import "regexp"

// The four shipped roles. gig assigns them no meaning beyond resolution.
const (
	Session = "session" // who you talk to
	Worker  = "worker"  // who does the work
	Review  = "review"  // who checks the work
	Quick   = "quick"   // who does the small stuff
)

// Shipped lists the shipped roles in display order.
var Shipped = []string{Session, Worker, Review, Quick}

// nameRE is the rule for names of CLIs, roles, presets, tools and hooks.
var nameRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)

// ValidName reports whether name is a legal gig name.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// IsShipped reports whether name is one of the shipped roles. Role
// registration arrives later; until then these are all the roles gig knows.
func IsShipped(name string) bool {
	for _, r := range Shipped {
		if r == name {
			return true
		}
	}
	return false
}
