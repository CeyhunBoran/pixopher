package color

import "testing"

// TestName: the names are stored in documents, so this table is a record of
// them: a line that changes is a change of behavior.
func TestName(t *testing.T) {
	for _, tt := range []struct{ hex, want string }{
		{"#1a1c2c", "dark_blue"},
		{"#5d275d", "dark_purple"},
		{"#b13e53", "red"},
		{"#ef7d57", "orange"},
		{"#ffcd75", "light_yellow"},
		{"#a7f070", "lime"},
		{"#38b764", "green"},
		{"#257179", "teal"},
		{"#29366f", "dark_blue"},
		{"#3b5dc9", "blue"},
		{"#41a6f6", "blue"},
		{"#73eff7", "light_teal"},
		{"#f4f4f4", "white"},
		{"#94b0c2", "light_blue"},
		{"#566c86", "blue"},
		{"#333c57", "dark_blue"},
		{"#7a1f33", "dark_red"},
		{"#ff0000", "red"},
		{"#00ff00", "green"},
		{"#0000ff", "blue"},
		{"#ffff00", "yellow"},
		{"#ff00ff", "pink"},
		{"#00ffff", "light_teal"},
		{"#ff8800", "orange"},
		{"#ffffff", "white"},
		{"#000000", "black"},
		{"#808080", "gray"},
		{"#303030", "dark_gray"},
		{"#8b4513", "brown"},
		{"#ffc0cb", "light_pink"},
		{"#808000", "olive"},
		{"#ffcc99", "light_orange"},
		{"#800080", "purple"},
		{"#4b2a14", "dark_brown"},
		{"#ab5236", "brown"},
		{"#c2c3c7", "light_gray"},
		{"#83769c", "purple"},
		{"#ff000080", "clear_red"},
		{"#1a1c2c40", "clear_dark_blue"},
	} {
		c, err := ParseHex(tt.hex)
		if err != nil {
			t.Fatal(err)
		}
		if got := Name(c); got != tt.want {
			t.Errorf("Name(%s) = %q, want %q", tt.hex, got, tt.want)
		}
	}
}
