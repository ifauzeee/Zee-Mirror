package search

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/pkg/utils"

	"github.com/PuerkitoBio/goquery"
)

const allProviders = "all"

type provider struct {
	search     func(query string) []Result
	key, label string
}

var providers = []provider{
	{searchSolidTorrents, "solid", "SolidTorrents"},
	{scrapeNyaa, "nyaa", "Nyaa"},
	{searchPirateBay, "apibay", "PirateBay"},
}

// searchProviders asks one source, or all of them at the same time.
func searchProviders(key, query string) []Result {
	found := make([][]Result, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		if key == p.key || key == allProviders {
			wg.Go(func() { found[i] = p.search(query) })
		}
	}
	wg.Wait()

	results := slices.Concat(found...)
	SortResultsBySeeders(results)
	return results
}

func SortResultsBySeeders(results []Result) {
	sort.Slice(results, func(i, j int) bool {
		s1 := parseSeeders(results[i].Seeders)
		s2 := parseSeeders(results[j].Seeders)
		return s1 > s2
	})
}

func parseSeeders(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	val, _ := strconv.Atoi(s)
	return val
}

// maxResponse limits what a search site can make the bot read.
const maxResponse = 5 << 20

func searchSolidTorrents(query string) []Result {
	var results []Result
	apiURL := fmt.Sprintf("https://solidtorrents.to/api/v1/search?q=%s&sort=seeders", url.QueryEscape(query))
	slog.Debug("Requesting SolidTorrents", "url", apiURL)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		slog.Error("SolidTorrents request failed", "error", err)
		return results
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Warn("Error closing SolidTorrents response body", "error", err)
		}
	}()

	slog.Debug("SolidTorrents response", "status", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		return results
	}

	var data struct {
		Results []struct {
			Title    string `json:"title"`
			Magnet   string `json:"magnet"`
			InfoHash string `json:"infohash"`
			Size     int64  `json:"size"`
			Seeders  int    `json:"seeders"`
		} `json:"results"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&data); err != nil {
		slog.Error("SolidTorrents decode error", "error", err)
		return results
	}

	seen := make(map[string]bool)

	for _, item := range data.Results {
		if item.Size < 10*1024*1024 {
			continue
		}

		cleanTitle := strings.ReplaceAll(item.Title, ".", " ")
		cleanTitle = strings.TrimSpace(cleanTitle)

		if seen[cleanTitle] {
			continue
		}
		seen[cleanTitle] = true

		magnet := item.Magnet
		if magnet == "" && item.InfoHash != "" {
			magnet = fmt.Sprintf("magnet:?xt=urn:btih:%s&dn=%s", item.InfoHash, url.QueryEscape(item.Title))
		}

		results = append(results, Result{
			Title:   cleanTitle,
			Size:    utils.FormatBytes(item.Size),
			Seeders: fmt.Sprintf("%d", item.Seeders),
			Magnet:  magnet,
			Source:  "Solid",
		})
	}
	return results
}

func scrapeNyaa(query string) []Result {
	var results []Result
	searchURL := fmt.Sprintf("https://nyaa.si/?f=0&c=0_0&q=%s", url.QueryEscape(query))
	slog.Debug("Requesting Nyaa", "url", searchURL)

	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", searchURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		slog.Error("Nyaa request failed", "error", err)
		return results
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			slog.Warn("Error closing Nyaa response body", "error", errClose)
		}
	}()

	slog.Debug("Nyaa response", "status", resp.StatusCode)

	if resp.StatusCode != 200 {
		return results
	}

	doc, err := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		slog.Error("Nyaa parse error", "error", err)
		return results
	}

	doc.Find("table.torrent-list tbody tr").Each(func(_ int, s *goquery.Selection) {
		if len(results) >= 20 {
			return
		}

		title := s.Find("td[colspan='2'] a").Last().AttrOr("title", "")
		if title == "" {
			title = s.Find("td[colspan='2'] a").Last().Text()
		}

		magnet, _ := s.Find("td.text-center a[href^='magnet:']").Attr("href")
		size := s.Find("td.text-center").Eq(1).Text()
		seeders := s.Find("td.text-center").Eq(3).Text()

		if title != "" && magnet != "" {
			results = append(results, Result{
				Title:   title,
				Size:    size,
				Seeders: seeders,
				Magnet:  magnet,
				Source:  "Nyaa",
			})
		}
	})

	return results
}

func searchPirateBay(query string) []Result {
	var results []Result
	apiURL := fmt.Sprintf("https://apibay.org/q.php?q=%s&cat=0", url.QueryEscape(query))

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return results
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Warn("Error closing PirateBay response body", "error", err)
		}
	}()

	var data []struct {
		Name     string `json:"name"`
		InfoHash string `json:"info_hash"`
		Seeders  string `json:"seeders"`
		Size     string `json:"size"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&data); err != nil {
		return results
	}

	for _, item := range data {
		if len(results) >= 20 {
			break
		}
		if item.InfoHash == "0000000000000000000000000000000000000000" {
			continue
		}

		sizeInt, _ := strconv.ParseInt(item.Size, 10, 64)

		magnet := fmt.Sprintf("magnet:?xt=urn:btih:%s&dn=%s", item.InfoHash, url.QueryEscape(item.Name))

		results = append(results, Result{
			Title:   item.Name,
			Size:    utils.FormatBytes(sizeInt),
			Seeders: item.Seeders,
			Magnet:  magnet,
			Source:  "TPB",
		})
	}
	return results
}

func CleanMagnetLink(magnet string) string {
	if magnet == "" {
		return "Magnet not available"
	}
	if strings.HasPrefix(magnet, "magnet:?") {
		return magnet
	}
	if len(magnet) >= 32 {
		return fmt.Sprintf("magnet:?xt=urn:btih:%s", magnet)
	}
	return magnet
}
