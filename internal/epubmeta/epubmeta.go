package epubmeta

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/beevik/etree"
)

type Update struct {
	Title       string
	Series      string
	SeriesIndex string
	Authors     []string
	Publisher   string
	Description string
	Lang        string
	Subjects    []string
	ISBN        string
	ReleaseYear string
}

func UpdateFile(path string, u Update) error {
	tmp := path + ".tmp.epub"
	if err := updateEpub(path, tmp, u); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func updateEpub(srcPath, dstPath string, u Update) error {
	r, err := zip.OpenReader(srcPath)
	if err != nil {
		return fmt.Errorf("open epub: %w", err)
	}
	defer r.Close()

	var containerXML []byte
	for _, f := range r.File {
		if f.Name == "META-INF/container.xml" {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			containerXML, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			break
		}
	}
	if containerXML == nil {
		return fmt.Errorf("META-INF/container.xml not found")
	}
	opfPath, err := parseContainerRootfile(containerXML)
	if err != nil {
		return err
	}

	var opfBytes []byte
	opfFileIndex := -1
	for i, f := range r.File {
		if f.Name == opfPath {
			opfFileIndex = i
			rc, err := f.Open()
			if err != nil {
				return err
			}
			opfBytes, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			break
		}
	}
	if opfBytes == nil {
		return fmt.Errorf("opf not found: %s", opfPath)
	}

	newOpf, err := patchOPF(opfBytes, u)
	if err != nil {
		return err
	}

	wf, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer wf.Close()
	zw := zip.NewWriter(wf)

	for i, f := range r.File {
		if i == opfFileIndex {
			hw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
			if err != nil {
				return err
			}
			if _, err := hw.Write(newOpf); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		hw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
		if err != nil {
			rc.Close()
			return err
		}
		if _, err := io.Copy(hw, rc); err != nil {
			rc.Close()
			return err
		}
		rc.Close()
	}
	return zw.Close()
}

func parseContainerRootfile(data []byte) (string, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return "", fmt.Errorf("parse container.xml: %w", err)
	}
	el := doc.FindElement(".//rootfile")
	if el == nil {
		return "", fmt.Errorf("no rootfile in container.xml")
	}
	fp := el.SelectAttrValue("full-path", "")
	if fp == "" {
		return "", fmt.Errorf("rootfile missing full-path")
	}
	return fp, nil
}

func patchOPF(data []byte, u Update) ([]byte, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return nil, fmt.Errorf("parse opf: %w", err)
	}
	pkg := doc.Root()
	if pkg == nil || !strings.EqualFold(localName(pkg.Tag), "package") {
		return nil, fmt.Errorf("opf root is not <package>")
	}
	// canonical package attrs for Kavita
	setOrAddAttr(pkg, "xmlns", "http://www.idpf.org/2007/opf")
	setOrAddAttr(pkg, "xmlns:dc", "http://purl.org/dc/elements/1.1/")
	setOrAddAttr(pkg, "xmlns:opf", "http://www.idpf.org/2007/opf")
	if pkg.SelectAttr("version") == nil {
		pkg.CreateAttr("version", "2.0")
	}

	metadata := pkg.FindElement("./metadata")
	if metadata == nil {
		metadata = pkg.FindElement(".//metadata")
	}
	if metadata == nil {
		// create and insert at top
		metadata = etree.NewElement("metadata")
		if len(pkg.Child) > 0 {
			pkg.InsertChildAt(0, metadata)
		} else {
			pkg.AddChild(metadata)
		}
	}

	// Remove all existing element children in metadata (rebuild canonical), keep nothing else important
	for _, ch := range metadata.ChildElements() {
		metadata.RemoveChild(ch)
	}
	// also drop other node types? rare; but etree keeps them; easier to rebuild cleanly

	if strings.TrimSpace(u.Title) != "" {
		addDC(metadata, "title", u.Title)
	}
	if strings.TrimSpace(u.Lang) != "" {
		addDC(metadata, "language", u.Lang)
	}
	if strings.TrimSpace(u.Description) != "" {
		addDC(metadata, "description", u.Description)
	}
	if strings.TrimSpace(u.Publisher) != "" {
		addDC(metadata, "publisher", u.Publisher)
	}
	if strings.TrimSpace(u.ReleaseYear) != "" {
		addDC(metadata, "date", u.ReleaseYear)
	}
	for _, subj := range u.Subjects {
		subj = strings.TrimSpace(subj)
		if subj == "" {
			continue
		}
		addDC(metadata, "subject", subj)
	}
	for _, a := range u.Authors {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		addDC(metadata, "creator", a)
	}
	if strings.TrimSpace(u.ISBN) != "" {
		el := metadata.CreateElement("dc:identifier")
		el.CreateAttr("opf:scheme", "ISBN")
		el.SetText(strings.TrimSpace(u.ISBN))
	}

	if strings.TrimSpace(u.Series) != "" {
		addMetaNameContent(metadata, "calibre:series", u.Series)
		if strings.TrimSpace(u.SeriesIndex) != "" {
			addMetaNameContent(metadata, "calibre:series_index", u.SeriesIndex)
		}
	}

	doc.IndentTabs()
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if _, err := doc.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("write opf: %w", err)
	}
	return []byte(buf.String()), nil
}

func localName(tag string) string {
	if idx := strings.LastIndex(tag, ":"); idx >= 0 {
		return tag[idx+1:]
	}
	return tag
}

func setOrAddAttr(el *etree.Element, key, val string) {
	if a := el.SelectAttr(key); a != nil {
		a.Value = val
		return
	}
	el.CreateAttr(key, val)
}

func addDC(metadata *etree.Element, local, value string) {
	el := metadata.CreateElement("dc:" + local)
	el.SetText(value)
}

func addMetaNameContent(metadata *etree.Element, name, content string) {
	el := metadata.CreateElement("meta")
	el.CreateAttr("name", name)
	el.CreateAttr("content", content)
}
