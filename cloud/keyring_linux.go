package cloud

import (
	"bytes"
	"errors"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// Tokens are kept in the kernel's per-user keyring: in memory only, and dropped
// by the kernel when they expire. It can be unavailable (containers) or full
// (20 kB per user by default), callers must cope with errors.

// Full access for the possessor and for the processes of the same user: not
// every login session links the user keyring.
const keyPerm = 0x3f3f0000

func keyringSave(name string, data []byte, timeout time.Duration) error {
	// The process keyring belongs to the thread's credentials.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Permissions and timeout are set before the key becomes reachable.
	id, err := unix.AddKey("user", name, data, unix.KEY_SPEC_PROCESS_KEYRING)
	if err != nil {
		return err
	}
	if err := unix.KeyctlSetperm(id, keyPerm); err != nil {
		return err
	}
	secs := max(int(timeout/time.Second), 1)
	if _, err := unix.KeyctlInt(unix.KEYCTL_SET_TIMEOUT, id, secs, 0, 0); err != nil {
		return err
	}
	if _, err := unix.KeyctlInt(unix.KEYCTL_LINK, id, unix.KEY_SPEC_USER_KEYRING, 0, 0); err != nil {
		return err
	}
	if got, err := keyringLoad(name); err != nil || !bytes.Equal(got, data) {
		return errors.New("the keyring does not give the key back")
	}
	return nil
}

func keyringLoad(name string) ([]byte, error) {
	id, err := unix.KeyctlSearch(unix.KEY_SPEC_USER_KEYRING, "user", name, 0)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 32767) // the maximum payload of a "user" key
	n, err := unix.KeyctlBuffer(unix.KEYCTL_READ, id, buf, 0)
	if err != nil {
		return nil, err
	}
	return buf[:min(n, len(buf))], nil
}

func keyringDelete(name string) {
	if id, err := unix.KeyctlSearch(unix.KEY_SPEC_USER_KEYRING, "user", name, 0); err == nil {
		unix.KeyctlInt(unix.KEYCTL_INVALIDATE, id, 0, 0, 0)
	}
}
