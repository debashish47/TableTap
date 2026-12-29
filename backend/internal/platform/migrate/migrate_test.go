package migrate

import (
	"testing"
	"testing/fstest"
)

func TestParseOrdersAndPairsMigrations(t *testing.T) {
	fsys := fstest.MapFS{
		"000002_tables.up.sql":   {Data: []byte("CREATE TABLE t (id INT);")},
		"000002_tables.down.sql": {Data: []byte("DROP TABLE t;")},
		"000001_init.up.sql":     {Data: []byte("CREATE EXTENSION pgcrypto;")},
		"000001_init.down.sql":   {Data: []byte("DROP EXTENSION pgcrypto;")},
	}

	got, err := Parse(fsys)
	if err != nil {
		t.Fatalf("expected valid migrations, got error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(got))
	}
	if got[0].Version != 1 || got[0].Name != "init" {
		t.Fatalf("unexpected first migration: %+v", got[0])
	}
	if got[1].Version != 2 || got[1].Name != "tables" {
		t.Fatalf("unexpected second migration: %+v", got[1])
	}
}

func TestParseRejectsMissingUpFile(t *testing.T) {
	fsys := fstest.MapFS{
		"000001_init.down.sql": {Data: []byte("DROP EXTENSION pgcrypto;")},
	}

	if _, err := Parse(fsys); err == nil {
		t.Fatalf("expected error for missing up.sql file")
	}
}

func TestParseRejectsBadFilename(t *testing.T) {
	fsys := fstest.MapFS{
		"init.sql": {Data: []byte("SELECT 1;")},
	}

	if _, err := Parse(fsys); err == nil {
		t.Fatalf("expected error for invalid filename")
	}
}

func TestParseRejectsMismatchedNames(t *testing.T) {
	fsys := fstest.MapFS{
		"000001_alpha.up.sql":  {Data: []byte("SELECT 1;")},
		"000001_beta.down.sql": {Data: []byte("SELECT 1;")},
	}

	if _, err := Parse(fsys); err == nil {
		t.Fatalf("expected error for mismatched migration names")
	}
}
