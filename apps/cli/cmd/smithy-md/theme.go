package main

import (
	"encoding/json"
	"fmt"
	"strconv"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
)

// palette is apps/cli/internal/surface/mdrender.Palette: the harness theme as hex colours for one background.
type palette struct {
	Dark      bool   `json:"dark"`
	Accent    string `json:"accent"`
	OnAccent  string `json:"on_accent"`
	Text      string `json:"text"`
	Strong    string `json:"strong"`
	Muted     string `json:"muted"`
	Info      string `json:"info"`
	CodeBg    string `json:"code_bg"`
	Rule      string `json:"rule"`
	TableRule string `json:"table_rule"`
}

// themed is glamour's dark or light style recoloured with the palette in raw; empty colours keep
// the stock ones.
func themed(raw string) (ansi.StyleConfig, error) {
	var p palette
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return ansi.StyleConfig{}, err
	}
	s := styles.LightStyleConfig
	if p.Dark {
		s = styles.DarkStyleConfig
	}
	set := func(dst **string, v string) {
		if v != "" {
			*dst = &v
		}
	}
	set(&s.Document.Color, p.Text)
	set(&s.Heading.Color, p.Accent)
	set(&s.H1.Color, p.OnAccent)
	set(&s.H1.BackgroundColor, p.Accent)
	bold := true
	for i, h := range []*ansi.StyleBlock{&s.H2, &s.H3, &s.H4, &s.H5, &s.H6} {
		h.Prefix = ""
		h.Bold = &bold
		if i == 0 {
			set(&h.Color, p.Accent)
		} else if i == 1 {
			set(&h.Color, p.Strong)
		} else {
			set(&h.Color, p.Text)
		}
	}
	set(&s.Strong.Color, p.Strong)
	set(&s.Emph.Color, p.Strong)
	set(&s.Link.Color, p.Info)
	set(&s.LinkText.Color, p.Info)
	set(&s.Image.Color, p.Info)
	set(&s.ImageText.Color, p.Muted)
	set(&s.Code.Color, p.Strong)
	set(&s.Code.BackgroundColor, p.CodeBg)
	set(&s.CodeBlock.Color, p.Text)
	set(&s.BlockQuote.Color, p.Muted)
	set(&s.Item.Color, p.Muted)
	set(&s.Enumeration.Color, p.Muted)
	set(&s.HorizontalRule.Color, p.Rule)
	set(&s.Table.Color, p.Text)
	if p.TableRule != "" {
		line := func(dst **string, def string) {
			if *dst != nil {
				def = **dst
			}
			*dst = tint(p.TableRule, def)
		}
		line(&s.Table.ColumnSeparator, "│")
		line(&s.Table.RowSeparator, "─")
		line(&s.Table.CenterSeparator, "┼")
	}
	if s.CodeBlock.Chroma != nil {
		ch := *s.CodeBlock.Chroma
		set(&ch.Text.Color, p.Text)
		set(&ch.Name.Color, p.Text)
		set(&ch.Comment.Color, p.Muted)
		set(&ch.Background.BackgroundColor, p.CodeBg)
		s.CodeBlock.Chroma = &ch
	}
	return s, nil
}

// tint is glyph drawn in the hex colour; glamour gives table separators no colour of their own.
func tint(hex, glyph string) *string {
	r, g, b, ok := rgb(hex)
	if !ok {
		return &glyph
	}
	v := fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", r, g, b, glyph)
	return &v
}

func rgb(hex string) (r, g, b int, ok bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	return int(n >> 16 & 255), int(n >> 8 & 255), int(n & 255), err == nil
}
