package commands

import (
	"fmt"
	"sort"

	"simple-api/app"

	"github.com/gin-gonic/gin"
	"github.com/urfave/cli/v2"
)

var RouteListCommand cli.Command = cli.Command{
	Name:    "route:list",
	Aliases: []string{"routes:list"},
	Usage:   "List registered routes",
	Action: func(c *cli.Context) error {
		gin.SetMode(gin.ReleaseMode)
		srv, err := app.Boot()
		if err != nil {
			return err
		}

		type row struct {
			method string
			path   string
		}

		rows := make([]row, 0, len(srv.Engine.Routes()))
		for _, r := range srv.Engine.Routes() {
			rows = append(rows, row{method: r.Method, path: r.Path})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].path == rows[j].path {
				return rows[i].method < rows[j].method
			}
			return rows[i].path < rows[j].path
		})

		for _, r := range rows {
			fmt.Printf("%-7s %s\n", r.method, r.path)
		}
		return nil
	},
}
