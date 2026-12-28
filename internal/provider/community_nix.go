package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

type communityNixProfile struct{ commandBackend }

type communityProfileEntry struct {
	Active      bool   `json:"active"`
	AttrPath    string `json:"attrPath"`
	OriginalURL string `json:"originalUrl"`
	URL         string `json:"url"`
}

func communityProfileMatch(data []byte, v model.Variant) (string, communityProfileEntry, error) {
	var doc struct {
		Elements map[string]communityProfileEntry `json:"elements"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", communityProfileEntry{}, err
	}
	var name string
	var found communityProfileEntry
	for key, entry := range doc.Elements {
		ref, _, _ := strings.Cut(entry.OriginalURL, "?")
		if !entry.Active || !strings.EqualFold(ref, v.FlakeRef) {
			continue
		}
		attr := strings.Split(entry.AttrPath, ".")
		if len(attr) != 3 || attr[0] != "packages" || (attr[2] != v.Package && !(v.Package == "tendril" && attr[2] == "default")) {
			continue
		}
		if name != "" {
			return "", communityProfileEntry{}, fmt.Errorf(i18n.T("multiple active installations of %s; manage duplicate entries with nix profile"), v.ProfileName)
		}
		name, found = key, entry
	}
	return name, found, nil
}

func readCommunityProfile(ctx context.Context, v model.Variant) (string, communityProfileEntry, error) {
	data, err := exec.CommandContext(ctx, "nix", nixArgs("profile", "list", "--json")...).Output()
	if err != nil {
		return "", communityProfileEntry{}, err
	}
	return communityProfileMatch(data, v)
}

func (b communityNixProfile) Installed(ctx context.Context, v model.Variant) bool {
	if v.Channel != "community" {
		return b.commandBackend.Installed(ctx, v)
	}
	name, _, err := readCommunityProfile(ctx, v)
	return err == nil && name != ""
}

func (b communityNixProfile) Queried(ctx context.Context, v model.Variant) (bool, error) {
	if v.Channel != "community" {
		return b.commandBackend.Queried(ctx, v)
	}
	name, _, err := readCommunityProfile(ctx, v)
	return err == nil && name != "", err
}

func (b communityNixProfile) Plan(app model.Application, distro model.Distro, v model.Variant, op Operation) (Plan, error) {
	plan, err := b.commandBackend.Plan(app, distro, v, op)
	if err != nil || v.Channel != "community" {
		return plan, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	name, _, err := readCommunityProfile(ctx, v)
	if err != nil {
		return Plan{}, fmt.Errorf("verify installed flake: %w", err)
	}
	if op == Install {
		if name != "" {
			return Plan{}, fmt.Errorf(i18n.T("%s is already installed in your Nix profile"), app.Name)
		}
		plan.Warnings = append(plan.Warnings, i18n.T("This independent application is built from its upstream GitHub flake, not a Ryoku-maintained package."))
		return plan, nil
	}
	if name == "" {
		return Plan{}, fmt.Errorf(i18n.T("no matching upstream Nix profile entry for %s"), app.Name)
	}
	plan.Steps[0].Args[len(plan.Steps[0].Args)-1] = name
	return plan, nil
}

func (b communityNixProfile) UpdateAvailable(ctx context.Context, v model.Variant) bool {
	if v.Channel != "community" {
		return b.commandBackend.UpdateAvailable(ctx, v)
	}
	name, entry, err := readCommunityProfile(ctx, v)
	if err != nil || name == "" {
		return false
	}
	locked, _, _ := strings.Cut(entry.URL, "?")
	current := strings.TrimPrefix(locked, v.FlakeRef+"/")
	if len(current) != 40 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "nix", nixArgs("flake", "metadata", "--json", "--refresh", v.FlakeRef)...).Output()
	if err != nil {
		return false
	}
	var meta struct {
		Locked struct {
			Rev string `json:"rev"`
		} `json:"locked"`
	}
	return json.Unmarshal(data, &meta) == nil && len(meta.Locked.Rev) == 40 && meta.Locked.Rev != current
}
