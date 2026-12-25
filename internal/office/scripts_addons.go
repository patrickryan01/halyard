package office

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/office/scripting"
)

// Add-ons on this computer are the person's own: they publish a script project as an add-on, install it, and its menus, its onOpen and the functions it
// defines are there in every sheet or document of the kinds it runs in, with the scopes they chose. It runs in a runtime of its own with a small store of
// its own, apart from the file's own project.

func kindRunsIn(kind string) string {
	if kind == KindSheet {
		return "sheet"
	}
	return "document"
}

func runsInValid(rs []string) bool {
	if len(rs) == 0 {
		return false
	}
	for _, r := range rs {
		if r != "sheet" && r != "document" {
			return false
		}
	}
	return true
}

// addonView is an add-on as the list shows it: a copy without the add-on's own store.
func addonView(a *addon) *addon {
	c := *a
	c.KV = nil
	return &c
}

func (v *scriptSvc) addons() []*addon {
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	out := []*addon{}
	for _, a := range v.st.addon.Addons {
		out = append(out, addonView(a))
	}
	return out
}

// publish makes an add-on of a project's files, or a new version of the one with that name.
func (v *scriptSvc) publish(d *Doc, name, desc string, runsIn, scopes []string) (*addon, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 || len(desc) > 500 || !runsInValid(runsIn) {
		return nil, fmt.Errorf("%w: an add-on has a name, a description and where it runs", errScriptBad)
	}
	for _, sc := range scopes {
		if !localScope(sc) {
			return nil, fmt.Errorf("%w: %q is not a scope here", errScriptBad, sc)
		}
	}
	key, path := v.pathOf(d)
	p, ok := v.st.project(key, path)
	if !ok {
		return nil, errScriptNone
	}
	if err := validFiles(p.Files); err != nil {
		return nil, err
	}
	if scopes == nil {
		scopes = []string{}
	}
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	for _, a := range v.st.addon.Addons {
		if strings.EqualFold(a.Name, name) {
			a.Description, a.RunsIn, a.Scopes, a.Files = desc, runsIn, scopes, append([]scripting.File(nil), p.Files...)
			a.Version++
			a.UpdatedAt, a.Withdrawn = time.Now().UTC(), false
			v.st.saveAddonsLocked()
			return addonView(a), nil
		}
	}
	a := &addon{ID: newID(), Name: name, Description: desc, Version: 1, RunsIn: runsIn, Scopes: scopes, UpdatedAt: time.Now().UTC(), Files: append([]scripting.File(nil), p.Files...)}
	v.st.addon.Addons = append(v.st.addon.Addons, a)
	v.st.saveAddonsLocked()
	return addonView(a), nil
}

func (v *scriptSvc) withdraw(id string) error {
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	for _, a := range v.st.addon.Addons {
		if a.ID == id && !a.Withdrawn {
			a.Withdrawn = true
			v.st.saveAddonsLocked()
			return nil
		}
	}
	return errScriptNone
}

func (v *scriptSvc) install(id string, scopes, hosts []string) (*addon, error) {
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	for _, a := range v.st.addon.Addons {
		if a.ID != id || a.Withdrawn {
			continue
		}
		declared := setOf(a.Scopes)
		if scopes == nil {
			scopes = []string{}
		}
		for _, sc := range scopes {
			if !declared[sc] {
				return nil, fmt.Errorf("%w: this add-on does not ask for %q", errScriptBad, sc)
			}
		}
		a.Installed, a.Granted, a.Hosts = true, scopes, cleanHosts(hosts)
		v.st.saveAddonsLocked()
		return addonView(a), nil
	}
	return nil, errScriptNone
}

func (v *scriptSvc) uninstall(id string) error {
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	for _, a := range v.st.addon.Addons {
		if a.ID == id && a.Installed {
			a.Installed, a.Granted, a.Hosts = false, nil, nil
			v.st.saveAddonsLocked()
			return nil
		}
	}
	return errScriptNone
}

// installedFor lists the installed, current add-ons that run in this kind of file.
func (v *scriptSvc) installedFor(d *Doc) []*addon {
	d.mu.Lock()
	kind := d.Kind
	d.mu.Unlock()
	if kind != KindSheet && kind != KindDoc {
		return nil
	}
	want := kindRunsIn(kind)
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	var out []*addon
	for _, a := range v.st.addon.Addons {
		if !a.Installed || a.Withdrawn {
			continue
		}
		for _, r := range a.RunsIn {
			if r == want {
				out = append(out, addonView(a))
				break
			}
		}
	}
	return out
}

func (v *scriptSvc) addonByID(d *Doc, id string) *addon {
	for _, a := range v.installedFor(d) {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// runAddon runs a function of an installed add-on, with the scopes the person chose for it.
func (v *scriptSvc) runAddon(ctx context.Context, d *Doc, ad *addon, in runIn) (*scriptOutcome, error) {
	key, path := v.pathOf(d)
	granted := setOf(ad.Granted)
	allowed := granted
	if in.Simple {
		allowed = map[string]bool{}
		for _, sc := range []string{scripting.ScopeDocRead, scripting.ScopeDocWrite, scripting.ScopeUI} {
			if granted[sc] {
				allowed[sc] = true
			}
		}
	}
	h, err := v.host(d, key, path, "addon:"+ad.ID, in.Tab, in.Selection, ad.Hosts)
	if err != nil {
		return nil, err
	}
	lim := limitsFor(in.Source)
	res := scripting.Run(ctx, scripting.Request{Files: ad.Files, Function: in.Function, Args: in.Args, Granted: allowed, Host: h, Limits: lim})
	out := &scriptOutcome{Result: res}
	if res.Err == nil {
		n, cerr := h.Commit()
		out.Applied = n
		if cerr != nil {
			out.Err = &scripting.RunError{Kind: scripting.ErrKindScript, Message: "the file could not take the add-on's changes: " + cerr.Error()}
		}
	}
	out.Granted = sortedKeys(granted)
	return out, nil
}
