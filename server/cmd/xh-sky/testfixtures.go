//go:build xhsky_testfixtures

package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/app"
	"xh-sky/server/internal/testfixtures"
)

func init() {
	installFixtures = func(ctx context.Context, db *pgxpool.Pool) error {
		if err := testfixtures.Install(ctx, db); err != nil {
			return err
		}
		return testfixtures.InstallCRM(ctx, db, app.New(db))
	}
	prepareDatabase = func(ctx context.Context, db *pgxpool.Pool, command string) error {
		return testfixtures.CheckDatabase(ctx, db)
	}
	newApplication = func(db *pgxpool.Pool) *app.App {
		application := app.New(db)
		testfixtures.Attach(application.Workflow)
		testfixtures.AttachJobs(application.System)
		return application
	}
}
