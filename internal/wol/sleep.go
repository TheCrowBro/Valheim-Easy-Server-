package wol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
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
