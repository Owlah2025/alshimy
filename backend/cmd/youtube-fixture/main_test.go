package main

import "testing"

func TestOpenRefusesProductionAndOtherAddresses(t *testing.T) {
	for _, test := range []struct{ address, environment string }{
		{"127.0.0.1:0", "production"},
		{"0.0.0.0:0", "development"},
		{":0", "development"},
		{"localhost:0", "development"},
		{"127.0.0.1", "development"},
	} {
		if listener, err := open(test.address, test.environment); err == nil {
			listener.Close()
			t.Errorf("%q in %q was opened", test.address, test.environment)
		}
	}
	listener, err := open("127.0.0.1:0", "development")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
}
