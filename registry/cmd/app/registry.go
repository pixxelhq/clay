package main

import (
	"log"

	"github.com/pixxelhq/clay/registry/api/http"

	_ "github.com/pixxelhq/clay/registry/api_docs" // Swagger docs
)

// @title				Clay Registry
// @version				1.0
// @description			HTTP API for the Clay block registry.
// @license.name		Apache 2.0
// @license.url			https://www.apache.org/licenses/LICENSE-2.0.html
// @host				localhost:8080
func main() {
	errCh := make(chan error, 2)

	httpSvr := http.NewServer()
	httpSvr.Init()

	listener, err := httpSvr.Listen()
	if err != nil {
		log.Fatal(err)
	}

	go func() {
		errCh <- httpSvr.Serve(listener)
	}()
	go func() {
		if err := httpSvr.PrepareDatabase(); err != nil {
			errCh <- err
		}
	}()

	log.Fatal(<-errCh)
}
