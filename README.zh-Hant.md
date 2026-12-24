# GF Build All — 面向 Go + Flutter 儲存庫的跨平台建置控制台

[English](README.md) | [简体中文](README.zh-Hans.md) | **繁體中文** | [日本語](README.ja.md)

GF Build All（`gf-build-all`）是一個單視窗、可攜的桌面程式，用來驅動 Go + Flutter 儲存庫的建置、執行與偵錯流程。它以子行程方式呼叫儲存庫現有的工具鏈 —— `go-build-all`、`flutter-build-all`、`go`、`dart`/`flutter`、`git`，並把每次建置、服務啟動與偵錯都放到**各自獨立的可見命令視窗**中執行，任務結束後輸出仍留在視窗裡；程式視窗本身不再內建控制台。它不修改任何被 Git 追蹤的檔案，不執行 `git add`/`commit`/`push`，也不存取任何線上服務。

典型用法：把 `GFBuildAll.exe` 複製到例如 `P:\mt2\backend`（Go 後端 + Flutter Web 前端）這樣的儲存庫中，開啟專案，在主頁按「一鍵啟動前後端」（先快速建置後端 → 啟動後端 → 啟動前端），在 Flutter 命令視窗裡直接按 `r`/`R`/`q` 互動，結束時按「一鍵停止前後端」。舊 `bat`/`sh` 輔助腳本已由程式原生實作取代，無需再保留。介面支援简体中文、繁體中文、英語、日語，可在執行時切換。

## 功能特色

- **專案自動偵測** —— 一鍵辨識目標儲存庫（`go.mod`、`build.ini`、`go-build-all/`、`frontend/`、`frontend/build.ini`、`flutter-build-all/`），維護最近專案清單，缺少部分會明確提示而不是直接失敗。若可執行檔位於目標儲存庫內（根目錄或其子目錄），啟動時會自動開啟所在專案。
- **後端快速建置** —— 帶建置標籤的 `go build` 與偵錯參數 `-gcflags=all=-N -l`，提供「快速建置並重新啟動」「快速建置 + 前端 Web 並重新啟動」等預設；建置在獨立命令視窗中執行。
- **後端發佈建置** —— 呼叫 `go-build-all` 建置一個或多個平台，可設定建置標籤 / jobs / analyze / l10n / CGO / trimpath / 版本 / 輸出名稱；由於該工具會清空並重建 `bin/`，建置前會請求確認；輸出顯示在命令視窗。
- **前端建置** —— 呼叫 `flutter-build-all` 建置 Web、Windows、Linux、Android、macOS、iOS（目前主機不可用的平台會灰顯），支援選用圖示產生、Web `base href`、Web 字型嵌入與脫敏代理；建置在獨立命令視窗中執行。
- **共用資源同步與 Web 部署** —— 把 `file/unit.json` 複製到前端資源目錄，並用 Web 建置產物替換 `internal/server/web_dist/`（產物缺少時建立 `embed_placeholder` 預留位置檔案，確保 Go `//go:embed` 仍可編譯）。這些是程式內的檔案步驟，不需要視窗。
- **Flutter 偵錯執行** —— 透過裝置選擇器（預設預選目前系統的原生桌面裝置）與額外參數啟動 `flutter run`；偵錯在獨立命令視窗中執行，可直接在該視窗輸入 `r`（熱重載）、`R`（熱重新啟動）、`q`（結束）。
- **執行後端服務** —— 在主頁快捷控制或後端頁啟動 / 停止後端；服務在獨立命令視窗中執行。停止會先要求行程正常結束、逾時再強制結束整個行程樹，並辨識首次設定網址（`http://127.0.0.1:<port>/config`）。
- **主頁快捷控制** —— 後端開始 / 停止、前端開始 / 停止、「一鍵啟動前後端」（先快速建置後端 → 啟動後端 → 啟動前端，任一步失敗即中止）與「一鍵停止前後端」（先停前端、再停後端）。
- **外部命令視窗** —— 所有建置、服務啟動與偵錯都會開啟獨立系統終端機：Windows 為 `cmd.exe`，Linux 為偵測到的終端機模擬器；預設任務結束即自動關閉視窗，可在設定裡選擇保留視窗檢視輸出（`pause` / hold）。
- **全域忙碌提示** —— 建置、安裝、腳本、子模組更新等一次性任務執行期間，主視窗頂端列下方會顯示全寬忙碌列：文案為「正在執行：{任務名稱}（已用時間 {已用時間}）」（多個任務平行時顯示任務數量；僅在建置已提交、尚未產生任務時顯示「正在準備…」），視窗標題同時附加「（執行中）」；任務結束自動消失。後端服務、偵錯工作階段與 `flutter run` 等常駐服務型任務不計入此提示，其狀態仍顯示在頂端列的狀態徽章與狀態列。
- **維護頁** —— 重現根目錄 `submodule_update` 流程（同步子模組 URL、可選 `--remote` 的子模組更新、解壓縮字型、初始化 Flutter Web、`dart pub get`），命令段落各自在獨立視窗執行，並顯示 `git submodule status` 摘要。
- **建置快取清理與權限修復** —— 在維護頁清除 Flutter 前端快取（`frontend/build`）、後端除錯執行檔與本機 Go 建置快取（`go clean -cache`），可單獨清理或全部清理；當儲存庫從其他機器/帳號複製導致後端無法啟動時，可修復 Evernight 主密鑰 ACL（`build/data/evernight/master.key`）。所有操作都會先顯示確認對話方塊，且不會刪除資料庫、設定與日誌。
- **原生取代舊腳本** —— 程式自行實作 `build_all`、`build_web`、`sync_assets`、`submodule_update` 與 `run` 流程；儲存庫裡的 `bat`/`sh` 輔助腳本不再需要，介面也不再提供腳本頁。
- **介面** —— 六個頁面（操作面板、後端、前端、維護、設定、關於）、四語執行時切換、淺色 / 深色 / 跟隨系統主題、鍵盤快速鍵（`F1` 開啟快速鍵說明）。
- **安裝到專案** —— 把正在執行的可執行檔複製到目標儲存庫，檢查目標是否被 Git 忽略，只警告而絕不修改 `.gitignore`，複製後驗證大小與雜湊。
- **可攜設定** —— `config.json`、`options.json` 與 `logs/` 位於 exe 同目錄；目錄無法寫入時回退到使用者設定目錄，並在設定頁顯示回退原因。`logs/jobs.log` 保存每個任務的摘要，`logs/term/` 保存產生的命令視窗腳本。
- **無視窗自檢** —— `--selftest` 不開啟視窗，輸出 JSON 自檢報告，供 CI 與 Linux 冒煙測試使用。

