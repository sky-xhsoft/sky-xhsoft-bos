package app

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Text is accepted by content, never by a .txt extension. Recognizable active
// formats/scripts are excluded; arbitrary prose remains downloadable plain text.
var activeText = regexp.MustCompile(`(?ism)<\s*[!?a-z/]|^\s*(#!|@echo\b|` +
	`(?:function|import|export|var|let|const|class|def|from|package|using|param|dim|sub|msgbox|echo|set)\s|` +
	`(?:powershell|cmd|wscript|cscript)\b|\$[a-z_]+\s*=)|(?:javascript|vbscript):|` +
	`\b(?:eval|alert|require|document\.write|console\.log)\s*\(`)

func sniffAttachment(data []byte) string {
	budget := int64(40 << 20)
	return sniffAttachmentDepth(data, 0, &budget)
}

func sniffAttachmentDepth(data []byte, depth int, budget *int64) string {
	if len(data) == 0 {
		return ""
	}
	if image := sniffImage(data); image != "" {
		return image
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) && bytes.Contains(data, []byte("%%EOF")) {
		return "application/pdf"
	}
	if bytes.HasPrefix(data, []byte{'P', 'K', 3, 4}) || bytes.HasPrefix(data, []byte{'P', 'K', 5, 6}) {
		if depth > 2 {
			return ""
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(z.File) > 2000 {
			return ""
		}
		names := map[string]bool{}
		for _, f := range z.File {
			name := strings.ToLower(f.Name)
			if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains("/"+name, "/../") {
				return ""
			}
			if f.FileInfo().IsDir() {
				continue
			}
			if !f.Mode().IsRegular() || names[name] || strings.Contains(name, "vbaproject") || strings.Contains(name, "activex/") {
				return ""
			}
			if f.UncompressedSize64 > uint64(max(*budget, 0)) {
				return ""
			}
			reader, err := f.Open()
			if err != nil {
				return ""
			}
			content, err := io.ReadAll(io.LimitReader(reader, *budget+1))
			_ = reader.Close()
			*budget -= int64(len(content))
			if err != nil || *budget < 0 {
				return ""
			}
			names[name] = true
			// OOXML consists of XML plus optional media. Macro-bearing and executable
			// parts are rejected even when their outer filename claims to be a document.
			if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
				root := attachmentXMLRoot(content)
				expected := map[string]string{
					"[content_types].xml": "Types", "_rels/.rels": "Relationships",
					"word/document.xml": "document", "xl/workbook.xml": "workbook", "ppt/presentation.xml": "presentation",
				}[name]
				if root == "" || (expected != "" && root != expected) {
					return ""
				}
			} else if len(content) > 0 && sniffAttachmentDepth(content, depth+1, budget) == "" {
				return ""
			}
		}
		if names["[content_types].xml"] && names["_rels/.rels"] {
			for _, doc := range []struct{ path, mime string }{
				{"word/document.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
				{"xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
				{"ppt/presentation.xml", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
			} {
				if names[doc.path] {
					return doc.mime
				}
			}
		}
		// Generic ZIP may contain only the same safe document/text/image formats.
		// XML is allowed only within an identified Office package.
		for name := range names {
			if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
				return ""
			}
		}
		return "application/zip"
	}
	if bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		return sniffOfficeOLE(data)
	}
	text := data

	if !utf8.Valid(text) || bytes.IndexFunc(text, func(r rune) bool { return r < 32 && r != '\n' && r != '\r' && r != '\t' || r == 127 }) >= 0 {
		return ""
	}
	if http.DetectContentType(text) != "text/plain; charset=utf-8" || activeText.Match(bytes.TrimPrefix(text, []byte{0xef, 0xbb, 0xbf})) {
		return ""
	}
	return "text/plain; charset=utf-8"
}

// Follow the CFB directory/FAT instead of searching arbitrary payload bytes for
// Office stream names. VBA directories mark executable macro containers.
func sniffOfficeOLE(data []byte) string {
	if len(data) < 512 || binary.LittleEndian.Uint16(data[28:30]) != 0xfffe {
		return ""
	}
	shift := binary.LittleEndian.Uint16(data[30:32])
	if shift != 9 && shift != 12 {
		return ""
	}
	size := 1 << shift
	sector := func(id uint32) []byte {
		start := (uint64(id) + 1) * uint64(size)
		if start+uint64(size) > uint64(len(data)) {
			return nil
		}
		return data[start : start+uint64(size)]
	}
	count := binary.LittleEndian.Uint32(data[44:48])
	if count == 0 || uint64(count) > uint64(len(data)/size) {
		return ""
	}
	fatIDs := make([]uint32, 0, count)
	for i := uint32(0); i < min(count, 109); i++ {
		fatIDs = append(fatIDs, binary.LittleEndian.Uint32(data[76+i*4:80+i*4]))
	}
	nextDIFAT := binary.LittleEndian.Uint32(data[68:72])
	difatSeen := map[uint32]bool{}
	for uint32(len(fatIDs)) < count {
		if difatSeen[nextDIFAT] {
			return ""
		}
		difatSeen[nextDIFAT] = true
		block := sector(nextDIFAT)
		if block == nil {
			return ""
		}
		for j := 0; j < size-4 && uint32(len(fatIDs)) < count; j += 4 {
			fatIDs = append(fatIDs, binary.LittleEndian.Uint32(block[j:j+4]))
		}
		nextDIFAT = binary.LittleEndian.Uint32(block[size-4:])
	}
	fat := []uint32{}
	fatSeen := map[uint32]bool{}
	for _, id := range fatIDs {
		if fatSeen[id] {
			return ""
		}
		fatSeen[id] = true
		block := sector(id)
		if block == nil {
			return ""
		}
		for j := 0; j < size; j += 4 {
			fat = append(fat, binary.LittleEndian.Uint32(block[j:j+4]))
		}
	}
	next := binary.LittleEndian.Uint32(data[48:52])
	seen := map[uint32]bool{}
	mime := ""
	for next != 0xfffffffe {
		if seen[next] || uint64(next) >= uint64(len(fat)) {
			return ""
		}
		seen[next] = true
		block := sector(next)
		if block == nil {
			return ""
		}
		for j := 0; j < size; j += 128 {
			entry := block[j : j+128]
			n := int(binary.LittleEndian.Uint16(entry[64:66]))
			if entry[66] == 0 {
				continue
			}
			if n < 2 || n > 64 || n%2 != 0 {
				return ""
			}
			units := make([]uint16, (n-2)/2)
			for k := range units {
				units[k] = binary.LittleEndian.Uint16(entry[k*2 : k*2+2])
			}
			name := strings.ToLower(string(utf16.Decode(units)))
			if strings.Contains(name, "vba") || strings.Contains(name, "macros") || name == "_vba_project" {
				return ""
			}
			if entry[66] != 2 {
				continue
			}
			switch name {
			case "worddocument":
				mime = "application/msword"
			case "workbook", "book":
				mime = "application/vnd.ms-excel"
			case "powerpoint document":
				mime = "application/vnd.ms-powerpoint"
			}
		}
		next = fat[next]
	}
	return mime
}

// Parse every OOXML part as XML, including required root elements. Merely
// naming a script [Content_Types].xml must not turn a ZIP into an Office file.
func attachmentXMLRoot(data []byte) string {
	if !utf8.Valid(data) {
		return ""
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	root := ""
	depth := 0
	ended := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			if depth == 0 && ended {
				return root
			}
			return ""
		}
		if err != nil {
			return ""
		}
		switch t := token.(type) {
		case xml.Directive:
			return "" // No DTD or external entities.
		case xml.StartElement:
			if ended {
				return ""
			}
			lower := strings.ToLower(t.Name.Local)
			if lower == "script" || lower == "html" || lower == "svg" {
				return ""
			}
			if depth == 0 {
				root = t.Name.Local
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				ended = true
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return ""
			}
		}
	}
}
