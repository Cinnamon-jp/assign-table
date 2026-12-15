package pdf

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/signintech/gopdf"
)

const (
	pageWidthMM      = 210.0
	pageHeightMM     = 297.0
	marginMM         = 12.0
	printableWidthMM = 186.0 // 210 - 2*12
	maxYMM           = 285.0 // 297 - 12
	borderWidthMM    = 0.25

	floorTitleYMM    = 12.0
	floorLabelYMM    = 24.0
	floorTableYMM    = 36.0
	floorRowHeightMM = 7.6
	floorRoomColWMM  = 17.0
	floorTaskColWMM  = 72.0
	floorColWMM      = 89.0
	floorGutterMM    = 8.0
	floorCellPadMM   = 2.0

	revTitleYMM      = 12.0
	revLabelYMM      = 23.0
	revTableTopYMM   = 34.0
	revHeadingHMM    = 7.0
	revContHeadHMM   = 6.0
	revColHeaderHMM  = 7.0
	revSectionGapMM  = 3.0
	revTaskColWMM    = 48.0
	revCountColWMM   = 16.0
	revRoomColWMM    = 122.0
	revCellPadMM     = 2.0
	revLineHeightMM  = 5.0
	revRowPadYMM     = 3.0
)

// Render generates a complete A4 PDF document for vm in memory.
func Render(vm *DocumentViewModel) ([]byte, error) {
	if vm == nil {
		return nil, fmt.Errorf("DocumentViewModel が nil です")
	}
	if err := VerifyCrossView(vm); err != nil {
		return nil, err
	}

	var pdf gopdf.GoPdf
	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{W: pageWidthMM, H: pageHeightMM},
		Unit:     gopdf.UnitMM,
	})
	if err := pdf.AddTTFFontData("noto", TTFBytes()); err != nil {
		return nil, fmt.Errorf("フォントの登録に失敗しました: %w", err)
	}

	for _, fp := range vm.FloorPages {
		if err := renderFloorPage(&pdf, fp); err != nil {
			return nil, err
		}
	}
	if len(vm.ReverseSections) > 0 {
		if err := renderReversePages(&pdf, vm.Title, vm.ReverseSections); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("PDF の書き出しに失敗しました: %w", err)
	}
	return buf.Bytes(), nil
}

func resetDrawColors(pdf *gopdf.GoPdf) {
	pdf.SetLineWidth(borderWidthMM)
	pdf.SetStrokeColor(0, 0, 0)
	pdf.SetFillColor(0, 0, 0)
	pdf.SetTextColor(0, 0, 0)
}

