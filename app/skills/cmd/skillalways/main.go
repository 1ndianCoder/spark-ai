// skillalways: turn "use in every chat" on or off for a skill from the terminal.
//
//	go run ./app/skills/cmd/skillalways humanizer on
package main

import (
	"fmt"
	"os"

	"github.com/ollama/ollama/app/skills"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("usage: skillalways <skill-id> on|off")
		os.Exit(2)
	}
	if err := skills.SetAlways(os.Args[1], os.Args[2] == "on"); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Printf("%s: always use %s\n", os.Args[1], os.Args[2])
}
