package Browser

// SetAutoplay lets the pages of all Browsers start to play sound by
// themselves: an autoplay attribute, or a script, as the page loads.
// Browsers keep a page silent otherwise, until the user has clicked or
// typed in it: its play() is refused with a NotAllowedError, though muted
// video plays. That is the default here too, except on macOS and with
// Firefox, where sound always plays.
//
// Call it before the first Browser enters the tree: later calls may do
// nothing, as the engine is already running. It does nothing on Android
// yet, and on the web, where the player's browser decides, it only lets
// other sites' pages play sound as soon as Serve's may: once the player has
// clicked in the game.
func SetAutoplay(on bool) { autoplay = on }

var autoplay bool

// chromeAutoplay is the argument for SetAutoplay that browsers of
// Chromium's family take, WebView2 among them.
const chromeAutoplay = "--autoplay-policy=no-user-gesture-required"
