package meta

import "context"

type draftDataKey struct{}

// WithDraftData marks configuration maintenance. It changes record content only;
// metadata, permissions and validators still read the published structure.
func WithDraftData(ctx context.Context) context.Context {
	return context.WithValue(ctx, draftDataKey{}, true)
}
func DataRelation(ctx context.Context, table string) string {
	if draft, _ := ctx.Value(draftDataKey{}).(bool); draft {
		return Quote(table)
	}
	return RuntimeRelation(table)
}
