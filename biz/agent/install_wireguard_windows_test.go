//go:build windows

package agent

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/require"
)

func TestDecodeMsiexecOutputAndNormalizePath(t *testing.T) {
	// UTF-16LE Chinese error text similar to msiexec output.
	text := "无法打开此安装程序包。"
	u16 := utf16.Encode([]rune(text))
	buf := make([]byte, len(u16)*2)
	for i, r := range u16 {
		binary.LittleEndian.PutUint16(buf[i*2:], r)
	}
	require.Equal(t, text, decodeMsiexecOutput(buf))

	// Invalid UTF-8 raw bytes are sanitized cleanly.
	require.Equal(t, "bad?byte", decodeMsiexecOutput([]byte{'b', 'a', 'd', 0xff, 'b', 'y', 't', 'e'}))

	// Mixed forward/backslashes become pure Windows backslashes.
	require.Equal(t, `C:\Users\Admin\AppData\Local\Temp\vaala-frp-panel-download\a\b.msi`,
		normalizeWindowsMsiPath(`C:\Users\Admin\AppData\Local\Temp/vaala-frp-panel-download/a/b.msi`))
}
