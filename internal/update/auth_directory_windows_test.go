//go:build windows

package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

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

func TestAuthDirectoryAcceptsAstraRustSDDL(t *testing.T) {
	root := filepath.Join(t.TempDir(), "auth")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	userSID, err := currentWindowsUserSID()
	if err != nil {
		t.Fatal(err)
	}
	// This is the exact DACL shape written by astra-credentials on Windows.
	sddl := "D:P(A;OICI;FA;;;" + userSID + ")(A;OICI;FA;;;SY)"
	value, err := windows.UTF16PtrFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	convert := windows.NewLazySystemDLL("advapi32.dll").NewProc(
		"ConvertStringSecurityDescriptorToSecurityDescriptorW",
	)
	var raw uintptr
	ok, _, callErr := convert.Call(
		uintptr(unsafe.Pointer(value)),
		1,
		uintptr(unsafe.Pointer(&raw)),
		0,
	)
	if ok == 0 {
		t.Fatal(callErr)
	}
	defer windows.LocalFree(windows.Handle(raw))
	descriptor := (*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(raw))
	acl, _, err := descriptor.DACL()
	if err != nil || acl == nil {
		t.Fatalf("Astra DACL unavailable: %v", err)
	}
	if err := windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	if err := validateAuthDirectoryACL(root, userSID, systemSID); err != nil {
		t.Fatalf("Astra Rust DACL rejected by the Windows updater: %v", err)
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

func TestAuthDirectoryStagesWindows(t *testing.T) {
	root := filepath.Join(t.TempDir(), "auth")
	t.Setenv("MOI_AUTH_DIR", root)
	if _, err := authDirectoryPath(); err != nil {
		t.Fatalf("path: %v", err)
	}
	userSID, err := currentWindowsUserSID()
	if err != nil {
		t.Fatalf("user SID: %v", err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		t.Fatalf("UTF-16 path: %v", err)
	}
	attributes, err := windows.GetFileAttributes(path)
	if err != nil {
		t.Fatalf("attributes: %v", err)
	}
	t.Logf("attributes=%#x", attributes)
	acl, err := authDirectoryACL(userSID, systemSID)
	if err != nil {
		t.Fatalf("build ACL: %v", err)
	}
	if err := windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		t.Fatalf("set DACL: %v", err)
	}
	descriptor, err := windows.GetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("get DACL: %v", err)
	}
	control, _, err := descriptor.Control()
	if err != nil {
		t.Fatalf("control: %v", err)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		t.Fatalf("DACL: %v", err)
	}
	t.Logf("control=%#x protected=%t ace_count=%d", control, control&windows.SE_DACL_PROTECTED != 0, dacl.AceCount)
	for index := range int(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(index), &ace); err != nil {
			t.Fatalf("ACE %d: %v", index, err)
		}
		t.Logf("ace=%d type=%d flags=%#x mask=%#x", index, ace.Header.AceType, ace.Header.AceFlags, ace.Mask)
	}
	if err := validateAuthDirectoryACL(root, userSID, systemSID); err != nil {
		t.Fatalf("validate: %v", err)
	}
}
