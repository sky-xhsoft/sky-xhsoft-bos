package security

import (
	"context"
	"testing"
)

func TestManagedNavigationDirectoryDenied(t *testing.T) {
	subject := Subject{UserID: 1}
	for _, tc := range []struct {
		name   string
		grants []grantFacts
	}{
		{"ungranted", nil},
		{"explicit_zero_overrides_legacy", []grantFacts{{group: 2, table: "src", mask: "Q"}, {group: 2, directory: 42}}},
		{"business_predicate", []grantFacts{{group: 2, directory: 42, bits: Read, scope: []byte(`{"kind":"predicate","field":"id","op":"eq","values":[42]}`), linked: []byte("[]"), policy: []byte(`{"enabled":false}`)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), authorizationSnapshotKey{}, &authorizationSnapshot{subject: subject, grants: tc.grants})
			ok, err := (Service{}).NavigationDirectoryVisible(ctx, subject, 42, "src")
			if err != nil || ok {
				t.Fatalf("allowed=%t err=%v", ok, err)
			}
		})
	}
}
