package pdf

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/signintech/gopdf"
)

func parseSFNTTables(t *testing.T, data []byte) map[string]struct{} {
	t.Helper()
	if len(data) < 12 {
		t.Fatalf("font data too short: %d", len(data))
	}
	sfnt := binary.BigEndian.Uint32(data[0:4])
	if sfnt != 0x00010000 {
		t.Fatalf("unexpected sfnt version: 0x%08x, want 0x00010000", sfnt)
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if len(data) < 12+numTables*16 {
		t.Fatalf("font table directory truncated")
	}
	tables := make(map[string]struct{}, numTables)
	for i := 0; i < numTables; i++ {
		off := 12 + i*16
		tag := string(data[off : off+4])
		tables[tag] = struct{}{}
	}
	return tables
}

func TestEmbeddedFontAndLicense(t *testing.T) {
	ttf := TTFBytes()
	tables := parseSFNTTables(t, ttf)
	if _, ok := tables["glyf"]; !ok {
		t.Fatalf("missing glyf table in embedded TTF")
	}
	for _, forbidden := range []string{"CFF ", "CFF2", "fvar"} {
		if _, ok := tables[forbidden]; ok {
			t.Fatalf("unexpected table %q in static TrueType font", forbidden)
		}
	}

	lic := LicenseText()
	if strings.TrimSpace(lic) == "" {
		t.Fatalf("LicenseText() is empty")
	}
	if !strings.Contains(lic, "SIL Open Font License") || !strings.Contains(lic, "Adobe") {
		t.Fatalf("LicenseText() missing required SIL OFL 1.1 or Adobe notice")
	}
}

func TestEmbeddedFontGlyphCoverage(t *testing.T) {
	var pdf gopdf.GoPdf
	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{W: 210, H: 297},
		Unit:     gopdf.UnitMM,
	})
	if err := pdf.AddTTFFontData("noto", TTFBytes()); err != nil {
		t.Fatalf("AddTTFFontData failed: %v", err)
	}
	if err := pdf.SetFont("noto", "", 10); err != nil {
		t.Fatalf("SetFont failed: %v", err)
	}

	checkRune := func(r rune) {
		t.Helper()
		ok, err := pdf.IsCurrFontContainGlyph(r)
		if err != nil {
			t.Fatalf("IsCurrFontContainGlyph(%q U+%04X) error: %v", r, r, err)
		}
		if !ok {
			t.Fatalf("embedded font missing glyph for %q (U+%04X)", r, r)
		}
	}

	for _, r := range []rune{'　', '（', '）', '(', ')', '~', '-', '>', ',', ' ', '.'} {
		checkRune(r)
	}
	for r := '0'; r <= '9'; r++ {
		checkRune(r)
	}
	for r := 'ぁ'; r <= 'ん'; r++ {
		checkRune(r)
	}
	for r := 'ァ'; r <= 'ン'; r++ {
		checkRune(r)
	}
	checkRune('ー')

	const dormitoryKanji = "清掃割り振り表逆引きシート階担当箇所人数部屋番号自室整美委員指導寮生保安長大浴場補食留洗濯ゴミ分別手前奥側保健衛生"
	for _, r := range dormitoryKanji {
		checkRune(r)
	}
}
