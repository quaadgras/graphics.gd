/*
var orientation := Input.get_device_orientation()
var euler := orientation.get_euler()
var roll := euler.z  # Device roll angle in radians.
*/

package main

import (
	"graphics.gd/classdb/Input"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Quaternion"
)

func Input_GetDeviceOrientation() {
	var orientation = Input.GetDeviceOrientation()
	var euler = Quaternion.EulerRadians(Angle.OrderYXZ, orientation)
	var roll = euler.Z // Device roll angle in radians.
	_ = roll
}
