package main

import (
	"log"
	"os"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
)

func main() {
	if err := app.New().CLI(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
