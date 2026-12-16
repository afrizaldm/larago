package main

import (
	"log"
	"os"

	c "simple-api/cmd/commands"

	"github.com/urfave/cli/v2"
)

func main() {
	app := &cli.App{
		Name:  "goat",
		Usage: "Larago CLI",
		Commands: c.UseCommands(
			&c.ServeCommand,
			&c.MigrateCommand,
			&c.MigrateStatusCommand,
			&c.RollbackCommand,
			&c.SeedCommand,
			&c.RouteListCommand,
			&c.BuildCommand,
			&c.BuildCleanCommand,
			&c.TestCommand,
		),
	}

	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
