//go:build windows

package index

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getNamedSecurityInfo = windows.GetNamedSecurityInfo

func indexTempSecurity(dir string, sources []Source) (*windows.SecurityAttributes, error) {
	root, ok := readIndexDACL(dir)
	if !ok {
		return fallbackIndexTempSecurity()
	}
	lists := make([][]indexACE, 0, len(sources))
	for _, src := range sources {
		aces, ok := readIndexDACL(src.Path)
		if !ok {
			return fallbackIndexTempSecurity()
		}
		lists = append(lists, aces)
	}
	if indexInheritanceAllowed(root, lists) {
		return nil, nil
	}
	return fallbackIndexTempSecurity()
}

func readIndexDACL(path string) ([]indexACE, bool) {
	sd, err := getNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, false
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return nil, false
	}
	aces := make([]indexACE, 0, dacl.AceCount)
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		ace, ok := readIndexACE(dacl, i)
		if !ok {
			return nil, false
		}
		aces = append(aces, ace)
	}
	return aces, true
}

func readIndexACE(dacl *windows.ACL, index uint32) (indexACE, bool) {
	var raw *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(dacl, index, &raw); err != nil || raw == nil {
		return indexACE{}, false
	}
	aceType := raw.Header.AceType
	if aceType != windows.ACCESS_ALLOWED_ACE_TYPE && aceType != windows.ACCESS_DENIED_ACE_TYPE {
		return indexACE{}, false
	}
	sid := (*windows.SID)(unsafe.Pointer(&raw.SidStart)).String()
	if sid == "" {
		return indexACE{}, false
	}
	return indexACE{aceType: aceType, mask: uint32(raw.Mask), sid: sid}, true
}

// WHY: os.Chmod on Windows only toggles the read-only attribute and cannot set
// a DACL, so the restrictive access list is attached at creation through
// SECURITY_ATTRIBUTES instead of a post-create mode change.
func fallbackIndexTempSecurity() (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid
	if sid == nil || sid.String() == "" {
		return nil, errors.New("index temp: empty user SID")
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + sid.String() + ")")
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}, nil
}

func createIndexTemp(path, dir string, sources []Source) (*os.File, error) {
	sa, err := indexTempSecurity(dir, sources)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		sa, windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("index temp: invalid handle")
	}
	return f, nil
}
