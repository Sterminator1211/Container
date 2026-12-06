// Rithi Controller - a small native Windows GUI written in Go.
// No third-party packages are required. Keyboard input is tracked while
// this window has focus; the right-hand panel is reserved for a future camera feed.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000

	wmDestroy    = 0x0002
	wmPaint      = 0x000F
	wmClose      = 0x0010
	wmEraseBkgnd = 0x0014
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmKillFocus  = 0x0008
	wmGetMinMax  = 0x0024

	vkW = 0x57
	vkA = 0x41
	vkS = 0x53
	vkD = 0x44

	dtLeft       = 0x0000
	dtCenter     = 0x0001
	dtVCenter    = 0x0004
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0800

	transparent = 1

	defaultCharSet     = 1
	outDefaultPrec     = 0
	clipDefaultPrec    = 0
	cleartypeQuality   = 5
	defaultPitchFamily = 0

	minWindowWidth  = 1000
	minWindowHeight = 650
)

type point struct {
	X int32
	Y int32
}

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  uintptr
}

type message struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type paintStruct struct {
	HDC       uintptr
	Erase     int32
	PaintRect rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type minMaxInfo struct {
	Reserved     point
	MaxSize      point
	MaxPosition  point
	MinTrackSize point
	MaxTrackSize point
}

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx        = user32.NewProc("RegisterClassExW")
	pCreateWindowEx         = user32.NewProc("CreateWindowExW")
	pDefWindowProc          = user32.NewProc("DefWindowProcW")
	pShowWindow             = user32.NewProc("ShowWindow")
	pUpdateWindow           = user32.NewProc("UpdateWindow")
	pGetMessage             = user32.NewProc("GetMessageW")
	pTranslateMsg           = user32.NewProc("TranslateMessage")
	pDispatchMsg            = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pBeginPaint             = user32.NewProc("BeginPaint")
	pEndPaint               = user32.NewProc("EndPaint")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pFillRect               = user32.NewProc("FillRect")
	pDrawText               = user32.NewProc("DrawTextW")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pCreateBrush            = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pCreateFont             = gdi32.NewProc("CreateFontW")
	pGetModuleHandle        = kernel32.NewProc("GetModuleHandleW")
	pLoadCursor             = user32.NewProc("LoadCursorW")
	pMessageBox             = user32.NewProc("MessageBoxW")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pDeleteDC               = gdi32.NewProc("DeleteDC")

	// keyState is the effective state displayed by the app. physicalKeyState
	// tracks actual key-down/key-up messages, including an opposite key that
	// is being held but temporarily blocked by the first direction pressed.
	keyState = map[uintptr]bool{
		vkW: false,
		vkA: false,
		vkS: false,
		vkD: false,
	}
	physicalKeyState = map[uintptr]bool{
		vkW: false,
		vkA: false,
		vkS: false,
		vkD: false,
	}
	keyPressOrder = map[uintptr]uint64{
		vkW: 0,
		vkA: 0,
		vkS: 0,
		vkD: 0,
	}
	pressSequence uint64

	fontTitle uintptr
	fontBody  uintptr
	fontSmall uintptr
	fontKey   uintptr
	fontPanel uintptr

	className = syscall.StringToUTF16Ptr("RithiControllerWindow")
	appTitle  = syscall.StringToUTF16Ptr("Rithi Controller")
)

func rgb(r, g, b uint8) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16
}

func makeFont(height, weight int32) uintptr {
	face := syscall.StringToUTF16Ptr("Segoe UI")
	h, _, _ := pCreateFont.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0,
		defaultCharSet, outDefaultPrec, clipDefaultPrec,
		cleartypeQuality, defaultPitchFamily,
		uintptr(unsafe.Pointer(face)),
	)
	return h
}