## 環境需求

### Windows

- Windows 10 / 11 x64。
- 從原始碼建置需要 Go 1.26 或更新版本。
- GUI 技術堆疊相依於 cgo（Fyne 透過 cgo 使用 OpenGL）：需要 `CGO_ENABLED=1` 與可用的 mingw-w64 gcc，例如 MSYS2 提供的 `C:\tools\msys64\mingw64\bin`。
- 中國大陸網路建議設定模組代理，例如 `GOPROXY=https://goproxy.cn,direct`。

### Linux

- Linux x64，需要 X11 桌面工作階段（已在 Xfce 上驗證）。
- Go 1.26 或更新版本、`gcc`、`pkg-config`，以及下文 Linux 建置章節列出的 GL / X11 開發套件；中文顯示建議安裝 Noto CJK 等 CJK 字型。
- 需在目標平台原生建置：cgo 使 GUI 無法從 Windows 交叉編譯。

### 目標儲存庫（選用）

沒有專案時程式仍可啟動；建置與執行功能需要符合參考專案結構的儲存庫：

```text
<repo>/
├── go.mod                  # 後端 module
├── build.ini               # 後端建置參數（唯讀）
├── go-build-all/           # 後端全平台建置工具（子模組）
├── frontend/
│   ├── build.ini           # 前端建置參數（唯讀）
│   ├── flutter-build-all/  # 前端全平台建置工具（子模組）
│   └── script/             # 輔助腳本
```

本 GUI 不內建這些工具、也不修改儲存庫；它只呼叫儲存庫既有的東西，並寫入被忽略的輸出目錄（`bin/`、`build/`、`frontend/bin/`、`internal/server/web_dist/`）。

