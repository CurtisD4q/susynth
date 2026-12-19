package audio

import "strings"

// dropConversions is a printf format with its conversions (%s, %d, %li,
// %.*s, …) left out and %% as %: what can be said of a message whose
// arguments are not read.
func dropConversions(format string) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			b.WriteByte(format[i])
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		// flags, width, precision and length, then the conversion's letter
		j := i + 1
		for j < len(format) && strings.IndexByte("-+ #0123456789.*hlLqjzt", format[j]) >= 0 {
			j++
		}
		i = j // the letter (or the end)
	}
	return b.String()
}
