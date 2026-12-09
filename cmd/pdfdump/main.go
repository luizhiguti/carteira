// pdfdump imprime o texto de um PDF Visão 360° como o parser o lê, com os
// dígitos mascarados por padrão. Serve para inspecionar o layout de um
// relatório real novo (tabela desconhecida, cabeçalho que mudou) sem expor
// nenhum valor (ADR 0004).
//
// Uso:
//
//	go run ./cmd/pdfdump testdata/real.pdf               # todas as páginas, fragmento a fragmento
//	go run ./cmd/pdfdump -page 15 testdata/real.pdf      # uma página
//	go run ./cmd/pdfdump -lines -page 15 testdata/real.pdf  # agrupado por linha: [x0-x1 tamanho *negrito]"texto"
//	go run ./cmd/pdfdump -raw testdata/fixture-sintetica.pdf  # sem máscara: só PDF sintético
//
// A saída vai para o terminal. Não a grave em arquivo dentro do repo nem a
// cole fora da máquina sem conferir: a máscara cobre dígitos, não nomes.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"

	"github.com/luizhiguti/carteira/internal/ingest/auvp360"
)

func main() {
	var opt auvp360.DumpOptions
	flag.IntVar(&opt.Page, "page", 0, "só esta página (a partir de 1); 0 = todas")
	flag.BoolVar(&opt.Lines, "lines", false, "agrupa os fragmentos por linha, como o parser os vê")
	flag.BoolVar(&opt.Raw, "raw", false, "não mascara os dígitos — nunca use com relatório real")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: pdfdump [-page N] [-lines] [-raw] arquivo.pdf")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	pdf, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "pdfdump:", err)
		os.Exit(1)
	}
	w := bufio.NewWriter(os.Stdout)
	err = auvp360.Dump(w, pdf, opt)
	if ferr := w.Flush(); err == nil {
		err = ferr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pdfdump:", err)
		os.Exit(1)
	}
}
