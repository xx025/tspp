package main

import (
	"os"

	"github.com/xx025/tspp/internal/tspp"
)

func main() {
	os.Exit(tspp.Main(os.Args[1:]))
}
