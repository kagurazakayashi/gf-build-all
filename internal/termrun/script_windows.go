//go:build windows

package termrun

import (
	"fmt"
	"strconv"
	"strings"
)

// buildWindowsScript 產生 .cmd 包裝腳本內容。
//
// 腳本結構（固定）：
//
//	@echo off
//	chcp 65001>nul          ← 之後的 echo/命令輸出以 UTF-8 解讀，避免中文亂碼
//	setlocal enableextensions
//	[gf] ===== 標題 =====
//	[gf] step i/N: 步驟標題
//	<cd /d "工作目錄">（若有）
//	<set "K=V">（若 Env）
//	<命令> <引用後的參數>
//
// 失敗時：非 Optional → 記錄並跳至結尾；Optional → 警告後繼續。
// 結尾先寫 <marker>.done.json（Manager 據此判定完成，與視窗是否保留無關）；
// spec.KeepOpen=true 時再 echo. + Press any key + pause>nul 保留視窗，
// false（預設）時腳本直接結束、視窗自動關閉。
func buildWindowsScript(spec Spec, markerPath string) (string, error) {
	if len(spec.Commands) == 0 {
		return "", fmt.Errorf("%w：Commands 不可為空", ErrInvalidSpec)
	}
	markerQuoted, err := quoteWindowsArg(markerPath)
	if err != nil {
		return "", err
	}
	title, err := echoSafeWindows(sanitizeScriptText(spec.Title))
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("@echo off\r\n")
	b.WriteString("chcp 65001>nul\r\n")
	b.WriteString("setlocal enableextensions\r\n")
	b.WriteString("title " + escapeWindowsTitle(windowTitleFor(sanitizeScriptText(spec.Title))) + "\r\n")
	b.WriteString("set \"gf_code=0\"\r\n")
	b.WriteString("set \"gf_step=0\"\r\n")
	b.WriteString("echo [gf] ===== " + title + " =====\r\n")

	total := len(spec.Commands)
	for i, command := range spec.Commands {
		step := i + 1
		stepTitle, titleErr := echoSafeWindows(sanitizeScriptText(command.Title))
		if titleErr != nil {
			return "", titleErr
		}
		if strings.TrimSpace(command.Path) == "" {
			return "", fmt.Errorf("%w：第 %d 步缺少 Path", ErrInvalidSpec, step)
		}
		commandLine, cmdErr := quoteWindowsCommand(command.Path, command.Args)
		if cmdErr != nil {
			return "", fmt.Errorf("第 %d 步（%s）：%w", step, command.Title, cmdErr)
		}

		b.WriteString("echo [gf] step " + strconv.Itoa(step) + "/" + strconv.Itoa(total) + ": " + stepTitle + "\r\n")
		b.WriteString("set \"gf_step=" + strconv.Itoa(step) + "\"\r\n")

		dir := strings.TrimSpace(command.Dir)
		if dir != "" {
			dirQuoted, dirErr := quoteWindowsArg(dir)
			if dirErr != nil {
				return "", fmt.Errorf("第 %d 步工作目錄：%w", step, dirErr)
			}
			b.WriteString("cd /d " + dirQuoted + "\r\n")
			b.WriteString("set \"gf_code=%ERRORLEVEL%\"\r\n")
			b.WriteString("if not \"%gf_code%\"==\"0\" goto gf_fail_" + strconv.Itoa(step) + "\r\n")
		}

		for _, entry := range command.Env {
			key, value, envErr := validateEnvEntry(entry)
			if envErr != nil {
				return "", fmt.Errorf("第 %d 步環境變數：%w", step, envErr)
			}
			if valueErr := validateWindowsToken(value); valueErr != nil {
				return "", fmt.Errorf("第 %d 步環境變數 %s 的值：%w", step, key, valueErr)
			}
			b.WriteString("set \"" + key + "=" + value + "\"\r\n")
		}

		b.WriteString(commandLine + "\r\n")
		b.WriteString("set \"gf_code=%ERRORLEVEL%\"\r\n")
		b.WriteString("if \"%gf_code%\"==\"0\" goto gf_ok_" + strconv.Itoa(step) + "\r\n")

		b.WriteString(":gf_fail_" + strconv.Itoa(step) + "\r\n")
		if command.Optional {
			warn, warnErr := echoSafeWindows(sanitizeScriptText(command.Title))
			if warnErr != nil {
				return "", warnErr
			}
			b.WriteString("echo [gf] WARN step " + strconv.Itoa(step) + " 失敗（exit code %gf_code%），Optional 繼續：" + warn + "\r\n")
			b.WriteString("set \"gf_code=0\"\r\n")
		} else {
			b.WriteString("goto gf_end\r\n")
		}
		b.WriteString(":gf_ok_" + strconv.Itoa(step) + "\r\n")
	}

	b.WriteString(":gf_end\r\n")
	b.WriteString("if \"%gf_code%\"==\"0\" goto gf_ok_all\r\n")
	b.WriteString("echo {\"ok\":false,\"exitCode\":%gf_code%,\"failedStep\":%gf_step%,\"endedAt\":\"\"} > " + markerQuoted + "\r\n")
	b.WriteString("goto gf_close\r\n")
	b.WriteString(":gf_ok_all\r\n")
	b.WriteString("echo {\"ok\":true,\"exitCode\":0,\"failedStep\":0,\"endedAt\":\"\"} > " + markerQuoted + "\r\n")
	b.WriteString(":gf_close\r\n")
	if spec.KeepOpen {
		b.WriteString("echo.\r\n")
		b.WriteString("echo Press any key to close this window...\r\n")
		b.WriteString("pause>nul\r\n")
	}
	return b.String(), nil
}

// echoSafeWindows 把要放進 `echo` 的文字轉義成批次安全形式。
//
// `& | < > ^` 需加 `^` 轉義、`%` 需寫成 `%%`、`"` 以 `""` 表示；
// CR/LF 直接改為空白（避免斷行注入額外命令）。
func echoSafeWindows(text string) (string, error) {
	replacer := strings.NewReplacer(
		"\r", " ",
		"\n", " ",
		"^", "^^",
		"&", "^&",
		"|", "^|",
		"<", "^<",
		">", "^>",
		"%", "%%",
		"\"", "\"\"",
	)
	return replacer.Replace(text), nil
}

// windowsScriptFileName 回傳包裝腳本檔名（<清洗後 ID>.cmd）。
func windowsScriptFileName(id string) string {
	return sanitizeID(id) + ".cmd"
}