func initFonts() {
	fontTitle = makeFont(-31, 700)
	fontBody = makeFont(-16, 500)
	fontSmall = makeFont(-12, 500)
	fontKey = makeFont(-32, 700)
	fontPanel = makeFont(-23, 700)

	stock, _, _ := pGetStockObject.Call(17) // DEFAULT_GUI_FONT
	if fontTitle == 0 {
		fontTitle = stock
	}
	if fontBody == 0 {
		fontBody = stock
	}
	if fontSmall == 0 {
		fontSmall = stock
	}
	if fontKey == 0 {
		fontKey = stock
	}
	if fontPanel == 0 {
		fontPanel = stock
	}
}

func cleanupFonts() {
	stock, _, _ := pGetStockObject.Call(17)
	for _, f := range []uintptr{fontTitle, fontBody, fontSmall, fontKey, fontPanel} {
		if f != 0 && f != stock {
			pDeleteObject.Call(f)
		}
	}
}

func fill(hdc uintptr, x, y, w, h int32, color uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	r := rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
	brush, _, _ := pCreateBrush.Call(uintptr(color))
	if brush == 0 {
		return
	}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush)
	pDeleteObject.Call(brush)
}

func outlinedBox(hdc uintptr, x, y, w, h int32, background, border uint32, borderWidth int32) {
	fill(hdc, x, y, w, h, border)
	fill(hdc, x+borderWidth, y+borderWidth, w-2*borderWidth, h-2*borderWidth, background)
}

func drawText(hdc uintptr, value string, x, y, w, h int32, color uint32, font uintptr, flags uint32) {
	text, err := syscall.UTF16FromString(value)
	if err != nil || len(text) == 0 {
		return
	}
	r := rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
	pSetTextColor.Call(hdc, uintptr(color))
	pSetBkMode.Call(hdc, transparent)
	oldFont, _, _ := pSelectObject.Call(hdc, font)
	pDrawText.Call(hdc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&r)), uintptr(flags|dtNoPrefix))
	if oldFont != 0 {
		pSelectObject.Call(hdc, oldFont)
	}
}

func drawKey(hdc uintptr, label string, x, y int32, down bool) {
	const keyW, keyH = int32(90), int32(100)
	background := rgb(22, 32, 49)
	border := rgb(49, 65, 88)
	textColor := rgb(235, 241, 250)
	status := "READY"
	if down {
		background = rgb(30, 84, 190)
		border = rgb(105, 169, 255)
		textColor = rgb(255, 255, 255)
		status = "PRESSED"
	}
	outlinedBox(hdc, x, y, keyW, keyH, background, border, 2)
	drawText(hdc, label, x, y+7, keyW, 49, textColor, fontKey, dtCenter|dtVCenter|dtSingleLine)
	drawText(hdc, status, x+2, y+59, keyW-4, 25, textColor, fontSmall, dtCenter|dtVCenter|dtSingleLine)
}

func heldKeys() string {
	keys := make([]string, 0, 4)
	for _, key := range []struct {
		code  uintptr
		label string
	}{
		{vkW, "W"}, {vkA, "A"}, {vkS, "S"}, {vkD, "D"},
	} {
		if keyState[key.code] {
			keys = append(keys, key.label)
		}
	}
	if len(keys) == 0 {
		return "NONE"
	}
	result := keys[0]
	for _, key := range keys[1:] {
		result += "  +  " + key
	}
	return result
}

