package main

import (
	"strings"
	"testing"
)

func TestOpenRefusesProductionAndOtherAddresses(t *testing.T) {
	const token = "100000000:made-up-token-of-no-bot"
	for _, test := range []struct{ address, base, token, environment string }{
		{"127.0.0.1:0", "", token, "production"},
		{"0.0.0.0:0", "", token, "development"},
		{":0", "", token, "development"},
		{"localhost:0", "", token, "development"},
		{"127.0.0.1", "", token, "development"},
		{"127.0.0.1:0", "", "", "development"},
		{"127.0.0.1:0", "api:8080", token, "development"},
		{"127.0.0.1:0", "http://api:8080/x", token, "development"},
	} {
		listener, err := open(test.address, test.base, test.token, test.environment)
		if err == nil {
			listener.Close()
			t.Errorf("%+v was opened", test)
		} else if strings.Contains(err.Error(), token) {
			t.Error("the error shows the token")
		}
	}
	listener, err := open("127.0.0.1:0", "http://api:8080", token, "development")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
}
