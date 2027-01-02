package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/portable"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

type Installed struct {
	App          model.Application
	VariantIndex int
}

type Update struct {
	Installed
}

type availabilityState struct {
	available bool
	checkedAt time.Time
}

type Service struct {
	Catalog      *catalog.Catalog
	Backends     map[model.ProviderKind]provider.Backend
	Runner       provider.Runner
	mu           sync.RWMutex
	cache        map[string]map[int]bool
	availability map[string]availabilityState
	blind        map[string]bool // apps whose Nix question came back without an answer
}

func New(c *catalog.Catalog) *Service {
	return &Service{
		Catalog: c, Backends: provider.Registry(), Runner: provider.ExecRunner{},
		cache: map[string]map[int]bool{}, availability: map[string]availabilityState{},
		blind: map[string]bool{},
	}
}

const availabilityTTL = 5 * time.Second

func (s *Service) cachedAvailability(key string, check func() bool) bool {
	now := time.Now()
	s.mu.RLock()
	state, ok := s.availability[key]
	s.mu.RUnlock()
	if ok && now.Sub(state.checkedAt) < availabilityTTL {
		return state.available
	}
	available := check()
	s.mu.Lock()
	s.availability[key] = availabilityState{available: available, checkedAt: now}
	s.mu.Unlock()
	return available
}

func (s *Service) Backend(kind model.ProviderKind) (provider.Backend, bool) {
	backend, ok := s.Backends[kind]
	if !ok {
		return nil, false
	}
	available := s.cachedAvailability("backend:"+string(kind), backend.Available)
	return backend, available
}

func (s *Service) VariantAvailable(distro model.Distro, variant model.Variant) bool {
	backend, ok := s.Backend(variant.Kind)
	if !ok {
		return false
	}
	if checker, ok := backend.(provider.DistroAvailability); ok {
		key := "distro:" + string(variant.Kind) + ":" + string(distro)
		if !s.cachedAvailability(key, func() bool { return checker.AvailableFor(distro) }) {
			return false
		}
	}
	if checker, ok := backend.(provider.VariantAvailability); ok {
		return checker.AvailableVariant(variant)
	}
	return true
}

func (s *Service) Plan(app model.Application, distro model.Distro, variantIndex int, op provider.Operation) (provider.Plan, error) {
	variants := app.Variants[distro]
	if variantIndex < 0 || variantIndex >= len(variants) {
		return provider.Plan{}, fmt.Errorf("invalid provider selection")
	}
	variant := variants[variantIndex]
	if variant.Blocked != "" && op != provider.Remove {
		return provider.Plan{}, errors.New(variant.Blocked)
	}
	backend, ok := s.Backend(variant.Kind)
	if !ok || !s.VariantAvailable(distro, variant) {
		return provider.Plan{}, fmt.Errorf(i18n.T("%s is not available on this system"), variant.Kind.DisplayName())
	}
	return backend.Plan(app, distro, variant, op)
}

func (s *Service) Execute(ctx context.Context, plan provider.Plan) (string, error) {
	if catalog.CommunityVariant(plan.Variant) {
		backend, ok := s.Backend(plan.Variant.Kind)
		if !ok {
			return "", errors.New(i18n.T("Nix is no longer available"))
		}
		app, ok := s.Catalog.App(plan.AppID)
		if !ok {
			return "", errors.New(i18n.T("community listing is no longer available"))
		}
		// Revalidate the source and selector before changing the profile.
		fresh, err := backend.Plan(app, plan.Distro, plan.Variant, plan.Operation)
		if err != nil {
			return "", err
		}
		plan = fresh
	}
	// a dnf removal here runs with -y and would take the others along unseen, so it is
	// weighed first, before any step can ask for a password.
	if plan.Variant.Kind == model.ProviderDNF && plan.Operation == provider.Remove {
		var log strings.Builder
		if err := provider.CheckRemoval(ctx, plan.Variant.Package, func(line string) {
			fmt.Fprintln(&log, line) // the line comes with a refusal, never before one
		}); err != nil {
			return log.String(), err
		}
	}
	// Only verify the selected Ryoku product. Never scan an installed app list.
	name, official := strings.CutPrefix(plan.AppID, "ryoku:")
	mayCount := official && plan.Operation == provider.Install && plan.Variant.Official && plan.Variant.Package == name &&
		!catalog.CommunityVariant(plan.Variant) && installcounts.Product("apps/"+name) &&
		installcounts.Enabled() && len(plan.Steps) > 0
	count := false
	if mayCount {
		// A second package variant or local installation can already supply
		// this application even if the selected package is absent.
		_, lookupErr := exec.LookPath(name)
		if b, ok := s.Backend(plan.Variant.Kind); ok && errors.Is(lookupErr, exec.ErrNotFound) && !b.Installed(ctx, plan.Variant) && ctx.Err() == nil {
			count = true
		}
	}
	out, err := provider.Execute(ctx, s.Runner, plan)
	there, couldTell := false, false
	if b, ok := s.Backend(plan.Variant.Kind); ok && ctx.Err() == nil {
		there, couldTell = b.Installed(ctx, plan.Variant), true
	}
	// an exit 0 alone is never believed after an install: the package must be there
	if err == nil && ctx.Err() == nil && couldTell && !there && plan.Operation == provider.Install {
		err = provider.NotInstalled(plan.Variant.Package)
	}
	if err == nil && plan.Operation == provider.Remove {
		// gone: only the check that follows says what is left
		s.mu.Lock()
		delete(s.cache, plan.AppID)
		s.mu.Unlock()
	}
	if count && err == nil && there && ctx.Err() == nil {
		installcounts.Record("apps", name)
	}
	return out, err
}

