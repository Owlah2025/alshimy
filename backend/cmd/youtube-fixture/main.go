// Command youtube-fixture is a YouTube in memory for the end-to-end tests
// (spec 004, research R3). It is in the test image only and refuses production.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "address on this machine, with a port")
	flag.Parse()
	if err := run(*listen, os.Getenv("APP_ENV")); err != nil {
		fmt.Fprintln(os.Stderr, "youtube-fixture:", err)
		os.Exit(1)
	}
}

func run(address, environment string) error {
	listener, err := open(address, environment)
	if err != nil {
		return err
	}
	youtube := youtubetest.New()
	if err := youtube.Do(youtubetest.Command{Do: "reset"}); err != nil {
		return err
	}
	fmt.Println("listening on", listener.Addr())
	server := &http.Server{Handler: youtube, ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

func open(address, environment string) (net.Listener, error) {
	if environment == "production" {
		return nil, errors.New("refused when APP_ENV=production")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if host != "127.0.0.1" {
		return nil, errors.New("-listen must begin with 127.0.0.1")
	}
	return net.Listen("tcp", address)
}
