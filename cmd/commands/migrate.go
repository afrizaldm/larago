package commands

import (
	"fmt"
	"os"

	"simple-api/config"
	"simple-api/database"
	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/urfave/cli/v2"
)

func mustDatabase() *database.Database {
	db, err := database.NewDatabase()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goat: "+err.Error())
		os.Exit(1)
	}
	return db
}

var MigrateCommand cli.Command = cli.Command{
	Name:  "migrate",
	Usage: "Run pending database migrations",
	Flags: []cli.Flag{
		&cli.BoolFlag{Name: "force", Usage: "Run in production without a confirmation prompt"},
	},
	Action: func(c *cli.Context) error {
		if err := productionGuard(config.AppInstance().APP_ENV, c.Bool("force")); err != nil {
			return err
		}

		db := mustDatabase()

		ran, err := migrator.Up(db.DB, migrations.All())
		if err != nil {
			return err
		}

		if len(ran) == 0 {
			fmt.Println("Nothing to migrate.")
			return nil
		}

		for _, version := range ran {
			fmt.Println("Migrated:", version)
		}
		return nil
	},
}
