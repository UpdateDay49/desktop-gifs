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

func TestWaitTapCommentInputTargetsEditableField(t *testing.T) {
	const tree = `<hierarchy>
		<node text="Comments" content-desc="Comments" class="android.widget.TextView" bounds="[0,0][100,50]" clickable="false"/>
		<node text="Comment..." content-desc="Comment..." class="android.widget.EditText" bounds="[70,523][1843,564]" clickable="true"/>
	</hierarchy>`
	var tapArgs []string
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		if reflect.DeepEqual(args, []string{"shell", "uiautomator", "dump", "/sdcard/window.xml"}) {
			return nil, nil
		}
		if reflect.DeepEqual(args, []string{"shell", "cat", "/sdcard/window.xml"}) {
			return []byte(tree), nil
		}
		tapArgs = append([]string(nil), args...)
		return nil, nil
	}}

	if err := ui.waitTapCommentInput(context.Background(), time.Second); err != nil {
		t.Fatalf("waitTapCommentInput() error = %v", err)
	}
	want := []string{"shell", "input", "tap", "956", "543"}
	if !reflect.DeepEqual(tapArgs, want) {
		t.Fatalf("ADB tap args = %#v, want %#v", tapArgs, want)
	}
}

func TestWaitTapCommentInputFindsYouTubeFooterPlaceholder(t *testing.T) {
	const tree = `<hierarchy>
		<node resource-id="com.google.android.youtube:id/footer" bounds="[1344,1028][1920,1087]">
			<node text="🤔 Reminds me of…" content-desc="🤔 Reminds me of…" class="android.widget.EditText" bounds="[1372,1038][1893,1076]"/>
		</node>
	</hierarchy>`
	var tapArgs []string
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		if reflect.DeepEqual(args, []string{"shell", "uiautomator", "dump", "/sdcard/window.xml"}) {
			return nil, nil
		}
		if reflect.DeepEqual(args, []string{"shell", "cat", "/sdcard/window.xml"}) {
			return []byte(tree), nil
		}
		tapArgs = append([]string(nil), args...)
		return nil, nil
	}}

	if err := ui.waitTapCommentInput(context.Background(), time.Second); err != nil {
		t.Fatalf("waitTapCommentInput() error = %v", err)
	}
	want := []string{"shell", "input", "tap", "1632", "1057"}
	if !reflect.DeepEqual(tapArgs, want) {
		t.Fatalf("ADB tap args = %#v, want %#v", tapArgs, want)
	}
}

func TestWaitTapCommentInputFindsCommentBottomSheet(t *testing.T) {
	const tree = `<hierarchy>
		<node resource-id="com.google.android.youtube:id/design_bottom_sheet" bounds="[0,514][1920,626]">
			<node class="android.widget.ScrollView" bounds="[70,523][1843,564]">
				<node text="🤔 Reminds me of…" content-desc="🤔 Reminds me of…" class="android.widget.EditText" bounds="[70,523][1843,564]"/>
			</node>
		</node>
	</hierarchy>`
	var tapArgs []string
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		if reflect.DeepEqual(args, []string{"shell", "uiautomator", "dump", "/sdcard/window.xml"}) {
			return nil, nil
		}
		if reflect.DeepEqual(args, []string{"shell", "cat", "/sdcard/window.xml"}) {
			return []byte(tree), nil
		}
		tapArgs = append([]string(nil), args...)
		return nil, nil
	}}

	if err := ui.waitTapCommentInput(context.Background(), time.Second); err != nil {
		t.Fatalf("waitTapCommentInput() error = %v", err)
	}
	want := []string{"shell", "input", "tap", "956", "543"}
	if !reflect.DeepEqual(tapArgs, want) {
		t.Fatalf("ADB tap args = %#v, want %#v", tapArgs, want)
	}
}

func TestTapCommentPreviewUsesWatchInfoPanelBounds(t *testing.T) {
	const tree = `<hierarchy>
		<node resource-id="com.google.android.youtube:id/watch_info_panel" bounds="[0,788][1344,1087]"/>
	</hierarchy>`
	var tapArgs []string
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		if reflect.DeepEqual(args, []string{"shell", "uiautomator", "dump", "/sdcard/window.xml"}) {
			return nil, nil
		}
		if reflect.DeepEqual(args, []string{"shell", "cat", "/sdcard/window.xml"}) {
			return []byte(tree), nil
		}
		tapArgs = append([]string(nil), args...)
		return nil, nil
	}}

	if err := ui.tapCommentPreview(); err != nil {
		t.Fatalf("tapCommentPreview() error = %v", err)
	}
	want := []string{"shell", "input", "tap", "672", "1027"}
	if !reflect.DeepEqual(tapArgs, want) {
		t.Fatalf("ADB tap args = %#v, want %#v", tapArgs, want)
	}
}
