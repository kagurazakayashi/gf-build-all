# GF Build All — Go + Flutter リポジトリ向けクロスプラットフォームビルドコンソール

[English](README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | **日本語**

GF Build All（`gf-build-all`）は、Go + Flutter リポジトリに散らばるビルド・実行・メンテナンス用スクリプトを 1 つの GUI にまとめた、シングルウィンドウでポータブルなデスクトップアプリです。リポジトリに既にあるツールチェーン（`go-build-all`、`flutter-build-all`、`go`、`dart`/`flutter`、`git`）を子プロセスとして呼び出し、その出力を内蔵コンソールにリアルタイム表示します。Git で追跡されているファイルは変更せず、`git add`/`commit`/`push` を実行せず、オンラインサービスにもアクセスしません。

典型的な使い方：`GFBuildAll.exe` を `P:\mt2\backend`（Go バックエンド + Flutter Web フロントエンド）のようなリポジトリにコピーし、プロジェクトを開いてバックエンドとフロントエンドをビルドし、Web ビルド成果物をバックエンドの隣にデプロイし、バックエンドサービスを起動・停止し、リポジトリのスクリプトを実行し、すべてのログを 1 か所で確認します。UI は簡体字中国語・繁体字中国語・英語・日本語に対応し、実行中に切り替えられます。

![GF Build All — overview](docs/images/overview.png)
![GF Build All — backend page](docs/images/backend.png)

## 機能

- **プロジェクト自動検出** — ワンクリックで対象リポジトリ（`go.mod`、`build.ini`、`go-build-all/`、`frontend/`、`frontend/build.ini`、`flutter-build-all/`、実行可能スクリプト）を認識し、最近のプロジェクト一覧を保持します。一部が欠けていても純粋なスクリプトランナーとして使用できます。実行ファイルがリポジトリ内（ルートまたはサブディレクトリ）にある場合、起動時にそのプロジェクトを自動的に開きます。
- **バックエンドのクイックビルド** — ビルドタグ付きの `go build` とデバッグ用フラグ `-gcflags=all=-N -l`。［クイックビルドして再起動］［クイックビルド + フロントエンド Web で再起動］などのプリセットがあります。
- **バックエンドのリリースビルド** — `go-build-all` を呼び出して 1 つまたは複数のプラットフォームをビルドします。jobs / analyze / l10n / CGO / バージョン / 出力名を指定できます。ツールが `bin/` を削除して作り直すため、開始前に確認を求めます。
- **フロントエンドビルド** — `flutter-build-all` を呼び出して Web、Windows、Linux、Android、macOS、iOS をビルドします（現在のホストで使用できないプラットフォームはグレー表示）。アイコン生成、Web `base href`、Web フォント埋め込み、マスク表示されるプロキシ、複数プラットフォーム選択に対応します。
- **共有リソースの同期と Web デプロイ** — `file/unit.json` をフロントエンドのアセットディレクトリへコピーし、Web ビルド成果物で `internal/server/web_dist/` を置き換えます（成果物がない場合は `embed_placeholder` ファイルを作成し、Go の `//go:embed` ビルドを維持します）。
- **Flutter デバッグ実行** — デバイス選択と追加引数を指定して `flutter run` を起動し、`r`（ホットリロード）、`R`（ホットリスタート）、`q`（終了）用の行単位 stdin チャネルを提供します。
- **バックエンドの実行** — 実行ファイル、作業ディレクトリ、引数、環境変数を指定して起動・停止・再起動します。まず正常終了を要求し、終了しない場合はプロセスツリーを強制終了する停止方式、終了コード表示、初回設定 URL（`http://127.0.0.1:<port>/config`）の検出に対応します。
- **スクリプトページ** — リポジトリ直下、`frontend/`、`frontend/script/` の `.bat`、`.sh`、`.ps1` スクリプトを一覧表示し、危険なスクリプト（`git reset --hard` など）には必須の確認を求め、現在のプラットフォームでの実行可否を表示します。
- **メンテナンス** — ルートの `submodule_update` フローを再現します。サブモジュール URL の同期、サブモジュール更新（任意で `--remote`）、`frontend/assets/fonts/font1.otf.xz` の展開、Web プラットフォームが無い場合の `flutter create`、`dart pub get`、最後に `git submodule status` の概要表示を行います。
- **コンソール** — ジョブごとのタブ、stdout/stderr/システムの色分け、ANSI SGR 解析、UTF-8 / GB18030 デコード、ハイライト／絞り込みを切り替えられる検索、自動スクロール、コピーボタン（ログ全体／絞り込み結果）、`.txt` としての保存、保持ポリシーに従ったジョブ別ログファイル。
- **UI** — 4 言語の実行中切り替え、ライト／ダーク／システムに従うテーマ、キーボードショートカット（`F1` でショートカット一覧）。
- **プロジェクトへのインストール** — 実行中の実行ファイルを対象リポジトリへコピーし、対象が Git で無視されているかを確認します。警告は出しますが `.gitignore` は変更せず、コピー後にサイズとハッシュを検証します。
- **ポータブル設定** — `config.json`、`options.json`、`logs/` は実行ファイルと同じディレクトリに置かれます。書き込み不可の場合はユーザー設定ディレクトリへフォールバックし、その理由を設定ページに表示します。
- **ヘッドレス自己診断** — `--selftest` はウィンドウを開かずに JSON レポートを出力します。CI と Linux のスモークテスト向けです。

## 動作環境

### Windows

- Windows 10 / 11 x64。
- ソースからビルドするには Go 1.26 以降が必要です。
- GUI スタックは cgo に依存します（Fyne は cgo 経由で OpenGL を使用）。`CGO_ENABLED=1` と、MSYS2 の `C:\tools\msys64\mingw64\bin` など利用可能な mingw-w64 gcc が必要です。
- 中国本土のネットワークでは、`GOPROXY=https://goproxy.cn,direct` などのモジュールプロキシを推奨します。

### Linux

- Linux x64 と X11 デスクトップセッション（Xfce で検証済み）。
- Go 1.26 以降、`gcc`、`pkg-config`、および [docs/build.md](docs/build.md) に記載の GL / X11 開発パッケージ。中国語表示には Noto CJK などの CJK フォントを推奨します。
- ターゲットマシン上でネイティブにビルドしてください。cgo のため、Windows から GUI をクロスコンパイルすることはできません。

### 対象リポジトリ（任意）

プロジェクトがなくても起動できます。ビルドと実行の機能には、参照プロジェクトと同じ構成のリポジトリが必要です：

```text
<repo>/
├── go.mod                  # バックエンド module
├── build.ini               # バックエンドビルドパラメータ（読み取り専用）
├── go-build-all/           # バックエンド全プラットフォームビルドツール（サブモジュール）
├── frontend/
│   ├── build.ini           # フロントエンドビルドパラメータ（読み取り専用）
│   ├── flutter-build-all/  # フロントエンド全プラットフォームビルドツール（サブモジュール）
│   └── script/             # 補助スクリプト
```

本 GUI はこれらのツールを同梱せず、リポジトリも変更しません。既にあるものを呼び出し、無視対象の出力ディレクトリ（`bin/`、`build/`、`frontend/bin/`、`internal/server/web_dist/`）にだけ書き込みます。

## ソースからのビルド

### Windows（PowerShell）

```powershell
# 1) MSYS2 mingw-w64 ツールチェーンを追加（cgo 用の gcc を提供）
$env:PATH = "C:\tools\msys64\mingw64\bin;" + $env:PATH

# 2) Windows では Fyne に cgo が必要
$env:CGO_ENABLED = 1

# 3) 任意：中国本土向けモジュールプロキシ
$env:GOPROXY = "https://goproxy.cn,direct"

# 4) 依存関係の取得
go mod tidy

# 5) 開発版：panic やログを確認できるようコンソールウィンドウを残す
go build -o bin/gf-build-all-dev.exe .

# 6) リリース版：コンソールウィンドウなし、シンボル削除
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/GFBuildAll.exe .
```

バージョン／commit／ビルド日時はリンク時に注入できます：

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.0.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
```

`-H windowsgui` はコンソールウィンドウを消します。起動する子プロセスもウィンドウを隠すため、黒いコマンドプロンプトは表示されません。

### Linux

```bash
# Arch Linux（環境事前チェックで確認済みのパッケージ構成）
sudo pacman -S --needed base-devel gcc pkg-config mesa libglvnd libx11 libxcb libxext \
  libxrender libxxf86vm libxkbcommon libxkbcommon-x11 libxcursor libxrandr libxinerama \
  libxi libdrm freetype2 fontconfig harfbuzz cairo pango glib2 gtk3 noto-fonts-cjk

# Debian / Ubuntu：最も近い相当パッケージ名（本プロジェクトでは未検証）
sudo apt install build-essential gcc pkg-config libgl1-mesa-dev libglvnd-dev libx11-dev \
  libxcb1-dev libxext-dev libxrender-dev libxxf86vm-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev \
  libdrm-dev libfreetype-dev libfontconfig1-dev libharfbuzz-dev libcairo2-dev \
  libpango1.0-dev libglib2.0-dev libgtk-3-dev fonts-noto-cjk

CGO_ENABLED=1 GOPROXY=https://goproxy.cn,direct go build -trimpath -ldflags "-s -w" -o bin/gf-build-all .

# X11/Xfce セッションでのスモークテスト
DISPLAY=:0 ./bin/gf-build-all
```

### ビルドの検証

```bash
go vet ./...
go test ./...
go run ./tools/i18n-extract -lint    # 4 言語のメッセージ整合性
./bin/gf-build-all --selftest        # ウィンドウなしの JSON 自己診断レポート
```

## 使い方

### プロジェクトを開く

上部バーのプロジェクト選択を使用するか、`--project <dir>` で起動します（ディレクトリ引数を直接渡すこともできます）。実行ファイルがリポジトリ内（ルートまたは任意のサブディレクトリ）にある場合、起動時にそのプロジェクトを自動的に開くため、手動で選択する必要はありません。どのプロジェクトにも含まれない場合は「プロジェクト未選択」のままで、ピッカーまたは `--project` で指定できます。含まれるプロジェクトは前回のプロジェクトより優先され、`--project` はそのどちらよりも優先されます。バックエンド、フロントエンド、スクリプト一覧を自動検出し、不足している部分は失敗ではなく明確なメッセージで示します。

### バックエンドのビルド

- **クイックビルド**（バックエンドページ）：バックエンドのビルドタグとデバッグ最適化フラグを使ってローカルバイナリをビルドします。タグ、出力名、デバッグフラグは編集可能です。［クイックビルドして再起動］［クイックビルド + フロントエンド Web で再起動］は手順を順に実行し、最初の失敗で停止します。
- **リリースビルド**：1 つ以上のプラットフォームパターンを選択し（初期値は `build.ini [platform] target`）、jobs / analyze / l10n / CGO / バージョン / 名前を調整して開始します。ツールが `bin/` を削除して作り直すため、GUI は先に確認を求めます。

### フロントエンドのビルドと Web デプロイ

Web のみ、選択したプラットフォームのみ、または現在のホストで利用可能なすべてのプラットフォームをビルドできます。ビルド時にアイコン生成、`Web base href` の設定、Web フォントの埋め込み、（マスクされた）プロキシの使用が可能で、Web ターゲットでは成果物を `internal/server/web_dist/` へデプロイできます。共有リソース（`file/unit.json`）はビルド前に同期できます。

### バックエンドの起動と停止

実行ファイル（クイックビルド成果物、リリース成果物、任意のファイル）、作業ディレクトリ、引数、環境変数を選んで起動します。停止はまず正常終了を要求し、時間内に終了しない場合はプロセスツリー全体を強制終了します。終了コードはコンソールに表示されます。プロセスが初回設定 URL を出力すると、設定ウィザードを開くボタンが表示されます。

### スクリプト

スクリプトページは実行可能なリポジトリススクリプトを種類フィルターと検索付きで一覧表示し、現在のプラットフォームで実行できるかを示し、実行前に危険なスクリプトを表示します。出力は他のジョブと同様にコンソールへ送られます。

### メンテナンス

メンテナンスページはルートの `submodule_update` スクリプトを再現します。サブモジュール URL の同期、サブモジュール更新（`--remote` は任意で UI では既定オフ）、フォント展開、Flutter Web の初期化、`dart pub get` を実行し、最後に `git submodule status` の概要を表示します。確認ダイアログでは `--remote` が Git ポインターを移動することを明示します。

### コンソールとログ

ビルド・実行・スクリプトの各ジョブにコンソールタブが付き、stdout/stderr/システムのソース、ANSI の色、検索（ハイライト／絞り込み）、自動スクロール、長い行の横スクロール、コピーボタン、ログの保存に対応します。表示をクリアしてもディスク上のログファイルは削除されません。ログはジョブごとにログディレクトリへ書き込まれ、失敗したジョブは保持され、成功したジョブは保持数に従って整理されます。

### 設定

言語、テーマ、コンソール制限（メモリ上の行数、ログディレクトリ、保持数、失敗ログの保持）、Go / Dart / Flutter / Git のツールチェーン検出と再検出、子プロセスにだけ適用される追加 `PATH` ディレクトリと追加環境変数、保存場所の情報、プロジェクトへのインストール操作があります。

### 対象リポジトリへのインストール

インストール操作は実行中の実行ファイルを次へコピーします：

- Windows：`<repo>\GFBuildAll.exe`（参照リポジトリでは `*.exe` が無視対象）；
- Linux：`<repo>/build/gf-build-all/gf-build-all`（`build/` が無視対象）。

コピー前に GUI は対象パスが Git で無視されているかを確認します。無視されていない場合は手動で追加するための `.gitignore` 行を提示しますが、`.gitignore` を変更することはありません。コピー後はサイズと SHA-256 で検証します。

### ファイルとポータブルモード

| ファイル | 用途 |
| --- | --- |
| `config.json` | ウィンドウ状態、言語、テーマ、ログ制限、最近のプロジェクト、インストール先 |
| `options.json` | プロジェクトごとのビルド／実行パラメータ（GUI は `build.ini` を書きません） |
| `logs/` | ジョブごとの UTF-8 ログファイル |

これらは実行ファイルと同じディレクトリ（ポータブルモード）に保存されます。書き込み不可の場合はユーザー設定ディレクトリ（Windows は `%AppData%\gf-build-all`、Linux は `~/.config/gf-build-all`）へフォールバックし、実際のパスと理由を設定ページに表示します。ファイルを削除すると初期状態に戻ります。

### コマンドラインオプション

| オプション | 説明 |
| --- | --- |
| `--version` | バージョン、commit、ビルド日時を出力して終了 |
| `--project <dir>` | 起動時に指定したプロジェクトディレクトリを開く |
| `--selftest` | ウィンドウなしで実行し、JSON 自己診断レポートを出力して終了（成功時は終了コード 0） |
| `--debug-log` | アプリケーションイベントをログディレクトリの `debug-*.log` にも書き出す |
| `[project-directory]` | `--project` の位置引数形式 |

## パラメータ一覧

### バックエンド

| GUI パラメータ | `build.ini` のキー | `go-build-all` へ渡す値 | 説明 |
| --- | --- | --- | --- |
| 出力名 | `[project] name` | `--name` | リリースビルド |
| バージョン | `[project] appver` | `--appver` | リリースビルド |
| アプリの説明 | `[project] appdesc` | `--appdesc` | リリースビルド |
| 汎用名 | `[project] appgeneric` | `--appgeneric` | リリースビルド |
| 対象プラットフォーム | `[platform] target` | `--target` | リリースビルド、複数選択可 |
| CGO | `[build] cgo` | `--cgo` | リリースビルド |
| 並列ジョブ数 | `[build] jobs` | `--jobs` | `0` は自動 |
| analyze | `[build] analyze` | `--analyze` | リリースビルド |
| l10n | `[build] l10n` | `--l10n` | リリースビルド |
| プロジェクトディレクトリ | `[build] project-dir` | `--project-dir` | GUI は絶対パスを渡す |
| ビルドタグ | `[build] tags` | *対応オプションなし* | クイックビルドのみタグを適用。既知の制限を参照 |
| クイックビルドのタグ | `run.bat` にハードコード | — | クイックビルドのみ |
| デバッグ最適化 | `run.bat` にハードコード | — | `-gcflags=all=-N -l`、クイックビルドのみ |

### フロントエンド

| GUI パラメータ | `frontend/build.ini` のキー | `flutter-build-all` へ渡す値 | 説明 |
| --- | --- | --- | --- |
| 対象プラットフォーム | `[platform] target` | `--target` | web、windows、linux、android、macos、ios |
| 出力名 | `[project] name` | `--name` | 空でない場合に渡す |
| バージョン | `[project] appver` | `--appver` | 空の場合は `pubspec.yaml` のバージョン |
| プロジェクトディレクトリ | `[project] project-dir` | `--project-dir` | GUI は絶対パスを渡す |
| analyze | `[build] analyze` | `--analyze` | on/off |
| l10n | `[build] l10n` | `--l10n` | on/off |
| アイコン | `[build] icon` | `--icon` | スクリプトは `off`。GUI の既定は `off` |
| 並列ジョブ数 | `[build] jobs` | `--jobs` | `0` は自動 |
| Web base href | `[web] web-base-href` | `--web-base-href` | 既定は `/` |
| Web フォント埋め込み | `[web] web-embed-fonts` | `--web-embed-fonts` | on/off |
| プロキシ | `[web] proxy` | `--proxy` | UI とログではマスク表示 |
| 前面／背景アイコン | `[desktop] appicon` / `[desktop] appiconbg` | `--appicon` / `--appiconbg` | アイコン生成 |

## 既知の制限と安全上の注意

- **`go-build-all` はビルドタグに対応していません。** そのためリリースビルドには `build.ini` のタグ（`mqtt`、`alert_advanced` など）が含まれません。GUI はリリースパラメータの横にこの注意を表示します。実験的な `GOFLAGS` によるタグ注入オプションがありますが、**既定ではオフ**で未検証です。クイックビルドはタグ付きの `go build` を使うため影響を受けません。
- **PTY はありません。** `flutter run` はパイプと行単位の stdin チャネル（`r`/`R`/`q`）で操作します。完全なターミナルエミュレーション、生のキー入力処理、端末サイズ変更には対応しません。より高度な対話が必要な場合は外部ターミナルを使用してください。
- **危険なスクリプトは警告のみです。** 破壊的な Git コマンドを含むスクリプトには印を付けて確認を求めますが、サンドボックス化はせず、同等機能の内蔵実装も行いません（`git reset --hard` / `git clean -fd` など）。
- **追跡ファイルは変更しません。** `build.ini`、`build.ini` の上書きファイル、`.gitignore`、`.gitmodules`、ソースコードには書き込みません。ビルドパラメータは GUI 自身の `options.json` に保存されます。
- **インストール時に追跡済みファイルを拒否しません。** インストール操作は `git check-ignore` による確認と警告のみを行い、Git で追跡されているファイルでも拒否しません。`.gitignore` を変更することもありません（推奨行は手動で追加してください）。
- **Git の書き込み操作は行いません。** GUI は `git add`、`git commit`、`git push`、`git tag` を実行しません。サブモジュール更新だけが GUI の起動する Git コマンドで、確認後にポインターを移動するだけです。
- **権限昇格もサービス導入も行いません。** 管理者/root 権限を要求せず、サービスをインストールせず、システムディレクトリにも書き込みません。
- **機密データはマスクされます。** プロキシ URL や pass/secret/token/key などに一致する環境変数は UI とログでマスクされます。GUI は対象リポジトリの `conf/config.yaml`、`config.key`、`*.pem` を読み取りません。
- **ビルドは同時に 1 つだけです。** ビルド要求はグローバルに直列化され、2 つ目のビルド要求は明確なメッセージとともに拒否されます。
- **停止の猶予は 5 秒で固定です。** バックエンドプロセスやジョブの停止は最大 5 秒の正常終了を待ってからプロセスツリーを強制終了します。`StopGraceSeconds` 設定は予約フィールドで、v1.0.0 では接続されていません。
- **コンソールのメモリ上限。** 各ジョブはメモリ上に最新 N 行（既定 20000）だけを保持し、古い行から破棄します。完全なログはディスク上に残ります。
- **コンソールのコピー・折り返し・自動スクロールの制限。** 範囲選択によるコピーとソフト折り返しはありません（長い行は横スクロール）。代わりにコピーボタン（ログ全体／絞り込み結果）やログの保存を使用してください。自動スクロールはチェックボックスで制御し、上へスクロールしても自動では一時停止しません。
- **Flutter デバッグの既定デバイス。** `flutter run` のデバイス既定値は `windows` です（`frontend/run.bat` と同じ）。Linux ではその既定デバイスが存在しないため、UI で明示的にデバイスを選択する必要があります。
- **開発者向けログは中国語固定です。** タスク名・ステップ名と runner が出力するシステム行は固定の中国語開発者ログで、v1.0.0 では UI 言語に追従しません。
- **v1.0.0 の対象は Windows x64 と Linux x64 です。** macOS などその他のプラットフォームはビルド・テスト・保証の対象外です。

## ライセンス

GF Build All は [Mulan PSL v2](LICENSE)（木蘭寛鬆許可証第 2 版）でライセンスされています。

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

## 謝辞

- [Fyne](https://fyne.io/) v2 — 本アプリが使用する GUI ツールキット。
- [Go](https://go.dev/) と Go 標準ライブラリ — 言語、ツールチェーン、プロセス実行。
- [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) — テキストエンコーディングのサポート。
- [go-build-all](https://github.com/kagurazakayashi/go-build-all) と [flutter-build-all](https://github.com/kagurazakayashi/flutter-build-all) — 本 GUI が呼び出すビルドエンジン。

## 関連ドキュメント

- [GitHub リポジトリ](https://github.com/kagurazakayashi/gf-build-all) — ソースコード、Issue、リリース。
- [docs/requirements.md](docs/requirements.md) — 機能要件と受け入れ基準。
- [docs/architecture.md](docs/architecture.md) — モジュール契約とビルド／デプロイのマッピング。
- [docs/build.md](docs/build.md) — クロスプラットフォームビルドと依存関係の詳細。
- [AGENTS.md](AGENTS.md) — AI 開発者・保守担当者向けのガイド（ローカルファイルのため未コミット）。
