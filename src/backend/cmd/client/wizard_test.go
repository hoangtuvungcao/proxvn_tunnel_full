package main

import (
	"reflect"
	"testing"
)

func TestExpandSubcommand(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"http", "3000"}, []string{"--proto", "http", "3000"}},
		{[]string{"--server", "x:1", "http", "3000"}, []string{"--server", "x:1", "--proto", "http", "3000"}},
		{[]string{"--ui=false", "tcp", "22"}, []string{"--ui=false", "--proto", "tcp", "22"}},
		{[]string{"share", "./d", "--permissions", "r"}, []string{"--file", "./d", "--permissions", "r"}},
		{[]string{"--subdomain", "http", "3000"}, []string{"--subdomain", "http", "3000"}},
		{[]string{"3000"}, []string{"3000"}},
	}
	for _, c := range cases {
		if got := expandSubcommand(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("expandSubcommand(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
