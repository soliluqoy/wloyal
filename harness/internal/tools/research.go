package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var researchHTTP = &http.Client{Timeout: 18 * time.Second}

type searchHit struct {
	Title   string
	URL     string
	Snippet string
}

func httpGetWithUA(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) SolusiResearch/0.2")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := researchHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, rawURL)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
}

func searchDuckDuckGo(ctx context.Context, query string, limit int) ([]searchHit, error) {
	u := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)
	body, err := httpGetWithUA(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var hits []searchHit
	var getText func(*html.Node) string
	getText = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var sb strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			sb.WriteString(getText(c))
		}
		return sb.String()
	}
	hasClass := func(n *html.Node, cls string) bool {
		for _, a := range n.Attr {
			if a.Key == "class" {
				for _, p := range strings.Fields(a.Val) {
					if p == cls {
						return true
					}
				}
			}
		}
		return false
	}
	getAttr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	cleanDDGURL := func(raw string) string {
		if strings.HasPrefix(raw, "//") {
			raw = "https:" + raw
		}
		if parsed, err := url.Parse(raw); err == nil {
			if uddg := parsed.Query().Get("uddg"); uddg != "" {
				return uddg
			}
		}
		return raw
	}

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(hits) >= limit {
			return
		}
		if n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "result") {
			var h searchHit
			var scan func(*html.Node)
			scan = func(c *html.Node) {
				if c.Type == html.ElementNode {
					if c.Data == "a" && hasClass(c, "result__a") {
						h.Title = strings.TrimSpace(getText(c))
						h.URL = cleanDDGURL(getAttr(c, "href"))
					} else if hasClass(c, "result__snippet") {
						h.Snippet = strings.TrimSpace(getText(c))
					}
				}
				for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
					scan(ch)
				}
			}
			scan(n)
			if h.Title != "" && h.URL != "" {
				hits = append(hits, h)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return hits, nil
}

