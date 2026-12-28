// Command telegram-fixture is a Telegram in memory for laptops and the
// end-to-end tests (spec 006, contracts/delivery.md). It is in the test image
// only and refuses production.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/telegram/telegramtest"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "address on this machine, with a port")
	webhookBase := flag.String("webhook-base", "", "stands in for scheme and host of the registered webhook, when they are not reachable from here")
	flag.Parse()
	// The token is not a flag: every list of processes shows those.
	if err := run(*listen, *webhookBase, os.Getenv("TELEGRAM_BOT_TOKEN"), os.Getenv("APP_ENV")); err != nil {
		fmt.Fprintln(os.Stderr, "telegram-fixture:", err)
		os.Exit(1)
	}
}

func run(address, webhookBase, token, environment string) error {
	listener, err := open(address, webhookBase, token, environment)
	if err != nil {
		return err
	}
	fmt.Println("listening on", listener.Addr())
	server := &http.Server{Handler: telegramtest.New(token, webhookBase), ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

func open(address, webhookBase, token, environment string) (net.Listener, error) {
	if environment == "production" {
		return nil, errors.New("refused when APP_ENV=production")
	}
	if token == "" {
		return nil, errors.New("TELEGRAM_BOT_TOKEN is empty; any made-up one will do, the same as the worker's")
	}
	if webhookBase != "" {
		if base, err := url.Parse(webhookBase); err != nil || base.Host == "" || base.Path != "" {
			return nil, errors.New("-webhook-base must be scheme and host")
		}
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
