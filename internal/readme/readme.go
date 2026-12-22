// Package readme finds a project's README on GitHub, GitLab or Codeberg and
// turns it into what a store page can show: plain text blocks and pictures.
package readme

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Repo is a source repository on one of the known hosts.
type Repo struct{ Host, Owner, Name string }

// ParseRepo reads a project's home page as a repository, if it is one.
func ParseRepo(page string) (Repo, bool) {
	u, err := url.Parse(strings.TrimSpace(page))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return Repo{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" || !slices.Contains([]string{"github.com", "gitlab.com", "codeberg.org"}, host) {
		return Repo{}, false
	}
	return Repo{Host: host, Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}, true
}

func (r Repo) URL() string { return "https://" + r.Host + "/" + r.Owner + "/" + r.Name }

// Avatar is the picture of the person or team behind the repository, or "".
func (r Repo) Avatar() string {
	switch r.Host {
	case "github.com":
		return "https://github.com/" + url.PathEscape(r.Owner) + ".png?size=128"
	case "codeberg.org":
		return "https://codeberg.org/" + url.PathEscape(r.Owner) + ".png"
	}
	return ""
}

// raw is where the repository serves its files, on its main branch.
func (r Repo) raw() string {
	path := url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name)
	switch r.Host {
	case "gitlab.com":
		return "https://gitlab.com/" + path + "/-/raw/HEAD/"
	case "codeberg.org":
		return "https://codeberg.org/" + path + "/raw/HEAD/"
	}
	return "https://raw.githubusercontent.com/" + path + "/HEAD/"
}

type Kind int

const (
	Text Kind = iota
	Heading
	Bullet
	Code
)

type Block struct {
	Kind Kind
	Text string
	// Lines are what is typed in a terminal, of a Code block that is that.
	Lines []Line
	// Options are what a tool's help says it takes, of a Code block that is that.
	Options []Option
	level   int // of a Heading
}

// Line is a command, what its project says about it, and what it answers.
type Line struct{ Note, Command, Output string }

// Option is a flag or a command of a tool and what it does. One without a Name
// is a heading over those that follow.
type Option struct{ Name, Says string }

type Page struct {
	// Usage is the part that says how to start and use it. It is not in Blocks.
	Usage    []Block
	Blocks   []Block
	Pictures []string
	// Cut is true when the README goes on after the last block.
	Cut bool
}

// ErrNone means the repository answered and has no README this package reads.
var ErrNone = errors.New("no README")

var client = &http.Client{Timeout: 12 * time.Second}

const freshFor = 3 * 24 * time.Hour

// Fetch reads a repository's README, from dir when it was fetched lately or the
// host cannot be reached.
func Fetch(ctx context.Context, r Repo, dir string) (Page, error) {
	base, err := url.Parse(r.raw())
	if err != nil {
		return Page{}, err
	}
	sum := sha256.Sum256([]byte(r.URL()))
	file := filepath.Join(dir, hex.EncodeToString(sum[:])+".md")
	kept, readErr := os.ReadFile(file)
	if info, err := os.Stat(file); err == nil && readErr == nil && time.Since(info.ModTime()) < freshFor {
		return Parse(string(kept), base, r), nil
	}
	err = ErrNone
	for _, name := range []string{"README.md", "readme.md", "Readme.md", ".github/README.md"} {
		var text []byte
		if text, err = get(ctx, r.raw()+name); err == nil {
			if os.MkdirAll(dir, 0o755) == nil {
				_ = os.WriteFile(file, text, 0o644)
			}
			return Parse(string(text), base, r), nil
		}
		if !errors.Is(err, ErrNone) {
			break
		}
	}
	if readErr == nil {
		return Parse(string(kept), base, r), nil
	}
	return Page{}, err
}

func get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Ryostore (+https://github.com/Ryoku-dev)")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNone
	}
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("the project's host answered " + res.Status)
	}
	text, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err == nil && !utf8.Valid(text) {
		return nil, ErrNone
	}
	return text, err
}

