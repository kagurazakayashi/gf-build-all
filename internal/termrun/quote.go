package termrun

import (
	"fmt"
	"strings"
)

// 本檔提供純字串的參數引用與安全檢查函式，可在 Windows 上直接單測；
// Unix 的 POSIX 引用也在本檔（不需 build tag，方便同時測試兩種規則）。

// windowsForbiddenArgChars 是 Windows 命令列中「無論如何引用都不安全」的字元。
//
// 包裝腳本以 cmd.exe 解析，`& | < > ^` 在引號外是控制字元、`%`/`!` 會被變數展開、
// 換行/CR 會直接斷行；因此含這些字元的參數一律拒絕（回傳錯誤），不做花式轉義。
const windowsForbiddenArgChars = "\"\r\n&|<>^%!"

// quoteWindowsArg 把單一 Windows 命令列參數轉成 cmd.exe 可安全解析的形式。
//
// 規則：
//   - 空字串 → `""`；
//   - 含空白或 Tab 時加雙引號；
//   - 含 `"`、換行、`& | < > ^ % !` 等危險字元 → 回傳錯誤（由 Start 在產生腳本前
//     就失敗，避免把半成品寫到磁碟）。
func quoteWindowsArg(arg string) (string, error) {
	if err := validateWindowsToken(arg); err != nil {
		return "", err
	}
	if arg == "" {
		return `""`, nil
	}
	if strings.ContainsAny(arg, " \t") {
		return `"` + arg + `"`, nil
	}
	return arg, nil
}

// validateWindowsToken 檢查字串不含 Windows 批次/命令列的危險字元。
func validateWindowsToken(value string) error {
	if value == "" {
		return nil
	}
	if idx := strings.IndexAny(value, windowsForbiddenArgChars); idx >= 0 {
		return fmt.Errorf("%w：含不安全字元 %q（位置 %d）", ErrInvalidSpec, value[idx], idx)
	}
	return nil
}

// quoteWindowsCommand 把程式路徑與參數串成一行 cmd.exe 命令。
//
// 程式路徑同樣套用參數引用規則（允許空白）；任何參數不安全即回傳錯誤。
func quoteWindowsCommand(path string, args []string) (string, error) {
	quotedPath, err := quoteWindowsArg(path)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quotedPath)
	for _, arg := range args {
		quoted, quoteErr := quoteWindowsArg(arg)
		if quoteErr != nil {
			return "", quoteErr
		}
		parts = append(parts, quoted)
	}
	return strings.Join(parts, " "), nil
}

// quotePOSIX 以 POSIX sh 單引號規則引用一個參數。
//
// 單引號字串內沒有轉義，因此把 `'` 置換為 `'\”`（關引號、跳脫單引號、再開引號）。
// 換行在單引號內合法，但腳本可讀性差且易被誤編輯，這裡直接拒絕 CR/LF 與 NUL。
func quotePOSIX(value string) (string, error) {
	if strings.ContainsAny(value, "\r\n\x00") {
		return "", fmt.Errorf("%w：POSIX 參數不可含換行或 NUL", ErrInvalidSpec)
	}
	if value == "" {
		return "''", nil
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'", nil
}

// quotePOSIXCommand 把程式路徑與參數串成一行 POSIX sh 命令。
func quotePOSIXCommand(path string, args []string) (string, error) {
	quotedPath, err := quotePOSIX(path)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quotedPath)
	for _, arg := range args {
		quoted, quoteErr := quotePOSIX(arg)
		if quoteErr != nil {
			return "", quoteErr
		}
		parts = append(parts, quoted)
	}
	return strings.Join(parts, " "), nil
}

// validateEnvEntry 驗證 "K=V" 形式的環境變數，回傳鍵與值。
//
// 鍵必須符合 [A-Za-z_][A-Za-z0-9_]*；值由各平台腳本再套用對應引用規則。
func validateEnvEntry(entry string) (key, value string, err error) {
	idx := strings.IndexByte(entry, '=')
	if idx <= 0 {
		return "", "", fmt.Errorf("%w：環境變數需為 K=V 形式：%q", ErrInvalidSpec, entry)
	}
	key = entry[:idx]
	value = entry[idx+1:]
	for i, r := range key {
		ok := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			(i > 0 && r >= '0' && r <= '9')
		if !ok {
			return "", "", fmt.Errorf("%w：環境變數名不合法：%q", ErrInvalidSpec, key)
		}
	}
	return key, value, nil
}
