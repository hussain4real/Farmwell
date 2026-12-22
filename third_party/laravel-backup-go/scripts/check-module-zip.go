package main

import (
	"fmt"
	"os"

	"golang.org/x/mod/zip"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	checked, err := zip.CheckDir(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Module archive check passed: %d valid files, %d omitted\n", len(checked.Valid), len(checked.Omitted))
	for _, omitted := range checked.Omitted {
		fmt.Println(omitted)
	}
}
