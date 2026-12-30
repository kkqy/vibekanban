package board

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestCredentialsDoNotInheritWindowsFolderAccess(t *testing.T) {
	b, _ := openBoard(t, 1)
	path := filepath.Join(b.dataDir, "credentials.json")
	for _, v := range []string{"initial", "replaced"} {
		must(b.Agents.SetKey("LOCAL_KEY", v, false))
		if _, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
		descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		control, _, err := descriptor.Control()
		if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
			t.Fatal("密钥文件不应继承目录的访问权限", err)
		}
		acl, _, err := descriptor.DACL()
		if err != nil || acl == nil || acl.AceCount != 1 {
			t.Fatal("密钥文件只能给运行账户授权", err)
		}
	}
}
