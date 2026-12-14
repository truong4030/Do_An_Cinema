package datastore

import (
	"context"
	_ "embed"
	"github.com/uptrace/bun"
)

//go:embed access.sql
var accessSQL string

func CreateCinemaAccess(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, q := range []string{`SET LOCAL lock_timeout='10s'`,
			`DO $$ BEGIN IF to_regprocedure('cinema_begin_operations(text,text,text)') IS NULL THEN RAISE EXCEPTION 'Install branch-operations first'; END IF; END $$`,
			accessSQL, beginOperations, assetGuard, activationReadiness} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		return nil
	})
}

func DropCinemaAccess(ctx context.Context, db *bun.DB) error {
	_, err := db.ExecContext(ctx, `DROP TRIGGER IF EXISTS cinema_assignment_role ON users;
 DROP TRIGGER IF EXISTS cinema_single_site ON staff_branch_assignments;
 DROP FUNCTION IF EXISTS cinema_can(text,text),cinema_role_guard(),cinema_scope_guard();
 DROP VIEW IF EXISTS cinema_staff_scope;
 DROP TABLE IF EXISTS cinema_access_log,cinema_access_rules,cinema_access_state`)
	return err
}
