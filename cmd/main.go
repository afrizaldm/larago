package main

import (
	"simple-api/app"
	"simple-api/app/http/controllers/web"
)

// version and buildTime are set by goat build via ldflags; default "dev".
var (
	version   = "dev"
	buildTime = "dev"
)

func main() {
	web.Version = version
	web.BuildTime = buildTime
	app.Run()
}
