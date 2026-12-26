package engine

import (
	"strings"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/store"
)

// What a person sets on an account (the name mail goes out under, the signature, the color, the provider settings, each identity's name,
// reply-to, signature and default) lives in mail.db with the account. Signing in again, adding the same address again, an upgrade and an
// identity refresh from the server all keep it; none of them starts the account over from the server's name and an empty signature.

// recoveredKey marks an account whose settings were filled in from an older record of the same address, so it is done once and a later
// edit is never undone.
const recoveredKey = "recovered_from"

// carryUserSettings returns in with everything the person set on prev kept: a name, signature or color the caller did not give is prev's,
// and the provider settings are prev's with the caller's keys on top.
func carryUserSettings(prev, in mailtypes.Account) mailtypes.Account {
	out := in
	out.ID = prev.ID
	if out.Name == "" {
		out.Name = prev.Name
	}
	if out.Signature == "" {
		out.Signature = prev.Signature
	}
	if out.Color == "" {
		out.Color = prev.Color
	}
	set := map[string]string{}
	for k, v := range prev.Settings {
		set[k] = v
	}
	for k, v := range in.Settings {
		set[k] = v
	}
	out.Settings = set
	return out
}

// sameAddress finds the account this program already keeps for a's kind and address.
func (e *Engine) sameAddress(a mailtypes.Account) (mailtypes.Account, bool) {
	if a.Email == "" {
		return mailtypes.Account{}, false
	}
	all, _ := e.St.Accounts()
	var found mailtypes.Account
	for _, x := range all {
		if x.Kind == a.Kind && strings.EqualFold(x.Email, a.Email) && (found.ID == "" || x.ID == a.ID) {
			found = x
		}
	}
	return found, found.ID != ""
}

// fillFrom copies what the person set on old onto cur: its name, signature, color, provider settings cur lacks, and every identity cur
// lacks, with the name, reply-to, signature and default of the ones both have. It returns whether anything changed.
func fillFrom(st *store.Store, cur, old mailtypes.Account, oldIdents []mailtypes.Identity) (mailtypes.Account, bool, error) {
	changed := false
	if old.Name != "" && old.Name != cur.Name {
		cur.Name, changed = old.Name, true
	}
	if old.Signature != "" && old.Signature != cur.Signature {
		cur.Signature, changed = old.Signature, true
	}
	if old.Color != "" && old.Color != cur.Color {
		cur.Color, changed = old.Color, true
	}
	if cur.Settings == nil {
		cur.Settings = map[string]string{}
	}
	for k, v := range old.Settings {
		if _, ok := cur.Settings[k]; !ok && k != recoveredKey {
			cur.Settings[k], changed = v, true
		}
	}
	have, err := st.Identities(cur.ID)
	if err != nil {
		return cur, changed, err
	}
	byEmail := map[string]mailtypes.Identity{}
	for _, h := range have {
		byEmail[strings.ToLower(h.Email)] = h
	}
	for _, oi := range oldIdents {
		if h, ok := byEmail[strings.ToLower(oi.Email)]; ok {
			n := h
			if oi.Name != "" {
				n.Name = oi.Name
			}
			if oi.ReplyTo != "" {
				n.ReplyTo = oi.ReplyTo
			}
			if oi.Signature != "" {
				n.Signature = oi.Signature
			}
			n.Default = oi.Default || h.Default && !hasDefault(oldIdents)
			if n != h {
				if _, err := st.PutIdentity(n); err != nil {
					return cur, changed, err
				}
				changed = true
			}
			continue
		}
		oi.ID, oi.AccountID = "", cur.ID
		if _, err := st.PutIdentity(oi); err != nil {
			return cur, changed, err
		}
		changed = true
	}
	return cur, changed, nil
}

func hasDefault(ids []mailtypes.Identity) bool {
	for _, i := range ids {
		if i.Default {
			return true
		}
	}
	return false
}

// RecoverSettings finds an address kept twice in this store, where the older record no longer has a working sign-in (the record a person
// left behind when they added the address again), and gives the account that works the name, signature, color, settings and identities the
// person had set on the old one. It runs once per account (the account is marked), so a later edit is kept. It never removes the old record
// or its mail. It returns how many accounts it filled in.
func (e *Engine) RecoverSettings() int {
	all, err := e.St.Accounts()
	if err != nil {
		return 0
	}
	n := 0
	for _, cur := range all {
		if cur.Settings[recoveredKey] != "" {
			continue
		}
		if !e.hasSecret(cur.ID) || cur.NeedsSignIn {
			continue
		}
		var from mailtypes.Account
		for _, old := range all {
			if old.ID != cur.ID && old.Kind == cur.Kind && strings.EqualFold(old.Email, cur.Email) && rowBefore(all, old.ID, cur.ID) &&
				(old.NeedsSignIn || !e.hasSecret(old.ID)) {
				from = old
			}
		}
		if from.ID == "" {
			continue
		}
		ids, _ := e.St.Identities(from.ID)
		upd, changed, err := fillFrom(e.St, cur, from, ids)
		if err != nil {
			continue
		}
		if upd.Settings == nil {
			upd.Settings = map[string]string{}
		}
		upd.Settings[recoveredKey] = from.ID
		if err := e.St.PutAccount(upd); err != nil {
			continue
		}
		if changed {
			n++
		}
	}
	return n
}

func (e *Engine) hasSecret(id string) bool {
	b, err := e.Sec.Get(id)
	return err == nil && len(b) > 0
}

// rowBefore reports whether account a was saved before account b (the list is in the order they were saved).
func rowBefore(all []mailtypes.Account, a, b string) bool {
	for _, x := range all {
		if x.ID == a {
			return true
		}
		if x.ID == b {
			return false
		}
	}
	return false
}