func searchBrave(ctx context.Context, apiKey, query string, limit int) ([]searchHit, error) {
	u := fmt.Sprintf("https://api.search.brave.com/res/v1/web/search?q=%s&count=%d", url.QueryEscape(query), limit)
	body, err := httpGetWithUA(ctx, u, map[string]string{
		"Accept":               "application/json",
		"X-Subscription-Token": apiKey,
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var hits []searchHit
	for _, r := range res.Web.Results {
		hits = append(hits, searchHit{Title: r.Title, URL: r.URL, Snippet: r.Description})
	}
	return hits, nil
}

func searchTavily(ctx context.Context, apiKey, query string, limit int) ([]searchHit, error) {
	payload, _ := json.Marshal(map[string]any{
		"api_key":     apiKey,
		"query":       query,
		"max_results": limit,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := researchHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	var res struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var hits []searchHit
	for _, r := range res.Results {
		hits = append(hits, searchHit{Title: r.Title, URL: r.URL, Snippet: r.Content})
	}
	return hits, nil
}

func searchSearxng(ctx context.Context, baseURL, query string, limit int) ([]searchHit, error) {
	u := strings.TrimRight(baseURL, "/") + "/search?format=json&q=" + url.QueryEscape(query)
	body, err := httpGetWithUA(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var hits []searchHit
	for i, r := range res.Results {
		if i >= limit {
			break
		}
		hits = append(hits, searchHit{Title: r.Title, URL: r.URL, Snippet: r.Content})
	}
	return hits, nil
}

func searchArXiv(ctx context.Context, query string, limit int) (string, error) {
	u := fmt.Sprintf("https://export.arxiv.org/api/query?search_query=all:%s&start=0&max_results=%d", url.QueryEscape(query), limit)
	body, err := httpGetWithUA(ctx, u, nil)
	if err != nil {
		return "", err
	}
	var feed struct {
		Entries []struct {
			ID        string `xml:"id"`
			Title     string `xml:"title"`
			Summary   string `xml:"summary"`
			Published string `xml:"published"`
			Authors   []struct {
				Name string `xml:"name"`
			} `xml:"author"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &feed); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, e := range feed.Entries {
		var auths []string
		for _, a := range e.Authors {
			auths = append(auths, a.Name)
		}
		sb.WriteString(fmt.Sprintf("%d. **%s** (%s)\n   Authors: %s\n   URL: %s\n   Summary: %s\n\n",
			i+1,
			strings.Join(strings.Fields(e.Title), " "),
			e.Published[:minInt(10, len(e.Published))],
			strings.Join(auths, ", "),
			strings.TrimSpace(e.ID),
			truncate(strings.Join(strings.Fields(e.Summary), " "), 360),
		))
	}
	if sb.Len() == 0 {
		return "No ArXiv papers found.", nil
	}
	return sb.String(), nil
}

func searchWikipedia(ctx context.Context, query string, limit int) (string, error) {
	u := fmt.Sprintf("https://en.wikipedia.org/w/api.php?action=query&list=search&srsearch=%s&srlimit=%d&format=json&utf8=1", url.QueryEscape(query), limit)
	body, err := httpGetWithUA(ctx, u, nil)
	if err != nil {
		return "", err
	}
	var res struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, r := range res.Query.Search {
		pageURL := "https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(r.Title, " ", "_"))
		snip := HTMLToReadableText(strings.NewReader(r.Snippet))
		sb.WriteString(fmt.Sprintf("%d. **%s**\n   URL: %s\n   %s\n\n", i+1, r.Title, pageURL, snip))
	}
	if sb.Len() == 0 {
		return "No Wikipedia articles found.", nil
	}
	return sb.String(), nil
}

func searchCrossref(ctx context.Context, query string, limit int) (string, error) {
	u := fmt.Sprintf("https://api.crossref.org/works?query=%s&rows=%d", url.QueryEscape(query), limit)
	body, err := httpGetWithUA(ctx, u, nil)
	if err != nil {
		return "", err
	}
	var res struct {
		Message struct {
			Items []struct {
				DOI    string   `json:"DOI"`
				Title  []string `json:"title"`
				URL    string   `json:"URL"`
				Author []struct {
					Given  string `json:"given"`
					Family string `json:"family"`
				} `json:"author"`
				Issued struct {
					DateParts [][]int `json:"date-parts"`
				} `json:"issued"`
			} `json:"items"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, it := range res.Message.Items {
		title := "(Untitled)"
		if len(it.Title) > 0 {
			title = it.Title[0]
		}
		yr := ""
		if len(it.Issued.DateParts) > 0 && len(it.Issued.DateParts[0]) > 0 {
			yr = fmt.Sprintf("%d", it.Issued.DateParts[0][0])
		}
		var auths []string
		for j, a := range it.Author {
			if j >= 4 {
				auths = append(auths, "et al.")
				break
			}
			auths = append(auths, strings.TrimSpace(a.Given+" "+a.Family))
		}
		sb.WriteString(fmt.Sprintf("%d. **%s** (%s)\n   Authors: %s\n   DOI: %s | URL: %s\n\n",
			i+1, title, yr, strings.Join(auths, ", "), it.DOI, it.URL))
	}
	if sb.Len() == 0 {
		return "No Crossref papers found.", nil
	}
	return sb.String(), nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func RegisterResearchTools(r *Registry) {
	r.Register(Tool{
		Name:        "web_search",
		Plugin:      "research",
		Network:     true,
		Description: "Search the web for current information, facts, articles, and sources. Returns titles, URLs, and snippets. Disabled automatically when Offline Privacy Lock is ON.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search query."},
				"limit": map[string]any{"type": "integer", "description": "Max results (default 6, max 10)."},
			},
			"required": []string{"query"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if in.Limit <= 0 {
				in.Limit = 6
			}
			if in.Limit > 10 {
				in.Limit = 10
			}
			sc := ec.Config.Get().Search
			var hits []searchHit
			var err error
			switch sc.Provider {
			case "brave":
				if sc.BraveKey != "" {
					hits, err = searchBrave(ctx, sc.BraveKey, in.Query, in.Limit)
				}
			case "tavily":
				if sc.TavilyKey != "" {
					hits, err = searchTavily(ctx, sc.TavilyKey, in.Query, in.Limit)
				}
			case "searxng":
				if sc.SearxngURL != "" {
					hits, err = searchSearxng(ctx, sc.SearxngURL, in.Query, in.Limit)
				}
			}
			if len(hits) == 0 && err == nil {
				hits, err = searchDuckDuckGo(ctx, in.Query, in.Limit)
			}
			if err != nil {
				return "", err
			}
			if len(hits) == 0 {
				return fmt.Sprintf("No web results found for %q.", in.Query), nil
			}
			var sb strings.Builder
			for i, h := range hits {
				sb.WriteString(fmt.Sprintf("%d. **%s**\n   URL: %s\n   %s\n\n", i+1, h.Title, h.URL, h.Snippet))
			}
			return sb.String(), nil
		},
	})

	r.Register(Tool{
		Name:        "web_read_page",
		Plugin:      "research",
		Network:     true,
		Description: "Fetch a web page URL and extract clean, readable Markdown text for research and citation.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{"type": "string", "description": "HTTP/HTTPS URL to read."},
			},
			"required": []string{"url"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct{ URL string `json:"url"` }
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
				return "", fmt.Errorf("URL must start with http:// or https://")
			}
			body, err := httpGetWithUA(ctx, in.URL, nil)
			if err != nil {
				return "", err
			}
			txt := HTMLToReadableText(bytes.NewReader(body))
			if txt == "" {
				return "(Could not extract readable text from page.)", nil
			}
			return fmt.Sprintf("Source: %s\n\n%s", in.URL, truncateForMode(ec, txt, 6000, 14000)), nil
		},
	})

	r.Register(Tool{
		Name:        "academic_search",
		Plugin:      "academic",
		Network:     true,
		Description: "Search academic literature and encyclopedias (arxiv, wikipedia, crossref) for peer-reviewed papers, DOIs, and reference facts.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source": map[string]any{"type": "string", "enum": []string{"arxiv", "wikipedia", "crossref"}, "description": "Academic source to query."},
				"query":  map[string]any{"type": "string", "description": "Research query."},
				"limit":  map[string]any{"type": "integer", "description": "Max results (default 5)."},
			},
			"required": []string{"source", "query"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Source string `json:"source"`
				Query  string `json:"query"`
				Limit  int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if in.Limit <= 0 {
				in.Limit = 5
			}
			if in.Limit > 10 {
				in.Limit = 10
			}
			switch in.Source {
			case "arxiv":
				return searchArXiv(ctx, in.Query, in.Limit)
			case "wikipedia":
				return searchWikipedia(ctx, in.Query, in.Limit)
			case "crossref":
				return searchCrossref(ctx, in.Query, in.Limit)
			default:
				return "", fmt.Errorf("unknown source %q", in.Source)
			}
		},
	})
}
