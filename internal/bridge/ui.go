package bridge

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type uiAutomator struct {
	runADB func(args ...string) ([]byte, error)
}

type uiDocument struct {
	Nodes []uiNode `xml:"node"`
}

type uiNode struct {
	Text        string   `xml:"text,attr"`
	Description string   `xml:"content-desc,attr"`
	ResourceID  string   `xml:"resource-id,attr"`
	Class       string   `xml:"class,attr"`
	Bounds      string   `xml:"bounds,attr"`
	Clickable   string   `xml:"clickable,attr"`
	Enabled     string   `xml:"enabled,attr"`
	Children    []uiNode `xml:"node"`
}

type point struct {
	x int
	y int
}

var errUINodeNotFound = errors.New("UI element was not found")

func (u uiAutomator) dump() ([]uiNode, error) {
	if _, err := u.runADB("shell", "uiautomator", "dump", "/sdcard/window.xml"); err != nil {
		return nil, fmt.Errorf("dump Android UI: %w", err)
	}
	data, err := u.runADB("shell", "cat", "/sdcard/window.xml")
	if err != nil {
		return nil, fmt.Errorf("read Android UI dump: %w", err)
	}
	var document uiDocument
	if err := xml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("parse Android UI XML: %w", err)
	}
	return document.Nodes, nil
}

func (u uiAutomator) waitTap(ctx context.Context, needle string, timeout time.Duration) error {
	needle = strings.ToLower(needle)
	return u.waitTapMatching(ctx, needle, timeout, func(node uiNode) bool {
		return node.Bounds != "" && strings.Contains(nodeText(node), needle)
	})
}

func (u uiAutomator) waitTapCommentInput(ctx context.Context, timeout time.Duration) error {
	return u.waitTapNode(ctx, "comment input", timeout, findCommentInput)
}

func (u uiAutomator) waitTapCommentEntry(ctx context.Context, timeout time.Duration) error {
	return u.waitTapMatching(ctx, "comments entry", timeout, func(node uiNode) bool {
		if node.Bounds == "" || !strings.EqualFold(node.Clickable, "true") {
			return false
		}
		for _, label := range []string{node.Text, node.Description} {
			label = strings.ToLower(strings.TrimSpace(label))
			if label == "comment" || label == "comments" || strings.HasPrefix(label, "comments ") {
				return true
			}
		}
		return strings.Contains(strings.ToLower(node.ResourceID), "comment_entry")
	})
}

func (u uiAutomator) waitTapMatching(ctx context.Context, label string, timeout time.Duration, matches func(uiNode) bool) error {
	return u.waitTapNode(ctx, label, timeout, func(nodes []uiNode) *uiNode {
		return findNode(nodes, matches)
	})
}

func (u uiAutomator) waitTapNode(ctx context.Context, label string, timeout time.Duration, find func([]uiNode) *uiNode) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		nodes, err := u.dump()
		if err != nil {
			lastErr = err
		} else if target := find(nodes); target != nil {
			if err := u.tap(target.Bounds); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("waiting for %q: %w", label, lastErr)
	}
	return fmt.Errorf("%w: %q", errUINodeNotFound, label)
}

func (u uiAutomator) tapCommentPreview() error {
	nodes, err := u.dump()
	if err != nil {
		return err
	}
	panel := findNode(nodes, func(node uiNode) bool {
		return strings.HasSuffix(node.ResourceID, "id/watch_info_panel")
	})
	if panel == nil {
		return errors.New("YouTube comments preview was not found on screen")
	}
	bounds, err := parseBounds(panel.Bounds)
	if err != nil {
		return err
	}
	width, height := bounds[2]-bounds[0], bounds[3]-bounds[1]
	if width < height*2 || height < 100 {
		return errors.New("YouTube comments preview is not visible in this layout")
	}
	x := bounds[0] + width/2
	y := bounds[1] + height*4/5
	if _, err := u.runADB("shell", "input", "tap", strconv.Itoa(x), strconv.Itoa(y)); err != nil {
		return fmt.Errorf("tap YouTube comments preview: %w", err)
	}
	return nil
}

func (u uiAutomator) waitTapFirstGIF(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		nodes, err := u.dump()
		if err != nil {
			lastErr = err
		} else {
			target := findGIFNode(nodes)
			if target != nil {
				return u.tap(target.Bounds)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("looking for GIF results: %w", lastErr)
	}
	return errors.New("no clickable GIF image was found")
}

func (u uiAutomator) waitAbsent(ctx context.Context, needle string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		nodes, err := u.dump()
		if err != nil {
			lastErr = err
		} else if findNode(nodes, func(node uiNode) bool {
			return node.Bounds != "" && strings.Contains(nodeText(node), strings.ToLower(needle))
		}) == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("verify UI after submission: %w", lastErr)
	}
	return fmt.Errorf("%q is still present in Android UI", needle)
}

