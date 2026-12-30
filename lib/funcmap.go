package lib

import (
	"html/template"
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
)

// AddFuncMaps .
func AddFuncMaps() {
	// t translates text written in a template, which is trusted and may hold HTML entities.
	_ = web.AddFuncMap("t", func(lang, text string) template.HTML {
		return template.HTML(Translate(lang, text))
	})
	// field_state connects a field with its message and its help texts for screen readers.
	_ = web.AddFuncMap("field_state", func(messages map[string]string, field, id string, help ...string) template.HTMLAttr {
		attributes := ""
		if messages[field] != "" {
			attributes, help = `aria-invalid="true" autofocus `, append([]string{id + "-error"}, help...)
		}
		if len(help) > 0 {
			attributes += fmt.Sprintf(`aria-describedby="%s"`, strings.Join(help, " "))
		}
		return template.HTMLAttr(attributes)
	})
	_ = web.AddFuncMap("field_error", func(messages map[string]string, field, id string) template.HTML {
		if messages[field] == "" {
			return ""
		}
		return template.HTML(fmt.Sprintf(`<p class="field-error" id="%s-error" role="alert">%s</p>`, id, template.HTMLEscapeString(messages[field])))
	})
	_ = web.AddFuncMap("printkb", func(i interface{}) string {
		switch v := i.(type) {
		case uint64:
			return num2str(int64(i.(uint64)/1024), '\u00A0')
		case int64:
			return num2str(i.(int64)/1024, '\u00A0')
		default:
			logs.Error("Unknown type:", v)
		}
		return "Mapping error"
	})
	_ = web.AddFuncMap("printmb", func(i interface{}) string {
		switch v := i.(type) {
		case uint64:
			return num2str(int64(i.(uint64)/1024/1024), '\u00A0')
		case int64:
			return num2str(i.(int64)/1024/1024, '\u00A0')
		default:
			logs.Error("Unknown type:", v)
		}
		return "Mapping error"
	})
	_ = web.AddFuncMap("printmbold", func(i uint64) string {
		return num2str(int64(i/1024/1024), ' ')
	})
	_ = web.AddFuncMap("printgb", func(i uint64) string {
		return num2str(int64(i/1024/1024/1024), ' ')
	})
	_ = web.AddFuncMap("percent", func(x, y interface{}) string {
		//logs.Notice("Percent", x, y)
		zValue := "0"
		switch v := x.(type) {
		case string:
			logs.Error("Not implemented")
		case int32:
			if x.(int32) == 0 || y.(int32) == 0 {
				return zValue
			}
			a := float64(x.(int32))
			b := float64(y.(int32))
			return fmt.Sprintf("%d", int((a/b)*float64(100)))
		case int64:
			if x.(int64) == 0 || y.(int64) == 0 {
				return zValue
			}
			a := float64(x.(int64))
			b := float64(y.(int64))
			return fmt.Sprintf("%d", int((a/b)*float64(100)))
		case uint64:
			if x.(uint64) == 0 || y.(uint64) == 0 {
				return zValue
			}
			a := float64(x.(uint64))
			b := float64(y.(uint64))
			return fmt.Sprintf("%d", int((a/b)*float64(100)))
		default:
			logs.Error("Unknown type:", v)
		}
		return "Mapping error"
	})
}

func num2str(n int64, sep rune) string {
	s := strconv.FormatInt(n, 10)
	startOffset := 0
	var buff bytes.Buffer
	if n < 0 {
		startOffset = 1
		buff.WriteByte('-')
	}
	l := len(s)
	commaIndex := 3 - ((l - startOffset) % 3)
	if commaIndex == 3 {
		commaIndex = 0
	}
	for i := startOffset; i < l; i++ {
		if commaIndex == 3 {
			buff.WriteRune(sep)
			commaIndex = 0
		}
		commaIndex++
		buff.WriteByte(s[i])
	}
	return buff.String()
}
