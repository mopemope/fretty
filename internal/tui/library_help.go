package tui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

// One heading and seven rows leave room for the live status and navigation
// even at the minimum terminal size (38 x 10).
type keyPage struct {
	title string
	rows  [7]string
}

var libraryKeys = [...]keyPage{
	{"キーバインド一覧", [7]string{
		"Tab / Shift+Tab  次 / 前のタブ",
		"↑↓候補 a詳細 F4 提案 F5 再スキャン",
		"/   検索入力    f  お気に入り切替",
		"g   お気に入り限定   o  最近順",
		"2   検索履歴   F2 設定パスを確認",
		"3 選択履歴   F3 除外・読込失敗",
		"PgUp/PgDn 頁 Home/End 端 q 終了",
	}},
	{"検索履歴（/ で入力中）", [7]string{
		"↑↓ 選択  Enter 確定  Esc 取消",
		"Delete   選択した履歴を削除",
		"Ctrl+D   現在のタブの履歴を削除",
		"Ctrl+X   全タブの履歴を削除",
		"Ctrl+Z / Ctrl+Y  取消 / やり直し",
		"Ctrl+P  検索語と履歴を完全削除",
		"完全削除は Undo・Redo も消去",
	}},
	{"最近選択したファイルの履歴", [7]string{
		"Delete   選択中の1件を履歴から外す",
		"Ctrl+D   種類別削除（ALL は全件）",
		"Ctrl+X   全タブの履歴を削除",
		"Ctrl+U / Ctrl+R  取消 / やり直し",
		"Ctrl+P   完全削除（Undo・Redo 含む）",
		"y 削除   n / Esc 取消",
		"ファイル本体と★は残ります",
	}},
	{"Rig 編集", [7]string{
		"←→ 段を選択  Enter 置換  + 追加",
		"プリセットと Rig は全段を置換",
		"x 削除  d 複製  h / l 前後へ移動",
		"n NAM 用途  z NAM サイズ / IR 用途",
		"w 出力先  c ミキサー  j Pitch",
		"u / Ctrl+Z 取消  Ctrl+Y やり直し",
		"r 名前変更  s 別名保存",
	}},
	{"詳細・ミキサー", [7]string{
		"a 詳細  ←→ / 1〜5 項目  [ ] 参照先",
		"↑↓ 行  PgUp/PgDn ページ送り",
		"Home / End 先頭 / 末尾  Esc 戻る",
		"c ミキサー  Tab 左右切替",
		"↑↓ 項目  ←→ 値  + / - 粗調整",
		"0 初期化  Enter 確定  Esc 取消",
		"保存失敗時は r で状態を再保存",
	}},
}

func (b *browser) keyPage(number int) keyPage {
	page := libraryKeys[number-1]
	if number == 1 {
		if b.session.Offline {
			page.rows[6] = "Esc / q  終了"
		} else {
			page.rows[6] = "v 試聴  p 確定  Esc / i 戻る  q 終了"
		}
	}
	return page
}

func (b *browser) helpLines(title string, w, height int) []string {
	if b.helpSearch != nil {
		return b.helpSearch.lines(title, w, height)
	}
	page := b.keyPage(b.helpPage)
	lines := []string{title, fmt.Sprintf("%d/%d  %s", b.helpPage, len(libraryKeys), page.title)}
	lines = append(lines, page.rows[:]...)
	return append(lines, "←→ ↑↓ ページ  / 検索  ? Esc 閉じる")
}

func (b *browser) moveHelp(key string) {
	page := b.helpPage
	switch key {
	case "/":
		b.helpSearch = &keySearch{}
		b.filterHelp()
		return
	case "?", "esc":
		b.helpPage = 0
		return
	case "up", "left", "pgup":
		page = max(1, page-1)
	case "down", "right", "pgdown":
		page = min(len(libraryKeys), page+1)
	case "home":
		page = 1
	case "end":
		page = len(libraryKeys)
	default:
		if len(key) == 1 && key[0] >= '1' && int(key[0]) <= '0'+len(libraryKeys) {
			page = int(key[0] - '0')
		}
	}
	b.showHelpPage(page)
}

func (b *browser) showHelpPage(page int) {
	if b.helpPage != page {
		b.helpPage = page
		b.session.RememberHelpPage(page)
		b.saveSelection("")
	}
}

// Help searches are transient and never enter the asset search history.
type keySearch struct {
	query  string
	cursor int
	hits   []keyHit
}

type keyHit struct {
	page int
	row  string
}

func (b *browser) filterHelp() {
	s := b.helpSearch
	s.cursor, s.hits = 0, s.hits[:0]
	terms := strings.Fields(strings.ToLower(s.query))
	for i := range libraryKeys {
		page := b.keyPage(i + 1)
		for _, row := range page.rows {
			text := strings.ToLower(page.title + " " + row)
			match := true
			for _, term := range terms {
				if !strings.Contains(text, term) {
					match = false
					break
				}
			}
			if match {
				s.hits = append(s.hits, keyHit{i + 1, row})
			}
		}
	}
}

func (b *browser) searchHelp(key, text string) {
	s := b.helpSearch
	switch key {
	case "esc":
		b.helpSearch = nil
	case "enter":
		if len(s.hits) > 0 {
			b.helpSearch = nil
			b.showHelpPage(s.hits[s.cursor].page)
		}
	case "up":
		s.cursor = max(0, s.cursor-1)
	case "down":
		s.cursor = min(s.cursor+1, max(0, len(s.hits)-1))
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(s.query)
		s.query = s.query[:len(s.query)-size]
		b.filterHelp()
	default:
		for _, r := range text {
			if len(s.query) < library.QueryInputLimit && unicode.IsPrint(r) {
				s.query += string(r)
			}
		}
		b.filterHelp()
	}
}

func (s *keySearch) lines(title string, w, height int) []string {
	query := s.query + "▏"
	for ansi.StringWidth(query) > w-7 {
		_, size := utf8.DecodeRuneInString(query)
		query = query[size:]
	}
	lines := []string{title, "検索 / " + query}
	if len(s.hits) == 0 {
		lines = append(lines, "一致する操作なし")
	} else {
		page := s.hits[s.cursor].page
		heading := fmt.Sprintf("%d/%d  %s", s.cursor+1, len(s.hits), libraryKeys[page-1].title)
		lines = append(lines, ansi.Truncate(heading, w, "…"))
		n := min(max(1, height-4), len(s.hits))
		first := min(max(0, s.cursor-n/2), len(s.hits)-n)
		for i, hit := range s.hits[first : first+n] {
			marker := " "
			if first+i == s.cursor {
				marker = "›"
			}
			row := strings.Join(strings.Fields(hit.row), " ")
			lines = append(lines, ansi.Truncate(marker+fmt.Sprint(hit.page)+" "+row, w, "…"))
		}
	}
	return append(lines, "↑↓ 選択  Enter ページへ  Esc 戻る")
}