## 儲存庫結構

| 路徑 | 職責 |
| --- | --- |
| `main.go` | 進入點：命令列參數、日誌初始化、裝配與結束 |
| `internal/app/` | 不依賴 Fyne 的應用門面：生命週期、動作、任務管理、事件匯流排、參數、健康檢查與自檢 |
| `internal/config/` | 可攜設定 `config.json`（視窗、語言、主題、限制、最近專案） |
| `internal/project/` | 唯讀偵測目標儲存庫（`go.mod`、`build.ini`、前端、腳本） |
| `internal/env/` | 偵測 Go、Dart、Flutter、Git 工具鏈 |
| `internal/ini/` | 解析 `build.ini`（程式只讀，從不寫回） |
| `internal/runner/` | 行程執行、輸出擷取與解碼、日誌落盤（v1 任務引擎） |
| `internal/termrun/` | 讓每個任務在獨立的命令視窗中執行（v2） |
| `internal/build/` | 建置與維護計畫：命令建構、產物命名、路徑檢查（純邏輯） |
| `internal/deploy/` | 將執行中的執行檔複製到目標儲存庫 |
| `internal/i18n/` | 四語訊息包與內嵌語系檔案 |
| `internal/ui/` | Fyne 外殼：視窗、主題、頁面、元件與圖示 |
| `tools/i18n-extract/` | 訊息鍵擷取與一致性檢查工具（不進入程式） |

只有 `internal/ui/` 與 `main.go` 匯入 Fyne，其餘 `internal/` 套件都維持無介面、可單獨測試。

## 從原始碼建置

### Windows（PowerShell）

```powershell
# 1) 加入 MSYS2 mingw-w64 工具鏈（為 cgo 提供 gcc）
$env:PATH = "C:\tools\msys64\mingw64\bin;" + $env:PATH

# 2) Windows 上 Fyne 需要 cgo
$env:CGO_ENABLED = 1

# 3) 選用：中國大陸模組代理
$env:GOPROXY = "https://goproxy.cn,direct"

# 4) 取得相依套件
go mod tidy

# 5) 開發版：保留控制台視窗，便於檢視 panic/日誌
go build -o bin/gf-build-all-dev.exe .

# 6) 發佈版：無控制台視窗、移除符號
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/GFBuildAll.exe .
```

版本/commit/建置時間可透過連結參數注入：

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.1.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
```

`-H windowsgui` 會移除控制台視窗；它啟動的子行程同樣隱藏視窗，因此不會出現黑色命令列框。

### Linux

```bash
# Arch Linux（環境預檢已驗證的套件集合）
sudo pacman -S --needed base-devel gcc pkg-config mesa libglvnd libx11 libxcb libxext \
  libxrender libxxf86vm libxkbcommon libxkbcommon-x11 libxcursor libxrandr libxinerama \
  libxi libdrm freetype2 fontconfig harfbuzz cairo pango glib2 gtk3 noto-fonts-cjk

# Debian / Ubuntu：最接近的等價套件名稱，本專案尚未實測
sudo apt install build-essential gcc pkg-config libgl1-mesa-dev libglvnd-dev libx11-dev \
  libxcb1-dev libxext-dev libxrender-dev libxxf86vm-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev \
  libdrm-dev libfreetype-dev libfontconfig1-dev libharfbuzz-dev libcairo2-dev \
  libpango1.0-dev libglib2.0-dev libgtk-3-dev fonts-noto-cjk

CGO_ENABLED=1 GOPROXY=https://goproxy.cn,direct go build -trimpath -ldflags "-s -w" -o bin/gf-build-all .

