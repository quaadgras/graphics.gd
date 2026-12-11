package main

import (
	"fmt"
	"os"
	"strings"

	"graphics.gd/internal/gdjson"
	"runtime.link/api/xray"
)

func main() {
	if err := work(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func check(class gdjson.Class, method gdjson.Method, name string, gdtype string) {
	if _, _, ok := gdjson.TypedDictionary(gdtype); ok {
		// the specification's key and value types are enough, unless what is
		// within a nested Array or Dictionary has to be looked up.
		if !gdjson.Structured(gdtype) {
			return
		}
		gdtype = "Dictionary"
	}
	if after, ok := strings.CutPrefix(gdtype, "typedarray::"); ok {
		gdtype = after
		check(class, method, name, gdtype)
		return
	}
	if gdjson.Returnables[class.Name+"."+method.Name][name] != nil {
		return
	}
	if gdtype == "Dictionary" {
		key := (class.Name + "." + method.Name + "." + name)
		if _, ok := gdjson.Structables[key]; !ok {
			fmt.Printf("%q\n", key)
		}
	}
	if gdtype == "Array" {
		key := (class.Name + "." + method.Name + "." + name)
		_, unpackable := gdjson.Unpackables[strings.TrimSuffix(key, ".")]
		if _, ok := gdjson.Structables[key]; !ok && !unpackable {
			fmt.Printf("%q\n", key)
		}
	}
}

func work() error {
	spec, err := gdjson.LoadSpecification()
	if err != nil {
		return xray.New(err)
	}
	for _, class := range spec.Classes {
		for _, method := range class.Methods {
			for _, arg := range method.Arguments {
				check(class, method, arg.Name, arg.Type)
			}
			check(class, method, "", method.ReturnValue.Type)
		}
	}
	return nil
}
