package migrations

import "testing"

func TestValidateAppliedMigrations(t *testing.T) {
	supported := []migration{{
		version:    1,
		name:       "gateway_idempotency_and_outbox",
		statements: []string{"CREATE TABLE example (id UUID PRIMARY KEY)"},
	}}
	valid := appliedMigration{
		Version:  1,
		Name:     supported[0].name,
		Checksum: supported[0].checksum(),
	}

	tests := []struct {
		name    string
		applied []appliedMigration
		wantErr bool
	}{
		{name: "empty ledger", applied: nil},
		{name: "known migration", applied: []appliedMigration{valid}},
		{name: "unknown future version", applied: []appliedMigration{{Version: 2, Name: "future", Checksum: "checksum"}}, wantErr: true},
		{name: "name drift", applied: []appliedMigration{{Version: 1, Name: "renamed", Checksum: valid.Checksum}}, wantErr: true},
		{name: "checksum drift", applied: []appliedMigration{{Version: 1, Name: valid.Name, Checksum: "different"}}, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateAppliedMigrations(test.applied, supported)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateAppliedMigrations() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
