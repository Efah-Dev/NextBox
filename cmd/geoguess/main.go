// geoguess prints the country internal/geo guesses for each node name read
// from standard input, one per line ("-" for none). ui/tools/check-places.mjs
// compares the interface's own guess (qml/Places.js) with it.
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"

	shared "nextbox/frontend/src"
	"nextbox/internal/geo"
)

func main() {
	if err := geo.LoadPlaces(shared.Places); err != nil {
		log.Fatal(err)
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		code := geo.Guess(sc.Text())
		if code == "" {
			code = "-"
		}
		fmt.Println(code)
	}
}