# 在 X11/Xfce 工作階段中冒煙
DISPLAY=:0 ./bin/gf-build-all
```

### 驗證建置

```bash
go vet ./...
go test ./...
go run ./tools/i18n-extract -lint    # 四語文案一致性
./bin/gf-build-all --selftest        # 無視窗 JSON 自檢報告
```

## 疑難排解

建置時的常見問題：

| 現象 | 原因 | 處理 |
| --- | --- | --- |
| 出現 `build constraints exclude all Go files` 或 cgo 相關錯誤 | `CGO_ENABLED=0`，或 `PATH` 裡沒有 gcc | 設定 `CGO_ENABLED=1`，並把 `mingw64\bin` 加入 `PATH` 或設定 `CC` |
| 出現 `gcc: not found`、`cc1.exe` 錯誤 | 未安裝 MSYS2 或路徑不正確 | 安裝 MSYS2 mingw-w64，並確認 `gcc.exe --version` 可用 |
| `go mod tidy` 逾時 | 網路 | 設定 `GOPROXY=https://goproxy.cn,direct` |
| Linux 啟動時報缺少 `libGL.so` / `libX11.so` | 執行期函式庫缺失 | 安裝上文列出的套件 |
| Linux 視窗可開啟但中文顯示方框 | 缺少 CJK 字型 | 安裝 `noto-fonts-cjk` / `fonts-noto-cjk`，或以 `FYNE_FONT` 指定字型檔案 |
| 雙擊 exe 沒有視窗 | 使用了開發版，或建置失敗 | 以發佈版參數建置；開發版保留主控台，請從終端機啟動查看錯誤 |
| `--selftest` 結束碼為 1 | 初始化失敗 | 查看 stderr 中 JSON 的 `error` 欄位 |

Linux 執行環境注意：需要有可用的 X11 顯示（桌面工作階段未登入的建置機器會在啟動時失敗）；軟體算繪下首幀較慢，屬正常現象；記憶體較小的機器建議使用 `go build -p 2`，並與介面煙霧測試串行執行。

有兩個問題來自目標儲存庫，與本程式無關：

- **Flutter Windows 建置報 `LNK1104: cannot open file ...\jvm.lib`。** `frontend/build/windows/CMakeCache.txt` 殘留了已不存在的 JDK 路徑：刪掉這個建置快取目錄，把 `JAVA_HOME` 指向確實含有 `include/jni.h` 與 `lib/jvm.lib` 的 JDK，再重新建置。
- **Linux 一鍵啟動顯示 `failed`、一鍵停止無效。** `xfce4-terminal` 預設透過 D-Bus 重用單一執行個體，程式會加上 `--disable-server`，讓每個任務各自開視窗；若仍重現，檢查 `xfce4-terminal --version` 與自訂的 `terminalrc`。

## 使用說明

### 開啟專案

使用頂端列的專案選擇器，或以 `--project <dir>` 啟動（直接傳目錄參數也可以）。當可執行檔位於儲存庫內（根目錄或其任意子目錄）時，啟動會自動開啟所在專案，無需手動選擇；若可執行檔不在任何專案內，程式保持「未選擇專案」，可用選擇器或 `--project` 指定。所在專案優先於上次儲存的專案，`--project` 優先於兩者。程式會自動辨識後端、前端與腳本清單；缺少的部分會明確提示，而不是直接失敗。

### 主頁快捷控制

操作面板頂部有快捷控制卡片：

- **後端服務** —— 狀態徽章 + 「開始」「停止」。
- **前端偵錯** —— 狀態徽章 + 偵錯裝置下拉（預設預選目前系統的原生桌面裝置）+ 「開始」「停止」。
- **一鍵啟動前後端** —— 先快速建置後端，再啟動後端，最後啟動前端偵錯；任一步失敗即中止，不啟動後續步驟。
- **一鍵停止前後端** —— 先停前端、再停後端，並回收兩棵行程樹。

這些動作的輸出都顯示在各自獨立的命令視窗中；執行期間快捷控制按鈕會停用。

**啟動保護**：點擊後端「開始」或「一鍵啟動前後端」時，程式會先檢查 `master.key` 是否可讀；若被 ACL 阻止，會彈出「修復後端金鑰權限並啟動？」對話方塊。確認後程式要求 Windows 管理員授權（UAC），僅由受限的 `--repair-key` 助手調整 `master.key` 的擁有者與存取權限，修復成功後自動繼續啟動；取消授權則不會啟動後端。前端偵錯、Flutter 工具鏈與裝置探測統一傳入 `--no-version-check`，略過可能卡在 `git fetch --tags` 的更新檢查；Windows 上的探測逾時會用 `taskkill /T` 回收子行程樹，避免殘留持有 Flutter 啟動鎖的行程。