var (
	comments  = regexp.MustCompile(`(?s)<!--.*?-->`)
	reference = regexp.MustCompile(`(?m)^ {0,3}\[([^\]^]+)\]:\s*<?([^\s>]+)>?.*$`)
	// tokens are the parts of a README that decide which pictures it shows
	tokens = regexp.MustCompile(`(?is)<a\b[^>]*?\bhref\s*=\s*["']?([^"'\s>]+)[^>]*>|(</a>)|<img\b[^>]*?\bsrc\s*=\s*["']?([^"'\s>]+)[^>]*>|\[!\[[^\]]*\]\(\s*<?([^)\s>]+)[^)]*\)\]\(\s*<?([^)\s>]+)[^)]*\)|\[!\[[^\]]*\]\[([^\]]+)\]\][\[(]([^\])]+)[\])]|!\[[^\]]*\]\(\s*<?([^)\s>]+)[^)]*\)|!\[([^\]]*)\]\[([^\]]*)\]`)
	badge  = regexp.MustCompile(`(?i)badge|shields\.io|\.svg($|\?)|star-history|contrib\.rocks|contributors-img|repology|opencollective|sponsor|ko-fi|buymeacoffee|buy-me|codecov|travis|\.(mp4|webm|mov)($|\?)|#gh-light-mode-only|^https://github\.com/[^/]+\.png`)

	tables    = regexp.MustCompile(`(?is)<table\b.*?</table>`)
	htmlHead  = regexp.MustCompile(`(?is)<h([1-6])\b[^>]*>(.*?)</h[1-6]>`)
	htmlItem  = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	htmlBreak = regexp.MustCompile(`(?i)<br\s*/?>|</?p\b[^>]*>|</?div\b[^>]*>|</li>`)
	htmlTag   = regexp.MustCompile(`(?s)</?[a-zA-Z][^>]*>`)
	image     = regexp.MustCompile(`!\[[^\]]*\](\([^)]*\)|\[[^\]]*\])`)
	link      = regexp.MustCompile(`\[([^\[\]]*)\](\([^()]*(\([^()]*\))?[^()]*\)|\[[^\]]*\])`)
	htmlLink  = regexp.MustCompile(`(?is)<a\b[^>]*>.*?</a>`)
	strong    = regexp.MustCompile(`(\*\*\*|\*\*|\*|~~)(\S|\S.*?\S)(\*\*\*|\*\*|\*|~~)`)
	under     = regexp.MustCompile(`(^|[\s(])_{1,3}(\S|\S.*?\S)_{1,3}($|[\s).,:;!?])`)
	shortcode = regexp.MustCompile(`(^|\s):[a-z][a-z0-9_+-]+:`)
	heading   = regexp.MustCompile(`^ {0,3}(#{1,6})\s+(.*?)\s*#*$`)
	bullet    = regexp.MustCompile(`^\s*([-*+]|\d{1,3}[.)])\s+(\[[ xX]\]\s+)?(.*)$`)
	ruler     = regexp.MustCompile(`^\s*([-*_=]\s*){3,}$`)
	notice    = regexp.MustCompile(`^\[!\w+\]\s*`)
	span      = regexp.MustCompile("`+[^`]+`+")
	thanks    = regexp.MustCompile(`(?i)^\W*(special )?thanks to\b.{0,20}$`)
	menu      = regexp.MustCompile(`^(\[[^\]]+\]\W*)+$|^https?://\S+$`)
	// skipped are the parts the store does itself or that are not about the tool
	usage   = regexp.MustCompile(`(?i)^\W*(basic |quick |command.?line |cli |simple |example )?(usage|use|quick ?start|getting started|examples?|how to (use|run|start)|running|commands?)\b`)
	skipped = regexp.MustCompile(`(?i)^\W*((table of )?contents?|index|news|change ?log|\d{1,2} \w+ \d{4})\b|\binstall|\bbuild(ing)?\b|compil|contribut|licen[cs]e|sponsor|donat|\bdownload|star history|credits|acknowledg|packag|communit|\bauthors?\b|maintain|support(ing)? (me|us|the)|\btoc\b`)
)