func (u uiAutomator) inputText(text string) error {
	if !utf8.ValidString(text) {
		return errors.New("text is not valid UTF-8")
	}
	if strings.Contains(text, "%s") {
		return errors.New("text containing the reserved ADB space sequence %s is unsupported")
	}
	for _, r := range text {
		if r < 0x20 || r > 0x7e {
			return errors.New("Android ADB text input currently supports printable ASCII only")
		}
	}
	encoded := strings.ReplaceAll(text, " ", "%s")
	if _, err := u.runADB("shell", "input", "text", shellQuote(encoded)); err != nil {
		return fmt.Errorf("ADB text input: %w", err)
	}
	return nil
}

func (u uiAutomator) tap(bounds string) error {
	p, err := centerOf(bounds)
	if err != nil {
		return err
	}
	if _, err := u.runADB("shell", "input", "tap", strconv.Itoa(p.x), strconv.Itoa(p.y)); err != nil {
		return fmt.Errorf("tap Android coordinate (%d,%d): %w", p.x, p.y, err)
	}
	return nil
}

func findNode(nodes []uiNode, match func(uiNode) bool) *uiNode {
	for i := range nodes {
		if match(nodes[i]) {
			return &nodes[i]
		}
		if nested := findNode(nodes[i].Children, match); nested != nil {
			return nested
		}
	}
	return nil
}

func findCommentInput(nodes []uiNode) *uiNode {
	for i := range nodes {
		node := &nodes[i]
		label := strings.ToLower(node.Text + " " + node.Description + " " + node.ResourceID)
		if node.Bounds != "" && strings.EqualFold(node.Class, "android.widget.EditText") &&
			strings.Contains(label, "comment") {
			return node
		}
		if strings.HasSuffix(node.ResourceID, "id/footer") ||
			strings.HasSuffix(node.ResourceID, "id/design_bottom_sheet") {
			if input := findNode(node.Children, func(child uiNode) bool {
				return child.Bounds != "" && strings.EqualFold(child.Class, "android.widget.EditText")
			}); input != nil {
				return input
			}
		}
		if nested := findCommentInput(node.Children); nested != nil {
			return nested
		}
	}
	return nil
}

func findGIFNode(nodes []uiNode) *uiNode {
	for i := range nodes {
		if target := findGIFNode(nodes[i].Children); target != nil {
			return target
		}
		width, height := boundsSize(nodes[i].Bounds)
		if strings.EqualFold(nodes[i].Clickable, "true") && hasImage(nodes[i]) && width >= 64 && height >= 64 {
			return &nodes[i]
		}
	}
	return nil
}

func hasImage(node uiNode) bool {
	if strings.Contains(strings.ToLower(node.Class), "imageview") {
		return true
	}
	for _, child := range node.Children {
		if hasImage(child) {
			return true
		}
	}
	return false
}

func nodeText(node uiNode) string {
	text := strings.ToLower(node.Text + " " + node.Description + " " + node.ResourceID)
	text = strings.NewReplacer("_", " ", "-", " ").Replace(text)
	return text
}

func centerOf(bounds string) (point, error) {
	coords, err := parseBounds(bounds)
	if err != nil {
		return point{}, err
	}
	x1, y1, x2, y2 := coords[0], coords[1], coords[2], coords[3]
	return point{x: x1 + (x2-x1)/2, y: y1 + (y2-y1)/2}, nil
}

func boundsSize(bounds string) (int, int) {
	coords, err := parseBounds(bounds)
	if err != nil {
		return 0, 0
	}
	return coords[2] - coords[0], coords[3] - coords[1]
}

func parseBounds(bounds string) ([4]int, error) {
	values := strings.ReplaceAll(bounds, "][", ",")
	values = strings.Trim(values, "[]")
	parts := strings.Split(values, ",")
	if len(parts) != 4 {
		return [4]int{}, fmt.Errorf("invalid UI bounds %q", bounds)
	}
	coords := [4]int{}
	for i, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return [4]int{}, fmt.Errorf("invalid UI bounds %q: %w", bounds, err)
		}
		coords[i] = value
	}
	x1, y1, x2, y2 := coords[0], coords[1], coords[2], coords[3]
	if x2 <= x1 || y2 <= y1 {
		return [4]int{}, fmt.Errorf("empty UI bounds %q", bounds)
	}
	return coords, nil
}