func drawScene(hwnd uintptr, hdc uintptr) {
	var client rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	width := client.Right - client.Left
	height := client.Bottom - client.Top
	if width <= 0 || height <= 0 {
		return
	}

	// Base surface.
	fill(hdc, 0, 0, width, height, rgb(13, 21, 35))
	leftWidth := width * 62 / 100
	panelWidth := width - leftWidth

	// Camera panel occupies the entire right edge, top to bottom.
	fill(hdc, leftWidth, 0, panelWidth, height, rgb(9, 16, 28))
	fill(hdc, leftWidth, 0, 1, height, rgb(43, 58, 80))

	// Left-side title and instructions.
	drawText(hdc, "Rithi Controller", 34, 25, leftWidth-64, 45, rgb(244, 247, 252), fontTitle, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, "KEYBOARD INPUT MONITOR", 36, 72, leftWidth-70, 24, rgb(137, 155, 180), fontSmall, dtLeft|dtVCenter|dtSingleLine)
	fill(hdc, 36, 111, 54, 3, rgb(59, 130, 246))

	// W/A/S/D key layout.
	const keyW, gap = int32(90), int32(14)
	gridWidth := keyW*3 + gap*2
	gridX := (leftWidth - gridWidth) / 2
	gridY := int32(169)
	drawKey(hdc, "W", gridX+keyW+gap, gridY, keyState[vkW])
	drawKey(hdc, "A", gridX, gridY+keyW+gap, keyState[vkA])
	drawKey(hdc, "S", gridX+keyW+gap, gridY+keyW+gap, keyState[vkS])
	drawKey(hdc, "D", gridX+(keyW+gap)*2, gridY+keyW+gap, keyState[vkD])

	instructionY := gridY + (keyW + gap) + 118
	drawText(hdc, "Press W, A, S, or D to test the controls.", 30, instructionY, leftWidth-60, 27, rgb(169, 184, 204), fontBody, dtCenter|dtVCenter|dtSingleLine)
	drawText(hdc, "You can combine keys; opposite directions are blocked.", 30, instructionY+27, leftWidth-60, 24, rgb(112, 132, 158), fontSmall, dtCenter|dtVCenter|dtSingleLine)

	// Live input readout.
	readoutY := instructionY + 75
	readoutW := leftWidth - 68
	outlinedBox(hdc, 34, readoutY, readoutW, 91, rgb(17, 28, 45), rgb(40, 55, 77), 1)
	drawText(hdc, "CURRENTLY HELD", 50, readoutY+10, readoutW-32, 20, rgb(137, 155, 180), fontSmall, dtLeft|dtVCenter|dtSingleLine)
	held := heldKeys()
	heldColor := rgb(229, 236, 247)
	if held != "NONE" {
		heldColor = rgb(111, 180, 255)
	}
	drawText(hdc, held, 50, readoutY+33, readoutW-32, 39, heldColor, fontPanel, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, "Tracking runs while this window is focused.", 34, height-35, leftWidth-68, 21, rgb(108, 128, 153), fontSmall, dtLeft|dtVCenter|dtSingleLine)

	// Camera placeholder: this whole panel is reserved for future video output.
	panelPad := int32(29)
	drawText(hdc, "CAMERA FEED", leftWidth+panelPad, 25, panelWidth-2*panelPad, 31, rgb(235, 242, 251), fontPanel, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, "VIDEO PREVIEW AREA", leftWidth+panelPad, 58, panelWidth-2*panelPad, 22, rgb(118, 139, 165), fontSmall, dtLeft|dtVCenter|dtSingleLine)

	badgeW := int32(145)
	badgeX := width - panelPad - badgeW
	if badgeX > leftWidth+panelPad+150 {
		outlinedBox(hdc, badgeX, 25, badgeW, 30, rgb(23, 34, 50), rgb(48, 65, 85), 1)
		drawText(hdc, "NOT CONNECTED", badgeX+3, 26, badgeW-6, 28, rgb(156, 174, 197), fontSmall, dtCenter|dtVCenter|dtSingleLine)
	}

	// Inset frame makes the future camera canvas visible without pretending a camera exists.
	frameX := leftWidth + 22
	frameY := int32(98)
	frameW := panelWidth - 44
	frameH := height - 124
	if frameW > 0 && frameH > 0 {
		outlinedBox(hdc, frameX, frameY, frameW, frameH, rgb(10, 18, 31), rgb(37, 52, 73), 1)
		centerY := frameY + frameH/2
		drawText(hdc, "CAMERA FEED", frameX+16, centerY-34, frameW-32, 31, rgb(177, 192, 212), fontPanel, dtCenter|dtVCenter|dtSingleLine)
		drawText(hdc, "Camera preview will appear here.", frameX+16, centerY+3, frameW-32, 26, rgb(105, 126, 153), fontSmall, dtCenter|dtVCenter|dtSingleLine)
		drawText(hdc, "Camera support is not implemented yet.", frameX+16, centerY+27, frameW-32, 24, rgb(81, 101, 127), fontSmall, dtCenter|dtVCenter|dtSingleLine)
	}
}

