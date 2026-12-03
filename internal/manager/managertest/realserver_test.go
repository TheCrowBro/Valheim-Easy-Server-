//go:build realserver

package managertest

// The real Minecraft through the manager (spec 7.4): the second of the two
// manager-level real checks (Valheim's is internal/manager's), run by
// real-server.yml on Windows and the Intel Mac (realserver.json in this
// folder). It does what the owner does in the panel: Add a game with the
// licence accepted, install (Mojang's server and the Java it needs are
// downloaded), start, stop, start again, remove.
//
//	go test -tags realserver -run TestRealServer -v -count=1 -timeout 60m ./internal/manager/managertest/

import "testing"

func TestRealServer(t *testing.T) {
	m := New(t, Options{})
	Lifecycle(t, m, minecraftRequest(), Real)
}
