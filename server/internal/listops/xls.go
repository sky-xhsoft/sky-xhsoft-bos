package listops

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Excel 97-2003 (BIFF8) workbooks inside an OLE2 compound document, as the original
// system's POI HSSF export wrote them and its import read them.

const (
	cfbSector     = 512
	cfbMiniCutoff = 4096
	cfbFree       = 0xFFFFFFFF
	cfbEnd        = 0xFFFFFFFE
	cfbFATSect    = 0xFFFFFFFD
	cfbDIFATSect  = 0xFFFFFFFC
	xlsMaxRows    = 65535
)

var cfbSignature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// cfbWrite wraps one "Workbook" stream in a version 3 compound document.
func cfbWrite(stream []byte) []byte {
	if len(stream) < cfbMiniCutoff {
		stream = append(stream, make([]byte, cfbMiniCutoff-len(stream))...)
	}
	dataSectors := (len(stream) + cfbSector - 1) / cfbSector
	fatSectors, difatSectors := 0, 0
	for {
		total := dataSectors + 1 + fatSectors + difatSectors
		needFAT := (total + 127) / 128
		needDIFAT := 0
		if needFAT > 109 {
			needDIFAT = (needFAT - 109 + 126) / 127
		}
		if needFAT == fatSectors && needDIFAT == difatSectors {
			break
		}
		fatSectors, difatSectors = needFAT, needDIFAT
	}
	dirSector := dataSectors
	firstFAT := dirSector + 1
	firstDIFAT := firstFAT + fatSectors
	total := firstDIFAT + difatSectors
	fat := make([]uint32, fatSectors*128)
	for i := range fat {
		fat[i] = cfbFree
	}
	for i := 0; i < dataSectors; i++ {
		fat[i] = uint32(i + 1)
	}
	fat[dataSectors-1] = cfbEnd
	fat[dirSector] = cfbEnd
	for i := 0; i < fatSectors; i++ {
		fat[firstFAT+i] = cfbFATSect
	}
	for i := 0; i < difatSectors; i++ {
		fat[firstDIFAT+i] = cfbDIFATSect
	}
	out := make([]byte, cfbSector*(1+total))
	le := binary.LittleEndian
	h := out[:cfbSector]
	copy(h, cfbSignature)
	le.PutUint16(h[24:], 0x003E)
	le.PutUint16(h[26:], 0x0003)
	le.PutUint16(h[28:], 0xFFFE)
	le.PutUint16(h[30:], 9)
	le.PutUint16(h[32:], 6)
	le.PutUint32(h[44:], uint32(fatSectors))
	le.PutUint32(h[48:], uint32(dirSector))
	le.PutUint32(h[56:], cfbMiniCutoff)
	le.PutUint32(h[60:], cfbEnd)
	le.PutUint32(h[68:], cfbEnd)
	if difatSectors > 0 {
		le.PutUint32(h[68:], uint32(firstDIFAT))
	}
	le.PutUint32(h[72:], uint32(difatSectors))
	for i := 0; i < 109; i++ {
		v := uint32(cfbFree)
		if i < fatSectors {
			v = uint32(firstFAT + i)
		}
		le.PutUint32(h[76+4*i:], v)
	}
	sector := func(n int) []byte { return out[cfbSector*(n+1) : cfbSector*(n+2)] }
	for i := 0; i < dataSectors; i++ {
		end := (i + 1) * cfbSector
		if end > len(stream) {
			end = len(stream)
		}
		copy(sector(i), stream[i*cfbSector:end])
	}
	dir := sector(dirSector)
	entry := func(slot int, name string, kind, child uint32, start uint32, size uint32) {
		e := dir[128*slot : 128*(slot+1)]
		units := utf16.Encode([]rune(name))
		for i, u := range units {
			le.PutUint16(e[2*i:], u)
		}
		le.PutUint16(e[64:], uint16(2*len(units)+2))
		e[66] = byte(kind)
		e[67] = 1
		le.PutUint32(e[68:], cfbFree)
		le.PutUint32(e[72:], cfbFree)
		le.PutUint32(e[76:], child)
		le.PutUint32(e[116:], start)
		le.PutUint32(e[120:], size)
	}
	entry(0, "Root Entry", 5, 1, cfbEnd, 0)
	entry(1, "Workbook", 2, cfbFree, 0, uint32(len(stream)))
	for slot := 2; slot < 4; slot++ {
		e := dir[128*slot : 128*(slot+1)]
		le.PutUint32(e[68:], cfbFree)
		le.PutUint32(e[72:], cfbFree)
		le.PutUint32(e[76:], cfbFree)
	}
	for i := 0; i < fatSectors; i++ {
		s := sector(firstFAT + i)
		for j := 0; j < 128; j++ {
			le.PutUint32(s[4*j:], fat[i*128+j])
		}
	}
	for i := 0; i < difatSectors; i++ {
		s := sector(firstDIFAT + i)
		for j := 0; j < 127; j++ {
			v := uint32(cfbFree)
			if k := 109 + i*127 + j; k < fatSectors {
				v = uint32(firstFAT + k)
			}
			le.PutUint32(s[4*j:], v)
		}
		next := uint32(cfbEnd)
		if i+1 < difatSectors {
			next = uint32(firstDIFAT + i + 1)
		}
		le.PutUint32(s[508:], next)
	}
	return out
}