### 後端建置

- **快速建置**（後端頁）：使用後端建置標籤與偵錯最佳化參數建置本機二進位檔。標籤、輸出名稱與偵錯開關均可編輯；「快速建置並重新啟動」「快速建置 + 前端 Web 並重新啟動」會依序執行並在第一個失敗處停止。建置在獨立命令視窗中執行。
- **發佈建置**：選擇一個或多個平台模式（初值來自 `build.ini [platform] target`），可調整標籤 / jobs / analyze / l10n / CGO / trimpath / 版本 / 名稱後開始。該工具會刪除並重建 `bin/`，因此 GUI 會先請求確認，隨後在獨立命令視窗中執行。發佈標籤以 go-build-all 原生的 `--tags=<csv>` 參數傳遞；GUI 一律傳遞（包括空值 `--tags=`），以明確覆寫 `build.ini [build] tags`，讓表單成為唯一權威來源。Trimpath 預設取自 `build.ini [build] trimpath`，GUI 一律傳遞 `--trimpath=true|false`，同樣明確覆寫 INI 值。

### 前端建置與 Web 部署

可以只建置 Web、建置所選平台，或建置目前主機可用的全部平台。建置時可產生圖示、設定 `Web base href`、嵌入 Web 字型、使用（脫敏的）代理；對 Web 目標還可把產物部署到 `internal/server/web_dist/`。共用資源（`file/unit.json`）可在建置前同步。flutter-build-all 與圖示產生都在獨立命令視窗中執行。`flutter run` 的裝置選擇器預設目前系統的原生桌面裝置，偵錯在獨立命令視窗中執行，可直接按 `r` / `R` / `q`。

### 啟動與停止後端

在主頁快捷控制或後端頁的「執行」分頁啟動 / 停止後端。服務在獨立命令視窗中執行，輸出與結束代碼留在視窗中；停止會先要求行程正常結束，若未及時結束則強制終止整個行程樹。當行程輸出首次設定網址時，頁面會提供開啟設定精靈的按鈕。

### 維護

維護頁重現根目錄 `submodule_update` 腳本：同步子模組 URL、更新子模組（`--remote` 可選，介面預設關閉）、解壓縮字型、初始化 Flutter Web、執行 `dart pub get`，最後給出 `git submodule status` 摘要。每個命令段落各自開啟獨立命令視窗（檔案步驟在程式內執行）；確認對話方塊會明確說明 `--remote` 會移動 Git 指標。

同一頁面也提供**建置快取與權限**操作。*清除前端快取* 刪除 `frontend/build`（Flutter/CMake 建置輸出，包含可能仍指向舊 JDK 路徑的 `CMakeCache.txt` 與除錯活動日誌）；*清除後端快取* 刪除後端除錯執行檔並執行 `go clean -cache`；*全部清除* 同時執行兩項。*修復檔案權限* 把 `build/data/evernight/master.key` 的擁有者改為目前使用者，並把 ACL 收緊為目前使用者、SYSTEM 與 Administrators（Windows；其他平台設為 0600）。這可修復專案目錄從其他機器或帳號複製後出現的「無法開啟密鑰檔案」/「擁有者不是受信任主體」啟動失敗。以上操作都不會刪除資料庫、設定與日誌，且執行前均需確認。

非管理員執行權限修復時，Windows 會自動要求 UAC 並啟動受限助手；修復只調整 `master.key` 的擁有者與 ACL，不讀取或修改金鑰內容，也不會刪除資料庫、設定與日誌。

### 命令視窗與日誌

