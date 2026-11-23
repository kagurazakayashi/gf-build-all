# GF Build All — Go + Flutter リポジトリ向けクロスプラットフォームビルドコンソール

[English](README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | **日本語**

GF Build All（`gf-build-all`）は、Go + Flutter リポジトリのビルド・実行・デバッグを操作するシングルウィンドウでポータブルなデスクトップアプリです。リポジトリに既にあるツールチェーン（`go-build-all`、`flutter-build-all`、`go`、`dart`/`flutter`、`git`）を子プロセスとして呼び出し、ビルド・サービス起動・デバッグを**それぞれ独立した表示可能なコマンドウィンドウ**で実行します。ジョブ終了後も出力はウィンドウに残り、アプリ本体にはコンソールを内蔵しません。Git で追跡されているファイルは変更せず、`git add`/`commit`/`push` を実行せず、オンラインサービスにもアクセスしません。

典型的な使い方：`GFBuildAll.exe` を `P:\mt2\backend`（Go バックエンド + Flutter Web フロントエンド）のようなリポジトリにコピーし、プロジェクトを開き、ダッシュボードの［フロントエンド + バックエンドを一括起動］を押します（バックエンドのクイックビルド → バックエンド起動 → フロントエンド起動）。Flutter のコマンドウィンドウで `r`/`R`/`q` を直接入力し、終了時は［フロントエンド + バックエンドを一括停止］を押します。旧 `bat`/`sh` ヘルパースクリプトはプログラムのネイティブ実装で置き換えられるため、残す必要はありません。UI は簡体字中国語・繁体字中国語・英語・日本語に対応し、実行中に切り替えられます。

## 機能

- **プロジェクト自動検出** — ワンクリックで対象リポジトリ（`go.mod`、`build.ini`、`go-build-all/`、`frontend/`、`frontend/build.ini`、`flutter-build-all/`）を認識し、最近のプロジェクト一覧を保持します。欠けている部分は失敗ではなく明確なメッセージで示します。実行ファイルがリポジトリ内（ルートまたはサブディレクトリ）にある場合、起動時にそのプロジェクトを自動的に開きます。
- **バックエンドのクイックビルド** — ビルドタグ付きの `go build` とデバッグ用フラグ `-gcflags=all=-N -l`。［クイックビルドして再起動］［クイックビルド + フロントエンド Web で再起動］などのプリセットがあり、ビルドは独立したコマンドウィンドウで実行されます。
- **バックエンドのリリースビルド** — `go-build-all` を呼び出して 1 つまたは複数のプラットフォームをビルドします。ビルドタグ / jobs / analyze / l10n / CGO / trimpath / バージョン / 出力名を指定でき、ツールが `bin/` を削除して作り直すため開始前に確認を求めます。出力はコマンドウィンドウに表示されます。
- **フロントエンドビルド** — `flutter-build-all` を呼び出して Web、Windows、Linux、Android、macOS、iOS をビルドします（現在のホストで使用できないプラットフォームはグレー表示）。アイコン生成、Web `base href`、Web フォント埋め込み、マスク表示されるプロキシに対応し、ビルドは独立したコマンドウィンドウで実行されます。
- **共有リソースの同期と Web デプロイ** — `file/unit.json` をフロントエンドのアセットディレクトリへコピーし、Web ビルド成果物で `internal/server/web_dist/` を置き換えます（成果物がない場合は `embed_placeholder` ファイルを作成し、Go の `//go:embed` ビルドを維持します）。これらはアプリ内のファイル処理で、ウィンドウは不要です。
- **Flutter デバッグ実行** — デバイス選択（現在のホストのネイティブデスクトップデバイスを既定で選択）と追加引数を指定して `flutter run` を起動します。デバッグは独立したコマンドウィンドウで動作し、そのウィンドウで `r`（ホットリロード）、`R`（ホットリスタート）、`q`（終了）を直接入力できます。
- **バックエンドの実行** — ダッシュボードのクイック操作またはバックエンドページから起動・停止します。サービスは独立したコマンドウィンドウで動作し、停止時はまず正常終了を要求し、終了しない場合はプロセスツリー全体を強制終了します。初回設定 URL（`http://127.0.0.1:<port>/config`）の検出にも対応します。
- **ダッシュボードのクイック操作** — バックエンドの開始 / 停止、フロントエンドの開始 / 停止、［フロントエンド + バックエンドを一括起動］（バックエンドをクイックビルド → バックエンド起動 → フロントエンド起動。途中で失敗したら中止）、［フロントエンド + バックエンドを一括停止］（フロントエンドを先に停止し、次にバックエンド）。
- **外部コマンドウィンドウ** — すべてのビルド・サービス起動・デバッグは独立したシステム端末を開きます。Windows は `cmd.exe`、Linux は検出されたターミナルエミュレーターです。既定ではタスク終了と同時にウィンドウが自動で閉じ、設定でウィンドウを保持して出力を確認できます（`pause` / hold）。
- **グローバルなビジーインジケーター** — ビルド・インストール・スクリプト実行・サブモジュール更新などの一回限りのタスク実行中、メインウィンドウのトップバー直下に全幅のビジーバーが表示されます：表示文言は *実行中：{タスク名}（経過時間 {経過時間}）* で、複数タスクの並列実行時はタスク数、最初のジョブが作成される前は「準備中…」。同時にウィンドウタイトルに「（実行中）」が付きます。タスク終了時に自動で消えます。バックエンドサービス・デバッグセッション・`flutter run` などの常駐サービス型タスクは対象外で、状態はトップバーのバッジとステータスバーに表示されます。
- **メンテナンス** — ルートの `submodule_update` フロー（サブモジュール URL の同期、任意の `--remote` 付きサブモジュール更新、フォント展開、Flutter Web 初期化、`dart pub get`）を再現し、コマンド区間ごとに独立したウィンドウで実行、最後に `git submodule status` の概要を表示します。
- **ビルドキャッシュの削除と権限修復** — メンテナンスページから Flutter フロントエンドのキャッシュ（`frontend/build`）、バックエンドのデバッグ実行ファイルと本機の Go ビルドキャッシュ（`go clean -cache`）を個別またはまとめて削除できます。他のマシンやアカウントからリポジトリをコピーしたためにバックエンドが起動しない場合は、Evernight のマスターキー ACL（`build/data/evernight/master.key`）を修復できます。各操作は確認ダイアログを表示し、データベース、設定、ログは削除しません。
- **旧スクリプトのネイティブ置き換え** — `build_all`、`build_web`、`sync_assets`、`submodule_update`、`run` のフローをプログラム自身が実装します。リポジトリの `bat`/`sh` ヘルパースクリプトは不要になり、アプリ内にスクリプトページもありません。
- **UI** — 6 ページ（ダッシュボード、バックエンド、フロントエンド、メンテナンス、設定、このアプリについて）、実行中の 4 言語切り替え、ライト / ダーク / システムに従うテーマ、キーボードショートカット（`F1` でショートカット一覧）。
- **プロジェクトへのインストール** — 実行中の実行ファイルを対象リポジトリへコピーし、対象が Git で無視されているかを確認します。警告は出しますが `.gitignore` は変更せず、コピー後にサイズとハッシュを検証します。
- **ポータブル設定** — `config.json`、`options.json`、`logs/` は実行ファイルと同じディレクトリに置かれます。書き込み不可の場合はユーザー設定ディレクトリへフォールバックし、その理由を設定ページに表示します。`logs/jobs.log` にはジョブごとの概要、`logs/term/` には生成されたコマンドウィンドウ用スクリプトが保存されます。
- **ヘッドレス自己診断** — `--selftest` はウィンドウを開かずに JSON レポートを出力します。CI と Linux のスモークテスト向けです。

## 動作環境

### Windows

- Windows 10 / 11 x64。
- ソースからビルドするには Go 1.26 以降が必要です。
- GUI スタックは cgo に依存します（Fyne は cgo 経由で OpenGL を使用）。`CGO_ENABLED=1` と、MSYS2 の `C:\tools\msys64\mingw64\bin` など利用可能な mingw-w64 gcc が必要です。
- 中国本土のネットワークでは、`GOPROXY=https://goproxy.cn,direct` などのモジュールプロキシを推奨します。

### Linux

- Linux x64 と X11 デスクトップセッション（Xfce で検証済み）。
- Go 1.26 以降、`gcc`、`pkg-config`、および後述の Linux ビルド手順に記載の GL / X11 開発パッケージ。中国語表示には Noto CJK などの CJK フォントを推奨します。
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

## リポジトリ構成

| パス | 役割 |
| --- | --- |
| `main.go` | エントリポイント：コマンドラインオプション、ログ初期化、組み立て、終了処理 |
| `internal/app/` | Fyne に依存しないアプリケーションファサード：ライフサイクル、操作、ジョブ管理、イベントバス、設定値、ヘルスチェック、セルフテスト |
| `internal/config/` | ポータブル設定 `config.json`（ウィンドウ、言語、テーマ、上限、最近のプロジェクト） |
| `internal/project/` | 対象リポジトリの読み取り専用検出（`go.mod`、`build.ini`、フロントエンド、スクリプト） |
| `internal/env/` | Go、Dart、Flutter、Git のツールチェーン検出 |
| `internal/ini/` | `build.ini` の解析（読み取り専用で、書き戻しは行いません） |
| `internal/runner/` | プロセス実行、出力の取得とデコード、ログの保存（v1 ジョブエンジン） |
| `internal/termrun/` | 各ジョブを独立したコマンドウィンドウで実行します（v2） |
| `internal/build/` | ビルドとメンテナンスの計画：コマンド組み立て、成果物の命名、パスの検証（純粋なロジック） |
| `internal/deploy/` | 実行中の実行ファイルを対象リポジトリへコピーします |
| `internal/i18n/` | 4 言語のメッセージセットと埋め込みロケールファイル |
| `internal/ui/` | Fyne のシェル：ウィンドウ、テーマ、ページ、ウィジェット、アイコン |
| `tools/i18n-extract/` | メッセージキーの抽出と整合性チェック（バイナリには含まれません） |

Fyne をインポートするのは `internal/ui/` と `main.go` だけで、他の `internal/` パッケージは GUI なしでテストできます。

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
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.1.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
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

## トラブルシューティング

ビルド時のよくある問題：

| 症状 | 原因 | 対処 |
| --- | --- | --- |
| `build constraints exclude all Go files` や cgo 関連のエラー | `CGO_ENABLED=0`、または `PATH` に gcc がない | `CGO_ENABLED=1` を設定し、`mingw64\bin` を `PATH` に追加するか `CC` を設定します |
| `gcc: not found`、`cc1.exe` のエラー | MSYS2 未導入、またはパスの誤り | MSYS2 mingw-w64 を導入し、`gcc.exe --version` が通ることを確認します |
| `go mod tidy` がタイムアウトする | ネットワーク | `GOPROXY=https://goproxy.cn,direct` を設定します |
| Linux の起動時に `libGL.so` / `libX11.so` が見つからない | 実行時ライブラリの不足 | 上記のパッケージを導入します |
| Linux でウィンドウは開くが中国語が四角になる | CJK フォントがない | `noto-fonts-cjk` / `fonts-noto-cjk` を導入するか、`FYNE_FONT` でフォントファイルを指定します |
| exe をダブルクリックしてもウィンドウが出ない | 開発版を使っている、またはビルドに失敗 | リリース用のオプションでビルドします。開発版はコンソールが残るため、ターミナルから起動してエラーを確認してください |
| `--selftest` の終了コードが 1 | 初期化の失敗 | stderr の JSON にある `error` フィールドを確認してください |

Linux の実行環境について：利用可能な X11 ディスプレイが必要です（デスクトップセッションにログインしていないビルド機では起動に失敗します）。ソフトウェアレンダリングでは最初のフレームが遅くなりますが正常な動作です。メモリの少ないマシンでは `go build -p 2` を使い、GUI のスモークテストは直列で実行してください。

次の 2 件は対象リポジトリ側の問題で、本プログラムの不具合ではありません：

- **Flutter の Windows ビルドで `LNK1104: cannot open file ...\jvm.lib` が出る。** `frontend/build/windows/CMakeCache.txt` に存在しない JDK のパスが残っています。このビルドキャッシュのディレクトリを削除し、`JAVA_HOME` を `include/jni.h` と `lib/jvm.lib` を実際に含む JDK に向けてから再ビルドしてください。
- **Linux の一括起動が `failed` になり、一括停止が効かない。** `xfce4-terminal` は D-Bus で単一インスタンスを再利用します。プログラムは `--disable-server` を付けてジョブごとにウィンドウを分けます。それでも再現する場合は `xfce4-terminal --version` と独自の `terminalrc` を確認してください。

## 使い方

### プロジェクトを開く

上部バーのプロジェクト選択を使用するか、`--project <dir>` で起動します（ディレクトリ引数を直接渡すこともできます）。実行ファイルがリポジトリ内（ルートまたは任意のサブディレクトリ）にある場合、起動時にそのプロジェクトを自動的に開くため、手動で選択する必要はありません。どのプロジェクトにも含まれない場合は「プロジェクト未選択」のままで、ピッカーまたは `--project` で指定できます。含まれるプロジェクトは前回のプロジェクトより優先され、`--project` はそのどちらよりも優先されます。バックエンド、フロントエンド、スクリプト一覧を自動検出し、不足している部分は失敗ではなく明確なメッセージで示します。

### ダッシュボードのクイック操作

ダッシュボード（操作パネル）の上部にクイック操作カードがあります。

- **バックエンドサービス** — 状態バッジと［開始］［停止］。
- **フロントエンドデバッグ** — 状態バッジ、デバッグデバイスの選択（現在のホストのネイティブデスクトップデバイスを既定で選択）、［開始］［停止］。
- **フロントエンド + バックエンドを一括起動** — まずバックエンドをクイックビルドし、次にバックエンドを起動、最後にフロントエンドのデバッグを起動します。途中で失敗した場合はそこで中止し、残りの手順は実行しません。
- **フロントエンド + バックエンドを一括停止** — 先にフロントエンドを停止し、次にバックエンドを停止して両方のプロセスツリーを回収します。

これらの操作の出力はそれぞれ独立したコマンドウィンドウに表示され、実行中はクイック操作のボタンが無効になります。

### バックエンドのビルド

- **クイックビルド**（バックエンドページ）：バックエンドのビルドタグとデバッグ最適化フラグを使ってローカルバイナリをビルドします。タグ、出力名、デバッグフラグは編集可能です。［クイックビルドして再起動］［クイックビルド + フロントエンド Web で再起動］は手順を順に実行し、最初の失敗で停止します。ビルドは独立したコマンドウィンドウで実行されます。
- **リリースビルド**：1 つ以上のプラットフォームパターンを選択し（初期値は `build.ini [platform] target`）、タグ / jobs / analyze / l10n / CGO / trimpath / バージョン / 名前を調整して開始します。ツールが `bin/` を削除して作り直すため、GUI は先に確認を求め、その後に独立したコマンドウィンドウで実行します。リリースビルドのタグは `go-build-all` のネイティブな `--tags=<csv>` 引数として渡されます。GUI は常にこれを渡し（空値の `--tags=` を含む）、`build.ini [build] tags` を明示的に上書きするため、フォームが唯一の情報源になります。Trimpath は既定で `build.ini [build] trimpath` から読み取り、GUI は常に `--trimpath=true|false` として渡して INI の値を同様に上書きします。

### フロントエンドのビルドと Web デプロイ

Web のみ、選択したプラットフォームのみ、または現在のホストで利用可能なすべてのプラットフォームをビルドできます。ビルド時にアイコン生成、`Web base href` の設定、Web フォントの埋め込み、（マスクされた）プロキシの使用が可能で、Web ターゲットでは成果物を `internal/server/web_dist/` へデプロイできます。共有リソース（`file/unit.json`）はビルド前に同期できます。flutter-build-all とアイコン生成は独立したコマンドウィンドウで実行されます。`flutter run` のデバイス選択は現在のホストのネイティブデスクトップデバイスが既定で、デバッグは独立したコマンドウィンドウで動作し、そのウィンドウで `r` / `R` / `q` を直接入力できます。

### バックエンドの起動と停止

ダッシュボードのクイック操作、またはバックエンドページの［実行］タブから起動・停止します。サービスは独立したコマンドウィンドウで動作し、出力と終了コードはそのウィンドウに残ります。停止はまず正常終了を要求し、時間内に終了しない場合はプロセスツリー全体を強制終了します。プロセスが初回設定 URL を出力すると、設定ウィザードを開くボタンが表示されます。

### メンテナンス

メンテナンスページはルートの `submodule_update` スクリプトを再現します。サブモジュール URL の同期、サブモジュール更新（`--remote` は任意で UI では既定オフ）、フォント展開、Flutter Web の初期化、`dart pub get` を実行し、最後に `git submodule status` の概要を表示します。コマンド区間ごとに独立したコマンドウィンドウが開きます（ファイル処理はアプリ内で実行）。確認ダイアログでは `--remote` が Git ポインターを移動することを明示します。

同じページには**ビルドキャッシュと権限**の操作もあります。*フロントエンドのキャッシュを削除* は `frontend/build`（古い JDK パスを指したままの `CMakeCache.txt` とデバッグ活動ログを含む Flutter/CMake の出力）を削除します。*バックエンドのキャッシュを削除* はバックエンドのデバッグ実行ファイルを削除し、`go clean -cache` を実行します。*すべて削除* は両方を実行します。*ファイル権限を修復* は `build/data/evernight/master.key` の所有者を現在のユーザーに変更し、ACL を現在のユーザー、SYSTEM、Administrators に制限します（Windows。他のプラットフォームでは 0600）。これにより、他のマシンやアカウントからプロジェクトをコピーした後に発生する「キーファイルを開けない」/「所有者が信頼されたプリンシパルではない」という起動失敗を修復できます。データベース、設定、ログは削除せず、すべての操作に確認が必要です。

### コマンドウィンドウとログ

ビルド・サービス起動・デバッグのたびに独立したコマンドウィンドウが開きます。Windows は `cmd.exe`、Linux は検出されたターミナルエミュレーターです。ウィンドウは各ステップの前に `[gf] step i/N: <タイトル>` を表示し、出力の確認やツールとの対話はこのウィンドウで行います。既定ではタスク終了と同時にウィンドウが自動で閉じるため、キー入力を待つウィンドウは残りません。設定の「タスク完了後にターミナルウィンドウを保持する（何かキーを押して閉じる）」を有効にすると、終了後も出力を保持し（Windows は `pause`、Linux はターミナルの hold）、手動で閉じるまで残ります。ジョブが完了を報告する前にウィンドウを閉じた場合は失敗として記録されます。アプリ本体にはコンソールを内蔵しません。ジョブごとの概要は `logs/jobs.log` に追記され、生成されたラッパースクリプトは調査用に `logs/term/` に残ります。ビルド・インストール・デプロイ・同期などの一回限りのタスク実行中（外部コマンドウィンドウを開かないプロセス内タスクを含む）、メインウィンドウはアイドル状態には見えません：トップバー直下に全幅のビジーバー（*実行中：{タスク名}（経過時間 {経過時間}）*、複数タスク時はタスク数）が表示され、ウィンドウタイトルに「（実行中）」が付きます。タスク終了時に消えます。バックエンドサービス・デバッグセッション・`flutter run` などの常駐サービス型タスクは対象外です。

### 設定

言語とテーマ、Go / Dart / Flutter / Git のツールチェーン検出と再検出、子プロセスにだけ適用される追加 `PATH` ディレクトリと追加環境変数、保存場所の情報、ヘルス問題、プロジェクトへのインストール操作があります。**タスク完了後にターミナルウィンドウを保持する（何かキーを押して閉じる）** はコマンドウィンドウの終了時の動作を制御します。既定はオフ（タスク終了と同時にウィンドウが閉じる）で、オンにすると手動で閉じるまで出力を保持します。v1 のアプリ内コンソール設定（メモリ上の行数、タブ上限、ソフト折り返し、自動スクロール）は削除されました。

### 対象リポジトリへのインストール

インストール操作は実行中の実行ファイルを次へコピーします：

- Windows：`<repo>\GFBuildAll.exe`（参照リポジトリでは `*.exe` が無視対象）；
- Linux：`<repo>/build/gf-build-all/gf-build-all`（`build/` が無視対象）。

コピー前に GUI は対象パスが Git で無視されているかを確認します。無視されていない場合は手動で追加するための `.gitignore` 行を提示しますが、`.gitignore` を変更することはありません。コピー後はサイズと SHA-256 で検証します。

### ファイルとポータブルモード

| ファイル | 用途 |
| --- | --- |
| `config.json` | ウィンドウ状態、言語、テーマ、ログ制限、最近のプロジェクト、インストール先 |
| `options.json` | プロジェクトごとのビルド／実行パラメータとグローバル設定（GUI は `build.ini` を書きません） |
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
| Trimpath | `[build] trimpath` | `--trimpath` | リリースビルド；常に `true`/`false` を渡して `build.ini` を上書き |
| 並列ジョブ数 | `[build] jobs` | `--jobs` | `0` は自動 |
| analyze | `[build] analyze` | `--analyze` | リリースビルド |
| l10n | `[build] l10n` | `--l10n` | リリースビルド |
| プロジェクトディレクトリ | `[build] project-dir` | `--project-dir` | GUI は絶対パスを渡す |
| ビルドタグ | `[build] tags` | `--tags` | リリースビルドとクイックビルドの両方に適用。常に渡され、空値でも `--tags=` を渡して `build.ini` を上書き |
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

- **コマンドウィンドウは OS が提供します。** Windows は `cmd.exe` を使用します。Linux は固定の検出リスト（`x-terminal-emulator`、`xfce4-terminal`、`gnome-terminal`、`konsole`、`xterm`）からターミナルエミュレーターを見つける必要があります。どれも利用できない場合、操作はバックグラウンド実行にフォールバックし、出力はログファイルへ書き込まれ、UI にはウィンドウではなく警告が表示されます。
- **コマンドウィンドウは既定でタスク終了時に閉じます。** 「タスク完了後にターミナルウィンドウを保持する（何かキーを押して閉じる）」がオフ（既定）の場合、タスクが完了を報告するとラッパースクリプトが直ちに終了し、ウィンドウも自動で閉じるため、キー入力を待つウィンドウは残りません。「フロントエンド + バックエンドを一括停止」は実行中のバックエンド／フロントエンドのプロセスだけを停止するので、停止後も残留ウィンドウはありません。設定をオンにすると出力を保持し（Windows は `pause`、Linux はターミナルの hold）、手動で閉じるまで残ります。ジョブが完了を報告する前にウィンドウを閉じると、ジョブは失敗として記録されます（完了マーカーが届かないため）。
- **一回限りのタスク実行中はメインウィンドウに進捗が表示されます。** トップバー直下の全幅ビジーバーに「実行中：{タスク名}（経過時間 {経過時間}）」が表示され、ウィンドウタイトルに「（実行中）」が付きます。タスク終了時に自動で消えます。対象は一回限りのタスク（ビルド・インストール・スクリプト実行・サブモジュール更新。インストール／デプロイ／同期など外部ウィンドウを持たないプロセス内タスクを含む）のみで、常駐サービス型タスク（バックエンドサービス・デバッグセッション・`flutter run`）はトップバーのバッジとステータスバーに状態が表示されます。
- **アプリ内ターミナルはありません。** 対話はネイティブのコマンドウィンドウ内で行います（`flutter run` ではそのウィンドウで `r`/`R`/`q` を入力）。アプリはターミナルをエミュレートせず、ウィンドウ出力を内蔵コンソールへ取り込まず、PTY の機能（生のキー入力、サイズ変更など）も提供しません。
- **旧ヘルパースクリプトは不要です。** プログラムが `build_all`、`build_web`、`sync_assets`、`submodule_update`、`run` のフローをネイティブ実装し、スクリプトページも提供しません。受け入れ後、対象リポジトリの `bat`/`sh` スクリプトは削除できます（一覧は[旧ヘルパースクリプト](#旧ヘルパースクリプト)）。任意のスクリプト実行機能は提供しません。
- **追跡ファイルは変更しません。** `build.ini`、`build.ini` の上書きファイル、`.gitignore`、`.gitmodules`、ソースコードには書き込みません。ビルドパラメータは GUI 自身の `options.json` に保存されます。
- **インストール時に追跡済みファイルを拒否しません。** インストール操作は `git check-ignore` による確認と警告のみを行い、Git で追跡されているファイルでも拒否しません。`.gitignore` を変更することもありません（推奨行は手動で追加してください）。
- **Git の書き込み操作は行いません。** GUI は `git add`、`git commit`、`git push`、`git tag` を実行しません。サブモジュール更新だけが GUI の起動する Git コマンドで、確認後にポインターを移動するだけです。
- **権限昇格もサービス導入も行いません。** 管理者/root 権限を要求せず、サービスをインストールせず、システムディレクトリにも書き込みません。
- **機密データはマスクされます。** プロキシ URL や pass/secret/token/key などに一致する環境変数は UI とログでマスクされます。GUI は対象リポジトリの `conf/config.yaml`、`config.key`、`*.pem` を読み取りません。
- **ビルドは同時に 1 つだけです。** ビルド要求はグローバルに直列化され、2 つ目のビルド要求は明確なメッセージとともに拒否されます。サービスは種類ごとに単一インスタンスです。
- **一括起動は失敗時に中止します。** クイックビルドが失敗した場合、バックエンドもフロントエンドも起動しません。バックエンドの起動が失敗した場合、フロントエンドは起動しません。一括停止は逆順で、先にフロントエンド、次にバックエンドを停止します。
- **停止の猶予は 5 秒で固定です。** バックエンドプロセスやジョブの停止は最大 5 秒の正常終了を待ってからプロセスツリーを強制終了します。`StopGraceSeconds` 設定は予約フィールドで、v2 では接続されていません。
- **開発者向けログは中国語固定です。** タスク名・ステップ名とジョブマネージャーが出力するシステム行は固定の中国語開発者ログで、v2 では UI 言語に追従しません。
- **v2 の対象は Windows x64 と Linux x64 です。** macOS などその他のプラットフォームはビルド・テスト・保証の対象外です。

### 旧ヘルパースクリプト

受け入れ後に削除できるスクリプトは次のとおりです。削除前にバックアップまたはブランチを残すことを推奨します：

| スクリプト | 代替する機能 |
| --- | --- |
| `build_all.bat` / `build_all.sh` | ダッシュボードの一括起動、またはバックエンドとフロントエンドのビルド |
| `build_web.bat` / `build_web.sh` | フロントエンドの Web ビルドと Web デプロイ |
| `build.bat` | バックエンドのクイックビルドとフロントエンドのビルド |
| `run.bat` | バックエンドの実行とフロントエンドのデバッグ |
| `submodule_update.bat` / `submodule_update.sh`（ルート） | メンテナンスページ |
| `frontend/build_all.bat` / `.sh` | フロントエンドのマルチプラットフォームビルド |
| `frontend/run.bat` | フロントエンドのデバッグ |
| `frontend/submodule_update.bat` / `.sh` | メンテナンスページ |
| `sync_assets.bat` / `sync_assets.sh` | 共有アセットの同期 |
| `frontend/script/build_*.bat` / `.sh` | フロントエンドの各プラットフォームビルドとアイコン生成 |

次のものは残す必要があります：

| ファイルまたはディレクトリ | 理由 |
| --- | --- |
| `go-build-all/`（サブモジュール） | リリースビルドがこれを呼び出します |
| `frontend/flutter-build-all/`（サブモジュール） | フロントエンドのビルドがこれを呼び出します |
| `build.ini`、`frontend/build.ini` | パラメータの取得元で、プログラムは書き戻しません |
| `.gitmodules`、Go と Flutter のソース | ビルドの入力 |
| `frontend/pkg-web.bat` | パッケージ用ツールで、プログラムでは代替しません |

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
