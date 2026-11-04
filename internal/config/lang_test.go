package config

import "testing"

func TestParseLocale(t *testing.T) {
	cases := map[string]string{
		"zh_TW.UTF-8":      LanguageZhHant,
		"zh_TW.utf8":       LanguageZhHant,
		"zh_HK.UTF-8":      LanguageZhHant,
		"zh_MO.UTF-8":      LanguageZhHant,
		"zh-Hant-TW":       LanguageZhHant,
		"zh_CN.UTF-8":      LanguageZhHans,
		"zh_SG.UTF-8":      LanguageZhHans,
		"zh_CN.UTF-8@x":    LanguageZhHans,
		"zh":               LanguageZhHans,
		"ja_JP.UTF-8":      LanguageJa,
		"ja":               LanguageJa,
		"en_US.UTF-8":      LanguageEn,
		"en_GB":            LanguageEn,
		"C":                "",
		"POSIX":            "",
		"":                 "",
		"fr_FR.UTF-8":      "",
		"de_DE.ISO-8859-1": "",
	}
	for in, want := range cases {
		if got := parseLocale(in); got != want {
			t.Errorf("parseLocale(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestLangFromEnv(t *testing.T) {
	clear := func(t *testing.T) {
		t.Helper()
		for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
			t.Setenv(key, "")
		}
	}

	t.Run("LANG 推斷", func(t *testing.T) {
		clear(t)
		t.Setenv("LANG", "ja_JP.UTF-8")
		if got := langFromEnv(); got != LanguageJa {
			t.Errorf("langFromEnv() = %q，期待 %q", got, LanguageJa)
		}
	})

	t.Run("LC_ALL 優先於 LANG", func(t *testing.T) {
		clear(t)
		t.Setenv("LC_ALL", "zh_TW.UTF-8")
		t.Setenv("LANG", "ja_JP.UTF-8")
		if got := langFromEnv(); got != LanguageZhHant {
			t.Errorf("langFromEnv() = %q，期待 %q", got, LanguageZhHant)
		}
	})

	t.Run("LANGUAGE 冒號清單", func(t *testing.T) {
		clear(t)
		t.Setenv("LANGUAGE", "ja:en")
		if got := langFromEnv(); got != LanguageJa {
			t.Errorf("langFromEnv() = %q，期待 %q", got, LanguageJa)
		}
	})

	t.Run("無法辨識的語系", func(t *testing.T) {
		clear(t)
		t.Setenv("LANG", "fr_FR.UTF-8")
		if got := langFromEnv(); got != "" {
			t.Errorf("無法辨識時應回傳空字串，得到 %q", got)
		}
	})

	t.Run("無環境變數", func(t *testing.T) {
		clear(t)
		if got := langFromEnv(); got != "" {
			t.Errorf("無環境變數時應回傳空字串，得到 %q", got)
		}
	})
}

func TestDetectLanguage(t *testing.T) {
	if got := DetectLanguage(); !supportedLanguage(got) {
		t.Errorf("DetectLanguage() = %q，應為四種支援語言之一", got)
	}
}