const (
	keptPictures = 8
	keptBlocks   = 18
	keptRunes    = 2000
	usageBlocks  = 10
	usageRunes   = 2400
)

// Parse turns Markdown into blocks and picture addresses. It reads the parts
// READMEs use and leaves out tables, badges, adverts and how to install.
// ponytail: not a full CommonMark parser; use goldmark if READMEs come out wrong.
func Parse(text string, base *url.URL, repo Repo) Page {
	text = comments.ReplaceAllString(strings.NewReplacer("\r\n", "\n", "\x00", "").Replace(text), "")
	refs := map[string]string{}
	for _, m := range reference.FindAllStringSubmatch(text, -1) {
		refs[strings.ToLower(m[1])] = m[2]
	}
	page := Page{Pictures: pictures(text, base, repo, refs)}
	all := blocks(reference.ReplaceAllString(text, ""), repo)
	start := slices.IndexFunc(all, func(b Block) bool { return b.Kind == Heading && usage.MatchString(b.Text) })
	if start >= 0 {
		end, code := start+1, false
		for end < len(all) && (all[end].Kind != Heading || all[end].level > all[start].level) {
			code = code || all[end].Kind == Code
			end++
		}
		// one without a command is a text like any other
		if code {
			page.Usage, page.Cut = kept(installed(all[start+1:end]), usageBlocks, usageRunes)
			all = slices.Delete(all, start, end)
		}
	}
	rest, cut := kept(all, keptBlocks, keptRunes)
	page.Blocks, page.Cut = rest, page.Cut || cut
	return page
}

var fromSource = regexp.MustCompile(`^((cargo|go|docker|podman|nix|npm|yarn|pnpm|bun|uv|poetry|make) run|docker|make|git clone)\b`)

// installed leaves out how to run a tool that is not on this computer yet, and
// the "or" before it.
func installed(all []Block) []Block {
	var out []Block
	for _, b := range all {
		if b.Kind == Code && len(b.Lines) > 0 && !slices.ContainsFunc(b.Lines, func(l Line) bool { return !fromSource.MatchString(l.Command) }) {
			if n := len(out) - 1; n >= 0 && out[n].Kind == Text && len(strings.Fields(out[n].Text)) < 5 {
				out = out[:n]
			}
			continue
		}
		out = append(out, b)
	}
	return out
}

// kept is the start of a text, and whether there is more.
func kept(all []Block, blocks, runes int) (out []Block, cut bool) {
	for _, b := range all {
		n := utf8.RuneCountInString(b.Text)
		if len(out) >= blocks || runes < n && len(out) > 0 {
			cut = true
			break
		}
		runes -= n
		out = append(out, b)
	}
	for len(out) > 0 && out[len(out)-1].Kind == Heading {
		out = out[:len(out)-1]
	}
	// a heading whose part was left out says nothing, nor does a line that leads to it
	said := out[:0:0]
	for i, b := range out {
		last := i+1 == len(out)
		leads := b.Kind == Text && strings.HasSuffix(b.Text, ":") && !last && out[i+1].Kind != Code && out[i+1].Kind != Bullet
		if !leads && (b.Kind != Heading || last || out[i+1].Kind != Heading) {
			said = append(said, b)
		}
	}
	return said, cut
}

var (
	prompt = regexp.MustCompile(`^\s*(\$|%|❯|➜|>)\s+(\S.*)$`)
	shells = []string{"sh", "bash", "shell", "console", "zsh", "fish", "terminal", "shell-session", "shellsession", "shellscript", "cmd"}
	// runners start a tool that is not installed
	runners = []string{"npx", "bunx", "uvx", "pipx", "cargo", "go", "python", "python3", "node", "sudo", "docker", "nix", "curl", "git", "echo", "cat", "man"}
)

