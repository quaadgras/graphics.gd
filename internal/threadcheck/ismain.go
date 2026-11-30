package threadcheck

// IsMain asks the engine whether this is its main thread, where that cannot
// be told without it. It is set by the package that reaches the engine
// (graphics.gd), which this one cannot import.
var IsMain = func() bool { return true }
