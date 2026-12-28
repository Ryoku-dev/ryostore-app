package ui

import (
	"image"
	"image/draw"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// rowfitNames are the desktop's translations of rowfitOrder; an empty one shows in English.
var rowfitOrder = []string{"Discover", "Creators", "Bundles", "Shells", "Look", "Panels", "Apps & tools", "Library", "Installed", "Updates", "Downloads", "Subshells", "Bars", "Docks", "Launchers", "Widgets", "Sidebars", "Overviews", "Rices", "Colour themes", "Lock screens", "Fastfetch", "Presets", "Settings panels", "Notifications", "Wallpaper pickers", "On-screen displays", "Power menus", "Clipboard panels", "Recording panels", "Authentication", "Keybind guides"}

var rowfitNames = map[string][]string{
	"es":    {"Descubrir", "Creadores", "Paquetes", "Shells", "Aspecto", "Paneles", "Aplicaciones y herramientas", "Biblioteca", "Instalado", "Actualizaciones", "Descargas", "Subshells", "Barras", "Docks", "Lanzadores", "Widgets", "Barras laterales", "Vistas generales", "Rices", "Temas de color", "Pantallas de bloqueo", "Fastfetch", "Preajustes", "Paneles de ajustes", "Notificaciones", "Selectores de fondo", "Indicadores en pantalla", "Menús de energía", "Paneles de portapapeles", "Paneles de grabación", "Autenticación", "Guías de atajos"},
	"de":    {"Entdecken", "Ersteller", "Bündel", "Shells", "Aussehen", "Leisten und Felder", "Apps & Tools", "Bibliothek", "Installiert", "Aktualisierungen", "Downloads", "Subshells", "Leisten", "Docks", "Starter", "Widgets", "Seitenleisten", "Übersichten", "Rices", "Farbdesigns", "Sperrbildschirme", "Fastfetch", "Voreinstellungen", "Einstellungsfelder", "Benachrichtigungen", "Hintergrundbild-Auswahlen", "Bildschirmanzeigen", "Ausschaltmenüs", "Zwischenablage-Felder", "Aufnahmefelder", "Authentifizierung", "Tastenkürzel-Hilfen"},
	"fr":    {"Découvrir", "Créateurs", "Packs", "Shells", "Apparence", "Panneaux", "Applications & outils", "Bibliothèque", "Installé", "Mises à jour", "Téléchargements", "Subshells", "Barres", "Docks", "Lanceurs", "Widgets", "Barres latérales", "Vues d'ensemble", "Rices", "Thèmes de couleur", "Écrans de verrouillage", "Fastfetch", "Préréglages", "Panneaux de paramètres", "Notifications", "Sélecteurs de fond d'écran", "Affichages à l'écran", "Menus d'arrêt", "Panneaux du presse-papiers", "Panneaux d'enregistrement", "Authentification", "Guides des raccourcis"},
	"hi":    {"खोजें", "क्रिएटर", "बंडल", "शेल", "रूप", "पैनल", "एप्लिकेशन और उपकरण", "लाइब्रेरी", "इंस्टॉल किया हुआ", "अपडेट", "डाउनलोड", "सबशेल", "बार", "डॉक", "लॉन्चर", "विजेट", "साइडबार", "अवलोकन", "राइस", "रंग थीम", "लॉक स्क्रीन", "Fastfetch", "प्रीसेट", "सेटिंग्स पैनल", "सूचनाएं", "वॉलपेपर पिकर", "ऑन-स्क्रीन डिस्प्ले", "पावर मेनू", "क्लिपबोर्ड पैनल", "रिकॉर्डिंग पैनल", "प्रमाणीकरण", "कीबाइंड गाइड"},
	"pt_BR": {"Descobrir", "Criadores", "Pacotes", "Shells", "Aparência", "Painéis", "Apps e ferramentas", "Biblioteca", "Instalado", "Atualizações", "Downloads", "Subshells", "Barras", "Docks", "Lançadores", "Widgets", "Barras laterais", "Visões gerais", "Rices", "Temas de cores", "Telas de bloqueio", "Fastfetch", "Predefinições", "Painéis de configurações", "Notificações", "Seletores de papel de parede", "Indicadores na tela", "Menus de energia", "Painéis da área de transferência", "Painéis de gravação", "Autenticação", "Guias de atalhos"},
	"ru":    {"Обзор", "Авторы", "Наборы", "Оболочки", "Внешний вид", "Панели", "Приложения и инструменты", "Библиотека", "Установлено", "Обновления", "Загрузки", "Сабшеллы", "Панели", "Доки", "Лаунчеры", "Виджеты", "Боковые панели", "Обзоры", "Райсы", "Цветовые темы", "Экраны блокировки", "Fastfetch", "Пресеты", "Панели настроек", "Уведомления", "Выбор обоев", "Экранные индикаторы", "Меню питания", "Панели буфера обмена", "Панели записи", "Аутентификация", "Шпаргалки клавиш"},
	"ja":    {"検出", "", "バンドル", "", "見た目", "パネル", "アプリとツール", "ライブラリ", "インストール済み", "更新", "ダウンロード", "サブシェル", "バー", "", "", "ウィジェット", "", "", "米", "カラーテーマ", "", "Fastfetch", "プリセット", "", "通知", "", "", "", "", "", "", ""},
}

var rowfitLangs = []string{"en", "es", "de", "fr", "hi", "pt_BR", "ru", "ja"}

func rowfitTable(lang string) map[string]string {
	t := map[string]string{}
	for _, key := range rowfitOrder {
		t[key] = key
	}
	for i, v := range rowfitNames[lang] {
		if v != "" {
			t[rowfitOrder[i]] = v
		}
	}
	return t
}

// rowfitRows are the tree's lines, every folder shut and open; one shut, counts 1-3 digits.
func rowfitRows(folders []treeFolder, table map[string]string) []marketNav {
	counts := []string{"5", "42", "256"}
	var rows []marketNav
	for i, f := range folders {
		head := marketNav{id: f.id, title: table[f.title], numeral: f.numeral, gloss: f.gloss, heading: len(f.rows) > 0}
		if head.heading {
			head.trailing = counts[i%3]
		}
		if f.id == "shells" {
			head.trailing, head.dot = "", true
		}
		rows = append(rows, head)
		if !head.heading {
			continue
		}
		head.expanded = true
		rows = append(rows, head)
		for j, r := range f.rows {
			rows = append(rows, marketNav{id: r.id, title: table[r.title], depth: 1, lit: r.lit, trailing: counts[j%3]})
		}
	}
	return rows
}

type rowfitPart struct {
	kind string
	text string
	box  image.Rectangle
}

func rowfitDraw(t *testing.T, a *App, m marketNav, widthPx int, scale float64) []rowfitPart {
	t.Helper()
	var got []rowfitPart
	reportRowParts = func(_, kind, text string, box image.Rectangle) {
		got = append(got, rowfitPart{kind: kind, text: text, box: box})
	}
	defer func() { reportRowParts = nil }()
	gtx := layout.Context{Ops: new(op.Ops), Now: time.Now(),
		Metric:      unit.Metric{PxPerDp: float32(scale), PxPerSp: float32(scale)},
		Constraints: layout.Exact(image.Pt(widthPx, int(34*scale)))}
	a.treeRow(gtx, new(kit.Click), animatedNavRow{nav: m, scale: 1, expandProgress: choose(m.expanded, float32(1), 0)}, false)
	return got
}

// rowfitCheck: boxes apart and inside the row; a cut name alone with a full tooltip.
func rowfitCheck(t *testing.T, ctx string, widthPx int, a *App, m marketNav, parts []rowfitPart, nat int, fitsCheck, narrow, engraved bool) {
	t.Helper()
	if len(parts) == 0 {
		t.Errorf("%s: the row reported nothing drawn", ctx)
		return
	}
	have := map[string]bool{}
	var name rowfitPart
	for i, p := range parts {
		have[p.kind] = true
		if p.kind == "name" {
			name = p
		}
		if p.box.Min.X < 0 || p.box.Max.X > widthPx {
			t.Errorf("%s: %s drawn at %v, outside the %d-px row", ctx, p.kind, p.box, widthPx)
		}
		for _, q := range parts[i+1:] {
			if p.box.Min.X < q.box.Max.X && q.box.Min.X < p.box.Max.X {
				t.Errorf("%s: %s %v overlaps %s %v", ctx, p.kind, p.box, q.kind, q.box)
			}
		}
	}
	if !have["name"] {
		t.Errorf("%s: no name drawn", ctx)
		return
	}
	cut := name.box.Dx() < nat
	switch {
	case name.text != m.title && !strings.HasSuffix(name.text, "…"):
		t.Errorf("%s: name %q is neither whole nor ellipsised", ctx, name.text)
	case cut && engraved && m.depth == 0 && name.text == m.title:
		// these letters are painted in one run, past their box, unless the words are cut
		t.Errorf("%s: name drawn whole past its %d px", ctx, name.box.Dx())
	case cut && a.navTips[m.id] == nil:
		t.Errorf("%s: name cut (%d asked, %d drawn) without a tooltip", ctx, nat, name.box.Dx())
	case cut && have["kanji"]:
		t.Errorf("%s: kanji kept while the name is cut", ctx)
	case cut && have["count"]:
		t.Errorf("%s: count kept while the name is cut", ctx)
	case !cut && name.text != m.title:
		t.Errorf("%s: name that fits was not drawn whole: %q", ctx, name.text)
	case fitsCheck && !cut && a.navTips[m.id] != nil:
		t.Errorf("%s: tooltip on a name that fits", ctx)
	}
	lang := strings.Split(ctx, "/")[1]
	if m.id == viewBrowse && lang == "es" && narrow && have["kanji"] {
		t.Errorf("%s: Spanish 06 still wears its kanji", ctx)
	}
	if engraved && lang == "en" && m.gloss != "" && m.depth == 0 && widthPx >= 268 && !have["kanji"] {
		t.Errorf("%s: English %s lost its kanji", ctx, m.numeral)
	}
}

func rowfitWear(t *testing.T, design string) *App {
	t.Helper()
	a := treeFixture(t)
	f := newDesktopFiles(t)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"`+design+`"}}`)
	f.wear()
	a.theme = newTheme()
	return a
}

// TestSidebarRowsGiveWayToNames is the matrix: every row, language, width, scale.
func TestSidebarRowsGiveWayToNames(t *testing.T) {
	for _, st := range []struct {
		design   string
		engraved bool
	}{{"lithic", true}, {"material", false}, {"adwaita", false}, {"fluent", false}} {
		a := rowfitWear(t, st.design)
		folders := a.tree()
		for _, lang := range rowfitLangs {
			a.navTips = nil // one tooltip ledger per language
			rows := rowfitRows(folders, rowfitTable(lang))
			if len(rows) < 20 {
				t.Fatalf("%s/%s: the tree gave %d rows", st.design, lang, len(rows))
			}
			for _, width := range []int{240, 268, 320} {
				for _, scale := range []float64{1, 1.5} {
					widthPx := int(float64(width) * scale)
					for _, m := range rows {
						ctx := st.design + "/" + lang + "/" + m.id + "/" + strconv.Itoa(widthPx)
						nat := 0
						for _, p := range rowfitDraw(t, a, m, int(4000*scale), scale) {
							if p.kind == "name" {
								nat = p.box.Dx()
							}
						}
						if nat == 0 {
							t.Errorf("%s: the line reports no name at all", ctx)
							continue
						}
						rowfitCheck(t, ctx, widthPx, a, m, rowfitDraw(t, a, m, widthPx, scale), nat, width == 240 && scale == 1, width <= 268, st.engraved)
					}
				}
			}
		}
	}
}

// TestSidebarPics shoots the whole tree, Panels open; SHOTS names the folder.
func TestSidebarPics(t *testing.T) {
	for _, design := range []string{"lithic", "material", "adwaita", "fluent"} {
		for _, lang := range []string{"es", "en"} {
			a := rowfitWear(t, design)
			table := rowfitTable(lang)
			var show []marketNav
			for _, f := range a.tree() {
				head := marketNav{id: f.id, title: table[f.title], numeral: f.numeral, gloss: f.gloss,
					heading: len(f.rows) > 0, expanded: f.id == "panels"}
				show = append(show, head)
				if head.expanded {
					for _, r := range f.rows {
						show = append(show, marketNav{id: r.id, title: table[r.title], depth: 1, lit: r.lit})
					}
				}
			}
			canvas := image.NewRGBA(image.Rect(0, 0, 268, 34*len(show)))
			draw.Draw(canvas, canvas.Bounds(), &image.Uniform{colors.rail}, image.Point{}, draw.Src)
			for i, m := range show {
				row := m
				img, _ := drawn(t, image.Pt(268, 34), func(gtx layout.Context) layout.Dimensions {
					return a.treeRow(gtx, new(kit.Click), animatedNavRow{nav: row, scale: 1,
						expandProgress: choose(row.expanded, float32(1), 0)}, false)
				})
				draw.Draw(canvas, image.Rect(0, i*34, 268, (i+1)*34), img, image.Point{}, draw.Over)
			}
			shot(t, "sidebar-"+lang+"-"+design, canvas)
		}
	}
}
