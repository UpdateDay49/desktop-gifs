package bridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"time"
)

var (
	ErrPickerInProgress = errors.New("a GIF picker session is already active")
	ErrPickerExpired    = errors.New("GIF picker session is missing or expired")
	ErrGIFNotSelected   = errors.New("select a GIF in the Android picker before posting")
)

const pickerSessionLifetime = 10 * time.Minute

type pickerSession struct {
	id          string
	serial      string
	videoID     string
	width       int
	height      int
	queryLength int
	expiresAt   time.Time
}

type PickerSnapshot struct {
	SessionID      string `json:"sessionId"`
	Image          string `json:"image"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	SelectionReady bool   `json:"selectionReady"`
}

func (c *Controller) StartPicker(ctx context.Context, videoID string) (PickerSnapshot, error) {
	c.cancelShutdown()
	c.queue.Lock()
	defer c.queue.Unlock()
	c.cancelShutdown()
	if c.picker != nil && time.Now().Before(c.picker.expiresAt) {
		return PickerSnapshot{}, ErrPickerInProgress
	}
	c.clearPickerLocked()

	workCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	serial, err := c.ensureDevice(workCtx)
	if err != nil {
		c.scheduleShutdown()
		return PickerSnapshot{}, err
	}
	if err := c.openGIFPicker(workCtx, serial, videoID); err != nil {
		c.scheduleShutdown()
		return PickerSnapshot{}, err
	}

	id, err := newPickerID()
	if err != nil {
		c.scheduleShutdown()
		return PickerSnapshot{}, err
	}
	session := &pickerSession{
		id:        id,
		serial:    serial,
		videoID:   videoID,
		expiresAt: time.Now().Add(pickerSessionLifetime),
	}
	c.picker = session
	snapshot, err := c.capturePicker(workCtx, session)
	if err != nil {
		c.clearPickerLocked()
		c.scheduleShutdown()
		return PickerSnapshot{}, err
	}
	c.setPickerExpiryLocked(session.id)
	return snapshot, nil
}

func (c *Controller) RefreshPicker(ctx context.Context, sessionID string) (PickerSnapshot, error) {
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return PickerSnapshot{}, err
	}
	snapshot, err := c.capturePicker(ctx, session)
	if err != nil {
		return PickerSnapshot{}, err
	}
	return snapshot, nil
}

func (c *Controller) SearchPicker(ctx context.Context, sessionID, query string) (PickerSnapshot, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 200 {
		return PickerSnapshot{}, errors.New("search query must contain 1 to 200 characters")
	}
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return PickerSnapshot{}, err
	}
	ui := c.pickerUI(ctx, session)
	if err := ui.waitTap(ctx, "search", 8*time.Second); err != nil {
		return PickerSnapshot{}, fmt.Errorf("focus Tenor search field: %w", err)
	}
	keyEvents := []string{"123"}
	for i := 0; i < session.queryLength; i++ {
		keyEvents = append(keyEvents, "67")
	}
	if _, err := c.runADB(ctx, session.serial, append([]string{"shell", "input", "keyevent"}, keyEvents...)...); err != nil {
		return PickerSnapshot{}, fmt.Errorf("clear previous Tenor search: %w", err)
	}
	if err := ui.inputText(query); err != nil {
		return PickerSnapshot{}, fmt.Errorf("enter Tenor search: %w", err)
	}
	if _, err := c.runADB(ctx, session.serial, "shell", "input", "keyevent", "66"); err != nil {
		return PickerSnapshot{}, fmt.Errorf("submit Tenor search: %w", err)
	}
	session.queryLength = len(query)
	if err := waitContext(ctx, 1200*time.Millisecond); err != nil {
		return PickerSnapshot{}, err
	}
	return c.capturePicker(ctx, session)
}

func (c *Controller) TapPicker(ctx context.Context, sessionID string, x, y int) (PickerSnapshot, error) {
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return PickerSnapshot{}, err
	}
	if x < 0 || y < 0 || x >= session.width || y >= session.height {
		return PickerSnapshot{}, errors.New("tap coordinates are outside the Android screen")
	}
	if _, err := c.runADB(ctx, session.serial, "shell", "input", "tap",
		fmt.Sprint(x), fmt.Sprint(y)); err != nil {
		return PickerSnapshot{}, fmt.Errorf("tap Android picker: %w", err)
	}
	if err := waitContext(ctx, 800*time.Millisecond); err != nil {
		return PickerSnapshot{}, err
	}
	return c.capturePicker(ctx, session)
}

func (c *Controller) ScrollPicker(ctx context.Context, sessionID string) (PickerSnapshot, error) {
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return PickerSnapshot{}, err
	}
	x := session.width / 2
	startY := session.height * 3 / 4
	endY := session.height / 4
	if _, err := c.runADB(ctx, session.serial, "shell", "input", "swipe",
		fmt.Sprint(x), fmt.Sprint(startY), fmt.Sprint(x), fmt.Sprint(endY), "400"); err != nil {
		return PickerSnapshot{}, fmt.Errorf("scroll Android GIF picker: %w", err)
	}
	if err := waitContext(ctx, 800*time.Millisecond); err != nil {
		return PickerSnapshot{}, err
	}
	return c.capturePicker(ctx, session)
}

func (c *Controller) PostPicker(ctx context.Context, sessionID, commentText string) error {
	if len(commentText) > 2000 {
		return errors.New("commentText must be at most 2000 characters")
	}
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return err
	}
	snapshot, err := c.capturePicker(ctx, session)
	if err != nil {
		return err
	}
	if !snapshot.SelectionReady {
		return ErrGIFNotSelected
	}
	ui := c.pickerUI(ctx, session)
	if commentText != "" {
		if err := ui.waitTap(ctx, "add a comment", 8*time.Second); err != nil {
			return fmt.Errorf("focus comment field: %w", err)
		}
		if err := ui.inputText(commentText); err != nil {
			return fmt.Errorf("enter comment text: %w", err)
		}
	}
	if err := ui.waitTap(ctx, "post", 8*time.Second); err != nil {
		return fmt.Errorf("submit GIF comment: %w", err)
	}
	if err := ui.waitAbsent(ctx, "post", 15*time.Second); err != nil {
		return fmt.Errorf("could not verify comment submission: %w", err)
	}
	c.clearPickerLocked()
	c.scheduleShutdown()
	return nil
}

func (c *Controller) CancelPicker(ctx context.Context, sessionID string) error {
	c.queue.Lock()
	defer c.queue.Unlock()
	session, err := c.requirePickerLocked(sessionID)
	if err != nil {
		return err
	}
	if _, err := c.runADB(ctx, session.serial, "shell", "input", "keyevent", "4"); err != nil {
		return fmt.Errorf("close Android GIF picker: %w", err)
	}
	c.clearPickerLocked()
	c.scheduleShutdown()
	return nil
}

func (c *Controller) openGIFPicker(ctx context.Context, serial, videoID string) error {
	url := "https://www.youtube.com/watch?v=" + videoID
	output, err := c.runADB(ctx, serial, "shell", "am", "start", "-a",
		"android.intent.action.VIEW", "-d", shellQuote(url), "-p", "com.google.android.youtube")
	if err != nil {
		return fmt.Errorf("open video in YouTube: %w", err)
	}
	if err := validateActivityStartOutput(output); err != nil {
		return fmt.Errorf("open video in YouTube: %w", err)
	}
	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		return c.runADB(ctx, serial, args...)
	}}
	if err := ui.waitTapCommentInput(ctx, time.Second); err != nil {
		if err := ui.waitTapCommentEntry(ctx, 2*time.Second); err != nil {
			if err := ui.tapCommentPreview(); err != nil {
				return fmt.Errorf("open video comments: %w", err)
			}
		}
		if err := ui.waitTapCommentInput(ctx, 4*time.Second); err != nil {
			return fmt.Errorf("open comment composer: %w", err)
		}
	}
	if err := ui.waitTap(ctx, "gif", 3*time.Second); err != nil {
		if errors.Is(err, errUINodeNotFound) {
			return ErrNoGIFAccess
		}
		return fmt.Errorf("open GIF picker: %w", err)
	}
	return nil
}

func (c *Controller) pickerUI(ctx context.Context, session *pickerSession) uiAutomator {
	return uiAutomator{runADB: func(args ...string) ([]byte, error) {
		return c.runADB(ctx, session.serial, args...)
	}}
}

func (c *Controller) capturePicker(ctx context.Context, session *pickerSession) (PickerSnapshot, error) {
	nodes, err := c.pickerUI(ctx, session).dump()
	if err != nil {
		return PickerSnapshot{}, err
	}
	pngData, err := c.runADB(ctx, session.serial, "exec-out", "screencap", "-p")
	if err != nil {
		return PickerSnapshot{}, fmt.Errorf("capture Android picker: %w", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		return PickerSnapshot{}, fmt.Errorf("decode Android screenshot: %w", err)
	}
	session.width = config.Width
	session.height = config.Height
	return PickerSnapshot{
		SessionID:      session.id,
		Image:          base64.StdEncoding.EncodeToString(pngData),
		Width:          session.width,
		Height:         session.height,
		SelectionReady: hasEnabledPost(nodes),
	}, nil
}

func hasEnabledPost(nodes []uiNode) bool {
	return findNode(nodes, func(node uiNode) bool {
		return node.Bounds != "" &&
			strings.EqualFold(node.Enabled, "true") &&
			strings.Contains(nodeText(node), "post")
	}) != nil
}

func (c *Controller) requirePickerLocked(sessionID string) (*pickerSession, error) {
	if c.picker == nil || c.picker.id != sessionID || time.Now().After(c.picker.expiresAt) {
		if c.picker != nil && time.Now().After(c.picker.expiresAt) {
			c.clearPickerLocked()
			c.scheduleShutdown()
		}
		return nil, ErrPickerExpired
	}
	return c.picker, nil
}

func (c *Controller) setPickerExpiryLocked(sessionID string) {
	c.stateMu.Lock()
	if c.pickerTimer != nil {
		c.pickerTimer.Stop()
	}
	c.pickerTimer = time.AfterFunc(pickerSessionLifetime, func() {
		c.queue.Lock()
		defer c.queue.Unlock()
		if c.picker == nil || c.picker.id != sessionID {
			return
		}
		c.clearPickerLocked()
		c.scheduleShutdown()
	})
	c.stateMu.Unlock()
}

func (c *Controller) clearPickerLocked() {
	c.picker = nil
	c.stateMu.Lock()
	if c.pickerTimer != nil {
		c.pickerTimer.Stop()
		c.pickerTimer = nil
	}
	c.stateMu.Unlock()
}

func newPickerID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("create picker session ID: %w", err)
	}
	return hex.EncodeToString(value), nil
}

func waitContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