// paintBuffered renders the complete interface into an off-screen bitmap,
// then copies the finished image to the window in one BitBlt operation. This
// prevents intermediate drawing steps from being visible as flicker.
func paintBuffered(hwnd uintptr, targetDC uintptr) {
	var client rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))

	width := client.Right - client.Left
	height := client.Bottom - client.Top
	if width <= 0 || height <= 0 {
		return
	}

	memoryDC, _, _ := pCreateCompatibleDC.Call(targetDC)
	if memoryDC == 0 {
		// Extremely low-resource fallback: preserve drawing rather than crash.
		drawScene(hwnd, targetDC)
		return
	}

	bitmap, _, _ := pCreateCompatibleBitmap.Call(
		targetDC,
		uintptr(width),
		uintptr(height),
	)
	if bitmap == 0 {
		pDeleteDC.Call(memoryDC)
		drawScene(hwnd, targetDC)
		return
	}

	oldBitmap, _, _ := pSelectObject.Call(memoryDC, bitmap)
	if oldBitmap == 0 || oldBitmap == ^uintptr(0) { // NULL or HGDI_ERROR
		pDeleteObject.Call(bitmap)
		pDeleteDC.Call(memoryDC)
		drawScene(hwnd, targetDC)
		return
	}

	// drawScene paints the entire client area, including both panels, so no
	// stale pixels from a previous frame remain in the back buffer.
	drawScene(hwnd, memoryDC)

	const srcCopy = uintptr(0x00CC0020) // SRCCOPY
	pBitBlt.Call(
		targetDC,
		0, 0,
		uintptr(width), uintptr(height),
		memoryDC,
		0, 0,
		srcCopy,
	)

	// Restore the DC's original bitmap before deleting the temporary bitmap.
	pSelectObject.Call(memoryDC, oldBitmap)
	pDeleteObject.Call(bitmap)
	pDeleteDC.Call(memoryDC)
}

func setKey(code uintptr, down bool) bool {
	if _, ok := keyState[code]; !ok {
		return false
	}

	// Ignore repeated WM_KEYDOWN messages, but keep actual physical state
	// separate from effective state so an opposite key can take over once
	// the first key is released.
	if down {
		if physicalKeyState[code] {
			return false
		}
		pressSequence++
		keyPressOrder[code] = pressSequence
		physicalKeyState[code] = true
	} else {
		if !physicalKeyState[code] {
			return false
		}
		physicalKeyState[code] = false
	}

	previous := make(map[uintptr]bool, len(keyState))
	for key, active := range keyState {
		previous[key] = active
		keyState[key] = physicalKeyState[key]
	}

	// Opposing directions cannot be active together. If both are physically
	// held, the one pressed first remains active until it is released.
	resolveOpposites := func(first, opposite uintptr) {
		if !physicalKeyState[first] || !physicalKeyState[opposite] {
			return
		}
		if keyPressOrder[first] < keyPressOrder[opposite] {
			keyState[opposite] = false
		} else {
			keyState[first] = false
		}
	}

	resolveOpposites(vkW, vkS)
	resolveOpposites(vkA, vkD)

	for key, active := range keyState {
		if previous[key] != active {
			return true
		}
	}
	return false
}

// safeWindowProc prevents a recoverable Go panic from escaping through the
// native Windows callback boundary. If one occurs, it is recorded so the
// failure can be diagnosed rather than silently disappearing.
func safeWindowProc(hwnd uintptr, msg uint32, wParam uintptr, lParam uintptr) (result uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			writeCrashLog(recovered)
			result, _, _ = pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
		}
	}()
	return windowProc(hwnd, msg, wParam, lParam)
}

