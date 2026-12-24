# Foruli

[English](README.md) | 繁體中文

在終端機裡將資料夾分組，不移動任何檔案。指令是 `lsgr`，意思是「分組的 ls」；
*foruli* 是拉丁文的書架。

先用一個示範資料夾試試看：

```sh
mkdir ~/demo && cd ~/demo
mkdir shop-api shop-web billing dotfiles scripts
touch logo.png notes.md todo.txt
lsgr
```

```text
~/demo

shop
  shop-api/   shop-web/

未分組
  billing/   dotfiles/   scripts/

圖片
  logo.png

文件
  notes.md   todo.txt
```

名稱開頭相同的資料夾已經自動成為一組，檔案則依類型分組。其餘的由你決定：

```sh
lsgr add shop billing
lsgr add tools dotfiles scripts
lsgr
```

```text
已將 billing 加入「shop」
已將 dotfiles, scripts 加入「tools」
~/demo

shop
  billing/   shop-api/   shop-web/

tools
  dotfiles/   scripts/

圖片
  logo.png

文件
  notes.md   todo.txt
```

在硬碟上，`billing` 還在原來的位置。

- **硬碟上的東西都不會移動。** 群組只記在設定資料夾裡的一個檔案，不會在你列出的
  資料夾裡放任何東西。
- **找到、看內容、直接前往。** `lsgr -i` 邊輸入邊搜尋，在清單旁顯示資料夾或檔案的
  內容，按 Enter 就直接切換到那個資料夾。
- **常用的置頂。** 置頂的項目會列在該資料夾的最上方，同時也留在原本的群組。
- **讓 AI 工具幫你整理。** 由你電腦上的 Claude Code 或其他 AI 工具建議群組。套用前
  可以先預覽、自己調整，或告訴它哪裡要改。

## 安裝

Linux 和 macOS：

```sh
curl -fsSL https://github.com/Maderaojen/foruli/releases/latest/download/install.sh | sh
```

Windows，在 PowerShell 執行：

```powershell
irm https://github.com/Maderaojen/foruli/releases/latest/download/install.ps1 | iex
```

這會下載一個執行檔、核對檢查碼，再放到 `~/.local/bin`（Windows 是
`%LOCALAPPDATA%\Programs\foruli`），不需要系統管理員權限。如果這個資料夾不在 PATH
裡，會顯示要加入的那一行；在 Windows 則會直接加入。想先看過內容，請見
[install.sh](install.sh) 和 [install.ps1](install.ps1)。