每次建置、服務啟動與偵錯都會開啟獨立命令視窗：Windows 為 `cmd.exe`，Linux 為偵測到的終端機模擬器。視窗會在每個步驟前印出 `[gf] step i/N: <標題>`，並作為檢視輸出或與工具互動的場所。預設任務結束即自動關閉視窗（不留下「按任意鍵」視窗）；在設定裡開啟「任務完成後保留終端機視窗（按任意鍵關閉）」可保留輸出（Windows `pause`、Linux 終端機 hold）並自行關閉視窗。若在任務回報完成前關閉視窗，任務會被記為失敗。程式本身不再內建控制台；每個任務的摘要附加到 `logs/jobs.log`，產生的包裝腳本保留在 `logs/term/` 供排查。建置、安裝、部署、同步等一次性任務執行期間（包含沒有外部命令視窗的行程內任務），主視窗不會看起來閒置：頂端列下方顯示全寬忙碌列（「正在執行：{任務名稱}（已用時間 {已用時間}）」，多任務顯示任務數量），視窗標題附加「（執行中）」後綴，任務結束後清除；後端服務、偵錯工作階段與 `flutter run` 等常駐服務型任務不計入。

### 設定

語言與主題、Go / Dart / Flutter / Git 工具鏈偵測與重新偵測、僅對子行程生效的附加 `PATH` 目錄與附加環境變數、儲存位置資訊、健康問題，以及安裝到專案動作。**任務完成後保留終端機視窗（按任意鍵關閉）** 控制命令視窗的收尾行為：預設關閉（任務結束即關窗），開啟後保留輸出直到你手動關閉。v1 的介面內控制台設定（記憶體行數、分頁上限、軟換行、自動捲動）已移除。

### 安裝到目標儲存庫

安裝動作會把目前執行的可執行檔複製到：

- Windows：`<repo>\GFBuildAll.exe`（參考儲存庫的 `*.exe` 已被忽略）；
- Linux：`<repo>/build/gf-build-all/gf-build-all`（`build/` 已被忽略）。

複製前 GUI 會檢查目標路徑是否被 Git 忽略；若未被忽略，會提供建議的 `.gitignore` 行供你手動加入 —— 它絕不修改 `.gitignore`。複製後依大小與 SHA-256 驗證。

### 檔案與可攜模式

| 檔案 | 用途 |
| --- | --- |
| `config.json` | 視窗狀態、語言、主題、日誌限制、最近專案、安裝目標 |
| `options.json` | 依專案儲存的建置/執行參數與全域偏好（GUI 從不寫 `build.ini`） |
| `logs/` | 每個任務的 UTF-8 日誌檔案 |

它們存放在 exe 同目錄（可攜模式）。若該目錄無法寫入，程式回退到使用者設定目錄（Windows 為 `%AppData%\gf-build-all`，Linux 為 `~/.config/gf-build-all`），並在設定頁顯示實際路徑與回退原因。刪除這些檔案即可重設程式。

### 命令列參數

| 參數 | 說明 |
| --- | --- |
| `--version` | 輸出版本、commit 與建置時間後結束 |
| `--project <dir>` | 啟動時開啟指定專案目錄 |
| `--selftest` | 無視窗執行，輸出 JSON 自檢報告後結束（成功結束代碼 0） |
| `--debug-log` | 額外把應用事件寫入日誌目錄的 `debug-*.log` |
| `[project-directory]` | `--project` 的位置參數形式 |

## 參數說明

### 後端

| GUI 參數 | `build.ini` 鍵 | 傳給 `go-build-all` | 說明 |
| --- | --- | --- | --- |
| 輸出名稱 | `[project] name` | `--name` | 發佈建置 |
| 版本號 | `[project] appver` | `--appver` | 發佈建置 |
| 應用程式描述 | `[project] appdesc` | `--appdesc` | 發佈建置 |
| 通用名稱 | `[project] appgeneric` | `--appgeneric` | 發佈建置 |
| 目標平台 | `[platform] target` | `--target` | 發佈建置，可多選 |
| CGO | `[build] cgo` | `--cgo` | 發佈建置 |
| Trimpath | `[build] trimpath` | `--trimpath` | 發佈建置；一律傳 `true`/`false`，覆寫 `build.ini` |
| 平行任務數 | `[build] jobs` | `--jobs` | `0` 表示自動 |
| analyze | `[build] analyze` | `--analyze` | 發佈建置 |
| l10n | `[build] l10n` | `--l10n` | 發佈建置 |
| 專案目錄 | `[build] project-dir` | `--project-dir` | GUI 傳絕對路徑 |
| 建置標籤 | `[build] tags` | `--tags` | 發佈建置與快速建置均適用；一律傳遞，空值也傳 `--tags=` 以覆寫 `build.ini` |
| 快速建置標籤 | `run.bat` 硬編碼 | — | 僅快速建置 |
| 偵錯最佳化 | `run.bat` 硬編碼 | — | `-gcflags=all=-N -l`，僅快速建置 |

