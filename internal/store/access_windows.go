//go:build windows

package store

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// WHY: golang.org/x/sys/windows exports no AccessCheck, so the advapi32 export is resolved lazily — the same idiom the package uses for every other call x/sys does not wrap.
var (
	advapi32        = windows.NewLazySystemDLL("advapi32.dll")
	procAccessCheck = advapi32.NewProc("AccessCheck")
)

// WHY: x/sys has no FILE_ALL_ACCESS constant; this composition expands to every right the Win32 file mapping assigns, which is what GENERIC_ALL in an ACE must resolve to.
const fileAllAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | windows.DELETE |
	windows.FILE_READ_DATA | windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA |
	windows.FILE_READ_EA | windows.FILE_WRITE_EA | windows.FILE_EXECUTE |
	windows.FILE_READ_ATTRIBUTES | windows.FILE_WRITE_ATTRIBUTES

type genericMapping struct {
	GenericRead    uint32
	GenericWrite   uint32
	GenericExecute uint32
	GenericAll     uint32
}

type privilegeSet struct {
	PrivilegeCount uint32
	Control        uint32
	Privilege      [1]windows.LUIDAndAttributes
}

// WHY: AccessCheck evaluates an impersonation token, and the process token is a primary one; the source handle must carry TOKEN_DUPLICATE, which OpenCurrentProcessToken does not request.
func impersonationToken() (windows.Token, error) {
	var processToken windows.Token
	access := uint32(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), access, &processToken); err != nil {
		return 0, err
	}
	defer processToken.Close()

	var token windows.Token
	err := windows.DuplicateTokenEx(processToken, windows.TOKEN_QUERY, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &token)
	if err != nil {
		return 0, err
	}
	return token, nil
}

func accessAllowed(sd *windows.SECURITY_DESCRIPTOR, token windows.Token) (bool, error) {
	mapping := genericMapping{
		GenericRead:    windows.FILE_GENERIC_READ,
		GenericWrite:   windows.FILE_GENERIC_WRITE,
		GenericExecute: windows.FILE_GENERIC_EXECUTE,
		GenericAll:     fileAllAccess,
	}
	privileges := privilegeSet{}
	privilegesLen := uint32(unsafe.Sizeof(privileges))
	var granted uint32
	var allowed int32

	ok, _, err := procAccessCheck.Call(
		uintptr(unsafe.Pointer(sd)),
		uintptr(token),
		uintptr(windows.GENERIC_READ),
		uintptr(unsafe.Pointer(&mapping)),
		uintptr(unsafe.Pointer(&privileges)),
		uintptr(unsafe.Pointer(&privilegesLen)),
		uintptr(unsafe.Pointer(&granted)),
		uintptr(unsafe.Pointer(&allowed)),
	)
	if ok == 0 {
		return false, err
	}
	return allowed != 0, nil
}

// WHY: effective read access on Windows comes from the DACL, not from mode bits — os.Chmod only toggles the read-only attribute, so stat-based checks would call a denied source readable (08-acceptance-rights.md п. 3).
func platformAccessCheck(path string) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}

	token, err := impersonationToken()
	if err != nil {
		return false, err
	}
	defer token.Close()

	return accessAllowed(sd, token)
}
