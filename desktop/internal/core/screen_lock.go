package core

// ScreenLocked reports the screen of this session locked; known is false
// when it cannot tell. A click on a notification's button is never
// answered while the screen is locked (Answers.Locked): the lock screen of
// macOS and Windows may show the buttons. Each OS reads its own state:
// screen_lock_darwin.go, screen_lock_windows.go, screen_lock_linux.go.
func ScreenLocked() (locked, known bool) { return screenLocked() }
