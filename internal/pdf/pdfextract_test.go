package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

type pdfObject struct {
	id     int
	dict   string
	stream []byte
}

type mediaBox struct {
	w float64
	h float64
}

type extractedPDF struct {
	PageCount  int
	MediaBoxes []mediaBox
	PageTexts  []string
}

var (
	objHeaderRe  = regexp.MustCompile(`(?m)^(\d+)\s+\d+\s+obj\b`)
	countRe      = regexp.MustCompile(`/Type\s*/Pages\b[\s\S]*?/Count\s+(\d+)`)
	mediaBoxRe   = regexp.MustCompile(`/MediaBox\s*\[\s*([0-9.-]+)\s+([0-9.-]+)\s+([0-9.-]+)\s+([0-9.-]+)\s*\]`)
	contentsRe   = regexp.MustCompile(`/Contents\s+(\d+)\s+\d+\s+R`)
	contentsArr  = regexp.MustCompile(`/Contents\s*\[([^\]]+)\]`)
	refRe        = regexp.MustCompile(`(\d+)\s+\d+\s+R`)
	toUnicodeRe  = regexp.MustCompile(`/ToUnicode\s+(\d+)\s+\d+\s+R`)
	fontRefRe    = regexp.MustCompile(`/(F\d+)\s+(\d+)\s+\d+\s+R`)
	fontDictRe   = regexp.MustCompile(`/Font\s*<<([^>]*)>>`)
	fontObjRefRe = regexp.MustCompile(`/Font\s+(\d+)\s+\d+\s+R`)
)

