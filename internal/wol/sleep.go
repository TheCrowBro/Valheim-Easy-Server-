package wol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"time"
)

// A sleep request is how the waker on the KVM asks the server computer's
// app to put the computer to sleep (/cmnd sleep in Discord). It is not a magic
// packet, so it can never wake a sleeping computer, and it is signed with a
// secret only the app and its waker know, so nothing else on the network can
// send one:
//
//	"EGSLEEP1" | MAC (6) | unix seconds (8) | nonce (6) | HMAC-SHA256 (32)
//
// The HMAC covers everything before it. The nonce tells a request's repeats
// apart (the waker sends it a few times, as UDP can lose packets), and the
// time keeps an old packet that someone recorded from working later.
const sleepMarker = "EGSLEEP1"

const sleepLen = len(sleepMarker) + 6 + 8 + 6 + sha256.Size

// SleepWindow is how far a request's time may be from the receiver's clock,
// before or after: the KVM and the computer each keep their own time.
const SleepWindow = 5 * time.Minute

// SleepPacket is the request to put the computer with the adapter mac to
// sleep, signed with secret. nonce is up to 6 bytes that are the same in
// every repeat of one request.
func SleepPacket(mac net.HardwareAddr, secret string, now time.Time, nonce []byte) []byte {
	p := make([]byte, 0, sleepLen)
	p = append(p, sleepMarker...)
	p = append(p, mac...)
	p = binary.BigEndian.AppendUint64(p, uint64(now.Unix()))
	n := make([]byte, 6)
	copy(n, nonce)
	p = append(p, n...)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(p)
	return h.Sum(p)
}

// SleepProblem says why a packet that looks like a sleep request was not
// accepted, in words for the activity feed, or "" when it isn't one or is
// fine. A request signed with the wrong secret means the waker on the KVM
// has an old copy of the settings; one far from this computer's clock means
// the KVM's clock is off.
func SleepProblem(b []byte, secret string, now time.Time) string {
	if len(b) != sleepLen || string(b[:len(sleepMarker)]) != sleepMarker {
		return ""
	}
	if secret == "" {
		return "this app has no sleep key yet"
	}
	body, sum := b[:sleepLen-sha256.Size], b[sleepLen-sha256.Size:]
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	if !hmac.Equal(sum, h.Sum(nil)) {
		return "it was signed with a different key, so the helper on the JetKVM is out of date: install it again from the Discord page"
	}
	at := time.Unix(int64(binary.BigEndian.Uint64(body[len(sleepMarker)+6:])), 0)
	if d := now.Sub(at); d > SleepWindow || d < -SleepWindow {
		return fmt.Sprintf("the clocks of the JetKVM and this computer are %s apart (more than %s)", d.Round(time.Second).Abs(), SleepWindow)
	}
	return ""
}

// ParseSleep reads a sleep request: the adapter it is for and its nonce,
// when b is one, was signed with secret and is recent enough.
func ParseSleep(b []byte, secret string, now time.Time) (mac net.HardwareAddr, nonce string, ok bool) {
	if secret == "" || len(b) != sleepLen || string(b[:len(sleepMarker)]) != sleepMarker {
		return nil, "", false
	}
	body, sum := b[:sleepLen-sha256.Size], b[sleepLen-sha256.Size:]
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	if !hmac.Equal(sum, h.Sum(nil)) {
		return nil, "", false
	}
	at := time.Unix(int64(binary.BigEndian.Uint64(body[len(sleepMarker)+6:])), 0)
	if d := now.Sub(at); d > SleepWindow || d < -SleepWindow {
		return nil, "", false
	}
	off := len(sleepMarker)
	return net.HardwareAddr(append([]byte(nil), body[off:off+6]...)), string(body[off+14 : off+20]), true
}

// A sleep answer is the app's reply to a sleep request, sent back to the
// address the request came from, so the waker can tell the person who
// asked whether the computer heard it. It is signed with the same secret
// and names the request's nonce, so nothing else can answer for it:
//
//	"EGSLPOK1" | nonce (6) | answer (1) | HMAC-SHA256 (32)
//
// An older waker never reads it, and an older app never sends it (the
// waker then says it had no answer).
const sleepAnswerMarker = "EGSLPOK1"

const sleepAnswerLen = len(sleepAnswerMarker) + 6 + 1 + sha256.Size

// What the app answers a sleep request.
const (
	SleepGoing byte = 1 // it is going to sleep
	SleepBusy  byte = 2 // someone is playing, so it stays awake
)

// SleepAnswer is the app's answer to the request with nonce, signed with
// secret.
func SleepAnswer(secret, nonce string, answer byte) []byte {
	p := make([]byte, 0, sleepAnswerLen)
	p = append(p, sleepAnswerMarker...)
	n := make([]byte, 6)
	copy(n, nonce)
	p = append(p, n...)
	p = append(p, answer)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(p)
	return h.Sum(p)
}

// ParseSleepAnswer reads the app's answer to the request with nonce: ok
// only when b is one, for that request, signed with secret.
func ParseSleepAnswer(b []byte, secret string, nonce []byte) (answer byte, ok bool) {
	if secret == "" || len(b) != sleepAnswerLen || string(b[:len(sleepAnswerMarker)]) != sleepAnswerMarker {
		return 0, false
	}
	body, sum := b[:sleepAnswerLen-sha256.Size], b[sleepAnswerLen-sha256.Size:]
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	if !hmac.Equal(sum, h.Sum(nil)) {
		return 0, false
	}
	n := make([]byte, 6)
	copy(n, nonce)
	if !hmac.Equal(body[len(sleepAnswerMarker):len(sleepAnswerMarker)+6], n) {
		return 0, false
	}
	return body[len(body)-1], true
}

// SleepKeyID is a short fingerprint of a sleep secret: the app and the
// waker each show theirs, so a mismatch shows without either telling the
// secret. "" for no secret.
func SleepKeyID(secret string) string {
	if secret == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:4])
}

// SendSleep sends a sleep request from conn to each address, so the app's
// answer comes back to conn. It fails only when it reached none of them.
func SendSleep(conn net.PacketConn, p []byte, addrs []string) error {
	var errs []error
	sent := false
	for _, a := range addrs {
		ua, err := net.ResolveUDPAddr("udp4", a)
		if err == nil {
			_, err = conn.WriteTo(p, ua)
		}
		if err != nil {
			errs = append(errs, err)
		} else {
			sent = true
		}
	}
	if !sent {
		return fmt.Errorf("couldn't send the sleep request: %w", errors.Join(errs...))
	}
	return nil
}