func (s *Service) DetectInstalled(ctx context.Context, app model.Application, distro model.Distro) (Installed, bool) {
	return s.detect(ctx, app, distro, nil)
}

// detect does not ask about a Flatpak that is neither in the list nor known from before.
// The list may be older than an install or a removal, so anything else is asked about.
func (s *Service) detect(ctx context.Context, app model.Application, distro model.Distro, flatpaks []string) (Installed, bool) {
	variants := app.Variants[distro]
	nix := -1
	for i, variant := range variants {
		if variant.Kind == model.ProviderNixProfile {
			nix = i
			break
		}
	}
	installed := make(map[int]bool)
	answered := make(map[int]bool)
	first := -1
	for i, variant := range variants {
		if ctx.Err() != nil {
			break
		}
		backend, ok := s.Backend(variant.Kind)
		if !ok || !s.VariantAvailable(distro, variant) {
			continue
		}
		there := false
		if variant.Kind != model.ProviderFlatpak || flatpaks == nil ||
			slices.Contains(flatpaks, variant.Package) || s.VariantInstalled(app.ID, i) {
			var err error
			if there, err = question(ctx, backend, variant); err != nil {
				continue
			}
		}
		answered[i] = true
		if there {
			installed[i] = true
			if first == -1 {
				first = i
			}
		}
	}
	// a Nix worth asking that never answered leaves the store unable to say, and what an
	// earlier answer found stays found: silence about a source is not news about it
	blind := nix >= 0 && !answered[nix] && s.VariantAvailable(distro, variants[nix])
	s.mu.Lock()
	s.blind[app.ID] = blind
	if blind && !installed[nix] && s.cache[app.ID][nix] {
		installed[nix] = true
		if first == -1 || nix < first {
			first = nix
		}
	}
	if len(installed) == 0 {
		delete(s.cache, app.ID)
	} else {
		s.cache[app.ID] = installed
	}
	s.mu.Unlock()
	if first == -1 {
		return Installed{}, false
	}
	return Installed{App: app, VariantIndex: first}, true
}

// question asks a backend what it holds, and keeps the failure of the ones that can say
// they could not tell.
func question(ctx context.Context, backend provider.Backend, v model.Variant) (bool, error) {
	if q, ok := backend.(provider.Querier); ok {
		return q.Queried(ctx, v)
	}
	return backend.Installed(ctx, v), nil
}

// NixUnknown says the last check of this application never heard from the Nix profile, or
// that there was no check yet, so what Nix holds of it is not known.
func (s *Service) NixUnknown(appID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	blind, asked := s.blind[appID]
	return blind || !asked
}

// listWait is how long a scan waits for its first list of Flatpaks before it asks about
// each app instead. Tests shorten it.
var listWait = 5 * time.Second

