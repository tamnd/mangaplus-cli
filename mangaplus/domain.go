package mangaplus

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes mangaplus as a kit Domain.
//
// A multi-domain host enables this driver with:
//
//	import _ "github.com/tamnd/mangaplus-cli/mangaplus"
func init() { kit.Register(Domain{}) }

// Domain is the MangaPlus driver.
type Domain struct{}

// Info describes the scheme and identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme:  "mangaplus",
		Aliases: []string{"mplus"},
		Hosts:   []string{"mangaplus.shueisha.co.jp", Host},
		Identity: kit.Identity{
			Binary: "mplus",
			Short:  "Browse Manga Plus official manga titles",
			Long: `mplus turns mangaplus.shueisha.co.jp into a fast, scriptable command line.

Browse the official Manga Plus catalog by Shueisha, search titles, and fetch
chapter lists for One Piece, Jujutsu Kaisen, and hundreds more.

Quick start:
  mplus list --lang en -n 20          English titles
  mplus search "one piece"            search by title
  mplus manga 100020                  One Piece detail
  mplus chapters 100020 -n 10         first 10 chapters

Note: requests from datacenter/VPS IPs may be blocked by the API.`,
			Site: "mangaplus.shueisha.co.jp",
			Repo: "https://github.com/tamnd/mangaplus-cli",
		},
	}
}

// Register installs the client factory and all operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "list",
		Group:   "browse",
		List:    true,
		Summary: "List all available manga titles",
	}, listOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "browse",
		List:    true,
		Summary: "Search manga titles by name or author",
		Args: []kit.Arg{
			{Name: "query", Help: "search query (title or author)"},
		},
	}, searchOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "manga",
		Group:   "browse",
		Single:  true,
		Summary: "Fetch manga title detail by ID",
		Args: []kit.Arg{
			{Name: "title-id", Help: "numeric MangaPlus title ID"},
		},
	}, mangaOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "chapters",
		Group:   "browse",
		List:    true,
		Summary: "List chapters for a manga title",
		Args: []kit.Arg{
			{Name: "title-id", Help: "numeric MangaPlus title ID"},
		},
	}, chaptersOp)
}

// newClient builds a *Client from the kit-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// ---- input structs ----

type listInput struct {
	Lang   string  `kit:"flag" help:"language filter: en, es, fr, id, pt, ru, th, de, vi"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type searchInput struct {
	Query  string  `kit:"arg"  help:"search query (title or author)"`
	Lang   string  `kit:"flag" help:"language filter: en, es, fr, id, pt, ru, th, de, vi"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type mangaInput struct {
	TitleID string  `kit:"arg"    help:"numeric MangaPlus title ID"`
	Client  *Client `kit:"inject"`
}

type chaptersInput struct {
	TitleID string  `kit:"arg"    help:"numeric MangaPlus title ID"`
	Limit   int     `kit:"flag,inherit" help:"max chapters"`
	Client  *Client `kit:"inject"`
}

// ---- handlers ----

func listOp(ctx context.Context, in listInput, emit func(*Title) error) error {
	if in.Lang != "" && langToAPI(in.Lang) == "" {
		return errs.Usage("unknown language %q; use en, es, fr, id, pt, ru, th, de, vi", in.Lang)
	}
	titles, err := in.Client.ListAll(ctx)
	if err != nil {
		return mapErr(err)
	}
	filtered := FilterTitles(titles, "", in.Lang)
	if len(filtered) == 0 {
		return errs.NotFound("no titles found")
	}
	if in.Limit > 0 && in.Limit < len(filtered) {
		filtered = filtered[:in.Limit]
	}
	for i := range filtered {
		if err := emit(&filtered[i]); err != nil {
			return err
		}
	}
	return nil
}

func searchOp(ctx context.Context, in searchInput, emit func(*Title) error) error {
	if in.Lang != "" && langToAPI(in.Lang) == "" {
		return errs.Usage("unknown language %q; use en, es, fr, id, pt, ru, th, de, vi", in.Lang)
	}
	titles, err := in.Client.ListAll(ctx)
	if err != nil {
		return mapErr(err)
	}
	results := FilterTitles(titles, in.Query, in.Lang)
	if len(results) == 0 {
		return errs.NotFound("no results for %q", in.Query)
	}
	if in.Limit > 0 && in.Limit < len(results) {
		results = results[:in.Limit]
	}
	for i := range results {
		if err := emit(&results[i]); err != nil {
			return err
		}
	}
	return nil
}

func mangaOp(ctx context.Context, in mangaInput, emit func(*TitleDetail) error) error {
	id, err := parseTitleID(in.TitleID)
	if err != nil {
		return err
	}
	detail, err := in.Client.GetDetail(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	return emit(detail)
}

func chaptersOp(ctx context.Context, in chaptersInput, emit func(*Chapter) error) error {
	id, err := parseTitleID(in.TitleID)
	if err != nil {
		return err
	}
	chapters, err := in.Client.GetChapters(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if len(chapters) == 0 {
		return errs.NotFound("no chapters found for title %d", id)
	}
	limit := in.Limit
	if limit > 0 && limit < len(chapters) {
		chapters = chapters[:limit]
	}
	for i := range chapters {
		if err := emit(&chapters[i]); err != nil {
			return err
		}
	}
	return nil
}

func parseTitleID(s string) (int, error) {
	s = strings.TrimSpace(s)
	id, err := strconv.Atoi(s)
	if err != nil {
		return 0, errs.Usage("title ID must be a number, got %q", s)
	}
	return id, nil
}

// mapErr converts library errors into kit error kinds.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case err == ErrNotFound:
		return errs.NotFound("%s", err.Error())
	case err == ErrBanned:
		return fmt.Errorf("%w", err)
	default:
		return err
	}
}
