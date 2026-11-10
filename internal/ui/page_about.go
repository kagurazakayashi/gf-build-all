package ui

import (
	"fmt"
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// 本檔實作「關於」頁：版本、建置資訊、授權、執行環境與第三方元件清單。
//
// 與外殼的接線：main.go 以 PageFactory 註冊
//
//	PageFactory{
//	    Key:      "about",
//	    TitleKey: "nav.about",
//	    New: func(a *app.App) fyne.CanvasObject {
//	        return NewAboutPage(a,
//	            WithAboutBuildInfo(version, commit, buildTime),
//	            WithAboutLicenseText(func() (string, error) { return licenseText, nil }),
//	            WithAboutShortcutsDialog(showShortcutsDialog),
//	        )
//	    },
//	}
//
// 版本號、Commit 與建置時間由 main.go 以 -ldflags -X 注入後經函式式選項傳入；
// 未注入時版本顯示 requirements 規定的 1.0.0，Commit/建置時間顯示「未知」。
// 所有文案取自 internal/i18n（鍵以 docs/ui-strings.md 為準）。

// defaultAppVersion 是需求硬約束的版本號（未注入建置資訊時使用）。
const defaultAppVersion = "1.0.0"

// aboutRepositoryURL 是本專案的首頁（模組路徑對應的 GitHub 倉庫）。
const aboutRepositoryURL = "https://github.com/kagurazakayashi/gf-build-all"

// AboutOption 是關於頁的選擇性建置參數。
type AboutOption func(*aboutPage)

// WithAboutBuildInfo 注入版本、Commit 與建置時間（空字串表示未注入）。
func WithAboutBuildInfo(version, commit, buildTime string) AboutOption {
	return func(p *aboutPage) {
		if strings.TrimSpace(version) != "" {
			p.version = version
		}
		p.commit = commit
		p.buildTime = buildTime
	}
}

// WithAboutLicenseText 注入授權全文載入函式（main.go 以 //go:embed LICENSE 提供）。
// 未注入時「查看许可」只顯示授權名稱與倉庫連結。
func WithAboutLicenseText(load func() (string, error)) AboutOption {
	return func(p *aboutPage) { p.licenseText = load }
}

// WithAboutShortcutsDialog 注入鍵盤快捷鍵說明的開啟函式（由外殼提供）。
// 未注入時不顯示快捷鍵按鈕，避免假按鈕。
func WithAboutShortcutsDialog(open func()) AboutOption {
	return func(p *aboutPage) { p.shortcuts = open }
}

// aboutPage 是關於頁的可變狀態（頁面內容可依語言/主題重建）。
//
// 實作為 fyne.Widget：嵌入 widget.BaseWidget 並以 root 容器作為唯一繪製內容
// （CreateRenderer 回傳 SimpleRenderer(root)）。不可用「嵌入 *fyne.Container
// 的自訂型別」：Fyne v2.8 畫布只認 *fyne.Container 具體型別或 fyne.Widget，
// 該寫法會讓頁面整片空白（已於煙測重現）。
type aboutPage struct {
	widget.BaseWidget

	a *app.App

	root *fyne.Container

	appName   string
	version   string
	commit    string
	buildTime string

	licenseText func() (string, error)
	shortcuts   func()

	infoBar   *InfoBar
	builtLang i18n.Lang
	builtDark bool
	cancelBus func()
}

// NewAboutPage 建立關於頁。回傳物件實作 Page 介面，外殼可在語言/主題
// 切換或頁面顯示時呼叫 Refresh 重建文案。
//
// 外殼以 PageFactory.New(AppHost) 呼叫；本頁使用 *app.App 的 BuildInfo()
// （main.go 以 app.Options.Build 注入版本資訊），WithAboutBuildInfo 可
// 覆寫注入值（供測試或 main 尚未注入時使用）。
func NewAboutPage(host AppHost, opts ...AboutOption) fyne.CanvasObject {
	a, ok := host.(*app.App)
	if !ok {
		return container.NewVScroll(container.NewVBox(widget.NewLabel("about: app facade unavailable")))
	}
	p := &aboutPage{a: a, version: defaultAppVersion}
	p.ExtendBaseWidget(p)
	info := a.BuildInfo()
	if strings.TrimSpace(info.AppName) != "" {
		p.appName = info.AppName
	}
	if strings.TrimSpace(info.Version) != "" {
		p.version = info.Version
	}
	p.commit = info.Commit
	p.buildTime = info.BuildTime
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}
	if strings.TrimSpace(p.appName) == "" {
		p.appName = a.T("app.name")
	}
	p.infoBar = newInfoBar(pagePalette)
	p.builtLang = a.Lang()
	p.builtDark = isDarkTheme()
	p.root = container.NewStack(container.NewVScroll(p.buildContent()))
	p.subscribe()
	return p
}

// CreateRenderer 讓 root 容器成為關於頁唯一繪製內容（fyne.Widget 介面）。
func (p *aboutPage) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(p.root)
}

