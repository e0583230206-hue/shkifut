package main

import "testing"

// Regression: a report names the AUTHOR of the reported message. It used to store the reporter's own address.
func TestReportedAuthorEmail(t *testing.T) {
	cases := map[string]string{
		"dev-owner@example.com": "dev-owner@example.com", // a message posted by a signed-in account
		"Anonymous":             "",                      // bridge posts: no address to show
		"":                      "",
		"a b@example.com":       "", // not an address
		"x@example.com\n":       "",
	}
	for in, want := range cases {
		if got := reportedAuthorEmail(in); got != want {
			t.Fatalf("reportedAuthorEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
