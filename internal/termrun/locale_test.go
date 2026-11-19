package termrun

import (
	"reflect"
	"strings"
	"testing"
)

// TestEnsureUTF8Locale 驗證補預設 UTF-8 locale 的各種環境組合。
//
// 跨平台純函式測試（Windows 上直接執行）；Unix 端 host_unix.go 以它構造
// 終端模擬器子進程環境。
func TestEnsureUTF8Locale(t *testing.T) {
	cases := []struct {
		name    string
		env     []string
		want    []string
		changed bool
	}{
		{
			name:    "無 LANG/LC_ALL 時追加 LC_ALL=C.UTF-8",
			env:     []string{"PATH=/usr/bin", "HOME=/home/u"},
			want:    []string{"PATH=/usr/bin", "HOME=/home/u", "LC_ALL=C.UTF-8"},
			changed: true,
		},
		{
			name:    "已有 LANG=en_US.UTF-8 不改",
			env:     []string{"LANG=en_US.UTF-8", "PATH=/usr/bin"},
			want:    []string{"LANG=en_US.UTF-8", "PATH=/usr/bin"},
			changed: false,
		},
		{
			name:    "LC_ALL=POSIX 替換為 C.UTF-8",
			env:     []string{"LC_ALL=POSIX", "PATH=/usr/bin"},
			want:    []string{"LC_ALL=C.UTF-8", "PATH=/usr/bin"},
			changed: true,
		},
		{
			name:    "LANG=C 時追加 LC_ALL=C.UTF-8（不改 LANG）",
			env:     []string{"LANG=C", "PATH=/usr/bin"},
			want:    []string{"LANG=C", "PATH=/usr/bin", "LC_ALL=C.UTF-8"},
			changed: true,
		},
		{
			name:    "LANG=POSIX 時追加",
			env:     []string{"LANG=POSIX"},
			want:    []string{"LANG=POSIX", "LC_ALL=C.UTF-8"},
			changed: true,
		},
		{
			name:    "LC_ALL=C.UTF-8 不改",
			env:     []string{"LC_ALL=C.UTF-8"},
			want:    []string{"LC_ALL=C.UTF-8"},
			changed: false,
		},
		{
			name:    "LC_ALL=zh_CN.UTF-8 不改（不覆蓋非空 locale）",
			env:     []string{"LC_ALL=zh_CN.UTF-8", "LANG=C"},
			want:    []string{"LC_ALL=zh_CN.UTF-8", "LANG=C"},
			changed: false,
		},
		{
			name:    "LC_ALL 空值時追加",
			env:     []string{"LC_ALL=", "LANG="},
			want:    []string{"LC_ALL=C.UTF-8", "LANG="},
			changed: true,
		},
		{
			name:    "小寫 c 也視為 POSIX",
			env:     []string{"LC_ALL=c"},
			want:    []string{"LC_ALL=C.UTF-8"},
			changed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := append([]string(nil), tc.env...)
			got := ensureUTF8Locale(tc.env)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ensureUTF8Locale(%v) = %v，期望 %v", tc.env, got, tc.want)
			}
			// 輸入切片不得被就地修改。
			if !reflect.DeepEqual(tc.env, original) {
				t.Fatalf("輸入環境被修改：before=%v after=%v", original, tc.env)
			}
			changed := !reflect.DeepEqual(got, tc.env)
			if changed != tc.changed {
				t.Fatalf("changed = %v，期望 %v（env=%v got=%v）", changed, tc.changed, tc.env, got)
			}
			for _, entry := range got {
				if strings.HasPrefix(entry, "LC_ALL=") {
					value := strings.TrimPrefix(entry, "LC_ALL=")
					if value != "" && !isUsableLocale(value) && value != "C.UTF-8" {
						t.Fatalf("輸出含不可用 locale：%q", entry)
					}
				}
			}
		})
	}
}

// TestIsUsableLocale 驗證 locale 可用性判定。
func TestIsUsableLocale(t *testing.T) {
	usable := []string{"C.UTF-8", "en_US.UTF-8", "zh_CN.UTF-8", "ja_JP.UTF-8", "POSIX.UTF-8"}
	for _, value := range usable {
		if !isUsableLocale(value) {
			t.Fatalf("isUsableLocale(%q) 應為 true", value)
		}
	}
	unusable := []string{"", "   ", "C", "c", "POSIX", "posix", " Posix "}
	for _, value := range unusable {
		if isUsableLocale(value) {
			t.Fatalf("isUsableLocale(%q) 應為 false", value)
		}
	}
}
