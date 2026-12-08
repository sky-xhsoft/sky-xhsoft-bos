package packagebundle

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// MapSubreports rewrites only the body of JRXML subreportExpression elements.
// Keep all other asset bytes, including master template comments, unchanged.
func MapSubreports(raw []byte, resolve func(string) (string, error)) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out bytes.Buffer
	var last int64
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "subreportExpression" {
			continue
		}
		begin := dec.InputOffset()
		var expr strings.Builder
		for {
			end := dec.InputOffset()
			token, err = dec.Token()
			if err != nil {
				return nil, err
			}
			if chars, ok := token.(xml.CharData); ok {
				expr.Write(chars)
				continue
			}
			close, ok := token.(xml.EndElement)
			if !ok || close.Name != start.Name {
				return nil, fmt.Errorf("不支持嵌套子模板表达式")
			}
			ref, err := strconv.Unquote(strings.TrimSpace(expr.String()))
			if err != nil {
				return nil, fmt.Errorf("可分发子模板须使用固定引用")
			}
			value, err := resolve(ref)
			if err != nil {
				return nil, err
			}
			out.Write(raw[last:begin])
			out.WriteString(strconv.Quote(value))
			last = end
			break
		}
	}
	out.Write(raw[last:])
	return out.Bytes(), nil
}
