package ranobedb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://ranobedb.org/api/v0"

type Client struct {
	http      *http.Client
	userAgent string
}

func NewClient() *Client {
	return &Client{
		http:      &http.Client{Timeout: 20 * time.Second},
		userAgent: "scrape/1.0 (+https://github.com/adamfitz/scrape)",
	}
}

type Language string

type BookImage struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
	Height   int    `json:"height"`
	Width    int    `json:"width"`
	Nsfw     bool   `json:"nsfw"`
	Spoiler  bool   `json:"spoiler"`
}

type BookListItem struct {
	ID           int        `json:"id"`
	Title        string     `json:"title"`
	Lang         string     `json:"lang"`
	Romaji       *string    `json:"romaji"`
	OLang        string     `json:"olang"`
	CReleaseDate int        `json:"c_release_date"`
	TitleOrig    *string    `json:"title_orig"`
	RomajiOrig   *string    `json:"romaji_orig"`
	CImageID     *int       `json:"c_image_id"`
	Image        *BookImage `json:"image"`
}

type BooksResponse struct {
	Books       []BookListItem `json:"books"`
	Count       string         `json:"count"`
	CurrentPage int            `json:"currentPage"`
	TotalPages  int            `json:"totalPages"`
}

type BookTitle struct {
	Lang     string  `json:"lang"`
	Romaji   *string `json:"romaji"`
	BookID   int     `json:"book_id"`
	Official bool    `json:"official"`
	Title    string  `json:"title"`
}

type SeriesTag struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	TType string `json:"ttype"`
}

type SeriesBook struct {
	ID         int        `json:"id"`
	Lang       string     `json:"lang"`
	Romaji     *string    `json:"romaji"`
	Title      string     `json:"title"`
	TitleOrig  *string    `json:"title_orig"`
	RomajiOrig *string    `json:"romaji_orig"`
	Image      *BookImage `json:"image"`
}

type SeriesInfo struct {
	ID         int          `json:"id"`
	Lang       string       `json:"lang"`
	Romaji     *string      `json:"romaji"`
	Title      string       `json:"title"`
	TitleOrig  *string      `json:"title_orig"`
	RomajiOrig *string      `json:"romaji_orig"`
	Books      []SeriesBook `json:"books"`
	Tags       []SeriesTag  `json:"tags"`
}

type StaffRole struct {
	Note         string  `json:"note"`
	RoleType     string  `json:"role_type"`
	Romaji       *string `json:"romaji"`
	Name         string  `json:"name"`
	StaffID      int     `json:"staff_id"`
	StaffAliasID int     `json:"staff_alias_id"`
}

type Edition struct {
	BookID int         `json:"book_id"`
	Lang   *string     `json:"lang"`
	Title  string      `json:"title"`
	EID    int         `json:"eid"`
	Staff  []StaffRole `json:"staff"`
}

type Release struct {
	Lang        string  `json:"lang"`
	ID          int     `json:"id"`
	Romaji      *string `json:"romaji"`
	Description string  `json:"description"`
	Title       string  `json:"title"`
	Website     *string `json:"website"`
	Amazon      *string `json:"amazon"`
	Bookwalker  *string `json:"bookwalker"`
	Format      string  `json:"format"`
	ISBN13      *string `json:"isbn13"`
	Pages       *int    `json:"pages"`
	Rakuten     *string `json:"rakuten"`
}

type Publisher struct {
	Lang          string  `json:"lang"`
	ID            int     `json:"id"`
	Romaji        *string `json:"romaji"`
	Name          string  `json:"name"`
	PublisherType string  `json:"publisher_type"`
}

type BookDetail struct {
	ID            int         `json:"id"`
	Title         string      `json:"title"`
	Lang          string      `json:"lang"`
	Romaji        *string     `json:"romaji"`
	TitleOrig     *string     `json:"title_orig"`
	RomajiOrig    *string     `json:"romaji_orig"`
	OLang         string      `json:"olang"`
	Description   string      `json:"description"`
	DescriptionJa string      `json:"description_ja"`
	CReleaseDate  int         `json:"c_release_date"`
	Image         *BookImage  `json:"image"`
	Titles        []BookTitle `json:"titles"`
	Editions      []Edition   `json:"editions"`
	Releases      []Release   `json:"releases"`
	Publishers    []Publisher `json:"publishers"`
	Series        *SeriesInfo `json:"series"`
}

func (c *Client) doGet(path string, query url.Values) ([]byte, error) {
	u, err := url.Parse(baseURL + path)
	if err != nil {
		return nil, err
	}
	if query != nil {
		u.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ranobedb API %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return b, nil
}

func (c *Client) SearchBooks(query string, limit int) ([]BookListItem, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("empty query")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	q := url.Values{}
	q.Set("q", query)
	q.Set("limit", strconv.Itoa(limit))
	b, err := c.doGet("/books", q)
	if err != nil {
		return nil, err
	}
	var out BooksResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out.Books, nil
}

func (c *Client) GetBook(id int) (*BookDetail, error) {
	b, err := c.doGet(fmt.Sprintf("/book/%d", id), nil)
	if err != nil {
		return nil, err
	}
	var out BookDetail
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