func parsePDFForTest(data []byte) (*extractedPDF, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-1.")) {
		return nil, fmt.Errorf("missing %%PDF-1. header")
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		return nil, fmt.Errorf("missing %%EOF trailer")
	}

	objs := make(map[int]pdfObject)
	locs := objHeaderRe.FindAllIndex(data, -1)
	for i, loc := range locs {
		endLimit := len(data)
		if i+1 < len(locs) {
			endLimit = locs[i+1][0]
		}
		chunk := data[loc[0]:endLimit]
		endObjIdx := bytes.Index(chunk, []byte("endobj"))
		if endObjIdx < 0 {
			continue
		}
		headerSub := objHeaderRe.FindSubmatch(chunk)
		id, _ := strconv.Atoi(string(headerSub[1]))
		body := chunk[len(headerSub[0]):endObjIdx]

		streamKW := []byte("stream")
		sIdx := bytes.Index(body, streamKW)
		endSIdx := bytes.LastIndex(body, []byte("endstream"))
		var dict string
		var stream []byte
		if sIdx >= 0 && endSIdx > sIdx {
			dict = string(body[:sIdx])
			rawStart := sIdx + len(streamKW)
			if rawStart < len(body) && body[rawStart] == '\r' {
				rawStart++
			}
			if rawStart < len(body) && body[rawStart] == '\n' {
				rawStart++
			}
			rawEnd := endSIdx
			if rawEnd > rawStart && body[rawEnd-1] == '\n' {
				rawEnd--
			}
			if rawEnd > rawStart && body[rawEnd-1] == '\r' {
				rawEnd--
			}
			rawStream := body[rawStart:rawEnd]
			if strings.Contains(dict, "/FlateDecode") {
				zr, err := zlib.NewReader(bytes.NewReader(rawStream))
				if err != nil {
					return nil, fmt.Errorf("obj %d zlib open: %w", id, err)
				}
				dec, err := io.ReadAll(zr)
				_ = zr.Close()
				if err != nil {
					return nil, fmt.Errorf("obj %d zlib read: %w", id, err)
				}
				stream = dec
			} else {
				stream = rawStream
			}
		} else {
			dict = string(body)
		}
		objs[id] = pdfObject{id: id, dict: dict, stream: stream}
	}

	out := &extractedPDF{}
	var inheritedMediaBox *mediaBox
	// Find /Count and optional inherited /MediaBox in /Type /Pages
	for _, obj := range objs {
		if m := countRe.FindStringSubmatch(obj.dict); len(m) == 2 {
			c, _ := strconv.Atoi(m[1])
			if c > out.PageCount {
				out.PageCount = c
			}
		}
		if regexp.MustCompile(`/Type\s*/Pages\b`).MatchString(obj.dict) {
			if mb := mediaBoxRe.FindStringSubmatch(obj.dict); len(mb) == 5 {
				x0, _ := strconv.ParseFloat(mb[1], 64)
				y0, _ := strconv.ParseFloat(mb[2], 64)
				x1, _ := strconv.ParseFloat(mb[3], 64)
				y1, _ := strconv.ParseFloat(mb[4], 64)
				inheritedMediaBox = &mediaBox{w: x1 - x0, h: y1 - y0}
			}
		}
	}

	// Build CMaps per font object ID
	fontCMaps := make(map[int]map[uint16]string)
	for id, obj := range objs {
		if m := toUnicodeRe.FindStringSubmatch(obj.dict); len(m) == 2 {
			cmapID, _ := strconv.Atoi(m[1])
			if cmapObj, ok := objs[cmapID]; ok {
				fontCMaps[id] = parseToUnicodeCMap(string(cmapObj.stream))
			}
		}
	}

	// Collect Page objects in ascending object ID order (gopdf emits pages sequentially).
	var pageIDs []int
	for id, obj := range objs {
		if regexp.MustCompile(`/Type\s*/Page\b`).MatchString(obj.dict) {
			pageIDs = append(pageIDs, id)
		}
	}
	// Sort pageIDs ascending
	for i := 0; i < len(pageIDs); i++ {
		for j := i + 1; j < len(pageIDs); j++ {
			if pageIDs[j] < pageIDs[i] {
				pageIDs[i], pageIDs[j] = pageIDs[j], pageIDs[i]
			}
		}
	}

	for _, pid := range pageIDs {
		pobj := objs[pid]
		if mb := mediaBoxRe.FindStringSubmatch(pobj.dict); len(mb) == 5 {
			x0, _ := strconv.ParseFloat(mb[1], 64)
			y0, _ := strconv.ParseFloat(mb[2], 64)
			x1, _ := strconv.ParseFloat(mb[3], 64)
			y1, _ := strconv.ParseFloat(mb[4], 64)
			out.MediaBoxes = append(out.MediaBoxes, mediaBox{w: x1 - x0, h: y1 - y0})
		} else if inheritedMediaBox != nil {
			out.MediaBoxes = append(out.MediaBoxes, *inheritedMediaBox)
		}

		// Resolve fonts for this page
		pageFonts := make(map[string]map[uint16]string)
		extractFonts := func(dict string) {
			for _, fm := range fontRefRe.FindAllStringSubmatch(dict, -1) {
				fid, _ := strconv.Atoi(fm[2])
				if cmap, ok := fontCMaps[fid]; ok {
					pageFonts[fm[1]] = cmap
				}
			}
		}
		if fd := fontDictRe.FindStringSubmatch(pobj.dict); len(fd) == 2 {
			extractFonts(fd[1])
		}
		if fr := fontObjRefRe.FindStringSubmatch(pobj.dict); len(fr) == 2 {
			fid, _ := strconv.Atoi(fr[1])
			if fobj, ok := objs[fid]; ok {
				extractFonts(fobj.dict)
			}
		}
		// Fallback: merge all fontCMaps if font resource lives in /Resources ref
		if len(pageFonts) == 0 {
			for _, obj := range objs {
				if strings.Contains(obj.dict, "/Font") {
					extractFonts(obj.dict)
				}
			}
		}

		var contentBytes bytes.Buffer
		if cm := contentsRe.FindStringSubmatch(pobj.dict); len(cm) == 2 {
			cid, _ := strconv.Atoi(cm[1])
			contentBytes.Write(objs[cid].stream)
		} else if ca := contentsArr.FindStringSubmatch(pobj.dict); len(ca) == 2 {
			for _, rm := range refRe.FindAllStringSubmatch(ca[1], -1) {
				cid, _ := strconv.Atoi(rm[1])
				contentBytes.Write(objs[cid].stream)
				contentBytes.WriteByte('\n')
			}
		}
		out.PageTexts = append(out.PageTexts, decodePageContent(contentBytes.String(), pageFonts, fontCMaps))
	}

	return out, nil
}

