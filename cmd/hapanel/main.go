package main

import (
	"fmt"
	"os"

	_ "github.com/BurntSushi/toml"
	_ "github.com/coder/websocket"

	"github.com/saanuregh/hapanel/assets"
	"github.com/saanuregh/hapanel/internal/ui"
)

func main() {
	if err := ui.InitStub(); err != nil {
		fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("hapanel 0.1.0 (%s, fonts=%d+%d bytes)\n", ui.BackendName(), len(assets.InterTTF), len(assets.IconsTTF))
}