支援 64 位元的 Intel、AMD 和 ARM 處理器。Foruli 在 Linux 上開發，也在
Windows 11 上實際試過；每次變更都會在三個系統上執行自動測試，但在 macOS 上還沒有人實際用過，如果遇到問題，請
[告訴我們](https://github.com/Maderaojen/foruli/issues)。

**更新：** 再執行一次同一行指令，你的群組會保持原樣。

**改用 Go 安裝**（1.26 以上），`lsgr` 會放在 Go 自己的 `bin` 資料夾：

```sh
go install github.com/Maderaojen/foruli/cmd/lsgr@latest
```

### 解除安裝

1. 如果曾讓 Foruli 設定 shell，請刪除含有 `lsgr shell` 的那一行，以及它上面的註解。
   位置在 `~/.bashrc`、`~/.zshrc`；macOS 的 bash 是 `~/.bash_profile`（或你原本就有的
   `~/.bash_login`、`~/.profile`）。fish 請刪除 `~/.config/fish/conf.d/lsgr.fish`；
   PowerShell 請看 `$PROFILE`。
2. `lsgr config` 會顯示群組存在哪裡。不想保留的話，刪除那個資料夾：
   `~/.config/foruli`，Windows 是 `%APPDATA%\foruli`。
3. 刪除程式：`~/.local/bin/lsgr`；Windows 是 `%LOCALAPPDATA%\Programs\foruli` 這個
   資料夾，也可以把它從 PATH 移除。

## 使用

```sh
lsgr                         # 目前的資料夾
lsgr -i                      # 用鍵盤選擇、搜尋、預覽和分組
lsgr ~/projects              # 其他資料夾
lsgr -d                      # 只列資料夾
lsgr -g                      # 只列出群組名稱與數量
lsgr -f shop                 # 只列一個群組，一行一個
lsgr --json                  # 給程式用

lsgr add shop billing        # 將 billing 加入群組 shop
lsgr rm billing              # 移出群組，之後也不會自動加回
lsgr suggest                 # 建議群組，每一個都先問過再儲存
lsgr suggest --ai            # 由你電腦上的 AI 工具建議
```

`lsgr --help` 會列出所有用法。每個項目最多屬於一個群組。群組只用在建立它的那個
資料夾，不包含裡面的子資料夾。

## 互動畫面

第一次在 `lsgr -i` 的資料夾上按 Enter 時，Foruli 會問要不要設定你的 shell（bash、zsh
或 fish），也就是在啟動檔加入一行。之後按 Enter 就會直接切換到該資料夾。當下的那個
終端機會在原本的 shell 裡再開一個新的，所以關閉時要輸入兩次 `exit`；之後新開的
終端機只要輸入一次。

`lsgr setup` 會加入同一行設定；PowerShell 則是顯示要自行加入的那一行。沒有設定時，
`lsgr -i` 會印出 `cd` 指令。

| 按鍵 | |
|---|---|
| 輸入文字 | 搜尋項目與群組名稱；`api\|web` 找出符合任一個的項目，`.` 顯示隱藏項目 |
| ↑ ↓ | 移動 |
| → ← | 查看資料夾內容、回上一層；展開或收合群組 |
| Enter | 前往資料夾，或在終端機裡查看檔案 |
| 空白鍵 | 選取項目；在群組名稱上則選取整個群組 |
| Ctrl+A | 全選目前列出的項目 |
| 有選取時按 Enter | 移至群組、新的群組，或移出群組 |
| 在群組上按 Enter | 重新命名或解散群組 |
| Shift+↑ Shift+↓ | 置頂、取消置頂；在群組上則調整順序 |
| * | 用 AI 為選取的項目分組；沒有選取時，為未分組的項目分組 |
| Ctrl+Z | 復原，包括上次使用 `lsgr -i` 時做的變更 |
| ? | 所有按鍵 |
| Tab | 預覽在右側、下方或關閉 |
| Ctrl+R | 重新讀取資料夾與群組 |
| Esc | 依序清除搜尋、取消選取、離開 |

更換搜尋文字時，選取的項目會保留，所以可以分幾次搜尋，一起選好再移動。

## AI 分組

在 `lsgr -i` 按 `*`。Foruli 會列出在你電腦上找到的 AI 工具：Claude Code、Codex、
Copilot CLI、Gemini CLI、Ollama 和 llm。其他指令只要能從標準輸入讀取文字並輸出回答，
也可以使用。

**目前只實際試過 Claude Code。** 其他工具是照它們的說明文件呼叫的，如果不能用，請
[告訴我們](https://github.com/Maderaojen/foruli/issues)。

- **先看再決定。** 建議會以預覽顯示，有變更的項目標上 `+`。你可以用平常的按鍵調整，
  或再按一次 `*`，輸入要改的地方。套用之前都不會儲存，套用後按一次 Ctrl+Z 就能全部
  復原。
- **Foruli 本身只會更改群組。** 工具只會收到文字，也只回傳文字；Foruli 只從中讀取
  每個項目該放在哪個群組，其他內容一概不理會。
- **由你決定它能知道什麼。** 每個資料夾和工具只會問一次。允許後會傳送：這個資料夾的
  名稱、你輸入的內容、要分組的項目名稱、現有群組的名稱與其中項目的名稱；要分組的
  各資料夾，還會傳送 README 的第一段、`package.json` 這類檔案裡的專案說明，以及第一層的
  名稱。隱藏項目不會傳送，這些資料夾裡名稱像密碼或金鑰的內容也不會；但要分組的項目
  本身，就算叫 `passwords.txt`，名稱仍會傳送。授權記在 `groups.toml` 旁的 `ai.toml`，
  按 `*` 後可以選擇撤回。
- **工具本身能做什麼，** 要看是哪個工具。Foruli 啟動 Claude Code 時會關閉它自己的
  工具。Codex、Copilot CLI 和 Gemini CLI 會被要求不做任何更動，但它們、Ollama 和
  自訂指令仍可能有讀取其他檔案的能力。第一次詢問時會說明。

你有好幾個 Claude Code、Codex 或 Copilot CLI 帳號，例如工作用和私人用的嗎？
[Tessera Janus](https://github.com/Maderaojen/tessera-janus)（指令是 `janus`）可以將
它們分開。安裝後，Foruli 會自動列出其中的帳號，讓你選擇由哪一個來分組。沒有它，
Foruli 也能正常使用。

## 設定

群組和設定都存在 `groups.toml`，`lsgr config` 會顯示它的位置。平常不需要打開它，但
可以在裡面關閉自動分組、新增檔案類型或選擇語言。[範例](examples/groups.toml)說明了
每一項設定。`lsgr add` 修改檔案時，會保留你寫的註解。

Foruli 有英文和臺灣繁體中文，會依照系統的語言顯示。

## 同一位作者的其他工具

- [Tessera Janus](https://github.com/Maderaojen/tessera-janus)：在同一台電腦上同時使用多個 Claude Code、
  Codex 或 Copilot CLI 帳號。
- [Tessera Hestia](https://github.com/Maderaojen/tessera-hestia)：用手機操作電腦終端機裡的 AI 工具。
- [specula](https://github.com/Maderaojen/specula)：在終端機裡看檔案，包括文字、圖片、
  PDF、Office 文件和壓縮檔。
- [instrumenta](https://github.com/Maderaojen/instrumenta)：在 Linux 上管理 USB 隨身碟，
  可以掛載、檢查、備份、格式化，以及製作系統安裝碟。

Foruli 的預覽就是用 specula 做的。

## 參與開發

請見 [CONTRIBUTING.md](CONTRIBUTING.md)。各版本的變更在
[CHANGELOG.md](CHANGELOG.md)，回報安全性問題的方式在 [SECURITY.md](SECURITY.md)。

## 授權條款

MIT，見 [LICENSE](LICENSE)。
