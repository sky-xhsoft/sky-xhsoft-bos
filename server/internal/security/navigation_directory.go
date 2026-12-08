package security

import "context"

// NavigationDirectoryVisible evaluates grants for a published static entry. With
// no business row to evaluate, a field-dependent grant cannot expose the entry.
func (p Service) NavigationDirectoryVisible(ctx context.Context, subject Subject, directory int64, master string) (bool, error) {
	grants, err := p.directoryGrants(ctx, subject, directory, master, Read, Query)
	if err != nil || len(grants) == 0 {
		return false, err
	}
	sql, args, err := CompileScope(Scope{Kind: "or", Terms: grants}, "", "", subject, 0)
	if err != nil {
		return false, nil
	}
	var allowed bool
	err = p.DB.QueryRow(ctx, "select "+sql, args...).Scan(&allowed)
	return allowed, err
}
