package main

import (
	"log"

	"github.com/egoist/mygo"

	"mutag/internal/app"
)

func main() {
	application, err := app.New()
	if err != nil {
		log.Fatal(err)
	}
	application.Bind()
	application.OpenWindow()

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