func writeCrashLog(recovered any) {
	// Crash logging is best-effort and must never cause a second panic.
	defer func() { _ = recover() }()
	configDir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	appDir := filepath.Join(configDir, "Rithi Controller")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(filepath.Join(appDir, "crash.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "\n[%s] Panic in Windows window callback: %v\n%s\n", time.Now().Format(time.RFC3339), recovered, debug.Stack())
}

func windowProc(hwnd uintptr, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc == 0 {
			// Do not call EndPaint with an uninitialized paint context.
			return 0
		}
		paintBuffered(hwnd, hdc)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmKeyDown:
		if setKey(wParam, true) {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmKeyUp:
		if setKey(wParam, false) {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmKillFocus:
		changed := false
		for key := range keyState {
			if keyState[key] {
				changed = true
			}
			keyState[key] = false
			physicalKeyState[key] = false
			keyPressOrder[key] = 0
		}
		if changed {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmGetMinMax:
		if lParam != 0 {
			info := (*minMaxInfo)(unsafe.Pointer(lParam))
			info.MinTrackSize.X = minWindowWidth
			info.MinTrackSize.Y = minWindowHeight
		}
		return 0

	case wmEraseBkgnd:
		// WM_PAINT draws the entire client area, so erase separately is unnecessary.
		return 1

	case wmDestroy:
		cleanupFonts()
		pPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return result
}

func showError(message string) {
	caption := syscall.StringToUTF16Ptr("Rithi Controller - Startup Error")
	body := syscall.StringToUTF16Ptr(message)
	pMessageBox.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(caption)), 0x10)
}

func main() {
	// Win32 windows and their message queues are tied to the OS thread that
	// creates them. Go goroutines can otherwise migrate between OS threads.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Resolve required Win32 functions before building the window.
	procs := []*syscall.LazyProc{
		pRegisterClassEx, pCreateWindowEx, pDefWindowProc, pShowWindow, pUpdateWindow,
		pGetMessage, pTranslateMsg, pDispatchMsg, pPostQuitMessage, pBeginPaint,
		pEndPaint, pInvalidateRect, pGetClientRect, pFillRect, pDrawText,
		pSetTextColor, pSetBkMode, pSelectObject, pCreateBrush, pDeleteObject,
		pCreateCompatibleDC, pCreateCompatibleBitmap, pBitBlt, pDeleteDC,
		pCreateFont, pGetModuleHandle, pLoadCursor, pMessageBox, pGetStockObject,
	}
	for _, proc := range procs {
		if err := proc.Find(); err != nil {
			showError("A required Windows API function could not be loaded.\n\n" + err.Error())
			return
		}
	}

	initFonts()
	instance, _, _ := pGetModuleHandle.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, 32512) // IDC_ARROW
	background := uintptr(6)                   // COLOR_WINDOW + 1 system brush

	class := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    syscall.NewCallback(safeWindowProc),
		Instance:   instance,
		Cursor:     cursor,
		Background: background,
		ClassName:  className,
	}
	atom, _, _ := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		cleanupFonts()
		showError("Windows could not register the Rithi Controller window class.")
		return
	}

	// CW_USEDEFAULT is 0x80000000. The initial window can be resized normally.
	const cwUseDefault = uintptr(0x80000000)
	style := uintptr(wsOverlappedWindow | wsVisible)
	hwnd, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(appTitle)),
		style,
		cwUseDefault, cwUseDefault,
		1350, 820,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		cleanupFonts()
		showError("Windows could not create the Rithi Controller window.")
		return
	}

	pShowWindow.Call(hwnd, 1) // SW_SHOWNORMAL
	pUpdateWindow.Call(hwnd)

	var msg message
	for {
		result, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) == -1 {
			showError("Windows failed while waiting for the next window message.")
			break
		}
		if result == 0 { // WM_QUIT
			break
		}
		pTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMsg.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
