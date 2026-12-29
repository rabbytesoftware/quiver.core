package readme_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/readme"
)

func TestTitleOf(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		readme string
		want   string
	}{
		{name: "one hash", readme: "# Zen", want: "Zen"},
		{name: "three hashes, closed", readme: "### Zen ###\n", want: "Zen"},
		{name: "a hash that belongs to the name", readme: "# C#\n", want: "C#"},
		{name: "four hashes are none", readme: "#### Zen\n", want: ""},
		{name: "windows line ends", readme: "# Zen\r\ntext\r\n", want: "Zen"},
		{name: "a byte order mark", readme: "\ufeff# Zen\n", want: "Zen"},
		{name: "underlined", readme: "text\n\nZen Browser\n===\n", want: "Zen Browser"},
		{name: "underlined with dashes", readme: "Zen Browser\n---\n", want: ""},
		{name: "html", readme: "<h1 align=\"center\">Zen</h1>", want: "Zen"},
		{name: "html over several lines", readme: "<H2>\n  <img src=\"a>b.png\">\n  <br/>\n  <a href=\"x\">Zen\n  Browser</a>\n</H2>\n", want: "Zen Browser"},
		{name: "html before a hash", readme: "<h1>Zen</h1>\n\n# Other\n", want: "Zen"},
		{name: "a hash before html", readme: "# Zen\n\n<h1>Other</h1>\n", want: "Zen"},
		{name: "the head of a page is no heading", readme: "<head>x</head>\n# Zen\n", want: "Zen"},
		{name: "a comment over several lines", readme: "<!--\n# No\n-->\n# Zen\n", want: "Zen"},
		{name: "a comment nobody closed", readme: "<!--\n# No\n", want: ""},
		{name: "a comment inside the heading", readme: "# Zen<!-- x --> Browser\n", want: "Zen Browser"},
		{name: "fenced code", readme: "```sh\n# No\n```\n# Zen\n", want: "Zen"},
		{name: "fenced with tildes", readme: "~~~\n# No\n~~~\n# Zen\n", want: "Zen"},
		{name: "a fence nobody closed", readme: "```\n# No\n", want: ""},
		{name: "a comment inside fenced code", readme: "```\n<!--\n```\n# Zen\n", want: "Zen"},
		{name: "a tag as inline code", readme: "Add an `<h2>` to it.\n\n# Tool\n\n<h2>Usage</h2>\n", want: "Tool"},
		{name: "a comment as inline code", readme: "Use the `<!--` marker.\n\n# Zen\n", want: "Zen"},
		{name: "inline code in the heading", readme: "# `Zen` <b>`<x>`</b>\n", want: "Zen <x>"},
		{name: "a badge with a link", readme: "# [![b](https://x/y.svg)](https://x) Zen ![i][ref]\n", want: "Zen"},
		{name: "a link by reference", readme: "# [Zen][home] [Browser]\n", want: "Zen Browser"},
		{name: "emphasis", readme: "# **Zen** _Browser_ x __y__\n", want: "Zen Browser x y"},
		{name: "a line inside a word stays", readme: "# zen_browser\n", want: "zen_browser"},
		{name: "a sign written as itself", readme: "# Notepad\\+\\+\n", want: "Notepad++"},
		{name: "emoji", readme: "# 🚀 Zen ❤️ 👍🏽 :rocket: :+1: 🇩🇪\n", want: "Zen"},
		{name: "signs of ownership", readme: "# Zen™ Browser® ©\n", want: "Zen Browser"},
		{name: "signs of ownership as entities", readme: "# Zen&trade; Browser&reg; &amp; &#67;o&nbsp;\n", want: "Zen Browser & Co"},
		{name: "loose marks at the ends", readme: "# :rocket: - Zen:\n", want: "Zen"},
		{name: "forty letters", readme: "# " + strings.Repeat("ä", 40), want: strings.Repeat("ä", 40)},
		{name: "one more", readme: "# " + strings.Repeat("ä", 41), want: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, readme.Title([]byte(tc.readme)))
		})
	}
}
