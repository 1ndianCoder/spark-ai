// skillinstall: add skill packs from GitHub into ~/.ollama/skills from the terminal.
//
//	go run ./app/skills/cmd/skillinstall [-skip REGEX] https://github.com/owner/repo ...
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"

	"github.com/ollama/ollama/app/skills"
)

func main() {
	skip := flag.String("skip", "", "leave out skill folders whose path matches this")
	flag.Parse()
	var re *regexp.Regexp
	if *skip != "" {
		re = regexp.MustCompile(*skip)
	}
	failed := false
	for _, url := range flag.Args() {
		added, err := skills.InstallURLSkip(url, re)
		if err != nil {
			fmt.Printf("%s: ERROR %v\n", url, err)
			failed = true
			continue
		}
		fmt.Printf("%s: added %d\n", url, len(added))
	}
	if failed {
		os.Exit(1)
	}
}
