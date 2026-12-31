//go:build !darwin

package main

import "github.com/wailsapp/wails/v2/pkg/options/mac"

func macOptions(name, about string, file func(string), url func(string)) *mac.Options { return nil }
