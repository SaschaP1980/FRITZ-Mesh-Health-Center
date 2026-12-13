package main

import "testing"

// Exercise the same real loopback/embedded asset contract before packaging.
// The run callback is synthetic and performs no device or network-target IO.
func TestNativeSmokeContract(t *testing.T) {
	if err := smoke(); err != nil {
		t.Fatal(err)
	}
}