// typed reads code as what someone types in a terminal, or gives nothing when
// it is something else, such as a settings file.
func typed(lang, code string, repo Repo) []Line {
	lines := strings.Split(code, "\n")
	prompts := slices.ContainsFunc(lines, func(l string) bool { m := prompt.FindStringSubmatch(l); return m != nil && m[1] != ">" })
	known := func(l string) bool {
		first, _, _ := strings.Cut(strings.TrimSpace(l), " ")
		return strings.EqualFold(strings.TrimPrefix(first, "./"), repo.Name) || slices.Contains(runners, first)
	}
	if !prompts && !slices.Contains(shells, lang) && !(lang == "" && slices.ContainsFunc(lines, known)) {
		return nil
	}
	var out []Line
	note, open := "", false // open is a command that goes on in the next line
	for _, l := range lines {
		bare := strings.TrimSpace(l)
		m := prompt.FindStringSubmatch(l)
		switch {
		case bare == "":
			open = false
		case open:
			last := &out[len(out)-1]
			last.Command = strings.TrimSpace(strings.TrimSuffix(last.Command, "\\")) + " " + strings.TrimSpace(strings.TrimSuffix(bare, "\\"))
			open = strings.HasSuffix(bare, "\\")
		case strings.HasPrefix(bare, "# ") || strings.HasPrefix(bare, "#") && !prompts:
			if said := strings.TrimSpace(strings.TrimLeft(bare, "#")); said != "" {
				note = strings.TrimSpace(note + " " + said)
			}
		case prompts && m == nil:
			if len(out) > 0 { // what the last one prints
				last := &out[len(out)-1]
				last.Output = strings.TrimLeft(last.Output+"\n"+strings.TrimRight(l, " "), "\n")
			}
		case !prompts && lang == "" && !known(l):
			return nil // a layout, a log or another language
		default:
			if m != nil {
				bare = m[2]
			}
			open = strings.HasSuffix(bare, "\\")
			out = append(out, Line{Note: note, Command: bare})
			note = ""
		}
	}
	for i, l := range out {
		l.Command = strings.TrimPrefix(l.Command, "./") // it is installed, not in this folder
		out[i].Command = l.Command
		// a # after a gap says what the command does
		if at := strings.Index(l.Command, " #"); at > 0 && !strings.ContainsAny(l.Command[at:], `"'`) {
			out[i].Command = strings.TrimSpace(l.Command[:at])
			out[i].Note = strings.TrimSpace(l.Note + " " + strings.TrimLeft(l.Command[at:], " #"))
		}
	}
	return out
}

var (
	flag      = regexp.MustCompile(`(?m)^\s*--?\w`)
	helpUsage = regexp.MustCompile(`(?i)^usage:\s*(.*)$`)
	gap       = regexp.MustCompile(`\s{2,}|\t`)
)

// options reads the text a tool prints for --help. Its columns are made for a
// terminal's width, and fall apart in any other.
func options(code string) []Option {
	if len(flag.FindAllString(code, 3)) < 3 {
		return nil
	}
	var out []Option
	for line := range strings.Lines(code) {
		bare := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		columns := gap.Split(bare, 2)
		switch m := helpUsage.FindStringSubmatch(bare); {
		case bare == "":
		case m != nil:
			out = append(out, Option{Says: "Usage"})
			if m[1] != "" {
				out = append(out, Option{Name: m[1]})
			}
		case strings.HasPrefix(bare, "-") || len(columns) == 2 && indent > 0 && indent <= 8:
			columns = append(columns, "")
			out = append(out, Option{Name: columns[0], Says: columns[1]})
		case indent == 0:
			out = append(out, Option{Says: strings.TrimSuffix(bare, ":")})
		case len(out) > 0 && out[len(out)-1].Name != "" && indent > 8:
			last := &out[len(out)-1]
			last.Says = strings.TrimSpace(last.Says + " " + bare)
		default:
			out = append(out, Option{Name: bare})
		}
	}
	return out
}

