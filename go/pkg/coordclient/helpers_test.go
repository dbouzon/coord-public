package coordclient

import (
	"runtime"
	"testing"
)

// skipSiWindows : le verrou inter-processus (flock) est POSIX uniquement ;
// sur Windows l'acquisition est refusée fail-closed par conception.
func skipSiWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("verrou inter-processus non supporté sur Windows (POSIX uniquement)")
	}
}