// cfbWorkbook returns the "Workbook" stream of a compound document.
func cfbWorkbook(data []byte) ([]byte, error) {
	bad := Reject(422, "XLS文件无效")
	if len(data) < cfbSector || !bytes.Equal(data[:8], cfbSignature) {
		return nil, bad
	}
	le := binary.LittleEndian
	shift := le.Uint16(data[30:])
	if shift != 9 && shift != 12 {
		return nil, bad
	}
	size := 1 << shift
	sectors := (len(data) - size) / size
	if sectors <= 0 {
		return nil, bad
	}
	sectorAt := func(n uint32) ([]byte, bool) {
		if int64(n) >= int64(sectors) {
			return nil, false
		}
		start := size * (int(n) + 1)
		return data[start : start+size], true
	}
	fatIDs := []uint32{}
	for i := 0; i < 109; i++ {
		if v := le.Uint32(data[76+4*i:]); v < cfbDIFATSect {
			fatIDs = append(fatIDs, v)
		}
	}
	next := le.Uint32(data[68:])
	for hops := 0; next < cfbDIFATSect; hops++ {
		s, ok := sectorAt(next)
		if !ok || hops > sectors {
			return nil, bad
		}
		per := size/4 - 1
		for j := 0; j < per; j++ {
			if v := le.Uint32(s[4*j:]); v < cfbDIFATSect {
				fatIDs = append(fatIDs, v)
			}
		}
		next = le.Uint32(s[4*per:])
	}
	fat := []uint32{}
	for _, id := range fatIDs {
		s, ok := sectorAt(id)
		if !ok {
			return nil, bad
		}
		for j := 0; j < size/4; j++ {
			fat = append(fat, le.Uint32(s[4*j:]))
		}
	}
	chain := func(start uint32, table []uint32, read func(uint32) ([]byte, bool), limit int) ([]byte, error) {
		var out []byte
		for n, hops := start, 0; n != cfbEnd; hops++ {
			if hops > len(table) || int(n) >= len(table) {
				return nil, bad
			}
			s, ok := read(n)
			if !ok {
				return nil, bad
			}
			out = append(out, s...)
			if len(out) > limit {
				return nil, Reject(413, "工作簿内容超限")
			}
			n = table[n]
		}
		return out, nil
	}
	dir, err := chain(le.Uint32(data[48:]), fat, sectorAt, MaxWorkbookBytes)
	if err != nil {
		return nil, err
	}
	var root, book []byte
	for off := 0; off+128 <= len(dir); off += 128 {
		e := dir[off : off+128]
		n := int(le.Uint16(e[64:]))
		if n < 2 || n > 64 {
			continue
		}
		units := make([]uint16, n/2-1)
		for i := range units {
			units[i] = le.Uint16(e[2*i:])
		}
		name := string(utf16.Decode(units))
		switch {
		case e[66] == 5:
			root = e
		case e[66] == 2 && (name == "Workbook" || name == "WORKBOOK"):
			book = e
		case e[66] == 2 && name == "Book":
			return nil, Reject(422, "仅支持Excel 97-2003（BIFF8）格式的XLS文件")
		}
	}
	if book == nil || root == nil {
		return nil, bad
	}
	length := int(le.Uint32(book[120:]))
	if length > MaxWorkbookBytes {
		return nil, Reject(413, "工作簿内容超限")
	}
	start := le.Uint32(book[116:])
	var stream []byte
	if length >= int(le.Uint32(data[56:])) {
		stream, err = chain(start, fat, sectorAt, MaxWorkbookBytes)
	} else {
		ministream, e := chain(le.Uint32(root[116:]), fat, sectorAt, MaxWorkbookBytes)
		if e != nil {
			return nil, e
		}
		minifatRaw, e := chain(le.Uint32(data[60:]), fat, sectorAt, MaxWorkbookBytes)
		if e != nil {
			return nil, e
		}
		minifat := make([]uint32, len(minifatRaw)/4)
		for i := range minifat {
			minifat[i] = le.Uint32(minifatRaw[4*i:])
		}
		mini := func(n uint32) ([]byte, bool) {
			if int(n+1)*64 > len(ministream) {
				return nil, false
			}
			return ministream[int(n)*64 : int(n+1)*64], true
		}
		stream, err = chain(start, minifat, mini, MaxWorkbookBytes)
	}
	if err != nil {
		return nil, err
	}
	if len(stream) < length {
		return nil, bad
	}
	return stream[:length], nil
}

