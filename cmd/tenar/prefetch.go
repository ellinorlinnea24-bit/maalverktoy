package main

// Telefonen slær upp ord paa fyrehand òg. Ordbøkene paa nettet svarar faa
// um gongen, so eit ord nokon hev trykt paa, skal ikkje venta bak deim.
// Merket fylgjer spursmaalet til slaaupp, som hev køen
// (cmd/slaaupp/wiktionary_later.go). Utan merket er ordet trykt paa.

import (
	"context"
	"net/http"
)

// prefetchHeader stend i SPEC.md, Lookups.
const prefetchHeader = "X-Prefetch"

type prefetchKey struct{}

func markPrefetch(r *http.Request) context.Context {
	if r.Header.Get(prefetchHeader) != "1" {
		return r.Context()
	}
	return context.WithValue(r.Context(), prefetchKey{}, true)
}

func isPrefetch(ctx context.Context) bool {
	yes, _ := ctx.Value(prefetchKey{}).(bool)
	return yes
}

func passPrefetch(r *http.Request) {
	if isPrefetch(r.Context()) {
		r.Header.Set(prefetchHeader, "1")
	}
}

type wholeBookKey struct{}

// forWholeBook merkjer uppslag for ei heil bok («Ta med»). Daa brukar
// slaaupp berre dei danske artiklane han alt hev henta.
func forWholeBook(ctx context.Context) context.Context {
	return context.WithValue(ctx, wholeBookKey{}, true)
}

func isWholeBook(ctx context.Context) bool {
	yes, _ := ctx.Value(wholeBookKey{}).(bool)
	return yes
}
