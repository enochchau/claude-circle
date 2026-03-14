package cmd

import (
	"fmt"

	"github.com/enochchau/claude-circle/db"
)

// checkPermission verifies that the caller and target both exist in the channel
// and that the caller has a privileged role (owner or moderator) with higher
// priority than the target. It returns both member records on success.
func checkPermission(d *db.DB, channel, callerName, targetName, action string) (*db.Member, *db.Member, error) {
	caller, err := d.GetMember(channel, callerName)
	if err != nil {
		return nil, nil, err
	}
	if caller == nil {
		return nil, nil, fmt.Errorf("%s is not a member of #%s", callerName, channel)
	}

	target, err := d.GetMember(channel, targetName)
	if err != nil {
		return nil, nil, err
	}
	if target == nil {
		return nil, nil, fmt.Errorf("%s is not a member of #%s", targetName, channel)
	}

	if caller.Role != "owner" && caller.Role != "moderator" {
		return nil, nil, fmt.Errorf("%s does not have permission to %s (role: %s)", callerName, action, caller.Role)
	}

	if caller.Priority <= target.Priority {
		return nil, nil, fmt.Errorf("%s (priority %d) cannot %s %s (priority %d): insufficient priority",
			callerName, caller.Priority, action, targetName, target.Priority)
	}

	return caller, target, nil
}