### 前端

| GUI 參數 | `frontend/build.ini` 鍵 | 傳給 `flutter-build-all` | 說明 |
| --- | --- | --- | --- |
| 目標平台 | `[platform] target` | `--target` | web、windows、linux、android、macos、ios |
| 輸出名稱 | `[project] name` | `--name` | 非空時傳入 |
| 版本號 | `[project] appver` | `--appver` | 為空時取 `pubspec.yaml` 版本 |
| 專案目錄 | `[project] project-dir` | `--project-dir` | GUI 傳絕對路徑 |
| analyze | `[build] analyze` | `--analyze` | on/off |
| l10n | `[build] l10n` | `--l10n` | on/off |
| 圖示 | `[build] icon` | `--icon` | 腳本傳 `off`；GUI 預設 `off` |
| 平行任務數 | `[build] jobs` | `--jobs` | `0` 表示自動 |
| Web base href | `[web] web-base-href` | `--web-base-href` | 預設 `/` |
| 嵌入 Web 字型 | `[web] web-embed-fonts` | `--web-embed-fonts` | on/off |
| 代理 | `[web] proxy` | `--proxy` | 介面與日誌中脫敏顯示 |
| 前景 / 背景圖示 | `[desktop] appicon` / `[desktop] appiconbg` | `--appicon` / `--appiconbg` | 圖示產生 |

## 已知限制與安全說明

