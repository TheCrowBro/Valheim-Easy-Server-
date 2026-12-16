package wol

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestSleepPacket(t *testing.T) {
	mac := net.HardwareAddr{1, 2, 3, 4, 5, 6}
	now := time.Unix(1_800_000_000, 0)
	p := SleepPacket(mac, "s3cret", now, []byte("abcdef"))
	if _, _, ok := Target(p); ok {
		t.Fatal("a sleep request must never look like a magic packet: it would wake the computer")
	}
	got, nonce, ok := ParseSleep(p, "s3cret", now.Add(time.Minute))
	if !ok || got.String() != mac.String() || nonce != "abcdef" {
		t.Fatalf("ParseSleep = %v %q %v", got, nonce, ok)
	}
	if _, _, ok := ParseSleep(p, "other", now); ok {
		t.Error("a request signed with another secret was accepted")
	}
	if _, _, ok := ParseSleep(p, "", now); ok {
		t.Error("a request was accepted with no secret")
	}
	if _, _, ok := ParseSleep(p, "s3cret", now.Add(SleepWindow+time.Second)); ok {
		t.Error("an old request was accepted")
	}
	if _, _, ok := ParseSleep(p, "s3cret", now.Add(-SleepWindow-time.Second)); ok {
		t.Error("a request from the future was accepted")
	}
	bad := append([]byte(nil), p...)
	bad[len(sleepMarker)] ^= 1 // another adapter
	if _, _, ok := ParseSleep(bad, "s3cret", now); ok {
		t.Error("a changed request was accepted")
	}
	if _, _, ok := ParseSleep(p[:len(p)-1], "s3cret", now); ok {
		t.Error("a cut-short request was accepted")
	}
}

func TestLastGamePacket(t *testing.T) {
	mac := net.HardwareAddr{1, 2, 3, 4, 5, 6}
	p := PacketFor(mac, []byte("tag123"), LastGame)
	if got := GameOf(p); got != LastGame {
		t.Fatalf("GameOf = %q, want %q", got, LastGame)
	}
	if _, tag, ok := Target(p); !ok || string(tag) != "tag123" {
		t.Fatal("the packet no longer reads as a magic packet with its tag")
	}
	if validID(LastGame) {
		t.Fatal("LastGame must never be a possible instance id")
	}
}

func TestSleepProblem(t *testing.T) {
	mac := net.HardwareAddr{1, 2, 3, 4, 5, 6}
	now := time.Now()
	good := SleepPacket(mac, "k", now, []byte("n"))
	if p := SleepProblem(good, "k", now); p != "" {
		t.Fatalf("problem with a good request: %s", p)
	}
	if p := SleepProblem(good, "other", now); !strings.Contains(p, "different key") {
		t.Fatalf("wrong key: %q", p)
	}
	if p := SleepProblem(SleepPacket(mac, "k", now.Add(-time.Hour), []byte("n")), "k", now); !strings.Contains(p, "clocks") {
		t.Fatalf("old request: %q", p)
	}
	if p := SleepProblem(good, "", now); p == "" {
		t.Fatal("no key, no problem")
	}
	if p := SleepProblem([]byte("something else"), "k", now); p != "" {
		t.Fatalf("not a sleep request: %q", p)
	}
}

// The app's answer to a sleep request is signed and names the request, so
// nothing else can answer for it, and it is neither a request nor a magic
// packet.
func TestSleepAnswer(t *testing.T) {
	a := SleepAnswer("s3cret", "abcdef", SleepGoing)
	if got, ok := ParseSleepAnswer(a, "s3cret", []byte("abcdef")); !ok || got != SleepGoing {
		t.Fatalf("ParseSleepAnswer = %d %v", got, ok)
	}
	if _, ok := ParseSleepAnswer(a, "other", []byte("abcdef")); ok {
		t.Error("an answer signed with another secret was believed")
	}
	if _, ok := ParseSleepAnswer(a, "s3cret", []byte("zzzzzz")); ok {
		t.Error("an answer to another request was believed")
	}
	if _, ok := ParseSleepAnswer(a, "", []byte("abcdef")); ok {
		t.Error("an answer was believed with no secret")
	}
	if _, _, ok := Target(a); ok {
		t.Error("an answer looks like a magic packet")
	}
	if SleepProblem(a, "s3cret", time.Now()) != "" {
		t.Error("an answer looks like a sleep request")
	}
	if SleepKeyID("") != "" || SleepKeyID("a") == SleepKeyID("b") || len(SleepKeyID("a")) != 8 {
		t.Error("SleepKeyID")
	}
}

// SendSleep sends from the given socket, so an answer comes back to it.
func TestSendSleepFromOneSocket(t *testing.T) {
	app, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	kvm, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer kvm.Close()
	if err := SendSleep(kvm, []byte("hello"), []string{"bad address", app.LocalAddr().String()}); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 100)
	app.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, from, err := app.ReadFrom(buf)
	if err != nil || from.String() != kvm.LocalAddr().String() {
		t.Fatalf("from %v: %v", from, err)
	}
	if err := SendSleep(kvm, []byte("hello"), []string{"bad address"}); err == nil {
		t.Fatal("no error when nothing was sent")
	}
}