func renderFloorPage(pdf *gopdf.GoPdf, fp FloorPage) error {
	pdf.AddPage()
	resetDrawColors(pdf)

	if err := drawHeaderTitle(pdf, fp.Title, marginMM, floorTitleYMM, printableWidthMM, 16.0, 8.0, 4.0); err != nil {
		return err
	}

	if err := pdf.SetFont("noto", "", 16.0); err != nil {
		return err
	}
	floorLabel := fmt.Sprintf("%d階", fp.Floor)
	pdf.SetXY(marginMM, floorLabelYMM)
	if err := pdf.CellWithOption(&gopdf.Rect{W: printableWidthMM, H: 8.0}, floorLabel, gopdf.CellOption{
		Align: gopdf.Center | gopdf.Top,
	}); err != nil {
		return err
	}

	for colIdx, col := range fp.Columns {
		colX := marginMM
		if colIdx == 1 {
			colX = marginMM + floorColWMM + floorGutterMM
		}
		for rowIdx, row := range col.Rows {
			y := floorTableYMM + float64(rowIdx)*floorRowHeightMM

			// Room cell
			resetDrawColors(pdf)
			pdf.RectFromUpperLeftWithStyle(colX, y, floorRoomColWMM, floorRowHeightMM, "D")
			if err := pdf.SetFont("noto", "", 10.0); err != nil {
				return err
			}
			pdf.SetXY(colX, y)
			if err := pdf.CellWithOption(&gopdf.Rect{W: floorRoomColWMM, H: floorRowHeightMM}, strconv.Itoa(row.Room), gopdf.CellOption{
				Align: gopdf.Center | gopdf.Middle,
			}); err != nil {
				return err
			}

			// Task cell
			taskX := colX + floorRoomColWMM
			resetDrawColors(pdf)
			pdf.RectFromUpperLeftWithStyle(taskX, y, floorTaskColWMM, floorRowHeightMM, "D")
			if row.Task == "" {
				continue
			}

			usableW := floorTaskColWMM - 2*floorCellPadMM
			fontSize, lines, err := fitSingleOrTwoLines(pdf, row.Task, usableW, 10.0, 6.0, 5.5)
			if err != nil {
				return err
			}
			if err := pdf.SetFont("noto", "", fontSize); err != nil {
				return err
			}
			if len(lines) == 1 {
				pdf.SetXY(taskX+floorCellPadMM, y)
				if err := pdf.CellWithOption(&gopdf.Rect{W: usableW, H: floorRowHeightMM}, lines[0], gopdf.CellOption{
					Align: gopdf.Left | gopdf.Middle,
				}); err != nil {
					return err
				}
			} else {
				lineH := 3.2
				topY := y + (floorRowHeightMM-lineH*2)/2
				for li, line := range lines {
					pdf.SetXY(taskX+floorCellPadMM, topY+float64(li)*lineH)
					if err := pdf.CellWithOption(&gopdf.Rect{W: usableW, H: lineH}, line, gopdf.CellOption{
						Align: gopdf.Left | gopdf.Middle,
					}); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

type preparedReverseRow struct {
	taskLines    []string
	taskFontSize float64
	countStr     string
	roomLines    []string
	height       float64
}

func renderReversePages(pdf *gopdf.GoPdf, title string, sections []ReverseFloorSection) error {
	startPage := func() (float64, error) {
		pdf.AddPage()
		resetDrawColors(pdf)
		if err := drawHeaderTitle(pdf, title, marginMM, revTitleYMM, printableWidthMM, 14.0, 8.0, 4.0); err != nil {
			return 0, err
		}
		if err := pdf.SetFont("noto", "", 14.0); err != nil {
			return 0, err
		}
		pdf.SetXY(marginMM, revLabelYMM)
		if err := pdf.CellWithOption(&gopdf.Rect{W: printableWidthMM, H: 7.0}, "逆引きシート", gopdf.CellOption{
			Align: gopdf.Center | gopdf.Top,
		}); err != nil {
			return 0, err
		}
		return revTableTopYMM, nil
	}

	curY, err := startPage()
	if err != nil {
		return err
	}

	for _, sec := range sections {
		rows := make([]preparedReverseRow, len(sec.Rows))
		for i, r := range sec.Rows {
			tSize, tLines, err := fitMultiLineShrink(pdf, r.Task, revTaskColWMM-2*revCellPadMM, 9.5, 6.5)
			if err != nil {
				return err
			}
			rLines, err := wrapRoomNumbers(pdf, r.Rooms, revRoomColWMM-2*revCellPadMM, 9.5)
			if err != nil {
				return err
			}
			nLines := len(tLines)
			if len(rLines) > nLines {
				nLines = len(rLines)
			}
			if nLines < 1 {
				nLines = 1
			}
			rows[i] = preparedReverseRow{
				taskLines:    tLines,
				taskFontSize: tSize,
				countStr:     strconv.Itoa(r.Count),
				roomLines:    rLines,
				height:       float64(nLines)*revLineHeightMM + revRowPadYMM,
			}
		}

		gap := 0.0
		if curY > revTableTopYMM {
			gap = revSectionGapMM
		}
		// Keep-with-next: floor heading + column header + first task row.
		keepHeight := gap + revHeadingHMM + revColHeaderHMM + rows[0].height
		if curY+keepHeight > maxYMM {
			curY, err = startPage()
			if err != nil {
				return err
			}
			gap = 0.0
		}

		curY += gap
		if err := drawFloorSectionHeading(pdf, fmt.Sprintf("%d階", sec.Floor), 12.0, curY, revHeadingHMM); err != nil {
			return err
		}
		curY += revHeadingHMM
		if err := drawReverseColumnHeader(pdf, curY); err != nil {
			return err
		}
		curY += revColHeaderHMM

		for i, row := range rows {
			if i > 0 && curY+row.height > maxYMM {
				curY, err = startPage()
				if err != nil {
					return err
				}
				if err := drawFloorSectionHeading(pdf, fmt.Sprintf("%d階（続き）", sec.Floor), 11.0, curY, revContHeadHMM); err != nil {
					return err
				}
				curY += revContHeadHMM
				if err := drawReverseColumnHeader(pdf, curY); err != nil {
					return err
				}
				curY += revColHeaderHMM
			}
			if err := drawReverseRow(pdf, curY, row); err != nil {
				return err
			}
			curY += row.height
		}
	}
	return nil
}

func drawFloorSectionHeading(pdf *gopdf.GoPdf, text string, fontSize, y, h float64) error {
	resetDrawColors(pdf)
	if err := pdf.SetFont("noto", "", fontSize); err != nil {
		return err
	}
	pdf.SetXY(marginMM, y)
	return pdf.CellWithOption(&gopdf.Rect{W: printableWidthMM, H: h}, text, gopdf.CellOption{
		Align: gopdf.Left | gopdf.Middle,
	})
}

func drawReverseColumnHeader(pdf *gopdf.GoPdf, y float64) error {
	pdf.SetLineWidth(borderWidthMM)
	pdf.SetStrokeColor(0, 0, 0)
	pdf.SetFillColor(238, 238, 238)

	pdf.RectFromUpperLeftWithStyle(marginMM, y, revTaskColWMM, revColHeaderHMM, "FD")
	pdf.RectFromUpperLeftWithStyle(marginMM+revTaskColWMM, y, revCountColWMM, revColHeaderHMM, "FD")
	pdf.RectFromUpperLeftWithStyle(marginMM+revTaskColWMM+revCountColWMM, y, revRoomColWMM, revColHeaderHMM, "FD")

	resetDrawColors(pdf)
	if err := pdf.SetFont("noto", "", 9.5); err != nil {
		return err
	}

	pdf.SetXY(marginMM+revCellPadMM, y)
	if err := pdf.CellWithOption(&gopdf.Rect{W: revTaskColWMM - 2*revCellPadMM, H: revColHeaderHMM}, "担当箇所", gopdf.CellOption{
		Align: gopdf.Left | gopdf.Middle,
	}); err != nil {
		return err
	}

	pdf.SetXY(marginMM+revTaskColWMM, y)
	if err := pdf.CellWithOption(&gopdf.Rect{W: revCountColWMM, H: revColHeaderHMM}, "人数", gopdf.CellOption{
		Align: gopdf.Center | gopdf.Middle,
	}); err != nil {
		return err
	}

	pdf.SetXY(marginMM+revTaskColWMM+revCountColWMM+revCellPadMM, y)
	return pdf.CellWithOption(&gopdf.Rect{W: revRoomColWMM - 2*revCellPadMM, H: revColHeaderHMM}, "部屋番号", gopdf.CellOption{
		Align: gopdf.Left | gopdf.Middle,
	})
}

func drawReverseRow(pdf *gopdf.GoPdf, y float64, row preparedReverseRow) error {
	resetDrawColors(pdf)
	xTask := marginMM
	xCount := marginMM + revTaskColWMM
	xRoom := xCount + revCountColWMM

	pdf.RectFromUpperLeftWithStyle(xTask, y, revTaskColWMM, row.height, "D")
	pdf.RectFromUpperLeftWithStyle(xCount, y, revCountColWMM, row.height, "D")
	pdf.RectFromUpperLeftWithStyle(xRoom, y, revRoomColWMM, row.height, "D")

	// Task column
	if err := pdf.SetFont("noto", "", row.taskFontSize); err != nil {
		return err
	}
	taskBlockH := float64(len(row.taskLines)) * revLineHeightMM
	taskTopY := y + (row.height-taskBlockH)/2
	for i, line := range row.taskLines {
		pdf.SetXY(xTask+revCellPadMM, taskTopY+float64(i)*revLineHeightMM)
		if err := pdf.CellWithOption(&gopdf.Rect{W: revTaskColWMM - 2*revCellPadMM, H: revLineHeightMM}, line, gopdf.CellOption{
			Align: gopdf.Left | gopdf.Middle,
		}); err != nil {
			return err
		}
	}

	// Count column
	if err := pdf.SetFont("noto", "", 9.5); err != nil {
		return err
	}
	pdf.SetXY(xCount, y)
	if err := pdf.CellWithOption(&gopdf.Rect{W: revCountColWMM, H: row.height}, row.countStr, gopdf.CellOption{
		Align: gopdf.Center | gopdf.Middle,
	}); err != nil {
		return err
	}

	// Room numbers column
	roomBlockH := float64(len(row.roomLines)) * revLineHeightMM
	roomTopY := y + (row.height-roomBlockH)/2
	for i, line := range row.roomLines {
		pdf.SetXY(xRoom+revCellPadMM, roomTopY+float64(i)*revLineHeightMM)
		if err := pdf.CellWithOption(&gopdf.Rect{W: revRoomColWMM - 2*revCellPadMM, H: revLineHeightMM}, line, gopdf.CellOption{
			Align: gopdf.Left | gopdf.Middle,
		}); err != nil {
			return err
		}
	}
	return nil
}

func drawHeaderTitle(pdf *gopdf.GoPdf, title string, x, y, maxW, startSize, minSize, lineStep float64) error {
	for size := startSize; size >= minSize-1e-6; size -= 0.5 {
		if err := pdf.SetFont("noto", "", size); err != nil {
			return err
		}
		w, err := pdf.MeasureTextWidth(title)
		if err != nil {
			return err
		}
		if w <= maxW {
			pdf.SetXY(x, y)
			return pdf.CellWithOption(&gopdf.Rect{W: maxW, H: lineStep + 2.0}, title, gopdf.CellOption{
				Align: gopdf.Left | gopdf.Top,
			})
		}
	}

	if err := pdf.SetFont("noto", "", minSize); err != nil {
		return err
	}
	lines, err := wrapRunesToLines(pdf, title, maxW, 2)
	if err != nil {
		return err
	}
	for i, line := range lines {
		pdf.SetXY(x, y+float64(i)*lineStep)
		if err := pdf.CellWithOption(&gopdf.Rect{W: maxW, H: lineStep}, line, gopdf.CellOption{
			Align: gopdf.Left | gopdf.Top,
		}); err != nil {
			return err
		}
	}
	return nil
}

func fitSingleOrTwoLines(pdf *gopdf.GoPdf, text string, maxW, startSize, minSingleSize, wrapSize float64) (float64, []string, error) {
	for size := startSize; size >= minSingleSize-1e-6; size -= 0.5 {
		if err := pdf.SetFont("noto", "", size); err != nil {
			return 0, nil, err
		}
		w, err := pdf.MeasureTextWidth(text)
		if err != nil {
			return 0, nil, err
		}
		if w <= maxW {
			return size, []string{text}, nil
		}
	}

	if err := pdf.SetFont("noto", "", wrapSize); err != nil {
		return 0, nil, err
	}
	lines, err := wrapRunesToLines(pdf, text, maxW, 2)
	if err != nil {
		return 0, nil, err
	}
	return wrapSize, lines, nil
}

func fitMultiLineShrink(pdf *gopdf.GoPdf, text string, maxW, startSize, minSize float64) (float64, []string, error) {
	for size := startSize; size >= minSize-1e-6; size -= 0.5 {
		if err := pdf.SetFont("noto", "", size); err != nil {
			return 0, nil, err
		}
		w, err := pdf.MeasureTextWidth(text)
		if err != nil {
			return 0, nil, err
		}
		if w <= maxW {
			return size, []string{text}, nil
		}
	}

	if err := pdf.SetFont("noto", "", minSize); err != nil {
		return 0, nil, err
	}
	lines, err := wrapRunesToLines(pdf, text, maxW, 0)
	if err != nil {
		return 0, nil, err
	}
	return minSize, lines, nil
}

// wrapRunesToLines wraps s by rune widths against maxW. If maxLines > 0, truncates the final
// line with "..." when text exceeds maxLines.
func wrapRunesToLines(pdf *gopdf.GoPdf, s string, maxW float64, maxLines int) ([]string, error) {
	runes := []rune(s)
	if len(runes) == 0 {
		return []string{""}, nil
	}
	var lines []string
	start := 0
	for start < len(runes) {
		if maxLines > 0 && len(lines) == maxLines-1 {
			rest := string(runes[start:])
			w, err := pdf.MeasureTextWidth(rest)
			if err != nil {
				return nil, err
			}
			if w <= maxW {
				lines = append(lines, rest)
				return lines, nil
			}
			truncated, err := truncateWithEllipsis(pdf, runes[start:], maxW)
			if err != nil {
				return nil, err
			}
			lines = append(lines, truncated)
			return lines, nil
		}

		end := start + 1
		for end <= len(runes) {
			w, err := pdf.MeasureTextWidth(string(runes[start:end]))
			if err != nil {
				return nil, err
			}
			if w > maxW {
				if end > start+1 {
					end--
				}
				break
			}
			end++
		}
		if end > len(runes) {
			end = len(runes)
		}
		lines = append(lines, string(runes[start:end]))
		start = end
	}
	return lines, nil
}

func truncateWithEllipsis(pdf *gopdf.GoPdf, runes []rune, maxW float64) (string, error) {
	for n := len(runes); n >= 1; n-- {
		candidate := string(runes[:n]) + "..."
		w, err := pdf.MeasureTextWidth(candidate)
		if err != nil {
			return "", err
		}
		if w <= maxW {
			return candidate, nil
		}
	}
	return "...", nil
}

// wrapRoomNumbers wraps ascending room numbers at ", " token boundaries, retaining trailing
// commas on non-final lines and never splitting digits mid-number.
func wrapRoomNumbers(pdf *gopdf.GoPdf, rooms []int, maxW, fontSize float64) ([]string, error) {
	if len(rooms) == 0 {
		return []string{""}, nil
	}
	if err := pdf.SetFont("noto", "", fontSize); err != nil {
		return nil, err
	}

	tokens := make([]string, len(rooms))
	for i, r := range rooms {
		s := strconv.Itoa(r)
		if i < len(rooms)-1 {
			s += ","
		}
		tokens[i] = s
	}

	var lines []string
	var cur strings.Builder
	for _, tok := range tokens {
		if cur.Len() == 0 {
			cur.WriteString(tok)
			continue
		}
		candidate := cur.String() + " " + tok
		w, err := pdf.MeasureTextWidth(candidate)
		if err != nil {
			return nil, err
		}
		if w <= maxW {
			cur.WriteByte(' ')
			cur.WriteString(tok)
		} else {
			lines = append(lines, cur.String())
			cur.Reset()
			cur.WriteString(tok)
		}
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines, nil
}
