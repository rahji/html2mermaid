package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

// Edge represents a connection from one node to another with a type.
type Edge struct {
	From string
	To   string
	Kind string // "page" or "image"
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}

	// Maps to ensure stable IDs and deduplication
	pageNodes := map[string]bool{}
	imageNodes := map[string]bool{}
	var edges []Edge

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !isHTML(path) {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		pageNodes[rel] = true

		f, err := os.Open(path)
		if err != nil {
			log.Printf("warn: cannot open %s: %v", path, err)
			return nil
		}
		defer f.Close()

		doc, err := html.Parse(f)
		if err != nil {
			log.Printf("warn: cannot parse %s: %v", path, err)
			return nil
		}

		// Traverse HTML tree
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch n.Data {
				case "a":
					if href := getAttr(n, "href"); href != "" {
						if target, kind := normalizeLink(href, rel); target != "" && kind == "page" {
							pageNodes[target] = true
							edges = append(edges, Edge{From: rel, To: target, Kind: "page"})
						}
					}
				case "img":
					if src := getAttr(n, "src"); src != "" {
						if target, kind := normalizeLink(src, rel); target != "" && kind == "image" {
							imageNodes[target] = true
							edges = append(edges, Edge{From: rel, To: target, Kind: "image"})
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)

		return nil
	})

	if err != nil {
		log.Fatalf("walk error: %v", err)
	}

	// Emit Mermaid
	fmt.Println("flowchart LR")

	// Pages
	for p := range pageNodes {
		id := pageID(p)
		label := escapeLabel(p)
		fmt.Printf("    %s[\"%s\"]\n", id, label)
	}

	// Images
	for img := range imageNodes {
		id := imageID(img)
		label := escapeLabel(img)
		fmt.Printf("    %s((\"%s\"))\n", id, label)
	}

	// Edges
	for _, e := range edges {
		fromID := pageID(e.From)
		var toID, arrow string
		if e.Kind == "page" {
			toID = pageID(e.To)
			arrow = "-->"
		} else {
			toID = imageID(e.To)
			arrow = "-.->"
		}
		fmt.Printf("    %s %s %s\n", fromID, arrow, toID)
	}
}

func isHTML(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".html" || ext == ".htm"
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

// normalizeLink resolves a link relative to the current page and classifies it.
func normalizeLink(link, fromPage string) (string, string) {
	link = strings.TrimSpace(link)
	if link == "" {
		return "", ""
	}
	// Skip external URLs and fragments
	if strings.HasPrefix(link, "http://") ||
		strings.HasPrefix(link, "https://") ||
		strings.HasPrefix(link, "mailto:") ||
		strings.HasPrefix(link, "tel:") ||
		strings.HasPrefix(link, "#") {
		return "", ""
	}

	// Strip query and fragment
	if i := strings.IndexAny(link, "?#"); i >= 0 {
		link = link[:i]
	}
	if link == "" {
		return "", ""
	}

	// Resolve relative to fromPage directory
	baseDir := filepath.Dir(fromPage)
	resolved := filepath.ToSlash(filepath.Clean(filepath.Join(baseDir, link)))

	ext := strings.ToLower(filepath.Ext(resolved))
	switch ext {
	case ".html", ".htm":
		return resolved, "page"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return resolved, "image"
	default:
		return "", ""
	}
}

func pageID(path string) string {
	return "page_" + sanitizeID(path)
}

func imageID(path string) string {
	return "img_" + sanitizeID(path)
}

// sanitizeID turns a path into a valid Mermaid node identifier.
func sanitizeID(path string) string {
	// Mermaid IDs should avoid spaces and punctuation; use underscores.
	id := path
	id = strings.ReplaceAll(id, "\\", "_")
	id = strings.ReplaceAll(id, "/", "_")
	id = strings.ReplaceAll(id, ".", "_")
	id = strings.ReplaceAll(id, "-", "_")
	id = strings.ReplaceAll(id, " ", "_")
	return id
}

func escapeLabel(label string) string {
	// Basic escaping; Mermaid is fairly tolerant but quotes can help.
	label = strings.ReplaceAll(label, "\"", "\\\"")
	return label
}
