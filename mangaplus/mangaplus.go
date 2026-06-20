// Package mangaplus is the library behind the mplus command line:
// the HTTP client, pacing, and the typed data models for the
// Manga Plus by Shueisha public JSON API at jumpg-webapi.tokyo-cdn.com.
//
// The API is used by the Manga Plus web and mobile apps. No API key or
// authentication is required for public listing and title detail endpoints.
// Requests from datacenter IPs may receive an "Account Banned" error body;
// the client detects this and returns a descriptive error.
package mangaplus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Host is the MangaPlus CDN hostname for the JSON API.
const Host = "jumpg-webapi.tokyo-cdn.com"

// BaseURL is the root every API request is built from.
const BaseURL = "https://" + Host

// DefaultUserAgent identifies the client to the MangaPlus API.
const DefaultUserAgent = "mplus-cli/dev (+https://github.com/tamnd/mangaplus-cli)"

// ErrNotFound is returned when a title or chapter is not found.
var ErrNotFound = errors.New("not found")

// ErrBanned is returned when the API reports an account ban (typically
// triggered by requests from datacenter/VPS IP ranges).
var ErrBanned = errors.New("manga plus API banned this IP; use a residential connection")

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults for the MangaPlus API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client is a rate-limited HTTP client for the MangaPlus API.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// pace blocks until at least cfg.Rate has elapsed since the last request.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// get fetches a URL with retries on transient errors.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			wait := time.Duration(attempt) * 500 * time.Millisecond
			if wait > 5*time.Second {
				wait = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// getJSON fetches a URL and JSON-decodes the response body into v.
func (c *Client) getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

// ---- Raw API response types ----

// apiResponse is the top-level wrapper for all MangaPlus API responses.
type apiResponse struct {
	Success *apiSuccess `json:"success"`
	Error   *apiError   `json:"error"`
}

// apiError is the error wrapper; its EnglishPopup carries the human message.
type apiError struct {
	EnglishPopup *struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
	} `json:"englishPopup"`
}

// apiSuccess holds the successful payload variants.
type apiSuccess struct {
	AllTitlesViewV2 *rawAllTitlesV2   `json:"allTitlesViewV2"`
	TitleDetailView *rawTitleDetail   `json:"titleDetailView"`
}

type rawAllTitlesV2 struct {
	AllTitlesGroup []rawTitleGroup `json:"AllTitlesGroup"`
}

type rawTitleGroup struct {
	TheTitle string     `json:"theTitle"`
	Titles   []rawTitle `json:"titles"`
}

type rawTitle struct {
	TitleID          int    `json:"titleId"`
	Name             string `json:"name"`
	Author           string `json:"author"`
	PortraitImageURL string `json:"portraitImageUrl"`
	ViewCount        int64  `json:"viewCount"`
	Language         string `json:"language"`
}

type rawTitleDetail struct {
	Title             rawTitle             `json:"title"`
	Overview          string               `json:"overview"`
	BackgroundImageURL string              `json:"backgroundImageUrl"`
	NextTimeStamp     int64               `json:"nextTimeStamp"`
	TitleLabels       *rawTitleLabels      `json:"titleLabels"`
	ChapterListGroup  []rawChapterGroup    `json:"chapterListGroup"`
}

type rawTitleLabels struct {
	ReleaseSchedule *struct {
		ReleaseSchedule string `json:"releaseSchedule"`
	} `json:"releaseSchedule"`
	PlanType *struct {
		PlanType string `json:"planType"`
	} `json:"planType"`
}

type rawChapterGroup struct {
	FirstChapterList []rawChapter `json:"firstChapterList"`
	LastChapterList  []rawChapter `json:"lastChapterList"`
}

type rawChapter struct {
	TitleID        int    `json:"titleId"`
	ChapterID      int    `json:"chapterId"`
	Name           string `json:"name"`
	SubTitle       string `json:"subTitle"`
	StartTimeStamp int64  `json:"startTimeStamp"`
	EndTimeStamp   int64  `json:"endTimeStamp"`
	IsVerticalOnly bool   `json:"isVerticalOnly"`
}

