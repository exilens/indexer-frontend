package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

//go:embed templates static
var files embed.FS

type lookupResult struct {
	Found            bool     `json:"found"`
	Name             string   `json:"name"`
	OwnerKey         string   `json:"owner_key"`
	ExpirationHeight uint64   `json:"expiration_height"`
	RemainingBlocks  uint64   `json:"remaining_blocks"`
	RemainingTime    string   `json:"-"`
	SourceTxIDs      []string `json:"source_txids"`
}

type pageData struct {
	Query  string
	Result *lookupResult
	Error  string
}

type server struct {
	indexer string
	client  *http.Client
	page    *template.Template
}

func main() {
	indexer := flag.String("indexer", "", "XNS indexer URL")
	listen := flag.String("listen", "", "HTTP listen address")
	flag.Parse()
	if *indexer == "" {
		log.Fatal("--indexer is required")
	}
	if *listen == "" {
		log.Fatal("--listen is required")
	}

	page, err := template.ParseFS(files, "templates/index.html")
	if err != nil {
		log.Fatal(err)
	}
	static, err := fs.Sub(files, "static")
	if err != nil {
		log.Fatal(err)
	}

	s := server{
		indexer: strings.TrimRight(*indexer, "/"),
		client:  &http.Client{Timeout: 15 * time.Second},
		page:    page,
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	mux.HandleFunc("GET /", s.home)

	log.Printf("indeXer listening on http://%s", *listen)
	log.Printf("using XNS indexer %s", s.indexer)
	log.Fatal(http.ListenAndServe(*listen, mux))
}

func (s server) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	data := pageData{Query: strings.TrimSpace(r.URL.Query().Get("name"))}
	if data.Query != "" {
		if err := validName(data.Query); err != nil {
			data.Error = err.Error()
		} else {
			result, err := s.lookup(r, data.Query)
			if err != nil {
				data.Error = err.Error()
			} else {
				data.Result = &result
			}
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.page.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("render: %v", err)
	}
}

func (s server) lookup(r *http.Request, name string) (lookupResult, error) {
	u := s.indexer + "/lookup?name=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
	if err != nil {
		return lookupResult{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return lookupResult{}, errors.New("indexer is unavailable")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return lookupResult{}, errors.New("could not read indexer response")
	}
	if resp.StatusCode != http.StatusOK {
		var rpcError struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &rpcError) == nil && rpcError.Error != "" {
			return lookupResult{}, errors.New(rpcError.Error)
		}
		return lookupResult{}, fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}

	var result lookupResult
	if err := json.Unmarshal(body, &result); err != nil {
		return lookupResult{}, errors.New("indexer returned an invalid response")
	}
	result.RemainingTime = remainingTime(result.RemainingBlocks)
	return result, nil
}

func remainingTime(blocks uint64) string {
	const (
		blocksPerHour = 30
		blocksPerDay  = 720
		blocksPerYear = 262800
	)
	if blocks == 0 {
		return "expired"
	}

	years := blocks / blocksPerYear
	blocks %= blocksPerYear
	days := blocks / blocksPerDay
	blocks %= blocksPerDay
	hours := blocks / blocksPerHour
	minutes := (blocks % blocksPerHour) * 2

	type part struct {
		value uint64
		unit  string
	}
	parts := []part{
		{years, "year"},
		{days, "day"},
		{hours, "hour"},
		{minutes, "minute"},
	}
	var out []string
	for _, p := range parts {
		if p.value == 0 {
			continue
		}
		unit := p.unit
		if p.value != 1 {
			unit += "s"
		}
		out = append(out, fmt.Sprintf("%d %s", p.value, unit))
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "less than 2 minutes"
	}
	return strings.Join(out, ", ")
}

func validName(name string) error {
	if len(name) < 1 || len(name) > 32 {
		return errors.New("name must be between 1 and 32 characters")
	}
	if name[0] == '-' || name[len(name)-1] == '-' {
		return errors.New("name cannot begin or end with a hyphen")
	}
	for _, c := range name {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return errors.New("use lowercase letters, numbers, and hyphens only")
		}
	}
	return nil
}
