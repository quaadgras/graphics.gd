/*
[gdscript]
var items := ["Potion of Healing", "Greater Health Potion", "Poison Vial"]
var fuzzy := FuzzySearch.new()

for result in fuzzy.search_all("health potion", items):
	# Prints "Greater Health Potion", "Potion of Healing"
	print(result.target)
[/gdscript]
[csharp]
string[] items = ["Potion of Healing", "Greater Health Potion", "Poison Vial"];
FuzzySearch fuzzy = new();

foreach (var result in fuzzy.SearchAll("health potion", items))
{
	// Prints "Greater Health Potion", "Potion of Healing"
	GD.Print(result.Target);
}
[/csharp]
*/

package main

import (
	"fmt"

	"graphics.gd/classdb/FuzzySearch"
)

func ExampleFuzzySearch() {
	var items = []string{"Potion of Healing", "Greater Health Potion", "Poison Vial"}
	var fuzzy = FuzzySearch.New()
	for _, result := range fuzzy.SearchAll("health potion", items) {
		// Prints "Greater Health Potion", "Potion of Healing"
		fmt.Println(result.Target())
	}
}
