package db

import (
	"context"
	"testing"
)

func TestMigrateSmoke(t *testing.T) {
	d, ownerDSN := migratedTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	checkCurrentVersion(t, ctx, d, ownerDSN)
	if len(mustMigrate(t, ctx, d, ownerDSN).Applied) != 0 {
		t.Fatalf("repeat migrate must apply nothing")
	}
	checkCurrentVersion(t, ctx, d, ownerDSN)
}