// ---- Public flat types for rendering ----

// Title is a manga title.
type Title struct {
	TitleID          int    `json:"title_id"`
	Name             string `json:"name"`
	Author           string `json:"author"`
	PortraitImageURL string `json:"portrait_image_url"`
	ViewCount        int64  `json:"view_count"`
	Language         string `json:"language"`
	URL              string `json:"url"`
}

// Chapter is one chapter entry.
type Chapter struct {
	TitleID        int    `json:"title_id"`
	ChapterID      int    `json:"chapter_id"`
	Name           string `json:"name"`
	SubTitle       string `json:"sub_title"`
	StartTimestamp int64  `json:"start_timestamp"`
	EndTimestamp   int64  `json:"end_timestamp"`
	IsVerticalOnly bool   `json:"is_vertical_only"`
	URL            string `json:"url"`
}

// TitleDetail is the full detail for one manga title (without chapters inline).
type TitleDetail struct {
	TitleID          int    `json:"title_id"`
	Name             string `json:"name"`
	Author           string `json:"author"`
	PortraitImageURL string `json:"portrait_image_url"`
	ViewCount        int64  `json:"view_count"`
	Language         string `json:"language"`
	Overview         string `json:"overview"`
	ReleaseSchedule  string `json:"release_schedule"`
	PlanType         string `json:"plan_type"`
	URL              string `json:"url"`
}

// titleURL constructs the Manga Plus web URL for a title.
func titleURL(id int) string {
	return fmt.Sprintf("https://mangaplus.shueisha.co.jp/titles/%d", id)
}

// chapterURL constructs the Manga Plus web URL for a chapter.
func chapterURL(id int) string {
	return fmt.Sprintf("https://mangaplus.shueisha.co.jp/viewer/%d", id)
}

func toTitle(r rawTitle) Title {
	return Title{
		TitleID:          r.TitleID,
		Name:             r.Name,
		Author:           r.Author,
		PortraitImageURL: r.PortraitImageURL,
		ViewCount:        r.ViewCount,
		Language:         r.Language,
		URL:              titleURL(r.TitleID),
	}
}

func toChapter(r rawChapter) Chapter {
	return Chapter{
		TitleID:        r.TitleID,
		ChapterID:      r.ChapterID,
		Name:           r.Name,
		SubTitle:       r.SubTitle,
		StartTimestamp: r.StartTimeStamp,
		EndTimestamp:   r.EndTimeStamp,
		IsVerticalOnly: r.IsVerticalOnly,
		URL:            chapterURL(r.ChapterID),
	}
}

// checkError checks an apiResponse for an error body and returns ErrBanned or
// a descriptive error if found.
func checkError(resp *apiResponse) error {
	if resp.Error == nil {
		return nil
	}
	if resp.Error.EnglishPopup != nil {
		subj := resp.Error.EnglishPopup.Subject
		if strings.Contains(subj, "Banned") || strings.Contains(subj, "banned") {
			return ErrBanned
		}
		return fmt.Errorf("manga plus error: %s", subj)
	}
	return fmt.Errorf("manga plus API error")
}

// ---- API Methods ----

// ListAll fetches all manga titles from the allV2 endpoint, deduplicating by TitleID.
func (c *Client) ListAll(ctx context.Context) ([]Title, error) {
	rawURL := fmt.Sprintf("%s/api/title_list/allV2?format=json", c.cfg.BaseURL)
	var resp apiResponse
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return nil, err
	}
	if err := checkError(&resp); err != nil {
		return nil, err
	}
	if resp.Success == nil || resp.Success.AllTitlesViewV2 == nil {
		return nil, fmt.Errorf("unexpected empty response from allV2")
	}
	seen := make(map[int]struct{})
	var out []Title
	for _, group := range resp.Success.AllTitlesViewV2.AllTitlesGroup {
		for _, t := range group.Titles {
			if _, ok := seen[t.TitleID]; ok {
				continue
			}
			seen[t.TitleID] = struct{}{}
			out = append(out, toTitle(t))
		}
	}
	return out, nil
}

