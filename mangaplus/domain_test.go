package mangaplus_test

import (
	"testing"

	"github.com/tamnd/mangaplus-cli/mangaplus"
)

func TestDomainInfo(t *testing.T) {
	info := mangaplus.Domain{}.Info()
	if info.Scheme != "mangaplus" {
		t.Errorf("Scheme = %q, want mangaplus", info.Scheme)
	}
	found := false
	for _, h := range info.Hosts {
		if h == "mangaplus.shueisha.co.jp" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Hosts %v does not contain mangaplus.shueisha.co.jp", info.Hosts)
	}
	if info.Identity.Binary != "mplus" {
		t.Errorf("Identity.Binary = %q, want mplus", info.Identity.Binary)
	}
	if info.Identity.Short == "" {
		t.Error("Identity.Short is empty")
	}
}

func TestDomainAliases(t *testing.T) {
	info := mangaplus.Domain{}.Info()
	found := false
	for _, a := range info.Aliases {
		if a == "mplus" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Aliases %v does not contain mplus", info.Aliases)
	}
}
