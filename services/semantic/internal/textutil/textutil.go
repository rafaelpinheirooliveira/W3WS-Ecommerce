// Package textutil: normalização de texto partilhada (sem acentos, minúsculas, palavras).
package textutil

import (
	"strings"
	"unicode"
)

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// Fold passa a minúsculas e retira os acentos comuns do português.
func Fold(s string) string { return accents.Replace(strings.ToLower(s)) }

// Words parte o texto em palavras (letras e dígitos), já normalizadas.
func Words(s string) []string {
	return strings.FieldsFunc(Fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Slug devolve um identificador seguro para usar em IRIs.
func Slug(s string) string { return strings.Join(Words(s), "-") }