func pictures(text string, base *url.URL, repo Repo, refs map[string]string) []string {
	var out []string
	around := ""
	add := func(src, href string) {
		src = html.UnescapeString(src)
		if strings.HasPrefix(src, "/") && !strings.HasPrefix(src, "//") {
			src = src[1:] // the repository's root, not the host's
		}
		u, err := base.Parse(src)
		if err != nil || u.Scheme != "https" || badge.MatchString(u.String()) || len(out) == keptPictures {
			return
		}
		// what links to another site is an advert or a badge
		if to, err := base.Parse(html.UnescapeString(href)); href != "" && (err != nil || to.Host != base.Host && !strings.Contains(strings.ToLower(to.String()), strings.ToLower(repo.Name))) {
			return
		}
		if parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 4); u.Host == "github.com" && len(parts) == 4 && (parts[2] == "blob" || parts[2] == "raw") {
			u, _ = url.Parse("https://raw.githubusercontent.com/" + parts[0] + "/" + parts[1] + "/" + parts[3])
		}
		u.Fragment = ""
		if address := u.String(); !slices.Contains(out, address) {
			out = append(out, address)
		}
	}
	for _, m := range tokens.FindAllStringSubmatch(text, -1) {
		switch {
		case m[1] != "":
			around = m[1]
		case m[2] != "":
			around = ""
		case m[3] != "":
			add(m[3], around)
		case m[4] != "":
			add(m[4], m[5])
		case m[6] != "":
			href := m[7]
			if to, ok := refs[strings.ToLower(href)]; ok {
				href = to
			}
			add(refs[strings.ToLower(m[6])], href)
		case m[8] != "":
			add(m[8], around)
		default:
			name := m[10]
			if name == "" {
				name = m[9]
			}
			if src := refs[strings.ToLower(name)]; src != "" {
				add(src, around)
			}
		}
	}
	return out
}

