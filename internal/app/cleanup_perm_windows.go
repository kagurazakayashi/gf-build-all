//go:build windows

package app

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

// repairKeyFilePermissions 把主密鑰檔案的所有者改為目前行程使用者，並把 DACL
// 收緊為「目前使用者、SYSTEM、Administrators 完全控制」。
//
// EvernightLogin 啟動時要求主密鑰檔案的所有者屬於上述受信任主體之一，且
// DACL 不得向其他主體授予存取。專案由其他機器/帳號複製過來時，檔案的
// 所有者可能是本機無法解析的舊 SID，導致一般權限讀不到、管理員權限啟動
// 也會被「所有者不是受信任主體」拒絕。
//
// 修改所有者需要 WRITE_OWNER（通常只有管理員或檔案目前所有者具備），因此
// 非管理員執行時會回報明確錯誤，而不會靜默略過。
func repairKeyFilePermissions(path string) (string, error) {
	me, system, admins, err := currentTrustedPrincipals()
	if err != nil {
		return "", fmt.Errorf("读取当前进程身份失败：%w", err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION, me, nil, nil, nil); err != nil {
		return "", fmt.Errorf("设置文件所有者失败（请以管理员身份运行本程序）：%w", err)
	}

	entries := []windows.EXPLICIT_ACCESS{
		fullControlAccess(me, windows.TRUSTEE_IS_USER),
		fullControlAccess(system, windows.TRUSTEE_IS_WELL_KNOWN_GROUP),
		fullControlAccess(admins, windows.TRUSTEE_IS_WELL_KNOWN_GROUP),
	}
	// SID 指標在 BuildSecurityDescriptor 期間必須保持存活。
	var pinner runtime.Pinner
	defer pinner.Unpin()
	for _, sid := range []*windows.SID{me, system, admins} {
		pinner.Pin(sid)
	}
	sd, err := windows.BuildSecurityDescriptor(nil, nil, entries, nil, nil)
	if err != nil {
		return "", fmt.Errorf("构造安全描述符失败：%w", err)
	}
	absolute, err := sd.ToAbsolute()
	if err != nil {
		return "", fmt.Errorf("转换安全描述符失败：%w", err)
	}
	dacl, _, err := absolute.DACL()
	if err != nil || dacl == nil {
		return "", fmt.Errorf("读取 DACL 失败：%w", err)
	}
	// PROTECTED_DACL 阻止从父目录继承更宽的权限。
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil); err != nil {
		return "", fmt.Errorf("设置文件 DACL 失败：%w", err)
	}

	// 复核：所有者必须已是目前使用者，避免只改 DACL 仍被启动检查拒绝。
	current, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return "", fmt.Errorf("复核文件安全描述符失败：%w", err)
	}
	owner, _, err := current.Owner()
	if err != nil || owner == nil || !owner.Equals(me) {
		return "", fmt.Errorf("复核失败：文件所有者仍不是当前用户")
	}
	return "owner=" + me.String() + ", dacl=current-user/SYSTEM/Administrators", nil
}

// currentTrustedPrincipals 回傳目前行程使用者、SYSTEM 與 Administrators 的 SID。
func currentTrustedPrincipals() (me, system, admins *windows.SID, err error) {
	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, nil, err
	}
	me, err = tokenUser.User.Sid.Copy()
	if err != nil {
		return nil, nil, nil, err
	}
	system, err = windows.StringToSid("S-1-5-18")
	if err != nil {
		return nil, nil, nil, err
	}
	admins, err = windows.StringToSid("S-1-5-32-544")
	if err != nil {
		return nil, nil, nil, err
	}
	return me, system, admins, nil
}

// fullControlAccess 构造一條「完全控制」允許項。
func fullControlAccess(sid *windows.SID, trusteeType windows.TRUSTEE_TYPE) windows.EXPLICIT_ACCESS {
	return windows.EXPLICIT_ACCESS{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  trusteeType,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}
}
