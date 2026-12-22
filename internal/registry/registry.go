// Package registry asks crates.io, npm and PyPI what a package is and where its
// project lives. gpk does not pass that on, and without it a page has no
// pictures, no words and no stars.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	hosts  = struct{ cargo, npm, pip string }{"https://crates.io/api/v1/crates/", "https://registry.npmjs.org/", "https://pypi.org/pypi/"}
	client = &http.Client{Timeout: 10 * time.Second}
)

// About is what a registry says of a package: the line under its name, and the
// repository, or else its website.
type About struct{ Line, Home string }

// Find is empty, without an error, for a manager that has no such registry.
func Find(ctx context.Context, source, name string) (About, error) {
	switch source {
	case "cargo":
		var d struct {
			Crate struct{ Description, Repository, Homepage string }
		}
		err := get(ctx, hosts.cargo+url.PathEscape(name), &d)
		return about(d.Crate.Description, d.Crate.Repository, d.Crate.Homepage), err
	case "npm", "pnpm", "bun":
		var d struct {
			Description, Homepage string
			Repository            json.RawMessage // a word, or an object with a url
		}
		err := get(ctx, hosts.npm+url.PathEscape(name)+"/latest", &d)
		var repo string
		if json.Unmarshal(d.Repository, &repo) != nil {
			var whole struct{ URL string }
			_ = json.Unmarshal(d.Repository, &whole)
			repo = whole.URL
		}
		return about(d.Description, repo, d.Homepage), err
	case "pip", "pipx", "uv":
		var d struct {
			Info struct {
				Summary  string
				HomePage string            `json:"home_page"`
				URLs     map[string]string `json:"project_urls"`
			}
		}
		err := get(ctx, hosts.pip+url.PathEscape(name)+"/json", &d)
		urls := map[string]string{}
		for label, link := range d.Info.URLs {
			urls[strings.ToLower(label)] = link
		}
		return about(d.Info.Summary, urls["repository"], urls["source"], urls["source code"], urls["code"], urls["github"], urls["homepage"], d.Info.HomePage), err
	}
	return About{}, nil
}

var short = regexp.MustCompile(`^(?:github:)?([\w.-]+/[\w.-]+)$`)

// about takes the first link to a repository, or the last one that is a page.
func about(line string, links ...string) About {
	a := About{Line: strings.Join(strings.Fields(line), " ")}
	for _, link := range links {
		link = strings.TrimSpace(link)
		if m := short.FindStringSubmatch(link); m != nil {
			link = "https://github.com/" + m[1]
		}
		link = strings.TrimPrefix(link, "git+")
		for _, old := range []string{"git://", "ssh://git@", "git@"} {
			if rest, ok := strings.CutPrefix(link, old); ok {
				link = "https://" + strings.Replace(rest, ":", "/", 1)
			}
		}
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
			continue
		}
		switch strings.TrimPrefix(u.Host, "www.") {
		case "github.com", "gitlab.com", "codeberg.org":
			a.Home = strings.TrimSuffix(link, ".git")
			return a
		}
		a.Home = link
	}
	return a
}

func get(ctx context.Context, address string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Ryostore (+https://github.com/Ryoku-dev)")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the registry answered %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(into)
}
