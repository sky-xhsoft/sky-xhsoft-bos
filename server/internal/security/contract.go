// Package security implements the cross-stream authorization contract and its database provider.
package security

import (
	"context"
	"fmt"
	"strings"
	"xh-sky/server/internal/meta"
)

type Permission uint8

const (
	Read   Permission = 1
	Write  Permission = 3
	Submit Permission = 5
	Audit  Permission = 9
	Export Permission = 17
)

func ParsePermission(raw int) (Permission, error) {
	if raw < 0 || raw > 31 || (raw != 0 && raw&1 == 0) {
		return 0, fmt.Errorf("invalid directory permission: %d", raw)
	}
	return Permission(raw), nil
}

func (p Permission) Includes(required Permission) bool {
	switch required {
	case Read, Write, Submit, Audit, Export:
		_, err := ParsePermission(int(p))
		return err == nil && p&required == required
	default:
		return false
	}
}

type Operation string

const (
	Query      Operation = "query"
	Create     Operation = "create"
	Modify     Operation = "modify"
	Delete     Operation = "delete"
	Void       Operation = "void"
	Post       Operation = "submit"
	Unpost     Operation = "unsubmit"
	BatchPost  Operation = "batchSubmit"
	BulkExport Operation = "export"
	Assign     Operation = "assign"
	Claim      Operation = "claim"
	Delegate   Operation = "delegate"
)

// Required distinguishes the table's character MASK from directory permission bits.
func Required(operation Operation) (Permission, string, error) {
	switch operation {
	case Query:
		return Read, "Q", nil
	case Create:
		return Write, "A", nil
	case Modify, Assign, Claim, Delegate:
		return Write, "M", nil
	case Delete:
		return Write, "D", nil
	case Void:
		return Write, "V", nil
	case Post:
		return Submit, "S", nil
	case BatchPost:
		return Submit, "G", nil
	case Unpost:
		return Audit, "PU", nil
	case BulkExport:
		return Export, "Q", nil
	default:
		return 0, "", fmt.Errorf("unregistered operation: %s", operation)
	}
}

// Allows checks non-relational grants. Managed relationship actions require an explicit scoped decision.
func Allows(mask string, grant Permission, operation Operation) bool {
	if actionOnly(operation) {
		return false
	}
	required, bits, err := Required(operation)
	return err == nil && grant.Includes(required) && strings.ContainsAny(mask, bits)
}

// Subject must be built from the authenticated session, never request JSON.
type Subject struct {
	relationBoundary        func(table, alias string, offset int) (string, []any, error)
	registry                *meta.Registry
	organizations           func(int64, int64, bool) (string, error)
	variable                func(string) (string, bool)
	Variables               map[string]string `json:"-"`
	UserID, ClientID, OrgID int64
	Grade                   int
	securityAdmin           bool
}

type Resource struct {
	Table    string
	ObjectID *int64
}

// Scope is a typed, validated AST. Raw source SQL is not part of this contract.
// Nil scope on a denied Decision must never be interpreted as unrestricted.
type Scope struct {
	relation  *AccessRule // Internal grant selected for the requested operation.
	ancestors bool        // Internal automatic boundary only.
	Kind      string      `json:"kind"` // true/false/and/or/not/predicate
	Terms     []Scope     `json:"terms,omitempty"`
	Field     string      `json:"field,omitempty"`
	Op        string      `json:"op,omitempty"`
	Values    []any       `json:"values,omitempty"`
	Context   string      `json:"context,omitempty"`
	// SQL is the original's condition text (Kind "sql", legacy_sql.go); Field is then the
	// table name its TABLE.COLUMN qualifier uses.
	SQL string `json:"sql,omitempty"`
}

type FieldRule struct {
	Key                     string
	Mask, Obtain            string
	Grade                   int
	Published, Modifiable   bool
	Credential, ServerOwned bool
}

type FieldCapability struct {
	Mask                                           string
	Allowed, Visible, CreateWritable, EditWritable bool
}

// FieldAccess supplements scene MASK checks. Grade 0 has no bypass; equal grades
// are visible. Audit, credentials and derived values are not client-writable.
func FieldAccess(subject Subject, field FieldRule, scene int) FieldCapability {
	if scene < 0 || scene > 9 || !field.Published || field.Credential ||
		subject.Grade < 0 || field.Grade < 0 || subject.Grade < field.Grade || len(field.Mask) != 10 {
		return FieldCapability{}
	}
	for _, bit := range field.Mask {
		if bit != '0' && bit != '1' {
			return FieldCapability{}
		}
	}
	writable := !field.ServerOwned
	switch field.Obtain {
	case "byPage", "select", "object", "password":
	default:
		writable = false
	}
	return FieldCapability{
		Mask:           field.Mask,
		Allowed:        true,
		Visible:        field.Mask[scene] == '1',
		CreateWritable: writable && field.Mask[0] == '1' && field.Mask[1] == '1',
		EditWritable:   writable && field.Modifiable && field.Mask[2] == '1' && field.Mask[3] == '1',
	}
}

type Decision struct {
	Real               *Decision
	DirectoryID        int64
	ScopeTable         string
	LogicalScope       Scope
	Allowed            bool
	Reason             string
	RequiredPermission Permission
	RowScope           *Scope
	Fields             map[string]FieldCapability
	PolicyVersion      int64
}

// Provider must load current grants/versions in the caller's transaction. Query,
// object writes, references, aggregate/export and downloads must all consume it.
// Service is the database-backed implementation; denied decisions never have an unrestricted scope.
type Provider interface {
	Authorize(context.Context, Subject, Resource, Operation) (Decision, error)
}
