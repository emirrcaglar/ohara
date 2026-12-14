package main

import (
	"io"
	"ohara/src/internal/media/manga"
	"testing"
)

func BenchmarkExtract(b *testing.B) {
	for i := 0; i < b.N; i++ {
		a, err := manga.Open("Benchmark Ch01.cbz")
		if err != nil {
			b.Fatal(err)
		}
		p, err := a.OpenPage(i % len(a.Pages))
		if err != nil {
			b.Fatal(err)
		}
		n, err := io.Copy(io.Discard, p)
		if err != nil || n != int64(a.Pages[i%len(a.Pages)].Size) {
			b.Fatal(n, err)
		}
		p.Close()
		a.Close()
	}
}