// subscribe 訂閱 app 偏好事件：語言/主題變更時重建頁面文案與顏色。
func (p *aboutPage) subscribe() {
	bus := p.a.Bus()
	if bus == nil {
		return
	}
	p.cancelBus = bus.Subscribe(func(ev app.Event) {
		if ev.Type != app.EvPrefs {
			return
		}
		fyne.Do(p.Refresh)
	})
}

// Title 回傳頁面標題（Page 介面）。
func (p *aboutPage) Title() string { return p.a.T("nav.about") }

// Content 回傳頁面內容（Page 介面）。
func (p *aboutPage) Content() fyne.CanvasObject { return p.root }

// OnShow 在頁面顯示時呼叫（Page 介面）；內容已是最新，無額外動作。
func (p *aboutPage) OnShow() {}

// OnHide 在頁面隱藏時呼叫（Page 介面）；無額外動作。
func (p *aboutPage) OnHide() {}

// Refresh 在 app 狀態或語言/主題變化時呼叫（Page 介面）。
//
// 只有語言或深淺主題改變時才重建內容（重建會損失彈出對話框以外的暫態），
// 其餘事件不需要更新關於頁。
func (p *aboutPage) Refresh() {
	lang, dark := p.a.Lang(), isDarkTheme()
	if lang == p.builtLang && dark == p.builtDark {
		return
	}
	p.builtLang, p.builtDark = lang, dark
	p.root.Objects = []fyne.CanvasObject{container.NewVScroll(p.buildContent())}
	p.root.Refresh()
}

// buildContent 依目前狀態與語言組裝整頁內容。
func (p *aboutPage) buildContent() fyne.CanvasObject {
	tr := p.a.T

	// 標題列：應用圖示 + 應用名/副標題。
	icon := canvas.NewImageFromResource(fyne.NewStaticResource("icon.png", iconPNG))
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSize(96, 96))
	titleArea := container.NewVBox(
		newPageTitle(tr("nav.about")),
		newHint(pagePalette, tr("app.description")),
	)
	header := container.NewBorder(nil, nil, icon, nil, titleArea)

	// 版本與建置資訊。
	versionCard := widget.NewCard(p.appName, "", container.NewVBox(
		widget.NewLabel(tr("about.version", "version", p.version)),
		widget.NewLabel(tr("about.buildTime", "buildTime", p.optionalText(p.buildTime))),
		widget.NewLabel(tr("about.commit", "commit", p.optionalText(p.commit))),
	))

	// 執行環境：OS/架構、Go、Fyne。
	runtimeRows := container.NewVBox(
		widget.NewLabel(tr("about.runtimeValue", "os", runtime.GOOS, "arch", runtime.GOARCH)),
		widget.NewLabel(tr("about.goVersion", "version", runtime.Version())),
		widget.NewLabel(tr("about.fyneVersion", "version", p.optionalText(fyneVersion()))),
	)
	runtimeCard := widget.NewCard(tr("about.runtime"), "", runtimeRows)

	// 授權與第三方元件。
	licenseRow := container.NewVBox(
		widget.NewLabel(tr("about.license") + "：" + tr("about.licenseName")),
	)
	licenseButtons := container.NewHBox(
		widget.NewButtonWithIcon(tr("about.viewLicense"), theme.DocumentIcon(), p.showLicense),
		widget.NewButtonWithIcon(tr("about.thirdPartyLicenses"), theme.InfoIcon(), p.showThirdPartyLicenses),
	)
	if p.shortcuts != nil {
		licenseButtons.Add(widget.NewButtonWithIcon(tr("about.keyboardShortcuts"), theme.HelpIcon(), p.shortcuts))
	}
	licenseCard := widget.NewCard("", "", container.NewVBox(
		licenseRow,
		widget.NewSeparator(),
		licenseButtons,
	))

	// 版本資訊複製與專案倉庫連結。
	actions := container.NewHBox(
		widget.NewButtonWithIcon(tr("about.copyVersion"), theme.ContentCopyIcon(), p.copyVersion),
	)
	if link := repositoryHyperlink(tr("about.openRepository")); link != nil {
		actions.Add(link)
	}
	actionsCard := widget.NewCard("", "", actions)

	scroll := container.NewVScroll(container.NewVBox(
		header,
		p.infoBar.Object(),
		versionCard,
		runtimeCard,
		licenseCard,
		actionsCard,
	))
	return scroll
}

// optionalText 回傳注入值；空字串時顯示「未知」，不虛構版本資訊。
func (p *aboutPage) optionalText(value string) string {
	if strings.TrimSpace(value) == "" {
		return p.a.T("status.unknown")
	}
	return value
}

// versionText 產生可複製的版本資訊（與頁面顯示內容一致）。
func (p *aboutPage) versionText() string {
	tr := p.a.T
	lines := []string{
		p.appName + " " + p.version,
		tr("about.commit", "commit", p.optionalText(p.commit)),
		tr("about.buildTime", "buildTime", p.optionalText(p.buildTime)),
		tr("about.goVersion", "version", runtime.Version()),
		tr("about.fyneVersion", "version", p.optionalText(fyneVersion())),
		tr("about.runtimeValue", "os", runtime.GOOS, "arch", runtime.GOARCH),
	}
	return strings.Join(lines, "\n")
}

