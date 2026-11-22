//go:build !windows

package termrun

import (
	"fmt"
	"strconv"
	"strings"
)

// buildUnixScript 產生 POSIX sh 包裝腳本內容。
//
// 結構：逐步 echo、cd、export、執行命令；失敗時非 Optional 記錄 failedStep 並停止，
// Optional 僅警告繼續；最後寫 marker（JSON）。spec.KeepOpen=true 時再以 read 等待
// 使用者關窗（多數終端模擬器另有 --hold，雙重保險）；false（預設）時腳本直接結束，
// 終端模擬器隨之關閉視窗。
func buildUnixScript(spec Spec, markerPath string) (string, error) {
	if len(spec.Commands) == 0 {
		return "", fmt.Errorf("%w：Commands 不可為空", ErrInvalidSpec)
	}
	markerQuoted, err := quotePOSIX(markerPath)
	if err != nil {
		return "", err
	}
	title, err := quotePOSIX(sanitizeScriptText(spec.Title))
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("# 由 GF Build All termrun 產生；請勿手動編輯\n")
	windowTitle, titleErr := quotePOSIX(windowTitleFor(sanitizeScriptText(spec.Title)))
	if titleErr != nil {
		return "", titleErr
	}
	b.WriteString("printf '\\033]0;%s\\007' " + windowTitle + "\n")
	b.WriteString("gf_code=0\n")
	b.WriteString("gf_fail=0\n")
	b.WriteString("gf_step=0\n")
	b.WriteString("echo \"[gf] ===== \" " + title + " \" =====\"\n")

	total := len(spec.Commands)
	for i, command := range spec.Commands {
		step := i + 1
		if strings.TrimSpace(command.Path) == "" {
			return "", fmt.Errorf("%w：第 %d 步缺少 Path", ErrInvalidSpec, step)
		}
		stepTitle, titleErr := quotePOSIX(sanitizeScriptText(command.Title))
		if titleErr != nil {
			return "", titleErr
		}
		commandLine, cmdErr := quotePOSIXCommand(command.Path, command.Args)
		if cmdErr != nil {
			return "", fmt.Errorf("第 %d 步（%s）：%w", step, command.Title, cmdErr)
		}

		b.WriteString("echo \"[gf] step " + strconv.Itoa(step) + "/" + strconv.Itoa(total) + ": \" " + stepTitle + "\n")
		b.WriteString("gf_step=" + strconv.Itoa(step) + "\n")

		dir := strings.TrimSpace(command.Dir)
		if dir != "" {
			dirQuoted, dirErr := quotePOSIX(dir)
			if dirErr != nil {
				return "", fmt.Errorf("第 %d 步工作目錄：%w", step, dirErr)
			}
			b.WriteString("if ! cd " + dirQuoted + "; then\n")
			b.WriteString("  echo \"[gf] 無法切換工作目錄：\" " + dirQuoted + "\n")
			b.WriteString("  gf_code=1\n  gf_fail=1\nfi\n")
		}

		for _, entry := range command.Env {
			key, value, envErr := validateEnvEntry(entry)
			if envErr != nil {
				return "", fmt.Errorf("第 %d 步環境變數：%w", step, envErr)
			}
			valueQuoted, quoteErr := quotePOSIX(value)
			if quoteErr != nil {
				return "", fmt.Errorf("第 %d 步環境變數 %s 的值：%w", step, key, quoteErr)
			}
			b.WriteString("export " + key + "=" + valueQuoted + "\n")
		}

		b.WriteString("if [ \"$gf_fail\" -eq 0 ]; then\n")
		b.WriteString("  " + commandLine + "\n")
		b.WriteString("  gf_code=$?\n")
		b.WriteString("  if [ \"$gf_code\" -ne 0 ]; then\n")
		if command.Optional {
			b.WriteString("    echo \"[gf] WARN step " + strconv.Itoa(step) + " 失敗（exit code $gf_code），Optional 繼續\"\n")
			b.WriteString("    gf_code=0\n")
		} else {
			b.WriteString("    gf_fail=1\n")
		}
		b.WriteString("  fi\n")
		b.WriteString("fi\n")
	}

	b.WriteString("if [ \"$gf_fail\" -ne 0 ]; then\n")
	b.WriteString("  printf '{\"ok\":false,\"exitCode\":%d,\"failedStep\":%d,\"endedAt\":\"\"}\\n' \"$gf_code\" \"$gf_step\" > " + markerQuoted + "\n")
	b.WriteString("else\n")
	b.WriteString("  printf '{\"ok\":true,\"exitCode\":0,\"failedStep\":0,\"endedAt\":\"\"}\\n' > " + markerQuoted + "\n")
	b.WriteString("fi\n")
	if spec.KeepOpen {
		b.WriteString("printf '\\nPress Enter to close this window...'\n")
		b.WriteString("read -r _gf_keep_window || true\n")
	}
	b.WriteString("exit 0\n")
	return b.String(), nil
}

// unixScriptFileName 回傳包裝腳本檔名（<清洗後 ID>.sh）。
func unixScriptFileName(id string) string {
	return sanitizeID(id) + ".sh"
}