func parseToUnicodeCMap(cmap string) map[uint16]string {
	m := make(map[uint16]string)

	bfCharRe := regexp.MustCompile(`(?s)beginbfchar\s*(.*?)\s*endbfchar`)
	pairRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	for _, blk := range bfCharRe.FindAllStringSubmatch(cmap, -1) {
		for _, pm := range pairRe.FindAllStringSubmatch(blk[1], -1) {
			code, err1 := strconv.ParseUint(pm[1], 16, 16)
			if err1 != nil {
				continue
			}
			if str, ok := decodeUTF16BEHex(pm[2]); ok {
				m[uint16(code)] = str
			}
		}
	}

	bfRangeRe := regexp.MustCompile(`(?s)beginbfrange\s*(.*?)\s*endbfrange`)
	rangeSeqRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	rangeArrRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*\[([^\]]+)\]`)
	hexTokenRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
	for _, blk := range bfRangeRe.FindAllStringSubmatch(cmap, -1) {
		for _, rm := range rangeSeqRe.FindAllStringSubmatch(blk[1], -1) {
			start, _ := strconv.ParseUint(rm[1], 16, 16)
			end, _ := strconv.ParseUint(rm[2], 16, 16)
			dstStart, _ := strconv.ParseUint(rm[3], 16, 32)
			for c := start; c <= end; c++ {
				r := rune(dstStart + (c - start))
				m[uint16(c)] = string(r)
			}
		}
		for _, am := range rangeArrRe.FindAllStringSubmatch(blk[1], -1) {
			start, _ := strconv.ParseUint(am[1], 16, 16)
			end, _ := strconv.ParseUint(am[2], 16, 16)
			toks := hexTokenRe.FindAllStringSubmatch(am[3], -1)
			for idx, tok := range toks {
				c := start + uint64(idx)
				if c > end {
					break
				}
				if str, ok := decodeUTF16BEHex(tok[1]); ok {
					m[uint16(c)] = str
				}
			}
		}
	}
	return m
}

func decodeUTF16BEHex(h string) (string, bool) {
	if len(h)%2 == 1 {
		h = "0" + h
	}
	b, err := hex.DecodeString(h)
	if err != nil || len(b) == 0 {
		return "", false
	}
	if len(b)%2 == 1 {
		b = append([]byte{0}, b...)
	}
	u16 := make([]uint16, len(b)/2)
	for i := 0; i < len(u16); i++ {
		u16[i] = binary.BigEndian.Uint16(b[2*i : 2*i+2])
	}
	return string(utf16.Decode(u16)), true
}

func decodePageContent(stream string, pageFonts map[string]map[uint16]string, allCMaps map[int]map[uint16]string) string {
	var merged map[uint16]string
	for _, cm := range pageFonts {
		merged = cm
		break
	}
	if merged == nil {
		for _, cm := range allCMaps {
			merged = cm
			break
		}
	}

	var b strings.Builder
	tfRe := regexp.MustCompile(`/(F\d+)\s+[0-9.]+\s+Tf`)
	tjHexRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*Tj`)
	tjArrRe := regexp.MustCompile(`\[([^\]]+)\]\s*TJ`)
	hexRe := regexp.MustCompile(`<([0-9A-Fa-f]+)>`)

	active := merged
	lines := strings.Split(stream, "\n")
	for _, line := range lines {
		if tm := tfRe.FindStringSubmatch(line); len(tm) == 2 {
			if cm, ok := pageFonts[tm[1]]; ok {
				active = cm
			}
		}
		if hm := tjHexRe.FindStringSubmatch(line); len(hm) == 2 {
			b.WriteString(decodeHexGlyphs(hm[1], active))
			b.WriteByte('\n')
		} else if am := tjArrRe.FindStringSubmatch(line); len(am) == 2 {
			for _, h := range hexRe.FindAllStringSubmatch(am[1], -1) {
				b.WriteString(decodeHexGlyphs(h[1], active))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func decodeHexGlyphs(h string, cmap map[uint16]string) string {
	b, err := hex.DecodeString(h)
	if err != nil {
		return ""
	}
	var out strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		code := binary.BigEndian.Uint16(b[i : i+2])
		if s, ok := cmap[code]; ok {
			out.WriteString(s)
		}
	}
	return out.String()
}