- **命令視窗由作業系統提供。** Windows 使用 `cmd.exe`；Linux 需要從固定偵測清單（`x-terminal-emulator`、`xfce4-terminal`、`gnome-terminal`、`konsole`、`xterm`）中找到終端機模擬器；若都不可用，操作會降級為背景執行並把輸出寫入日誌檔案，介面顯示降級警告而不是視窗。
- **命令視窗預設在任務結束時關閉。** 「任務完成後保留終端機視窗（按任意鍵關閉）」預設關閉：任務一回報完成，包裝腳本立即結束、視窗自動關閉，因此不會留下「按任意鍵」視窗——「一鍵停止前後端」只停止執行中的前後端行程，停止後同樣沒有殘留視窗。開啟該設定才會保留輸出（Windows `pause`、Linux 終端機 hold），直到你手動關閉。若在任務回報完成前關閉視窗，任務會被記為失敗（完成標記永遠不會到達）。
- **一次性任務執行期間主視窗會顯示進度。** 頂端列下方全寬忙碌列顯示「正在執行：{任務名稱}（已用時間 {已用時間}）」，視窗標題附加「（執行中）」，任務結束自動隱藏；此提示只涵蓋一次性任務（建置、安裝、腳本、子模組更新，含安裝/部署/同步等沒有外部命令視窗的行程內任務），常駐服務型任務（後端服務、偵錯工作階段、`flutter run`）仍由頂端列的狀態徽章與狀態列顯示執行狀態。
- **沒有程式內終端機。** 互動在原生命令視窗中進行（`flutter run` 時直接在該視窗按 `r`/`R`/`q`）。程式不模擬終端機、不把視窗輸出擷取到內建控制台，也不提供 PTY 特性（原始按鍵、終端尺寸變化等）。
- **舊輔助腳本不再需要。** 程式原生實作了 `build_all`、`build_web`、`sync_assets`、`submodule_update` 與 `run` 流程，且不再提供腳本頁；驗收通過後目標儲存庫的 `bat`/`sh` 腳本可以刪除（清單見[舊輔助腳本](#舊輔助腳本)）。程式不提供任意腳本執行入口。
- **不修改被追蹤檔案。** GUI 從不寫 `build.ini`、`build.ini` 覆寫檔、`.gitignore`、`.gitmodules` 或原始碼；建置參數保存在 GUI 自己的 `options.json` 中。
- **安裝不拒絕被追蹤的目標。** 安裝動作只執行 `git check-ignore` 檢查並提出警告，不會拒絕已被 Git 追蹤的檔案，也絕不修改 `.gitignore`（建議行需你自行加入）。
- **不執行 Git 寫入操作。** GUI 從不執行 `git add`、`git commit`、`git push`、`git tag`；子模組更新是它唯一會啟動的 Git 命令，且只在確認後移動指標。
- **不提權、不裝服務。** 不請求管理員/root 權限，不安裝服務，不寫系統目錄。
- **敏感資料保持脫敏。** 代理 URL、符合 pass/secret/token/key 等的環境變數在介面與日誌中顯示為遮罩；GUI 從不讀取目標儲存庫的 `conf/config.yaml`、`config.key`、`*.pem`。
- **同一時間只跑一個建置。** 建置請求全域串行，第二個建置請求會被明確拒絕並提示；服務依類型單實例。
- **一鍵啟動失敗即中止。** 快速建置失敗時不會啟動後端或前端；後端啟動失敗時不會啟動前端。一鍵停止的順序相反：先停前端、再停後端。
- **停止寬限固定為 5 秒。** 停止後端行程或任務時最多等待 5 秒正常結束，隨後強制結束行程樹；`StopGraceSeconds` 設定項為保留欄位，v2 未接線。
- **開發者日誌固定為中文。** 任務/步驟標題與任務管理器產生的系統行屬於固定的中文開發者日誌，v2 不隨介面語言切換。
- **v2 目標平台為 Windows x64 與 Linux x64。** 不建置、不測試、不承諾 macOS 與其他平台。

### 舊輔助腳本

驗收通過後，下列腳本可以刪除；刪除前仍建議保留一份備份或分支：

| 腳本 | 由什麼取代 |
| --- | --- |
| `build_all.bat` / `build_all.sh` | 主頁一鍵啟動，或後端與前端建置 |
| `build_web.bat` / `build_web.sh` | 前端 Web 建置與 Web 部署 |
| `build.bat` | 後端快速建置加前端建置 |
| `run.bat` | 後端執行與前端除錯 |
| `submodule_update.bat` / `submodule_update.sh`（根目錄） | 維護頁 |
| `frontend/build_all.bat` / `.sh` | 前端多平台建置 |
| `frontend/run.bat` | 前端除錯 |
| `frontend/submodule_update.bat` / `.sh` | 維護頁 |
| `sync_assets.bat` / `sync_assets.sh` | 共用資源同步 |
| `frontend/script/build_*.bat` / `.sh` | 前端各平台建置與圖示產生 |

這些必須保留：

| 檔案或目錄 | 原因 |
| --- | --- |
| `go-build-all/`（子模組） | 發佈建置需要呼叫它 |
| `frontend/flutter-build-all/`（子模組） | 前端建置需要呼叫它 |
| `build.ini`、`frontend/build.ini` | 參數來源；程式從不寫回 |
| `.gitmodules`、Go 與 Flutter 原始碼 | 建置輸入 |
| `frontend/pkg-web.bat` | 打包工具，程式不取代 |

## 授權

GF Build All 以 [Mulan PSL v2](LICENSE)（木蘭寬鬆授權條款第 2 版）授權。

```text
Copyright (c) 2026 KagurazakaYashi
GF Build All is licensed under Mulan PSL v2.
You can use this software according to the terms and conditions of the Mulan PSL v2.
You may obtain a copy of Mulan PSL v2 at:
         http://license.coscl.org.cn/MulanPSL2
THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
See the Mulan PSL v2 for more details.
```

## 致謝

- [Fyne](https://fyne.io/) v2 —— 本程式使用的 GUI 工具包。
- [Go](https://go.dev/) 與 Go 標準函式庫 —— 語言、工具鏈與行程執行。
- [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) —— 文字編碼支援。
- [go-build-all](https://github.com/kagurazakayashi/go-build-all) 與 [flutter-build-all](https://github.com/kagurazakayashi/flutter-build-all) —— 本 GUI 驅動的建置引擎。

## 另見

- [GitHub 儲存庫](https://github.com/kagurazakayashi/gf-build-all) —— 原始碼、問題回報與發佈。
