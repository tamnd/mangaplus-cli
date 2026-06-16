package mangaplus_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/mangaplus-cli/mangaplus"
)

func TestDefaultConfig(t *testing.T) {
	cfg := mangaplus.DefaultConfig()
	if cfg.BaseURL == "" {
		t.Error("BaseURL is empty")
	}
	if cfg.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
	if cfg.Rate <= 0 {
		t.Errorf("Rate = %v, want > 0", cfg.Rate)
	}
	if cfg.Retries <= 0 {
		t.Errorf("Retries = %d, want > 0", cfg.Retries)
	}
	if cfg.Timeout <= 0 {
		t.Errorf("Timeout = %v, want > 0", cfg.Timeout)
	}
}

func TestNewClientNotNil(t *testing.T) {
	c := mangaplus.NewClient(mangaplus.DefaultConfig())
	if c == nil {
		t.Fatal("NewClient returned nil")
	}
}

func TestHostConstant(t *testing.T) {
	if mangaplus.Host != "jumpg-webapi.tokyo-cdn.com" {
		t.Errorf("Host = %q, want jumpg-webapi.tokyo-cdn.com", mangaplus.Host)
	}
}

func TestErrNotFound(t *testing.T) {
	if mangaplus.ErrNotFound == nil {
		t.Error("ErrNotFound is nil")
	}
	if mangaplus.ErrNotFound.Error() == "" {
		t.Error("ErrNotFound has empty message")
	}
}

func TestErrBanned(t *testing.T) {
	if mangaplus.ErrBanned == nil {
		t.Error("ErrBanned is nil")
	}
}

