//go:build windows

package index

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const testFullMask = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1FF

func verify(t *testing.T, ok bool, v any) {
	t.Helper()
	if !ok {
		t.Fatal(v)
	}
}
func hookInfo(t *testing.T, fn func(string) (string, error)) {
	orig := getNamedSecurityInfo
	getNamedSecurityInfo = func(p string, _ windows.SE_OBJECT_TYPE, _ windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
		sddl, err := fn(p)
		if err != nil {
			return nil, err
		}
		return windows.SecurityDescriptorFromString(sddl)
	}
	t.Cleanup(func() { getNamedSecurityInfo = orig })
}
func wantOneACE(t *testing.T, sa *windows.SecurityAttributes) {
	verify(t, sa != nil && sa.SecurityDescriptor != nil, "want protected SecurityAttributes")
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	verify(t, err == nil, "token lookup failed")
	sid := u.User.Sid.String()
	c, _, err := sa.SecurityDescriptor.Control()
	verify(t, err == nil && c&windows.SE_DACL_PROTECTED != 0, "temp DACL not protected")
	dacl, _, err := sa.SecurityDescriptor.DACL()
	verify(t, err == nil && dacl != nil && dacl.AceCount == 1, "want one ACE")
	var ace *windows.ACCESS_ALLOWED_ACE
	verify(t, windows.GetAce(dacl, 0, &ace) == nil, "GetAce failed")
	got := (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()
	verify(t, got == sid && ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE && uint32(ace.Mask) == testFullMask, "ACE is not allow full control for current user")
}
func TestRightsWindows_Inheritance(t *testing.T) {
	hookInfo(t, func(string) (string, error) { return "D:(A;;FA;;;WD)", nil })
	sa, err := indexTempSecurity(t.TempDir(), []Source{{Name: "T-0001-open.md", Path: "T-0001-open.md"}})
	verify(t, err == nil && sa == nil, "equal DACLs must select inheritance (nil attributes)")
}
func TestRightsWindows_DifferenceFallback(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range [][2]string{{"D:(A;;FA;;;WD)", "D:(A;;FR;;;WD)"}, {"D:(A;;FA;;;WD)", "D:(A;;FA;;;WD)(A;;FA;;;BU)"}} {
		hookInfo(t, func(p string) (string, error) { return map[bool]string{true: tc[0], false: tc[1]}[p == dir], nil })
		sa, err := indexTempSecurity(dir, []Source{{Name: "T-0001-open.md", Path: "src"}})
		verify(t, err == nil, err)
		wantOneACE(t, sa)
	}
}
func TestRightsWindows_FallbackOnDACLFailure(t *testing.T) {
	hookInfo(t, func(string) (string, error) { return "", windows.ERROR_ACCESS_DENIED })
	sa, err := indexTempSecurity(t.TempDir(), nil)
	verify(t, err == nil, err)
	wantOneACE(t, sa)
}
func TestRightsWindows_CreateTempExclusive(t *testing.T) {
	dir := t.TempDir()
	hookInfo(t, func(string) (string, error) { return "", windows.ERROR_ACCESS_DENIED })
	path := filepath.Join(dir, ".ticket-index.gob.tmp")
	f, err := createIndexTemp(path, dir, nil)
	verify(t, err == nil, err)
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	verify(t, err == nil, err)
	wantOneACE(t, &windows.SecurityAttributes{SecurityDescriptor: sd})
	_, err = createIndexTemp(path, dir, nil)
	verify(t, err != nil, "second CREATE_NEW must fail")
	verify(t, f.Close() == nil, "close failed")
}
func TestRightsWindows_RestrictedDeleted(t *testing.T) {
	dir := t.TempDir()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	verify(t, err == nil, "token lookup failed")
	deleted := filepath.Join(dir, "deleted")
	verify(t, os.Mkdir(deleted, 0o755) == nil, "mkdir deleted failed")
	verify(t, os.WriteFile(filepath.Join(deleted, "T-0002-deleted.md"), []byte("x"), 0o600) == nil, "write source failed")
	out, err := exec.Command("icacls", deleted, "/inheritance:r", "/grant:r", "*"+u.User.Sid.String()+":(OI)(CI)(M)", "/T").CombinedOutput() // WHY: M keeps DELETE for t.TempDir cleanup while staying restrictive (no FA/WRITE_DAC/WRITE_OWNER, no inherited or SYSTEM/Administrators ACEs)
	if err != nil {
		t.Skipf("cannot set restricted DACL on deleted/: %v: %s", err, out)
	}
	sa, err := indexTempSecurity(dir, []Source{{Name: "T-0002-deleted.md", Path: filepath.Join(deleted, "T-0002-deleted.md")}})
	verify(t, err == nil, err)
	wantOneACE(t, sa)
}
