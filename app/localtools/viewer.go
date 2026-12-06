package localtools

// Spark AI: the file viewer panel. View() gets a file ready to show in its own format;
// Browse() lists a folder. Only files Spark AI may read are shown: your home folder (not
// Library or hidden files), Documents/AI Files, and folders shared with the + button.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FileView is what the panel needs to draw a file
type FileView struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Ext  string `json:"ext"`
	// kind: pdf, image, html (rendered page), doc (Word/RTF/Pages as HTML), markdown,
	// csv, code, text, sheet/slides (extracted text)
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Text     string `json:"text,omitempty"` // source text (code, md, csv, html source…)
	HTML     string `json:"html,omitempty"` // for docs: the document as HTML (shown with no scripts)
}

const viewMax = 3 << 20 // 3 MB of text is plenty for a panel

var imageExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".heic": true, ".bmp": true, ".tiff": true, ".svg": true}

// ViewPath resolves a path the panel asked for (a full path, ~/…, or a name in AI Files)
func ViewPath(given string) (string, error) {
	p, err := allowed(given)
	if err != nil {
		if q, err2 := allowed(filepath.Join(OutDir(), given)); err2 == nil {
			return q, nil
		}
		return "", err
	}
	return p, nil
}

// View reads a file for the panel
func View(ctx context.Context, given string) (*FileView, error) {
	p, err := ViewPath(given)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("that's a folder")
	}
	ext := strings.ToLower(filepath.Ext(p))
	v := &FileView{Name: filepath.Base(p), Path: p, Ext: strings.TrimPrefix(ext, "."), Size: st.Size(), Modified: st.ModTime().Format(time.RFC3339)}
	readText := func() error {
		if st.Size() > viewMax {
			return fmt.Errorf("this file is too big to show (%d MB)", st.Size()>>20)
		}
		b, err := os.ReadFile(p)
		v.Text = string(b)
		return err
	}
	switch {
	case ext == ".pdf":
		v.Kind = "pdf"
	case imageExt[ext] && ext != ".svg":
		v.Kind = "image"
	case ext == ".svg":
		v.Kind = "image"
		err = readText()
	case ext == ".html" || ext == ".htm":
		v.Kind = "html"
		err = readText()
	case ext == ".md" || ext == ".markdown":
		v.Kind = "markdown"
		err = readText()
	case ext == ".csv" || ext == ".tsv":
		v.Kind = "csv"
		err = readText()
	case textutilExt.MatchString(p):
		v.Kind = "doc"
		v.HTML, err = run(ctx, "textutil", "-convert", "html", "-stdout", p)
	case ext == ".xlsx" || ext == ".ods":
		v.Kind = "sheet"
		v.Text, err = zipText(p, ext)
	case ext == ".pptx" || ext == ".odp" || ext == ".epub":
		v.Kind = "slides"
		v.Text, err = zipText(p, ext)
	case textExt.MatchString(p) || textTypes[ext] || isProbablyText(p):
		v.Kind = "code"
		if ext == ".txt" || ext == ".log" || ext == "" {
			v.Kind = "text"
		}
		err = readText()
	default:
		return nil, fmt.Errorf("Spark AI can't show %s files yet", ext)
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// isProbablyText: no zero bytes in the first 4 KB (Makefile, Dockerfile, .gitignore-free names…)
func isProbablyText(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	for _, c := range buf[:n] {
		if c == 0 {
			return false
		}
	}
	return n > 0
}

// BrowseEntry is one file or folder in the panel's list
type BrowseEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// Browse lists a folder (default: Documents/AI Files), folders first, newest files first.
func Browse(given string) (string, []BrowseEntry, error) {
	if strings.TrimSpace(given) == "" {
		os.MkdirAll(OutDir(), 0o755)
		given = OutDir()
	}
	d, err := allowed(given)
	if err != nil {
		return "", nil, err
	}
	es, err := os.ReadDir(d)
	if err != nil {
		return "", nil, err
	}
	var out []BrowseEntry
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BrowseEntry{Name: e.Name(), Path: filepath.Join(d, e.Name()), Dir: e.IsDir(), Size: info.Size(), Modified: info.ModTime().Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return out[i].Modified > out[j].Modified
	})
	if len(out) > 300 {
		out = out[:300]
	}
	return d, out, nil
}
