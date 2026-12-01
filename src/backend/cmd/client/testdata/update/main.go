package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

var version = "9.0.0"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("proxvn %s\n", version)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "echo" {
		_, _ = io.Copy(os.Stdout, os.Stdin)
		return
	}
	cwd, _ := os.Getwd()
	_ = json.NewEncoder(os.Stdout).Encode(struct {
		Args  []string `json:"args"`
		Guard string   `json:"guard"`
		Token string   `json:"token"`
		CWD   string   `json:"cwd"`
	}{os.Args[1:], os.Getenv("PROXVN_UPDATE_REEXEC"), os.Getenv("PROXVN_TEST_TOKEN"), cwd})
}