// copyVersion 複製版本資訊並顯示非阻塞提示。
func (p *aboutPage) copyVersion() {
	if clipboard := fyne.CurrentApp().Clipboard(); clipboard != nil {
		clipboard.SetContent(p.versionText())
	}
	p.infoBar.ShowSuccess(p.a.T("about.copyVersionSucceeded"), "", nil)
}

// showLicense 開啟授權全文；未注入全文時顯示授權名稱與倉庫連結。
func (p *aboutPage) showLicense() {
	title := p.a.T("about.licenseTitle")
	text := ""
	if p.licenseText != nil {
		if loaded, err := p.licenseText(); err == nil {
			text = loaded
		} else {
			text = err.Error()
		}
	}
	if strings.TrimSpace(text) == "" {
		text = p.a.T("about.licenseName") + "\n\n" + aboutRepositoryURL + "/blob/main/LICENSE"
	}
	p.showTextDialog(title, text)
}

// showThirdPartyLicenses 開啟第三方元件與致謝清單。
func (p *aboutPage) showThirdPartyLicenses() {
	p.showTextDialog(p.a.T("about.thirdPartyLicenses"), p.thirdPartyText())
}

// thirdPartyText 產生第三方元件清單（技術名稱與授權條款不翻譯）。
func (p *aboutPage) thirdPartyText() string {
	lines := []string{
		"GF Build All — " + p.a.T("about.licenseName"),
		"Go " + runtime.Version() + " — BSD-3-Clause",
		"Fyne " + displayVersion(fyneVersion()) + " — BSD-3-Clause",
		"golang.org/x/text " + displayVersion(moduleVersion("golang.org/x/text")) + " — BSD-3-Clause",
		"",
		// 四語介面致謝：語言名稱固定顯示本名，不翻譯。
		p.a.T("language.zhHans") + " · " + p.a.T("language.zhHant") + " · " + p.a.T("language.en") + " · " + p.a.T("language.ja"),
	}
	return strings.Join(lines, "\n")
}

// showTextDialog 以可捲動的唯讀文字開啟內容對話框。
func (p *aboutPage) showTextDialog(title, text string) {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	body := container.NewVScroll(container.NewVBox(label))
	body.SetMinSize(fyne.NewSize(620, 420))
	win := currentWindow()
	if win == nil {
		fyne.LogError("無法顯示關於頁對話框：主視窗尚未就緒", nil)
		return
	}
	dialog.ShowCustom(title, p.a.T("action.close"), body, win)
}

// repositoryHyperlink 建立專案倉庫連結；URL 無效時回傳 nil（不放假連結）。
func repositoryHyperlink(text string) fyne.CanvasObject {
	parsed, err := url.Parse(aboutRepositoryURL)
	if err != nil || parsed.Host == "" {
		return nil
	}
	return widget.NewHyperlink(text, parsed)
}

// pagePalette 回傳目前實際套用主題的語意色（頁面自繪控件取色用）。
//
// 必須即時查詢 CurrentPalette，不可在構造期快照：作業系統深色 + 應用淺色時
// fyne.Settings().ThemeVariant() 會回報深色，與實際繪製的淺色主題相反。
func pagePalette() Palette {
	return CurrentPalette()
}

// themeVariantNow 回傳目前畫面實際使用的深淺變體；無法取得時視為淺色。
//
// 委派給 CurrentVariant（internal/ui/theme.go）：以目前套用的 *Theme 為準，
// 因此「跟隨系統」得到系統變體、「強制淺色/深色」得到強制變體。
func themeVariantNow() fyne.ThemeVariant {
	return CurrentVariant()
}

// isDarkTheme 回報目前是否為深色主題。
func isDarkTheme() bool { return themeVariantNow() == theme.VariantDark }

// fyneVersion 從建置資訊取得 Fyne 版本；無法取得時回傳空字串。
func fyneVersion() string { return moduleVersion("fyne.io/fyne/v2") }

// moduleVersion 从 debug.BuildInfo 取得指定模組版本（找不到回傳空字串）。
func moduleVersion(path string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	if info.Main.Path == path && info.Main.Version != "" {
		return info.Main.Version
	}
	for _, dep := range info.Deps {
		if dep.Path == path {
			if dep.Replace != nil && dep.Replace.Version != "" {
				return dep.Replace.Version
			}
			return dep.Version
		}
	}
	return ""
}

// displayVersion 將空版本號轉為可讀的未知標記（技術清單用，不翻譯）。
func displayVersion(version string) string {
	if strings.TrimSpace(version) == "" {
		return "(unknown)"
	}
	return version
}

// String 讓 aboutPage 在日誌中可讀（除錯用）。
func (p *aboutPage) String() string {
	return fmt.Sprintf("aboutPage(version=%s)", p.version)
}
