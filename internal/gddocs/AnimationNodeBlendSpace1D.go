/*
[gdscript]
var observer = tree.get("parameters/BlendSpace/observer")
observer.closest_point_changed.connect(on_closest_point_changed)
[/gdscript]
[csharp]
var observer = animationTree.Get("parameters/BlendSpace/observer").As<AnimationNodeObserverBlendSpace>();
observer.ClosestPointChanged += OnClosestPointChanged;
[/csharp]
*/

package main

import (
	"graphics.gd/classdb/AnimationNodeObserverBlendSpace"
	"graphics.gd/classdb/AnimationTree"
	"graphics.gd/variant/Object"
)

func ExampleAnimationNodeBlendSpace1D(tree AnimationTree.Instance) {
	var observer = Object.Get(tree, "parameters/BlendSpace/observer").(AnimationNodeObserverBlendSpace.Instance)
	observer.OnClosestPointChanged(func(closest_point_name string) {})
}
