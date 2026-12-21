package clrc6

import (
	"runtime"
	"testing"
)

// skipSiNonLinux : les sessions locales (socket Unix + SO_PEERCRED) ne
// tournent que sur Linux ; ailleurs identifiantPair renvoie ErrAuth
// (fail-closed par conception).
func skipSiNonLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("session locale CLRC/6 : Linux uniquement (SO_PEERCRED)")
	}
}
