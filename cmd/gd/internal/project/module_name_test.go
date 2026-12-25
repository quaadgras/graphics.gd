package project

import "testing"

func TestModuleName(t *testing.T) {
	for directory, want := range map[string]string{
		"hello":          "hello",
		"my-game_2":      "my-game_2",
		"My Game (2)":    "My-Game-2",
		"Spiel für Zwei": "Spiel-fr-Zwei",
		"ゲーム":            "game",
		"Jane's":         "Janes",
		"...":            "game",
		"con":            "game", // which is not a directory on Windows.
		"v1.2":           "v1.2",
		"image":          "image-game", // which is a package of go's.
	} {
		if got := moduleName(directory); got != want {
			t.Errorf("moduleName(%q) = %q, want %q", directory, got, want)
		}
	}
}

func TestSafePackageName(t *testing.T) {
	for name, want := range map[string][2]string{ // of Android and of Apple.
		"hello":       {"hello", "hello"},
		"my-game_2":   {"my_game_2", "my-game2"},
		"My Game (2)": {"MyGame2", "MyGame2"},
		"2048":        {"game2048", "game2048"},
		"Spiel für 2": {"Spielfr2", "Spielfr2"},
		"ゲーム":         {"game", "game"},
	} {
		if got := AndroidSafePackageName(name); got != want[0] {
			t.Errorf("AndroidSafePackageName(%q) = %q, want %q", name, got, want[0])
		}
		if got := AppleSafePackageName(name); got != want[1] {
			t.Errorf("AppleSafePackageName(%q) = %q, want %q", name, got, want[1])
		}
	}
}
