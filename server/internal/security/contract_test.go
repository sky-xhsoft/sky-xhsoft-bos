package security

import "testing"

func TestPermissionBits_ReadWriteSubmitAuditExport(t *testing.T) {
	for raw := -1; raw <= 64; raw++ {
		p, err := ParsePermission(raw)
		valid := raw == 0 || (raw > 0 && raw <= 31 && raw&1 == 1)
		if (err == nil) != valid {
			t.Fatalf("permission %d validation: %v", raw, err)
		}
		if !valid {
			continue
		}
		for _, required := range []Permission{Read, Write, Submit, Audit, Export} {
			if p.Includes(required) != (raw&int(required) == int(required)) {
				t.Fatalf("bit inclusion %d %d", p, required)
			}
		}
	}
	if Write.Includes(Submit) || Write.Includes(Audit) || Write.Includes(Export) || Permission(31).Includes(0) {
		t.Fatal("write is not submit/audit/export; unknown operation must deny")
	}
}

func TestCapability_TableMaskDoesNotGrantDirectoryPermission(t *testing.T) {
	for _, c := range []struct {
		mask string
		p    Permission
		op   Operation
		want bool
	}{
		{"AMDQ", Read, Query, true}, {"AMDQ", Read, Modify, false},
		{"AMQ", Write, Delete, false}, {"AMQV", Write, Void, true},
		{"AMDQ", Permission(31), Post, false}, {"S", Submit, Post, true},
		{"P", Audit, Unpost, true}, {"U", Audit, Unpost, true},
		{"G", Submit, BatchPost, true}, {"Q", Export, BulkExport, true},
		{"AMDQ", Write, BulkExport, false}, {"AMDQ", Permission(31), "sql", false},
	} {
		if got := Allows(c.mask, c.p, c.op); got != c.want {
			t.Fatalf("%+v got %v", c, got)
		}
	}
}

func TestFieldWrite_MaskModifiableObtainAndGrade(t *testing.T) {
	f := FieldRule{Key: "cost", Mask: "1111111111", Grade: 200, Published: true, Modifiable: true, Obtain: "byPage"}
	for _, grade := range []int{0, 199, 200, 201} {
		caps := FieldAccess(Subject{Grade: grade}, f, 4)
		if caps.Visible != (grade >= 200) || caps.EditWritable != (grade >= 200) || caps.CreateWritable != (grade >= 200) {
			t.Fatalf("grade %d: %+v", grade, caps)
		}
	}
	actor := Subject{Grade: 200}
	f.Modifiable = false
	if caps := FieldAccess(actor, f, 4); caps.EditWritable || !caps.CreateWritable {
		t.Fatal("modifiable only limits edits", caps)
	}
	for _, obtain := range []string{"pk", "operate", "sysdate", "trigger", "creator", "unknown"} {
		f.Obtain = obtain
		if caps := FieldAccess(actor, f, 4); caps.CreateWritable || caps.EditWritable {
			t.Fatal("server-assigned/unknown obtain writable", obtain)
		}
	}
	f.Obtain, f.Modifiable, f.Credential = "byPage", true, true
	if caps := FieldAccess(actor, f, 4); caps != (FieldCapability{}) {
		t.Fatal("credential visible", caps)
	}
	f.Credential, f.Mask = false, "1100111111"
	if caps := FieldAccess(actor, f, 4); !caps.Visible || caps.EditWritable || !caps.CreateWritable {
		t.Fatal("MASK ignored", caps)
	}
}

func TestPasswordFieldAccess(t *testing.T) {
	f := FieldRule{Key: "secret", Mask: "1111111111", Grade: 2, Published: true, Modifiable: true, Obtain: "password"}
	s := Subject{Grade: 2}
	if cap := FieldAccess(s, f, 6); !cap.CreateWritable || !cap.EditWritable || !cap.Visible {
		t.Fatalf("ordinary password: %+v", cap)
	}
	f.Modifiable = false
	if cap := FieldAccess(s, f, 6); !cap.CreateWritable || cap.EditWritable {
		t.Fatalf("modifiable: %+v", cap)
	}
	f.Modifiable, f.Mask = true, "1010111111"
	if cap := FieldAccess(s, f, 6); cap.CreateWritable || cap.EditWritable {
		t.Fatalf("mask: %+v", cap)
	}
	f.Mask, f.ServerOwned = "1111111111", true
	if cap := FieldAccess(s, f, 6); cap.CreateWritable || cap.EditWritable {
		t.Fatalf("server owned: %+v", cap)
	}
	f.ServerOwned, f.Credential = false, true
	if cap := FieldAccess(s, f, 6); cap != (FieldCapability{}) {
		t.Fatalf("credential: %+v", cap)
	}
	f.Credential = false
	if cap := FieldAccess(Subject{Grade: 1}, f, 6); cap != (FieldCapability{}) {
		t.Fatalf("grade: %+v", cap)
	}
}
