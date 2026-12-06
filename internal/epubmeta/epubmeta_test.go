package epubmeta

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beevik/etree"
)

func makeTestEPUB(t *testing.T, opfContent string) string {
	t.Helper()
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "test.epub")
	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)

	// container.xml
	w, err := zw.Create("META-INF/container.xml")
	if err != nil {
		t.Fatal(err)
	}
	container := `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`
	if _, err := w.Write([]byte(container)); err != nil {
		t.Fatal(err)
	}

	w, err = zw.Create("OEBPS/content.opf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(opfContent)); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return epubPath
}

func TestUpdateFileSetsFields(t *testing.T) {
	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="BookId" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>Old Title</dc:title>
    <dc:language>en</dc:language>
  </metadata>
</package>`
	p := makeTestEPUB(t, opf)
	err := UpdateFile(p, Update{
		Title:       "New Title",
		Authors:     []string{"Author One"},
		Publisher:   "Pub",
		Description: "Desc",
		Lang:        "ja",
		Series:      "My Series",
		SeriesIndex: "3",
	})
	if err != nil {
		t.Fatalf("UpdateFile: %v", err)
	}
	r, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var opfBytes []byte
	for _, f := range r.File {
		if f.Name == "OEBPS/content.opf" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			buf := new(bytes.Buffer)
			buf.ReadFrom(rc)
			rc.Close()
			opfBytes = buf.Bytes()
			break
		}
	}
	if opfBytes == nil {
		t.Fatal("opf not found in written epub")
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(opfBytes); err != nil {
		t.Fatalf("parse opf: %v", err)
	}
	meta := doc.FindElement(".//metadata")
	if meta == nil {
		t.Fatal("no metadata")
	}
	foundTitle := false
	for _, ch := range meta.ChildElements() {
		tn := ch.Tag
		if idx := len(tn) - 1; idx >= 0 {
		}
		if strings.HasSuffix(strings.ToLower(tn), ":title") || strings.EqualFold(tn, "title") {
			if ch.Text() == "New Title" {
				foundTitle = true
			}
		}
	}
	if !foundTitle {
		t.Errorf("title not updated; got opf:\n%s", string(opfBytes))
	}
}