func TestListAllOK(t *testing.T) {
	resp := allV2Response([]titleEntry{
		{ID: 100020, Name: "One Piece", Author: "Eiichiro Oda", Language: "ENGLISH"},
		{ID: 100021, Name: "Naruto", Author: "Masashi Kishimoto", Language: "ENGLISH"},
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request has no User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	titles, err := c.ListAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(titles) != 2 {
		t.Fatalf("len(titles) = %d, want 2", len(titles))
	}
	if titles[0].TitleID != 100020 {
		t.Errorf("TitleID = %d, want 100020", titles[0].TitleID)
	}
	if titles[0].Name != "One Piece" {
		t.Errorf("Name = %q, want One Piece", titles[0].Name)
	}
	if titles[0].Language != "ENGLISH" {
		t.Errorf("Language = %q, want ENGLISH", titles[0].Language)
	}
}

func TestListAllDeduplication(t *testing.T) {
	// Same title in two groups — should appear once.
	resp := allV2ResponseMultiGroup(
		[]titleEntry{{ID: 100020, Name: "One Piece", Author: "Oda", Language: "ENGLISH"}},
		[]titleEntry{{ID: 100020, Name: "One Piece", Author: "Oda", Language: "ENGLISH"}},
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	titles, err := c.ListAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(titles) != 1 {
		t.Errorf("len(titles) = %d after dedup, want 1", len(titles))
	}
}

func TestListAllIPBan(t *testing.T) {
	banResp := banResponse("Account Banned")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(banResp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	_, err := c.ListAll(context.Background())
	if err == nil {
		t.Fatal("expected error for banned response, got nil")
	}
}

func TestGetDetailOK(t *testing.T) {
	resp := titleDetailResponse(100020, "One Piece", "Eiichiro Oda", "ENGLISH",
		"A young pirate seeks the One Piece treasure.", "WEEKLY",
		[]chapterEntry{{ID: 1000001, Name: "#1", SubTitle: "Romance Dawn"}},
		[]chapterEntry{{ID: 1001101, Name: "#1101", SubTitle: "Latest Chapter"}},
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	detail, err := c.GetDetail(context.Background(), 100020)
	if err != nil {
		t.Fatal(err)
	}
	if detail.TitleID != 100020 {
		t.Errorf("TitleID = %d, want 100020", detail.TitleID)
	}
	if detail.Name != "One Piece" {
		t.Errorf("Name = %q, want One Piece", detail.Name)
	}
	if detail.Overview == "" {
		t.Error("Overview is empty")
	}
	if detail.URL == "" {
		t.Error("URL is empty")
	}
}

func TestGetChaptersOK(t *testing.T) {
	resp := titleDetailResponse(100020, "One Piece", "Oda", "ENGLISH", "Synopsis", "WEEKLY",
		[]chapterEntry{
			{ID: 1000001, Name: "#1", SubTitle: "Romance Dawn"},
			{ID: 1000002, Name: "#2", SubTitle: "They Call Him \"Straw Hat Luffy\""},
		},
		[]chapterEntry{
			{ID: 1001101, Name: "#1101", SubTitle: "Latest"},
		},
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	chapters, err := c.GetChapters(context.Background(), 100020)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 3 {
		t.Fatalf("len(chapters) = %d, want 3", len(chapters))
	}
	if chapters[0].ChapterID != 1000001 {
		t.Errorf("ChapterID[0] = %d, want 1000001", chapters[0].ChapterID)
	}
}

func TestGetChaptersDedup(t *testing.T) {
	// Same chapter ID in first and last lists.
	resp := titleDetailResponse(100020, "One Piece", "Oda", "ENGLISH", "Synopsis", "WEEKLY",
		[]chapterEntry{{ID: 1000001, Name: "#1", SubTitle: "Romance Dawn"}},
		[]chapterEntry{{ID: 1000001, Name: "#1", SubTitle: "Romance Dawn"}},
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := mangaplus.NewClient(cfg)

	chapters, err := c.GetChapters(context.Background(), 100020)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 1 {
		t.Errorf("len(chapters) = %d after dedup, want 1", len(chapters))
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := mangaplus.DefaultConfig()
	cfg.Rate = 0
	cfg.Retries = 0
	c := mangaplus.NewClient(cfg)

	_, err := c.ListAll(ctx)
	if err == nil {
		t.Error("expected error with cancelled context, got nil")
	}
}

func TestPaceGap(t *testing.T) {
	var times []time.Time
	resp := allV2Response(nil)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		times = append(times, time.Now())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 50 * time.Millisecond
	cfg.Retries = 0
	c := mangaplus.NewClient(cfg)

	ctx := context.Background()
	_, _ = c.ListAll(ctx)
	_, _ = c.ListAll(ctx)

	if len(times) < 2 {
		t.Fatalf("expected at least 2 requests, got %d", len(times))
	}
	gap := times[1].Sub(times[0])
	if gap < 40*time.Millisecond {
		t.Errorf("requests too close: gap = %v, want >= 40ms", gap)
	}
}

func TestGet503Retry(t *testing.T) {
	calls := 0
	resp := allV2Response(nil)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			http.Error(w, "server error", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	cfg := mangaplus.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 2
	c := mangaplus.NewClient(cfg)

	_, err := c.ListAll(context.Background())
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if calls < 2 {
		t.Errorf("expected at least 2 calls, got %d", calls)
	}
}

func TestTitleRoundTrip(t *testing.T) {
	want := mangaplus.Title{
		TitleID:   100020,
		Name:      "One Piece",
		Author:    "Eiichiro Oda",
		Language:  "ENGLISH",
		ViewCount: 1234567890,
		URL:       "https://mangaplus.shueisha.co.jp/titles/100020",
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got mangaplus.Title
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.TitleID != want.TitleID || got.Name != want.Name {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestChapterRoundTrip(t *testing.T) {
	want := mangaplus.Chapter{
		TitleID:   100020,
		ChapterID: 1000001,
		Name:      "#1",
		SubTitle:  "Romance Dawn",
		URL:       "https://mangaplus.shueisha.co.jp/viewer/1000001",
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got mangaplus.Chapter
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.ChapterID != want.ChapterID || got.SubTitle != want.SubTitle {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestFilterTitlesEmpty(t *testing.T) {
	out := mangaplus.FilterTitles(nil, "anything", "")
	if len(out) != 0 {
		t.Errorf("expected empty, got %v", out)
	}
}

func TestFilterTitlesMatchName(t *testing.T) {
	titles := []mangaplus.Title{
		{TitleID: 1, Name: "One Piece", Language: "ENGLISH"},
		{TitleID: 2, Name: "Naruto", Language: "ENGLISH"},
	}
	out := mangaplus.FilterTitles(titles, "one piece", "")
	if len(out) != 1 || out[0].TitleID != 1 {
		t.Errorf("unexpected filter result: %v", out)
	}
}

func TestFilterTitlesCaseInsensitive(t *testing.T) {
	titles := []mangaplus.Title{
		{TitleID: 1, Name: "Naruto", Language: "ENGLISH"},
	}
	out := mangaplus.FilterTitles(titles, "NARUTO", "")
	if len(out) != 1 {
		t.Errorf("case-insensitive match failed: %v", out)
	}
}

func TestFilterTitlesMatchAuthor(t *testing.T) {
	titles := []mangaplus.Title{
		{TitleID: 1, Name: "One Piece", Author: "Eiichiro Oda", Language: "ENGLISH"},
	}
	out := mangaplus.FilterTitles(titles, "oda", "")
	if len(out) != 1 {
		t.Errorf("author match failed: %v", out)
	}
}

func TestFilterTitlesNoMatch(t *testing.T) {
	titles := []mangaplus.Title{
		{TitleID: 1, Name: "One Piece", Language: "ENGLISH"},
	}
	out := mangaplus.FilterTitles(titles, "dragon ball", "")
	if len(out) != 0 {
		t.Errorf("expected no match, got %v", out)
	}
}

func TestFilterTitlesLanguage(t *testing.T) {
	titles := []mangaplus.Title{
		{TitleID: 1, Name: "One Piece", Language: "ENGLISH"},
		{TitleID: 2, Name: "One Piece ES", Language: "SPANISH"},
	}
	out := mangaplus.FilterTitles(titles, "", "en")
	if len(out) != 1 || out[0].Language != "ENGLISH" {
		t.Errorf("language filter failed: %v", out)
	}
}

// ---- JSON fixture helpers ----

type titleEntry struct {
	ID       int
	Name     string
	Author   string
	Language string
}

type chapterEntry struct {
	ID       int
	Name     string
	SubTitle string
}

func allV2Response(titles []titleEntry) []byte {
	return allV2ResponseMultiGroup(titles, nil)
}

func allV2ResponseMultiGroup(group1, group2 []titleEntry) []byte {
	groups := []map[string]any{}
	if len(group1) > 0 {
		groups = append(groups, titlesGroup("Hot Titles", group1))
	}
	if len(group2) > 0 {
		groups = append(groups, titlesGroup("New Titles", group2))
	}
	resp := map[string]any{
		"success": map[string]any{
			"allTitlesViewV2": map[string]any{
				"AllTitlesGroup": groups,
			},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func titlesGroup(name string, titles []titleEntry) map[string]any {
	ts := make([]map[string]any, len(titles))
	for i, t := range titles {
		ts[i] = map[string]any{
			"titleId":  t.ID,
			"name":     t.Name,
			"author":   t.Author,
			"language": t.Language,
		}
	}
	return map[string]any{"theTitle": name, "titles": ts}
}

func titleDetailResponse(id int, name, author, lang, overview, schedule string,
	first, last []chapterEntry) []byte {
	firstList := make([]map[string]any, len(first))
	for i, c := range first {
		firstList[i] = map[string]any{
			"titleId":   id,
			"chapterId": c.ID,
			"name":      c.Name,
			"subTitle":  c.SubTitle,
		}
	}
	lastList := make([]map[string]any, len(last))
	for i, c := range last {
		lastList[i] = map[string]any{
			"titleId":   id,
			"chapterId": c.ID,
			"name":      c.Name,
			"subTitle":  c.SubTitle,
		}
	}
	resp := map[string]any{
		"success": map[string]any{
			"titleDetailView": map[string]any{
				"title": map[string]any{
					"titleId":  id,
					"name":     name,
					"author":   author,
					"language": lang,
				},
				"overview": overview,
				"titleLabels": map[string]any{
					"releaseSchedule": map[string]any{"releaseSchedule": schedule},
					"planType":        map[string]any{"planType": "TITLE_PLAN_FREE"},
				},
				"chapterListGroup": []map[string]any{
					{
						"firstChapterList": firstList,
						"lastChapterList":  lastList,
					},
				},
			},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func banResponse(subject string) []byte {
	resp := map[string]any{
		"error": map[string]any{
			"englishPopup": map[string]any{
				"subject": subject,
				"body":    "You have been banned from MANGA Plus by SHUEISHA.",
			},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}