// GetDetail fetches the full detail for one title by its numeric ID.
func (c *Client) GetDetail(ctx context.Context, titleID int) (*TitleDetail, error) {
	rawURL := fmt.Sprintf("%s/api/title_detail?title_id=%d&lang=eng", c.cfg.BaseURL, titleID)
	var resp apiResponse
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return nil, err
	}
	if err := checkError(&resp); err != nil {
		return nil, err
	}
	if resp.Success == nil || resp.Success.TitleDetailView == nil {
		return nil, ErrNotFound
	}
	v := resp.Success.TitleDetailView
	d := &TitleDetail{
		TitleID:          v.Title.TitleID,
		Name:             v.Title.Name,
		Author:           v.Title.Author,
		PortraitImageURL: v.Title.PortraitImageURL,
		ViewCount:        v.Title.ViewCount,
		Language:         v.Title.Language,
		Overview:         v.Overview,
		URL:              titleURL(v.Title.TitleID),
	}
	if v.TitleLabels != nil {
		if v.TitleLabels.ReleaseSchedule != nil {
			d.ReleaseSchedule = v.TitleLabels.ReleaseSchedule.ReleaseSchedule
		}
		if v.TitleLabels.PlanType != nil {
			d.PlanType = v.TitleLabels.PlanType.PlanType
		}
	}
	return d, nil
}

// GetChapters fetches the chapter list for one title.
// It combines firstChapterList and lastChapterList from all chapterListGroup entries,
// deduplicating by ChapterID.
func (c *Client) GetChapters(ctx context.Context, titleID int) ([]Chapter, error) {
	rawURL := fmt.Sprintf("%s/api/title_detail?title_id=%d&lang=eng", c.cfg.BaseURL, titleID)
	var resp apiResponse
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return nil, err
	}
	if err := checkError(&resp); err != nil {
		return nil, err
	}
	if resp.Success == nil || resp.Success.TitleDetailView == nil {
		return nil, ErrNotFound
	}
	v := resp.Success.TitleDetailView
	seen := make(map[int]struct{})
	var out []Chapter
	for _, group := range v.ChapterListGroup {
		for _, raw := range group.FirstChapterList {
			if _, ok := seen[raw.ChapterID]; ok {
				continue
			}
			seen[raw.ChapterID] = struct{}{}
			out = append(out, toChapter(raw))
		}
		for _, raw := range group.LastChapterList {
			if _, ok := seen[raw.ChapterID]; ok {
				continue
			}
			seen[raw.ChapterID] = struct{}{}
			out = append(out, toChapter(raw))
		}
	}
	return out, nil
}

// Search filters all titles by case-insensitive substring match on Name and Author.
func (c *Client) Search(ctx context.Context, query string) ([]Title, error) {
	all, err := c.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return FilterTitles(all, query, ""), nil
}

// FilterTitles filters titles by query (case-insensitive on name+author)
// and optional language code (e.g. "en" maps to "ENGLISH").
func FilterTitles(titles []Title, query, lang string) []Title {
	q := strings.ToLower(query)
	langAPI := langToAPI(lang)
	var out []Title
	for _, t := range titles {
		if langAPI != "" && t.Language != langAPI {
			continue
		}
		if q == "" {
			out = append(out, t)
			continue
		}
		if strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(t.Author), q) {
			out = append(out, t)
		}
	}
	return out
}

// langToAPI maps a short CLI language code to the API's LANGUAGE enum value.
func langToAPI(code string) string {
	switch strings.ToLower(code) {
	case "en":
		return "ENGLISH"
	case "es":
		return "SPANISH"
	case "fr":
		return "FRENCH"
	case "id":
		return "INDONESIAN"
	case "pt":
		return "PORTUGUESE_BR"
	case "ru":
		return "RUSSIAN"
	case "th":
		return "THAI"
	case "de":
		return "GERMAN"
	case "vi":
		return "VIETNAMESE"
	default:
		return ""
	}
}