// ExcelDateFormat reports whether a number format renders a date, and whether it shows time.
func ExcelDateFormat(id int, code string) (isDate, hasTime bool) {
	switch {
	case id >= 14 && id <= 17, id == 30, id == 31, id == 57, id == 58:
		return true, false
	case id == 18 || id == 19 || id == 20 || id == 21 || id == 22 || id == 45 || id == 46 || id == 47:
		return true, id == 22 || id >= 18 && id <= 21 || id >= 45
	}
	if code == "" {
		return false, false
	}
	var plain strings.Builder
	quoted, bracket := false, false
	for _, r := range strings.ToLower(code) {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '[':
			bracket = true
		case r == ']':
			bracket = false
		case bracket:
		default:
			plain.WriteRune(r)
		}
	}
	p := plain.String()
	if strings.ContainsAny(p, "ymd") {
		return true, strings.ContainsAny(p, "hs")
	}
	return false, false
}

// ExcelSerialText renders a date serial the way imports expect dates and date-times.
func ExcelSerialText(serial float64, date1904, withTime bool) string {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	t := base.Add(time.Duration(math.Round(serial*86400)) * time.Second)
	if withTime || t.Hour() != 0 || t.Minute() != 0 || t.Second() != 0 {
		return t.Format("2006-01-02 15:04:05")
	}
	return t.Format("2006-01-02")
}

