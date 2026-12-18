// Command verify runs an opt-in read-only source scan using an isolated cache.
// It prints only aggregate counts (never paths, identifiers, keywords or text).
package main

import (
	"agentwrapped/internal/data"
	"context"
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	dir := flag.String("cache", "", "separate verification cache directory")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "指定单独的 -cache 目录后才会读取本地记录。")
		os.Exit(2)
	}
	db, err := data.Open(*dir)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	t := time.Now()
	snap, err := db.Scan(context.Background(), false, func(v data.Progress) {
		if v.Done%50 == 0 || v.Total == v.Done {
			fmt.Printf("scan %d/%d\n", v.Done, v.Total)
		}
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("elapsed %.2fs\n", time.Since(t).Seconds())
	for _, s := range snap.Sources {
		fmt.Printf("%+v\n", s)
		counts := map[string]int{}
		chars := map[string]int{}
		turns := map[string]bool{}
		models := map[string]bool{}
		for _, f := range snap.Events {
			if data.ClientFamily(f.Client) != s.Name {
				continue
			}
			counts[f.Kind]++
			chars[f.Kind] += f.Chars
			if f.Kind == "prompt" {
				turns[f.Thread+"|"+f.Turn] = true
			}
			if f.Model != "" {
				models[f.Model] = true
			} else {
				counts["unknown"]++
			}
		}
		fmt.Println("rows", counts, "chars", chars, "turns", len(turns), "models", len(models))
	}
}
