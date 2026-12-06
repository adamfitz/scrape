package commands

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/adamfitz/scrape/internal/epubmeta"
	"github.com/adamfitz/scrape/internal/ranobedb"
	"github.com/spf13/cobra"
)

var metaCmd = &cobra.Command{
	Use:   "meta <path>",
	Short: "Apply RanobeDB metadata to EPUB files (dir or file)",
	Long: `Look up metadata on RanobeDB (light novels / web novels) and write into EPUB OPF metadata for Kavita.
Path can be a .epub file or a directory (recursively scans for .epub).`,
	Args: cobra.ExactArgs(1),
	RunE: runMeta,
}

var metaType string
var metaLang string
var metaNonInteractive bool
var metaDryRun bool

func init() {
	metaCmd.Flags().StringVar(&metaType, "type", "lightnovel", "Media type: lightnovel or webnovel (used for context only)")
	metaCmd.Flags().StringVar(&metaLang, "lang", "en", "Preferred title language: en, ja, etc.")
	metaCmd.Flags().BoolVar(&metaNonInteractive, "yes", false, "Pick first RanobeDB match without prompting")
	metaCmd.Flags().BoolVar(&metaDryRun, "dry-run", false, "Do not write files, only show what would change")
}

func runMeta(cmd *cobra.Command, args []string) error {
	p := args[0]
	info, err := os.Stat(p)
	if err != nil {
		return err
	}
	var files []string
	if info.IsDir() {
		err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if strings.EqualFold(filepath.Ext(path), ".epub") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	} else {
		if !strings.EqualFold(filepath.Ext(p), ".epub") {
			return fmt.Errorf("file must be .epub: %s", p)
		}
		files = append(files, p)
	}
	if len(files) == 0 {
		fmt.Println("No .epub files found.")
		return nil
	}

	client := ranobedb.NewClient()
	for _, fp := range files {
		if err := processOneEpub(client, fp); err != nil {
			fmt.Printf("[error] %s: %v\n", fp, err)
			continue
		}
	}
	return nil
}

func processOneEpub(client *ranobedb.Client, fp string) error {
	base := filepath.Base(fp)
	query := strings.TrimSuffix(base, filepath.Ext(base))
	// crude cleanup
	query = strings.ReplaceAll(query, "_", " ")
	query = strings.ReplaceAll(query, ".", " ")
	query = strings.TrimSpace(query)
	if query == "" {
		query = base
	}
	fmt.Printf("== %s\n", fp)
	fmt.Printf("Query: %q\n", query)

	results, err := client.SearchBooks(query, 10)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}
	if len(results) == 0 {
		// try a shorter query (first 6 words)
		words := strings.Fields(query)
		if len(words) > 6 {
			query2 := strings.Join(words[:6], " ")
			fmt.Printf("No results, retry with: %q\n", query2)
			results, err = client.SearchBooks(query2, 10)
			if err != nil {
				return fmt.Errorf("search retry: %w", err)
			}
		}
	}
	if len(results) == 0 {
		fmt.Println("No RanobeDB results.")
		return nil
	}

	var pick ranobedb.BookListItem
	if len(results) == 1 || metaNonInteractive {
		pick = results[0]
	} else {
		fmt.Println("Matches:")
		for i, r := range results {
			rom := ""
			if r.Romaji != nil && *r.Romaji != "" {
				rom = " (" + *r.Romaji + ")"
			}
			fmt.Printf("  [%d] %s%s [id:%d lang:%s]\n", i+1, r.Title, rom, r.ID, r.Lang)
		}
		fmt.Print("Pick number (0 to skip): ")
		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		n, err := strconv.Atoi(line)
		if err != nil || n < 0 || n > len(results) {
			fmt.Println("Skip.")
			return nil
		}
		if n == 0 {
			fmt.Println("Skip.")
			return nil
		}
		pick = results[n-1]
	}

	detail, err := client.GetBook(pick.ID)
	if err != nil {
		return fmt.Errorf("get book: %w", err)
	}

	title := pickTitle(*detail, metaLang)
	series := ""
	seriesIndex := ""
	if detail.Series != nil {
		series = detail.Series.Title
		// try to find this book's position in series books
		for i, sb := range detail.Series.Books {
			if sb.ID == detail.ID {
				seriesIndex = strconv.Itoa(i + 1)
				break
			}
		}
	}
	// authors from editions: collect author role names
	authors := collectAuthors(*detail)
	publisher := ""
	if len(detail.Publishers) > 0 {
		publisher = detail.Publishers[0].Name
	}
	// subjects/tags from series
	var subjects []string
	if detail.Series != nil {
		for _, t := range detail.Series.Tags {
			subjects = append(subjects, t.Name)
		}
	}
	isbn := ""
	for _, rel := range detail.Releases {
		if rel.ISBN13 != nil && strings.TrimSpace(*rel.ISBN13) != "" {
			isbn = strings.TrimSpace(*rel.ISBN13)
			break
		}
	}
	upd := epubmeta.Update{
		Title:       title,
		Series:      series,
		SeriesIndex: seriesIndex,
		Authors:     authors,
		Publisher:   publisher,
		Description: detail.Description,
		Lang:        mapLangToDC(detail.Lang),
		Subjects:    subjects,
		ISBN:        isbn,
		ReleaseYear: "",
	}

	fmt.Printf("-> title=%q series=%q idx=%q authors=%v pub=%q\n", upd.Title, upd.Series, upd.SeriesIndex, upd.Authors, upd.Publisher)
	if metaDryRun {
		fmt.Println("(dry-run, not written)")
		return nil
	}
	if err := epubmeta.UpdateFile(fp, upd); err != nil {
		return err
	}
	fmt.Println("Updated.")
	return nil
}

func pickTitle(b ranobedb.BookDetail, pref string) string {
	if pref == "" {
		pref = "en"
	}
	// check titles list
	for _, t := range b.Titles {
		if strings.EqualFold(t.Lang, pref) && strings.TrimSpace(t.Title) != "" {
			return t.Title
		}
	}
	// fallback: original? or first
	if strings.TrimSpace(b.Title) != "" {
		return b.Title
	}
	if len(b.Titles) > 0 {
		return b.Titles[0].Title
	}
	return ""
}

func collectAuthors(b ranobedb.BookDetail) []string {
	seen := map[string]bool{}
	var out []string
	// from editions staff
	for _, ed := range b.Editions {
		for _, s := range ed.Staff {
			if strings.EqualFold(s.RoleType, "author") {
				name := s.Name
				if name == "" && s.Romaji != nil {
					name = *s.Romaji
				}
				if name == "" {
					continue
				}
				if !seen[name] {
					seen[name] = true
					out = append(out, name)
				}
			}
		}
	}
	if len(out) == 0 {
		// try any staff named author-like? fallback empty
	}
	return out
}

func mapLangToDC(lang string) string {
	// RanobeDB uses e.g. "ja", "en"
	l := strings.ToLower(strings.TrimSpace(lang))
	if l == "" {
		return ""
	}
	return l
}
