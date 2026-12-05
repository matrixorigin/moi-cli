//go:build windows

package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const systemSID = "S-1-5-18"

func authDirectoryPath() (string, error) {
	root, set := os.LookupEnv("MOI_AUTH_DIR")
	if !set {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", invalid("AUTH_DIRECTORY")
		}
		root = filepath.Join(home, ".moi")
	}
	root = strings.TrimRight(root, "\\/")
	volume := filepath.VolumeName(root)
	if root == "" || !filepath.IsAbs(root) || filepath.Clean(root) != root ||
		root == volume || root == volume+string(filepath.Separator) {
		return "", invalid("AUTH_DIRECTORY")
	}
	return root, nil
}

func currentWindowsUserSID() (string, error) {
	process, err := windows.GetCurrentProcess()
	if err != nil {
		return "", err
	}
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	info, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	if info.User.Sid == nil {
		return "", errors.New("missing Windows user SID")
	}
	sid := info.User.Sid.String()
	if sid == "" {
		return "", errors.New("empty Windows user SID")
	}
	return sid, nil
}

func authDirectoryACL(sids ...string) (*windows.ACL, error) {
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(sids))
	var pinner runtime.Pinner
	defer pinner.Unpin()
	for _, value := range sids {
		sid, err := windows.StringToSid(value)
		if err != nil {
			return nil, err
		}
		pinner.Pin(sid)
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}
	return windows.ACLFromEntries(entries, nil)
}

func fullDirectoryAccess(mask windows.ACCESS_MASK) bool {
	const fileAllAccess windows.ACCESS_MASK = 0x1f01ff
	return mask&windows.GENERIC_ALL != 0 || mask&fileAllAccess == fileAllAccess
}

type authDirectoryCoverage struct {
	directory bool
	children  bool
}

func validateAuthDirectoryACL(root string, expectedSIDs ...string) error {
	descriptor, err := windows.GetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil || descriptor == nil {
		return invalid("AUTH_DIRECTORY")
	}
	control, _, err := descriptor.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return invalid("AUTH_DIRECTORY")
	}
	dacl, _, err := descriptor.DACL()
	if err != nil || dacl == nil {
		return invalid("AUTH_DIRECTORY")
	}
	coverage := make(map[string]*authDirectoryCoverage, len(expectedSIDs))
	for _, sid := range expectedSIDs {
		if _, exists := coverage[sid]; !exists {
			coverage[sid] = &authDirectoryCoverage{}
		}
	}
	for index := range int(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(index), &ace); err != nil || ace == nil {
			return invalid("AUTH_DIRECTORY")
		}
		flags := uint32(ace.Header.AceFlags)
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			flags&windows.INHERITED_ACE != 0 || !fullDirectoryAccess(ace.Mask) {
			return invalid("AUTH_DIRECTORY")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()
		current := coverage[sid]
		if current == nil {
			return invalid("AUTH_DIRECTORY")
		}
		if flags&windows.INHERIT_ONLY_ACE == 0 {
			current.directory = true
		}
		if flags&(windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE) ==
			(windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE) {
			current.children = true
		}
	}
	for _, sid := range expectedSIDs {
		current := coverage[sid]
		if current == nil || !current.directory || !current.children {
			return invalid("AUTH_DIRECTORY")
		}
	}
	return nil
}

// prepareAuthDirectory prepares only the directory, never Astra's credentials.
// Windows ACLs are set and read back with the native security APIs; POSIX mode
// bits are not a security boundary on Windows.
func prepareAuthDirectory() error {
	root, err := authDirectoryPath()
	if err != nil {
		return err
	}
	userSID, err := currentWindowsUserSID()
	if err != nil {
		return invalid("AUTH_DIRECTORY")
	}
	if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return invalid("AUTH_DIRECTORY")
	}
	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return invalid("AUTH_DIRECTORY")
	}
	attributes, err := windows.GetFileAttributes(path)
	if err != nil || attributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return invalid("AUTH_DIRECTORY")
	}
	acl, err := authDirectoryACL(userSID, systemSID)
	if err != nil {
		return invalid("AUTH_DIRECTORY")
	}
	if err := windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		return invalid("AUTH_DIRECTORY")
	}
	return validateAuthDirectoryACL(root, userSID, systemSID)
}
