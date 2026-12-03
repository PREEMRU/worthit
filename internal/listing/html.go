package listing

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

func attr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(node *html.Node, key string) bool {
	return slices.ContainsFunc(node.Attr, func(a html.Attribute) bool { return a.Key == key })
}

func nodeText(node *html.Node) string {
	var text strings.Builder
	for child := range node.Descendants() {
		switch {
		case child.Type == html.TextNode:
			text.WriteString(child.Data)
		case child.Type == html.ElementNode && child.Data == "br":
			text.WriteByte('\n')
		}
	}
	return strings.TrimSpace(text.String())
}

func microdataProducts(root *html.Node) []map[string]any {
	var products []map[string]any
	for node := range root.Descendants() {
		if hasAttr(node, "itemscope") && schemaTerm(attr(node, "itemtype")) == "product" {
			products = append(products, microdata(node))
		}
	}
	return products
}

func microdata(root *html.Node) map[string]any {
	data := map[string]any{"@type": attr(root, "itemtype")}
	conflicts := make(map[string]bool)
	for node := root.FirstChild; node != nil; {
		property := attr(node, "itemprop")
		scope := hasAttr(node, "itemscope")
		switch property {
		case "offers", "additionalProperty":
			if scope {
				children, _ := data[property].([]any)
				if kind := schemaTerm(attr(node, "itemtype")); kind == "offer" || kind == "propertyvalue" {
					data[property] = append(children, microdata(node))
				}
			}
		case "image":
			if src := attr(node, "src"); src != "" {
				images, _ := data[property].([]any)
				data[property] = append(images, src)
			}
		case "name", "description", "price", "priceCurrency", "itemCondition", "availability", "value", "unitText":
			if !scope {
				value := attr(node, "content")
				if value == "" {
					value = attr(node, "href")
				}
				if value == "" {
					value = nodeText(node)
				}
				if old, seen := data[property]; seen && old != value {
					conflicts[property] = true
				}
				data[property] = value
			}
		}

		// Nested scopes own their properties, even if the scope has no
		// itemprop attribute on the current product or offer.
		if !scope && node.FirstChild != nil {
			node = node.FirstChild
			continue
		}
		for node != root && node.NextSibling == nil {
			node = node.Parent
		}
		if node == root {
			break
		}
		node = node.NextSibling
	}
	for property := range conflicts {
		delete(data, property)
	}
	return data
}

func farpostFields(root *html.Node, values fields) string {
	var description string
	for node := range root.Descendants() {
		if attr(node, "data-field") == "text" && node.Data == "p" {
			description = nodeText(node)
		}
		if !slices.Contains(strings.Fields(attr(node, "class")), "viewbull-field__container") {
			continue
		}
		var label, value string
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			switch attr(child, "class") {
			case "label":
				label = nodeText(child)
			case "value":
				value = nodeText(child)
			}
		}
		values.add(label, value)
	}
	return description
}

var esimWord = regexp.MustCompile(`(?i)\besim\b`)

func knsFields(root *html.Node, values fields) {
	for node := range root.Descendants() {
		if !slices.Contains(strings.Fields(attr(node, "class")), "field-ex-name") {
			continue
		}
		label := nodeText(node)
		if strings.EqualFold(label, "Объём памяти") {
			label = "Оперативная память"
		}
		if fieldFor(label) == "" && label != "Количество SIM-карт" {
			continue
		}
		sibling := node.NextSibling
		for sibling != nil && sibling.Type != html.ElementNode {
			sibling = sibling.NextSibling
		}
		if sibling == nil {
			continue
		}
		value := sibling
		for child := range sibling.Descendants() {
			if slices.Contains(strings.Fields(attr(child, "class")), "f-link-block") {
				value = child
				break
			}
		}
		raw := nodeText(value)
		if label == "Количество SIM-карт" && esimWord.MatchString(raw) {
			values.add("esim", "да")
		}
		values.add(label, raw)
	}
}
