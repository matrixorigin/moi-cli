//go:build windows

package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPrepareAuthDirectoryWindows(t *testing.T) {
	root := filepath.Join(t.TempDir(), "auth with spaces")
	t.Setenv("MOI_AUTH_DIR", root)
	if err := prepareAuthDirectory(); err != nil {
		t.Fatal(err)
	}
	if err := prepareAuthDirectory(); err != nil {
		t.Fatal(err)
	}
	userSID, err := currentWindowsUserSID()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAuthDirectoryACL(root, userSID, systemSID); err != nil {
		t.Fatal(err)
	}
	credentials := filepath.Join(root, "auth.json")
	if err := os.WriteFile(credentials, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(credentials)
	if err != nil || string(data) != "preserve" {
		t.Fatalf("credentials changed: %q %v", data, err)
	}
}

func TestAuthDirectoryRejectsBroadACE(t *testing.T) {
	root := filepath.Join(t.TempDir(), "auth")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOI_AUTH_DIR", root)
	userSID, err := currentWindowsUserSID()
	if err != nil {
		t.Fatal(err)
	}
	acl, err := authDirectoryACL(userSID, systemSID, "S-1-1-0")
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	if err := validateAuthDirectoryACL(root, userSID, systemSID); err == nil ||
		!strings.Contains(PublicError(err), "CLI_UPDATE_AUTH_DIRECTORY:") {
		t.Fatalf("broad DACL accepted: %v", err)
	}
	if err := prepareAuthDirectory(); err != nil {
		t.Fatal(err)
	}
	if err := validateAuthDirectoryACL(root, userSID, systemSID); err != nil {
		t.Fatal(err)
	}
}