func (s *Service) ScanInstalled(ctx context.Context, distro model.Distro) []Installed {
	apps := s.Catalog.CuratedSearch(distro, "", "")
	out := make([]Installed, 0)
	seen := map[string]bool{}
	listCtx, cancel := context.WithTimeout(ctx, listWait)
	flatpaks := listFlatpaks(listCtx)
	cancel()
	for _, app := range apps {
		if ctx.Err() != nil {
			break
		}
		s.detect(ctx, app, distro, flatpaks)
		for _, index := range s.InstalledVariants(app.ID) {
			key := fmt.Sprintf("%s:%d", app.ID, index)
			seen[key] = true
			out = append(out, Installed{App: app, VariantIndex: index})
		}
	}
	for _, item := range s.scanNixProfileInstalled(ctx, distro) {
		key := fmt.Sprintf("%s:%d", item.App.ID, item.VariantIndex)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	for _, item := range s.scanFlatpakInstalled(listFlatpaks(ctx), distro) {
		key := fmt.Sprintf("%s:%d", item.App.ID, item.VariantIndex)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	for _, item := range s.scanPortableInstalled(distro) {
		key := fmt.Sprintf("%s:%d", item.App.ID, item.VariantIndex)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}

func (s *Service) scanPortableInstalled(distro model.Distro) []Installed {
	manifests, err := portable.ListManifests()
	if err != nil {
		return nil
	}
	out := make([]Installed, 0, len(manifests))
	for _, manifest := range manifests {
		kind := model.ProviderAppImage
		if manifest.Kind == "archive" {
			kind = model.ProviderUpstream
		}
		app, index, ok := s.Catalog.FindProvider(distro, kind, manifest.ID)
		if !ok {
			continue
		}
		s.mu.Lock()
		if s.cache[app.ID] == nil {
			s.cache[app.ID] = map[int]bool{}
		}
		s.cache[app.ID][index] = true
		s.mu.Unlock()
		out = append(out, Installed{App: app, VariantIndex: index})
	}
	return out
}

func (s *Service) scanNixProfileInstalled(ctx context.Context, distro model.Distro) []Installed {
	out, err := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "profile", "list", "--json").Output()
	if err != nil {
		return nil
	}
	var document struct {
		Elements map[string]struct {
			Active      bool   `json:"active"`
			AttrPath    string `json:"attrPath"`
			OriginalURL string `json:"originalUrl"`
		} `json:"elements"`
	}
	if json.Unmarshal(out, &document) != nil || document.Elements == nil {
		return nil
	}
	installed := make([]Installed, 0, len(document.Elements))
	for name, element := range document.Elements {
		if !element.Active {
			continue
		}
		if catalog.CommunityProfileSource(element.OriginalURL) {
			// Curated community packages are detected by source, not by generic attribute names.
			continue
		}
		packageID := normalizeNixAttr(element.AttrPath)
		app, index, ok := s.Catalog.FindProvider(distro, model.ProviderNixProfile, packageID)
		if !ok {
			app, index, ok = s.Catalog.FindProvider(distro, model.ProviderNixProfile, name)
		}
		if !ok {
			continue
		}
		s.mu.Lock()
		if s.cache[app.ID] == nil {
			s.cache[app.ID] = map[int]bool{}
		}
		s.cache[app.ID][index] = true
		s.mu.Unlock()
		installed = append(installed, Installed{App: app, VariantIndex: index})
	}
	return installed
}

func normalizeNixAttr(value string) string {
	value = strings.TrimSpace(value)
	parts := strings.Split(value, ".")
	if len(parts) >= 3 && (parts[0] == "legacyPackages" || parts[0] == "packages") {
		return strings.Join(parts[2:], ".")
	}
	return value
}

// listFlatpaks names every Flatpak here, the person's own and the system's, or is
// nil when Flatpak gave no answer.
func listFlatpaks(ctx context.Context) []string {
	out, err := exec.CommandContext(ctx, "flatpak", "list", "--app", "--columns=application").Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out)) // an id has no spaces
}

func (s *Service) scanFlatpakInstalled(flatpaks []string, distro model.Distro) []Installed {
	seen := map[string]bool{}
	installed := make([]Installed, 0)
	for _, packageID := range flatpaks {
		if seen[packageID] {
			continue
		}
		seen[packageID] = true
		app, index, ok := s.Catalog.FindProvider(distro, model.ProviderFlatpak, packageID)
		if !ok {
			continue
		}
		s.mu.Lock()
		if s.cache[app.ID] == nil {
			s.cache[app.ID] = map[int]bool{}
		}
		s.cache[app.ID][index] = true
		s.mu.Unlock()
		installed = append(installed, Installed{App: app, VariantIndex: index})
	}
	return installed
}

func (s *Service) ScanUpdates(ctx context.Context, distro model.Distro, installed []Installed) []Update {
	out := make([]Update, 0)
	for _, item := range installed {
		if ctx.Err() != nil {
			break
		}
		variants := item.App.Variants[distro]
		if item.VariantIndex < 0 || item.VariantIndex >= len(variants) {
			continue
		}
		variant := variants[item.VariantIndex]
		backend, ok := s.Backend(variant.Kind)
		if !ok || variant.Blocked != "" {
			continue
		}
		checker, ok := backend.(provider.UpdateChecker)
		if ok && checker.UpdateAvailable(ctx, variant) {
			out = append(out, Update{Installed: item})
		}
	}
	return out
}

func (s *Service) VariantInstalled(appID string, variantIndex int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache[appID][variantIndex]
}

func (s *Service) InstalledVariants(appID string) []int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	variants := s.cache[appID]
	out := make([]int, 0, len(variants))
	for index := range variants {
		out = append(out, index)
	}
	sort.Ints(out)
	return out
}

func (s *Service) CachedInstalled(appID string) (Installed, bool) {
	app, ok := s.Catalog.App(appID)
	if !ok {
		return Installed{}, false
	}
	indexes := s.InstalledVariants(appID)
	if len(indexes) == 0 {
		return Installed{}, false
	}
	return Installed{App: app, VariantIndex: indexes[0]}, true
}
