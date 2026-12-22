package client

import (
	"errors"
	"testing"
)

// A dropped Windows socket words its errors differently from a Unix one, and
// the reopening logic only fires for what connectionLost recognises.
func TestConnectionLostRecognisesWindowsSocketErrors(t *testing.T) {
	for _, msg := range []string{
		"failed to send packet payload: write tcp 127.0.0.1:56931->127.0.0.1:56930: wsasend: An established connection was aborted by the software in your host machine.",
		"read tcp 127.0.0.1:1->127.0.0.1:2: wsarecv: An existing connection was forcibly closed by the remote host.",
	} {
		if !connectionLost(errors.New(msg)) {
			t.Errorf("not recognised as a lost connection: %s", msg)
		}
	}
}

func TestConnectionLostIgnoresOrdinaryErrors(t *testing.T) {
	if connectionLost(errors.New("file does not exist")) || connectionLost(nil) {
		t.Error("an ordinary error counted as a lost connection")
	}
}