func blocks(text string, repo Repo) (out []Block) {
	text = tables.ReplaceAllString(text, "")
	text = htmlHead.ReplaceAllStringFunc(text, func(s string) string {
		m := htmlHead.FindStringSubmatch(s)
		return "\n\n" + strings.Repeat("#", int(m[1][0]-'0')) + " " + strings.Join(strings.Fields(m[2]), " ") + "\n\n"
	})
	text = htmlItem.ReplaceAllString(htmlBreak.ReplaceAllString(text, "\n"), "\n- ")
	skip, level := 0, 0 // skip is the heading level of a part that is left out
	lang := ""
	add := func(kind Kind, s string) {
		if skip > 0 || strings.TrimSpace(s) == "" {
			return
		}
		b := Block{Kind: kind, Text: s}
		switch kind {
		case Heading:
			b.level = level
		case Code:
			if b.Lines = typed(lang, s, repo); b.Lines == nil {
				b.Options = options(s)
			}
		}
		out = append(out, b)
	}
	var words []string
	kind, advert := Text, false
	flush := func() {
		joined := strings.Join(words, " ")
		switch said := plain(joined); {
		case said == "":
		case thanks.MatchString(said):
			advert = true // what comes next is the sponsor
		case advert:
			advert = false
		case hasProse(joined) && !menu.MatchString(said) && !strings.EqualFold(said, repo.Name):
			add(kind, said)
		}
		words, kind = nil, Text
	}
	head := func(depth int, title string) {
		flush()
		level = depth
		if skip > 0 && level > skip {
			return
		}
		skip, advert = 0, false
		if strings.Contains(title, "http") && !hasProse(title) {
			return // a heading that is only a link out is an advert
		}
		title = plain(title)
		if skipped.MatchString(title) {
			skip = level
			return
		}
		named := strings.Contains(strings.ToLower(title), strings.ToLower(repo.Name))
		if level == 1 && len(out) == 0 || strings.EqualFold(title, repo.Name) || named && !slices.ContainsFunc(out, func(b Block) bool { return b.Kind == Heading }) {
			return // the page already has the name
		}
		add(Heading, title)
	}
	fence, blank := "", true
	const inset = "    " // a fence that is not closed by a line of its own
	var code []string
	closeCode := func() {
		add(Code, strings.Trim(strings.Join(code, "\n"), "\n"))
		fence, code = "", nil
	}
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, " \t\n")
		bare := strings.TrimSpace(line)
		indented := strings.HasPrefix(line, inset) || strings.HasPrefix(line, "\t")
		after := blank
		blank = bare == ""
		if fence == inset {
			if indented || bare == "" {
				code = append(code, strings.TrimPrefix(strings.ReplaceAll(line, "\t", inset), inset))
				continue
			}
			closeCode()
		}
		if indented && after && fence == "" && bare != "" && (len(out) == 0 || out[len(out)-1].Kind != Bullet) && !strings.HasPrefix(bare, "<") && !bullet.MatchString(line) {
			flush()
			fence, lang = inset, ""
			code = append(code, strings.TrimPrefix(strings.ReplaceAll(line, "\t", inset), inset))
			continue
		}
		if fence != "" {
			if strings.HasPrefix(bare, fence) {
				closeCode()
			} else {
				code = append(code, strings.ReplaceAll(line, "\t", "    "))
			}
			continue
		}
		if strings.HasPrefix(bare, "```") || strings.HasPrefix(bare, "~~~") {
			flush()
			fence = bare[:3]
			lang = strings.ToLower(strings.TrimLeft(bare, "`~ "))
			lang, _, _ = strings.Cut(lang, " ")
			continue
		}
		bare = notice.ReplaceAllString(strings.TrimSpace(strings.TrimLeft(bare, ">")), "")
		switch m := heading.FindStringSubmatch(line); {
		case m != nil:
			head(len(m[1]), m[2])
			continue
		case bare == "" || strings.HasPrefix(bare, "|"):
			flush()
			continue
		case ruler.MatchString(bare):
			if len(words) == 1 && kind == Text && strings.Trim(bare, "=") == "" || len(words) == 1 && kind == Text && strings.Trim(bare, "-") == "" {
				title := words[0]
				words = nil
				head(choose(bare[0] == '=', 1, 2), title)
			} else {
				flush()
			}
			continue
		}
		if m := bullet.FindStringSubmatch(line); m != nil {
			flush()
			kind, words = Bullet, []string{m[3]}
			continue
		}
		words = append(words, bare)
	}
	if fence == inset {
		closeCode()
	}
	flush()
	return out
}

func choose(ok bool, a, b int) int {
	if ok {
		return a
	}
	return b
}

// hasProse is false for a line of nothing but links, badges and dots, which is
// a README's menu.
func hasProse(s string) bool {
	if bare := strings.TrimSpace(s); strings.HasPrefix(bare, "**") || !strings.ContainsAny(s, "[<") {
		return strings.ContainsFunc(s, unicode.IsLetter)
	}
	rest := htmlLink.ReplaceAllString(link.ReplaceAllString(image.ReplaceAllString(s, ""), ""), "")
	return strings.ContainsFunc(htmlTag.ReplaceAllString(rest, ""), unicode.IsLetter)
}

// plain drops Markdown's and HTML's marks and keeps the words, and what stands
// between backticks as it is.
func plain(s string) string {
	var spans []string
	s = span.ReplaceAllStringFunc(s, func(m string) string {
		spans = append(spans, strings.Trim(m, "`"))
		return "\x00"
	})
	s = image.ReplaceAllString(s, "")
	s = link.ReplaceAllString(s, "$1")
	s = htmlTag.ReplaceAllString(s, "")
	s = strong.ReplaceAllString(s, "$2")
	s = under.ReplaceAllString(s, "$1$2$3")
	s = html.UnescapeString(shortcode.ReplaceAllString(s, "$1"))
	for _, code := range spans {
		s = strings.Replace(s, "\x00", code, 1)
	}
	return strings.TrimLeft(strings.Join(strings.Fields(s), " "), "# ")
}
