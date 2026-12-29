package desktopcatalog

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// The catalogue names a service and a page, never an address. The Store builds
// the address itself, so nothing can point the button anywhere else.
var supportSites = map[string]string{
	"kofi":         "https://ko-fi.com/",
	"buymeacoffee": "https://buymeacoffee.com/",
}

var supportPage = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_-]{1,49}\z`)

// supportReserved are the services' own pages, in any case. The catalogue refuses the same.
var supportReserved = []string{
	"about", "account", "admin", "api", "app", "apps", "blog", "bmc", "brand", "button", "buttons", "buymeacoffee",
	"careers", "cart", "category", "checkout", "commissions", "contact", "creator", "creators", "dashboard",
	"developers", "discover", "donate", "download", "embed", "explore", "faq", "features", "feed", "gallery", "goal",
	"gold", "guidelines", "help", "home", "img", "inbox", "index", "invite", "jobs", "join", "ko-fi", "kofi", "legal",
	"login", "logout", "manage", "membership", "memberships", "messages", "my-page", "news", "notifications", "page",
	"payout", "payouts", "post", "posts", "press", "pricing", "privacy", "profile", "register", "search", "security",
	"settings", "shop", "sign-in", "sign-up", "signin", "signup", "static", "store", "streamalerts", "subscribe",
	"summary", "support", "supporters", "team", "terms", "tips", "transactions", "upload", "user", "users", "widget",
	"widgets", "wishlist", "www",
}

func supportURL(service, page string) string {
	site := supportSites[service]
	if site == "" || !supportPage.MatchString(page) || slices.Contains(supportReserved, strings.ToLower(page)) {
		return ""
	}
	return site + page
}

// applySupport adds the authors' own support pages, from support.json
// of the official catalogue only. A port never has one: its page thanks the
// original project instead. Anything unexpected is left out.
func applySupport(entries []Entry, base string, raw []byte) []Entry {
	var doc struct {
		Schema    int
		Subshells map[string]json.RawMessage
	}
	if !storeorigin.IsOfficialURL(base) || json.Unmarshal(raw, &doc) != nil || doc.Schema != 1 {
		return entries
	}
	for i := range entries {
		r := &entries[i].Release
		if entries[i].ProductCategory() != "subshells" || r.Origin != "ryoku-original" || r.Metadata.ComponentsOnly {
			continue
		}
		var link struct{ Service, Page string }
		if json.Unmarshal(doc.Subshells[r.ID], &link) == nil {
			r.Support = supportURL(link.Service, link.Page)
		}
	}
	return entries
}
