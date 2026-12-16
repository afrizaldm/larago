package commands

import (
	"fmt"
	"strings"

	"simple-api/boostrap/module/env"
	"simple-api/config"
	"simple-api/database/seeder"

	"github.com/urfave/cli/v2"
)

var SeedCommand cli.Command = cli.Command{
	Name:  "db:seed",
	Usage: "Seed the database with initial data",
	Flags: []cli.Flag{
		&cli.BoolFlag{Name: "force", Usage: "Run in production without a confirmation prompt"},
	},
	Action: func(c *cli.Context) error {
		appConfig := config.AppInstance()
		if err := productionGuard(appConfig.APP_ENV, c.Bool("force")); err != nil {
			return err
		}

		password := env.Load().Get("APP_SEED_PASSWORD", "")
		if err := seedPasswordGuard(appConfig.APP_ENV, password); err != nil {
			return err
		}

		db := mustDatabase()

		if err := seeder.Run(db.DB, seeder.Options{Password: password}); err != nil {
			return err
		}

		fmt.Println("Database seeded.")
		return nil
	},
}

// seedPasswordGuard keeps the guessable development password local. Every
// other environment must name APP_SEED_PASSWORD, so a staging or production
// database never gets admin@larago.test / "password".
func seedPasswordGuard(appEnv, password string) error {
	if strings.EqualFold(strings.TrimSpace(appEnv), "local") || password != "" {
		return nil
	}
	return fmt.Errorf("APP_SEED_PASSWORD is required for db:seed when APP_ENV=%q; only local may use the development default", appEnv)
}