func excelNumberText(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

type biffReader struct {
	data []byte
	pos  int
}

func (r *biffReader) next() (uint16, []byte, bool) {
	if r.pos+4 > len(r.data) {
		return 0, nil, false
	}
	id := binary.LittleEndian.Uint16(r.data[r.pos:])
	n := int(binary.LittleEndian.Uint16(r.data[r.pos+2:]))
	if r.pos+4+n > len(r.data) {
		return 0, nil, false
	}
	body := r.data[r.pos+4 : r.pos+4+n]
	r.pos += 4 + n
	return id, body, true
}

// biffString reads an XLUnicodeString (16-bit length) or, with short, a ShortXLUnicodeString.
func biffString(b []byte, short bool) (string, int, error) {
	pos, n := 0, 0
	if short {
		if len(b) < 2 {
			return "", 0, fmt.Errorf("short string")
		}
		n, pos = int(b[0]), 1
	} else {
		if len(b) < 3 {
			return "", 0, fmt.Errorf("short string")
		}
		n, pos = int(binary.LittleEndian.Uint16(b)), 2
	}
	flags := b[pos]
	pos++
	runs, ext := 0, 0
	if flags&0x08 != 0 {
		runs = int(binary.LittleEndian.Uint16(b[pos:]))
		pos += 2
	}
	if flags&0x04 != 0 {
		ext = int(binary.LittleEndian.Uint32(b[pos:]))
		pos += 4
	}
	text, used, err := biffChars(b[pos:], n, flags&1 != 0)
	if err != nil {
		return "", 0, err
	}
	return text, pos + used + 4*runs + ext, nil
}

func biffChars(b []byte, n int, wide bool) (string, int, error) {
	if !wide {
		if len(b) < n {
			return "", 0, fmt.Errorf("truncated")
		}
		units := make([]uint16, n)
		for i := 0; i < n; i++ {
			units[i] = uint16(b[i])
		}
		return string(utf16.Decode(units)), n, nil
	}
	if len(b) < 2*n {
		return "", 0, fmt.Errorf("truncated")
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(units)), 2 * n, nil
}

// parseSST reads the shared strings, whose characters may continue in CONTINUE records;
// each continuation of character data starts with a new high-byte flag.
func parseSST(parts [][]byte) ([]string, error) {
	if len(parts) == 0 || len(parts[0]) < 8 {
		return nil, fmt.Errorf("sst")
	}
	unique := int(binary.LittleEndian.Uint32(parts[0][4:]))
	part, pos := 0, 8
	cur := parts[0]
	need := func(k int) error {
		for pos+k > len(cur) {
			if pos < len(cur) || part+1 >= len(parts) {
				return fmt.Errorf("sst truncated")
			}
			part++
			cur, pos = parts[part], 0
		}
		return nil
	}
	skip := func(k int) error {
		for k > 0 {
			if pos >= len(cur) {
				if part+1 >= len(parts) {
					return fmt.Errorf("sst truncated")
				}
				part++
				cur, pos = parts[part], 0
			}
			step := k
			if left := len(cur) - pos; step > left {
				step = left
			}
			pos += step
			k -= step
		}
		return nil
	}
	out := make([]string, 0, unique)
	for len(out) < unique {
		if err := need(3); err != nil {
			return nil, err
		}
		n := int(binary.LittleEndian.Uint16(cur[pos:]))
		flags := cur[pos+2]
		pos += 3
		runs, ext := 0, 0
		if flags&0x08 != 0 {
			if err := need(2); err != nil {
				return nil, err
			}
			runs = int(binary.LittleEndian.Uint16(cur[pos:]))
			pos += 2
		}
		if flags&0x04 != 0 {
			if err := need(4); err != nil {
				return nil, err
			}
			ext = int(binary.LittleEndian.Uint32(cur[pos:]))
			pos += 4
		}
		wide := flags&1 != 0
		units := make([]uint16, 0, n)
		for len(units) < n {
			if pos >= len(cur) {
				if part+1 >= len(parts) || len(parts[part+1]) == 0 {
					return nil, fmt.Errorf("sst truncated")
				}
				part++
				cur, pos = parts[part], 0
				wide = cur[0]&1 != 0
				pos = 1
			}
			if wide {
				if pos+2 > len(cur) {
					return nil, fmt.Errorf("sst split char")
				}
				units = append(units, binary.LittleEndian.Uint16(cur[pos:]))
				pos += 2
			} else {
				units = append(units, uint16(cur[pos]))
				pos++
			}
		}
		if err := skip(4*runs + ext); err != nil {
			return nil, err
		}
		out = append(out, string(utf16.Decode(units)))
	}
	return out, nil
}

func rkValue(rk uint32) float64 {
	var v float64
	if rk&2 != 0 {
		v = float64(int32(rk) >> 2)
	} else {
		v = math.Float64frombits(uint64(rk&0xFFFFFFFC) << 32)
	}
	if rk&1 != 0 {
		v /= 100
	}
	return v
}

// parseXLS reads the first worksheet of a BIFF8 workbook into text cells.
func parseXLS(content []byte) (Sheet, error) {
	stream, err := cfbWorkbook(content)
	if err != nil {
		return Sheet{}, err
	}
	bad := Reject(422, "XLS文件无效")
	r := &biffReader{data: stream}
	id, body, ok := r.next()
	if !ok || id != 0x0809 || len(body) < 4 {
		return Sheet{}, bad
	}
	if binary.LittleEndian.Uint16(body) != 0x0600 {
		return Sheet{}, Reject(422, "仅支持Excel 97-2003（BIFF8）格式的XLS文件")
	}
	formats := map[int]string{}
	xfFormats := []int{}
	date1904 := false
	sheetName, sheetPos := "", -1
	var sstParts [][]byte
	inSST := false
	for {
		id, body, ok = r.next()
		if !ok {
			return Sheet{}, bad
		}
		if id != 0x003C {
			inSST = false
		}
		switch id {
		case 0x002F:
			return Sheet{}, Reject(422, "不支持加密的工作簿")
		case 0x0022:
			date1904 = len(body) >= 2 && binary.LittleEndian.Uint16(body) == 1
		case 0x041E:
			if len(body) > 2 {
				if code, _, e := biffString(body[2:], false); e == nil {
					formats[int(binary.LittleEndian.Uint16(body))] = code
				}
			}
		case 0x00E0:
			if len(body) >= 4 {
				xfFormats = append(xfFormats, int(binary.LittleEndian.Uint16(body[2:])))
			}
		case 0x0085:
			if sheetPos < 0 && len(body) > 6 {
				sheetPos = int(binary.LittleEndian.Uint32(body))
				sheetName, _, _ = biffString(body[6:], true)
			}
		case 0x00FC:
			sstParts, inSST = [][]byte{body}, true
		case 0x003C:
			if inSST {
				sstParts = append(sstParts, body)
			}
		}
		if id == 0x000A {
			break
		}
	}
	var sst []string
	if len(sstParts) > 0 {
		if sst, err = parseSST(sstParts); err != nil {
			return Sheet{}, Reject(422, "共享字符串无效")
		}
	}
	if sheetPos < 0 || sheetPos >= len(stream) {
		return Sheet{}, Reject(422, "工作簿没有可读取的工作表")
	}
	numberText := func(xf int, v float64) string {
		if xf >= 0 && xf < len(xfFormats) {
			fid := xfFormats[xf]
			if isDate, withTime := ExcelDateFormat(fid, formats[fid]); isDate {
				return ExcelSerialText(v, date1904, withTime)
			}
		}
		return excelNumberText(v)
	}
	rows := [][]string{}
	set := func(row, col int, value string) error {
		if row > MaxImportRows+100 {
			return Reject(413, "工作表行数超限")
		}
		if col > 2000 {
			return Reject(413, "工作表列数超限")
		}
		for len(rows) <= row {
			rows = append(rows, []string{})
		}
		for len(rows[row]) <= col {
			rows[row] = append(rows[row], "")
		}
		rows[row][col] = value
		return nil
	}
	cell := func(b []byte) (int, int, int) {
		le := binary.LittleEndian
		return int(le.Uint16(b)), int(le.Uint16(b[2:])), int(le.Uint16(b[4:]))
	}
	r.pos = sheetPos
	pendingString := [2]int{-1, -1}
	for {
		id, body, ok = r.next()
		if !ok || id == 0x000A {
			break
		}
		var e error
		switch id {
		case 0x00FD:
			if len(body) >= 10 {
				row, col, _ := cell(body)
				i := int(binary.LittleEndian.Uint32(body[6:]))
				if i >= len(sst) {
					return Sheet{}, Reject(422, "字符串索引无效")
				}
				e = set(row, col, sst[i])
			}
		case 0x0204, 0x00D6:
			if len(body) > 6 {
				row, col, _ := cell(body)
				s, _, se := biffString(body[6:], false)
				if se != nil {
					return Sheet{}, bad
				}
				e = set(row, col, s)
			}
		case 0x0203:
			if len(body) >= 14 {
				row, col, xf := cell(body)
				e = set(row, col, numberText(xf, math.Float64frombits(binary.LittleEndian.Uint64(body[6:]))))
			}
		case 0x027E:
			if len(body) >= 10 {
				row, col, xf := cell(body)
				e = set(row, col, numberText(xf, rkValue(binary.LittleEndian.Uint32(body[6:]))))
			}
		case 0x00BD:
			if len(body) >= 6 {
				row, first := int(binary.LittleEndian.Uint16(body)), int(binary.LittleEndian.Uint16(body[2:]))
				for i := 0; 4+6*i+6 <= len(body)-2; i++ {
					p := body[4+6*i:]
					xf := int(binary.LittleEndian.Uint16(p))
					if e = set(row, first+i, numberText(xf, rkValue(binary.LittleEndian.Uint32(p[2:])))); e != nil {
						break
					}
				}
			}
		case 0x0205:
			if len(body) >= 8 {
				row, col, _ := cell(body)
				if body[7] == 1 {
					return Sheet{}, Reject(422, fmt.Sprintf("工作表第%d行存在错误单元格", row+1))
				}
				e = set(row, col, strconv.Itoa(int(body[6])))
			}
		case 0x0006:
			if len(body) >= 14 {
				row, col, xf := cell(body)
				res := body[6:14]
				if res[6] == 0xFF && res[7] == 0xFF {
					switch res[0] {
					case 0:
						pendingString = [2]int{row, col}
					case 1:
						e = set(row, col, strconv.Itoa(int(res[2])))
					case 2:
						return Sheet{}, Reject(422, fmt.Sprintf("工作表第%d行存在错误单元格", row+1))
					}
				} else {
					e = set(row, col, numberText(xf, math.Float64frombits(binary.LittleEndian.Uint64(res))))
				}
			}
		case 0x0207:
			if pendingString[0] >= 0 {
				s, _, se := biffString(body, false)
				if se != nil {
					return Sheet{}, bad
				}
				e = set(pendingString[0], pendingString[1], s)
				pendingString = [2]int{-1, -1}
			}
		}
		if e != nil {
			return Sheet{}, e
		}
	}
	return Sheet{Name: sheetName, Rows: rows}, nil
}

// XLS writes header and rows as an Excel 97-2003 workbook with one "download" sheet:
// header in 宋体, text as "@", numbers General, dates yyyy-MM-dd and date-times
// yyyy-MM-dd hh:mm:ss, as the original HSSF export did.
func XLS(header []string, rows [][]ExportCell) []byte {
	return xlsBook("download", header, nil, rows, false)
}

// XLSTemplate is the import template of 更多 → 导入 (the original's ExcelTemplateManager):
// one header row named after the fields, required fields in red bold, the first row frozen.
func XLSTemplate(sheet string, header []string, required []bool) []byte {
	return xlsBook(sheet, header, required, nil, true)
}

func xlsBook(sheetName string, header []string, required []bool, rows [][]ExportCell, freeze bool) []byte {
	le := binary.LittleEndian
	record := func(buf *bytes.Buffer, id uint16, body []byte) {
		var h [4]byte
		le.PutUint16(h[:], id)
		le.PutUint16(h[2:], uint16(len(body)))
		buf.Write(h[:])
		buf.Write(body)
	}
	u16 := func(v int) []byte { b := make([]byte, 2); le.PutUint16(b, uint16(v)); return b }
	u32 := func(v int) []byte { b := make([]byte, 4); le.PutUint32(b, uint32(v)); return b }
	wide := func(s string) []byte {
		units := utf16.Encode([]rune(s))
		b := make([]byte, 2*len(units))
		for i, u := range units {
			le.PutUint16(b[2*i:], u)
		}
		return b
	}
	// fontStyled: 10pt 宋体-style font; red bold uses palette index 10 and weight 700.
	fontStyled := func(name string, red bool) []byte {
		b := []byte{0xC8, 0x00, 0, 0, 0xFF, 0x7F, 0x90, 0x01, 0, 0, 0, 0, 0x86, 0}
		if red {
			b[4], b[5] = 0x0A, 0x00
			b[6], b[7] = 0xBC, 0x02
		}
		b = append(b, byte(len([]rune(name))), 1)
		return append(b, wide(name)...)
	}
	font := func(name string) []byte { return fontStyled(name, false) }
	xf := func(fontIndex, format int, style bool) []byte {
		b := make([]byte, 20)
		le.PutUint16(b, uint16(fontIndex))
		le.PutUint16(b[2:], uint16(format))
		if style {
			le.PutUint16(b[4:], 0xFFF5)
			b[9] = 0xF4
		} else {
			le.PutUint16(b[4:], 0x0001)
			b[9] = 0xF8
		}
		b[6] = 0x20
		b[18], b[19] = 0xC0, 0x20
		return b
	}
	const (
		xfHeader         = 16
		xfText           = 17
		xfNumber         = 18
		xfDate           = 19
		xfDateTime       = 20
		xfRequiredHeader = 21
	)
	// Shared strings, split into CONTINUE records at the 8224-byte record limit.
	strings := []string{}
	index := map[string]int{}
	cells := 0
	intern := func(s string) int {
		cells++
		if i, ok := index[s]; ok {
			return i
		}
		index[s] = len(strings)
		strings = append(strings, s)
		return len(strings) - 1
	}
	headerIDs := make([]int, len(header))
	for i, h := range header {
		headerIDs[i] = intern(h)
	}
	ids := make([][]int, len(rows))
	for r, row := range rows {
		ids[r] = make([]int, len(row))
		for c, v := range row {
			if v.Kind == KindText && v.Text != "" {
				ids[r][c] = intern(v.Text)
			}
		}
	}
	type sstPos struct{ record, offset int }
	var sstRecords [][]byte
	positions := make([]sstPos, len(strings))
	cur := append(u32(cells), u32(len(strings))...)
	for i, s := range strings {
		units := utf16.Encode([]rune(s))
		if len(cur)+3 > 8224 {
			sstRecords, cur = append(sstRecords, cur), []byte{}
		}
		positions[i] = sstPos{len(sstRecords), len(cur)}
		cur = append(cur, u16(len(units))...)
		cur = append(cur, 1)
		for _, u := range units {
			if len(cur)+2 > 8224 {
				sstRecords, cur = append(sstRecords, cur), []byte{1}
			}
			cur = append(cur, u16(int(u))...)
		}
	}
	sstRecords = append(sstRecords, cur)

	var globals bytes.Buffer
	bof := func(buf *bytes.Buffer, kind int) {
		record(buf, 0x0809, []byte{0x00, 0x06, byte(kind), byte(kind >> 8), 0xBB, 0x0D, 0xCC, 0x07, 0, 0, 0, 0, 0x06, 0, 0, 0})
	}
	bof(&globals, 0x0005)
	record(&globals, 0x0042, u16(1200))
	record(&globals, 0x003D, []byte{0x68, 0x01, 0x0E, 0x01, 0x5C, 0x3A, 0xBE, 0x23, 0x38, 0, 0, 0, 0, 0, 1, 0, 0x58, 0x02})
	record(&globals, 0x0022, u16(0))
	for i := 0; i < 4; i++ {
		record(&globals, 0x0031, font("Arial"))
	}
	record(&globals, 0x0031, font("宋体"))
	// Required header: 宋体 10pt red bold (the palette's red is index 10). BIFF font index 4 is skipped,
	// so this record is font 6.
	record(&globals, 0x0031, fontStyled("宋体", true))
	for _, f := range []struct {
		id   int
		code string
	}{{164, "yyyy-MM-dd"}, {165, "yyyy-MM-dd hh:mm:ss"}} {
		body := append(u16(f.id), u16(len([]rune(f.code)))...)
		body = append(body, 1)
		record(&globals, 0x041E, append(body, wide(f.code)...))
	}
	for i := 0; i < 15; i++ {
		record(&globals, 0x00E0, xf(0, 0, true))
	}
	record(&globals, 0x00E0, xf(0, 0, false))
	record(&globals, 0x00E0, xf(5, 0, false))
	record(&globals, 0x00E0, xf(0, 49, false))
	record(&globals, 0x00E0, xf(0, 0, false))
	record(&globals, 0x00E0, xf(0, 164, false))
	record(&globals, 0x00E0, xf(0, 165, false))
	record(&globals, 0x00E0, xf(6, 0, false))
	record(&globals, 0x0293, []byte{0x00, 0x80, 0x00, 0xFF})
	sheetNameBytes := []byte{byte(len([]rune(sheetName))), 1}
	sheetNameBytes = append(sheetNameBytes, wide(sheetName)...)
	boundsheetAt := globals.Len()
	record(&globals, 0x0085, append(u32(0), append([]byte{0, 0}, sheetNameBytes...)...))
	streamPos := make([]int, len(sstRecords))
	for i, body := range sstRecords {
		streamPos[i] = globals.Len()
		id := uint16(0x003C)
		if i == 0 {
			id = 0x00FC
		}
		record(&globals, id, body)
	}
	bucket := 8
	if n := (len(strings) + 127) / 128; n > bucket {
		bucket = n
	}
	ext := u16(bucket)
	for i := 0; i < len(strings); i += bucket {
		p := positions[i]
		ext = append(ext, u32(streamPos[p.record]+4+p.offset)...)
		ext = append(ext, u16(4+p.offset)...)
		ext = append(ext, 0, 0)
	}
	record(&globals, 0x00FF, ext)
	record(&globals, 0x000A, nil)

	var sheet bytes.Buffer
	bof(&sheet, 0x0010)
	ncols := len(header)
	for _, row := range rows {
		if len(row) > ncols {
			ncols = len(row)
		}
	}
	nrows := len(rows) + 1
	record(&sheet, 0x0200, append(append(u32(0), u32(nrows)...), append(append(u16(0), u16(ncols)...), 0, 0)...))
	widths := make([]int, ncols)
	measure := func(c int, s string) {
		w := 0
		for _, r := range s {
			if r > 0x2E7F {
				w += 2
			} else {
				w++
			}
		}
		if w > widths[c] {
			widths[c] = w
		}
	}
	for c, h := range header {
		measure(c, h)
	}
	for _, row := range rows {
		for c, v := range row {
			switch v.Kind {
			case KindText:
				measure(c, v.Text)
			case KindNumber:
				measure(c, excelNumberText(v.Number))
			case KindDate:
				measure(c, "yyyy-MM-dd")
			case KindDateTime:
				measure(c, "yyyy-MM-dd hh:mm:ss")
			}
		}
	}
	for c, w := range widths {
		width := (w + 2) * 256
		if width > 255*256 {
			width = 255 * 256
		}
		record(&sheet, 0x007D, append(append(append(u16(c), u16(c)...), u16(width)...), append(append(u16(15), u16(0)...), 0, 0)...))
	}
	row := func(r, cols int) {
		record(&sheet, 0x0208, append(append(append(u16(r), u16(0)...), u16(cols)...),
			append(append(u16(0xFF), 0, 0, 0, 0), u32(0x100)...)...))
	}
	cellHead := func(r, c, x int) []byte { return append(append(u16(r), u16(c)...), u16(x)...) }
	row(0, len(header))
	for c := range header {
		x := xfHeader
		if c < len(required) && required[c] {
			x = xfRequiredHeader
		}
		record(&sheet, 0x00FD, append(cellHead(0, c, x), u32(headerIDs[c])...))
	}
	for r, values := range rows {
		row(r+1, len(values))
		for c, v := range values {
			switch v.Kind {
			case KindText:
				if v.Text != "" {
					record(&sheet, 0x00FD, append(cellHead(r+1, c, xfText), u32(ids[r][c])...))
				}
			case KindNumber:
				b := make([]byte, 8)
				le.PutUint64(b, math.Float64bits(v.Number))
				record(&sheet, 0x0203, append(cellHead(r+1, c, xfNumber), b...))
			case KindDate, KindDateTime:
				x, at := xfDate, dateOnly(v.Time)
				if v.Kind == KindDateTime {
					x, at = xfDateTime, v.Time
				}
				b := make([]byte, 8)
				le.PutUint64(b, math.Float64bits(excelSerial(at)))
				record(&sheet, 0x0203, append(cellHead(r+1, c, x), b...))
			}
		}
	}
	if freeze {
		// WINDOW2 with fFrozen | fFrozenNoSplit, then PANE: the first row stays visible.
		record(&sheet, 0x023E, []byte{0xBE, 0x07, 0, 0, 0, 0, 0x40, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		record(&sheet, 0x0041, []byte{0, 0, 1, 0, 1, 0, 0, 0, 2})
	} else {
		record(&sheet, 0x023E, []byte{0xB6, 0x06, 0, 0, 0, 0, 0x40, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	}
	record(&sheet, 0x000A, nil)

	stream := globals.Bytes()
	le.PutUint32(stream[boundsheetAt+4:], uint32(len(stream)))
	stream = append(stream, sheet.Bytes()...)
	return cfbWrite(stream)
}
