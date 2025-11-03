package main

import (
	"log"

	"github.com/wendylabsinc/wendyos/tools/wendy/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		log.Fatalf("error: %v", err)
	}
}
