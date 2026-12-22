package pgsql

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/micromdm/nanomdm/test/e2e"
)

func deletePreviousTestCommands(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		// commands in the queue tests should start with "CMD"
		"DELETE FROM enrollment_queue WHERE command_uuid LIKE 'CMD%';",
		"DELETE FROM command_results  WHERE command_uuid LIKE 'CMD%';",
		"DELETE FROM commands         WHERE command_uuid LIKE 'CMD%';",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPgSQL(t *testing.T) {
	testDSN := os.Getenv("NANOMDM_PGSQL_STORAGE_TEST_DSN")
	if testDSN == "" {
		t.Skip("NANOMDM_PGSQL_STORAGE_TEST_DSN not set")
	}

	s, err := New(WithDSN(testDSN), WithDeleteCommands())
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	deletePreviousTestCommands(t, ctx, s.db)
	t.Run("e2e-WithDeleteCommands()", func(t *testing.T) { e2e.TestE2E(t, ctx, s) })

	s, err = New(WithDSN(testDSN))
	if err != nil {
		t.Fatal(err)
	}

	deletePreviousTestCommands(t, ctx, s.db)
	t.Run("e2e", func(t *testing.T) { e2e.TestE2E(t, ctx, s) })
}
