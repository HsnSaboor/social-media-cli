package webhooks

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

func secret() []byte {
	raw, _ := base64.StdEncoding.DecodeString("c2VjcmV0LWtleS1mb3ItdGVzdHM=")
	return raw
}

func TestSignVerify(t *testing.T) {
	body := []byte(`{"event":"post.published"}`)
	id := "msg_1"
	ts := "1700000000"
	sig := Sign(secret(), id, ts, body)
	now := time.Unix(1700000000, 0)
	if err := Verify(secret(), id, ts, sig, body, DefaultTolerance, now); err != nil {
		t.Fatalf("Verify = %v", err)
	}
}

func TestVerifyMultipleSignatures(t *testing.T) {
	body := []byte(`{"a":1}`)
	id, ts := "msg_2", "1700000000"
	good := Sign(secret(), id, ts, body)
	header := "v1,AAAA " + good
	if err := Verify(secret(), id, ts, header, body, DefaultTolerance, time.Unix(1700000000, 0)); err != nil {
		t.Fatalf("Verify = %v", err)
	}
}

func TestVerifyRejectsTamperedBody(t *testing.T) {
	body := []byte(`{"a":1}`)
	id, ts := "msg_3", "1700000000"
	sig := Sign(secret(), id, ts, body)
	err := Verify(secret(), id, ts, sig, []byte(`{"a":2}`), DefaultTolerance, time.Unix(1700000000, 0))
	if !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v, want ErrSignature", err)
	}
}

func TestVerifyRejectsStaleTimestamp(t *testing.T) {
	body := []byte(`{}`)
	id, ts := "msg_4", "1700000000"
	sig := Sign(secret(), id, ts, body)
	err := Verify(secret(), id, ts, sig, body, DefaultTolerance, time.Unix(1700000000+3600, 0))
	if !errors.Is(err, ErrTimestamp) {
		t.Fatalf("err = %v, want ErrTimestamp", err)
	}
}

func TestVerifyMissingHeaders(t *testing.T) {
	if err := Verify(secret(), "", "", "", nil, 0, time.Now()); !errors.Is(err, ErrMissingHeaders) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSecret(t *testing.T) {
	s := "whsec_" + base64.StdEncoding.EncodeToString([]byte("abc"))
	got, err := ParseSecret(s)
	if err != nil || string(got) != "abc" {
		t.Fatalf("ParseSecret = %q %v", got, err)
	}
	if _, err := ParseSecret("whsec_!!!"); err == nil {
		t.Fatal("expected an error for invalid base64")
	}
}
