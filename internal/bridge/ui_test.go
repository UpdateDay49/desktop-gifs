package bridge

import (
	"context"
	"encoding/xml"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseUITreeAndNormalizeResourceID(t *testing.T) {
	input := []byte(`<hierarchy><node text="" content-desc="" resource-id="root" class="android.view.View" bounds="[0,0][500,900]" clickable="false"><node text="" content-desc="" resource-id="comment_add_button" class="android.widget.Button" bounds="[10,20][110,60]" clickable="true"/></node></hierarchy>`)
	var document uiDocument
	if err := xml.Unmarshal(input, &document); err != nil {
		t.Fatal(err)
	}

	node := findNode(document.Nodes, func(node uiNode) bool {
		return strings.Contains(nodeText(node), "comment add")
	})
	if node == nil {
		t.Fatal("expected comment_add_button to match normalized selector")
	}
	center, err := centerOf(node.Bounds)
	if err != nil {
		t.Fatal(err)
	}
	if center != (point{60, 40}) {
		t.Fatalf("centerOf() = %+v, want {60 40}", center)
	}
}

func TestFindGIFNodeSelectsClickableImageContainer(t *testing.T) {
	nodes := []uiNode{{
		Class:     "android.view.View",
		Bounds:    "[0,0][400,900]",
		Clickable: "true",
		Children: []uiNode{{
			Class:     "android.widget.FrameLayout",
			Bounds:    "[20,100][220,300]",
			Clickable: "true",
			Children: []uiNode{{
				Class:  "android.widget.ImageView",
				Bounds: "[20,100][220,300]",
			}},
		}},
	}}

	target := findGIFNode(nodes)
	if target == nil || target.Class != "android.widget.FrameLayout" {
		t.Fatalf("findGIFNode() = %#v, want the clickable image container", target)
	}
}

func TestHasEnabledPostRequiresEnabledPostNode(t *testing.T) {
	if !hasEnabledPost([]uiNode{{Text: "Post", Bounds: "[1,2][30,20]", Enabled: "true"}}) {
		t.Fatal("expected enabled Post node to make selection ready")
	}
	if hasEnabledPost([]uiNode{{Text: "Post", Bounds: "[1,2][30,20]", Enabled: "false"}}) {
		t.Fatal("disabled Post node must not make selection ready")
	}
}

func TestInputTextQuotesShellArgumentAndRejectsUnicode(t *testing.T) {
	var got []string
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		got = append([]string(nil), args...)
		return nil, nil
	}}

	if err := ui.inputText("hello world'"); err != nil {
		t.Fatal(err)
	}
	want := []string{"shell", "input", "text", "'hello%sworld'\\'''"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ADB args = %#v, want %#v", got, want)
	}
	if err := ui.inputText("café"); err == nil {
		t.Fatal("expected non-ASCII text to be rejected")
	}
	if err := ui.inputText("literal %s"); err == nil {
		t.Fatal("expected the reserved ADB space sequence to be rejected")
	}
}

func TestWaitTapSurfacesDumpErrors(t *testing.T) {
	ui := uiAutomator{runADB: func(...string) ([]byte, error) {
		return nil, errors.New("adb unavailable")
	}}
	err := ui.waitTap(context.Background(), "gif", 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "adb unavailable") {
		t.Fatalf("waitTap() error = %v, want ADB failure", err)
	}
}
