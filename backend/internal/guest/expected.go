package guest

import (
	"context"
	"errors"
	"regexp"
)

var ErrProfileChanged = errors.New("authenticated guest differs from expected profile")
var profileUUID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type expectedProfileKey struct{}

// ValidProfileID checks the canonical UUID representation used in the public profile.
func ValidProfileID(id string) bool { return profileUUID.MatchString(id) }

// WithExpectedProfile records a request precondition (never a repository selector).
// The caller must validate the header and enforce presence at the mutation boundary.
func WithExpectedProfile(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, expectedProfileKey{}, id)
}

func verifyExpectedProfile(ctx context.Context, p Profile) error {
	if expected, ok := ctx.Value(expectedProfileKey{}).(string); ok && expected != p.ID {
		return ErrProfileChanged
	}
	return nil
}
