/**************************************************************************/
/*  test_quaternion.cpp                                                   */
/**************************************************************************/
/*                         This file is part of:                          */
/*                             GODOT ENGINE                               */
/*                        https://godotengine.org                         */
/**************************************************************************/
/* Copyright (c) 2014-present Godot Engine contributors (see AUTHORS.md). */
/* Copyright (c) 2007-2014 Juan Linietsky, Ariel Manzur.                  */
/*                                                                        */
/* Permission is hereby granted, free of charge, to any person obtaining  */
/* a copy of this software and associated documentation files (the        */
/* "Software"), to deal in the Software without restriction, including    */
/* without limitation the rights to use, copy, modify, merge, publish,    */
/* distribute, sublicense, and/or sell copies of the Software, and to     */
/* permit persons to whom the Software is furnished to do so, subject to  */
/* the following conditions:                                              */
/*                                                                        */
/* The above copyright notice and this permission notice shall be         */
/* included in all copies or substantial portions of the Software.        */
/*                                                                        */
/* THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,        */
/* EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF     */
/* MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. */
/* IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY   */
/* CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,   */
/* TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE      */
/* SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.                 */
/**************************************************************************/

// Ported from Godot 4.8's tests: test_quaternion.cpp

package Quaternion_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Euler"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Quaternion"
	"graphics.gd/variant/Vector3"
)

// approx is doctest::Approx with its default tolerance:
// |got-want| < 100*FLT_EPSILON * (1 + max(|got|, |want|)).
func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func eulerRadians(x, y, z float64) Euler.Radians {
	return Euler.Radians{X: Angle.Radians(x), Y: Angle.Radians(y), Z: Angle.Radians(z)}
}

// fromBasis is the Go spelling of Quaternion(Basis).
func fromBasis(b Basis.XYZ) Quaternion.IJKX {
	q := Basis.AsQuaternion(b)
	return Quaternion.IJKX{q.I, q.J, q.K, q.X}
}

// axisAngle is the Go spelling of Quaternion(axis, angle), via Basis(Vector3, float)
// and Basis.get_rotation_quaternion.
func axisAngle(axis Vector3.XYZ, angle float64) Quaternion.IJKX {
	return fromBasis(Basis.RotatesAxisAngle(axis, Angle.Radians(angle)))
}

func checkComponents(t *testing.T, q Quaternion.IJKX, want [4]float64) {
	t.Helper()
	got := Quaternion.AsArray(q)
	for i := range 4 {
		approx(t, float64(got[i]), want[i])
	}
}

// [Quaternion] Default Construct
func TestGodotDefaultConstruct(t *testing.T) {
	q := Quaternion.New()
	gdtests.That(t, q.I, Float.X(0))
	gdtests.That(t, q.J, Float.X(0))
	gdtests.That(t, q.K, Float.X(0))
	gdtests.That(t, q.X, Float.X(1))
}

// [Quaternion] Construct x,y,z,w
func TestGodotConstructXYZW(t *testing.T) {
	q := Quaternion.IJKX{I: 0.2391, J: 0.099, K: 0.3696, X: 0.8924}
	approx(t, float64(q.I), 0.2391)
	approx(t, float64(q.J), 0.099)
	approx(t, float64(q.K), 0.3696)
	approx(t, float64(q.X), 0.8924)
}

// [Quaternion] Construct AxisAngle 1
func TestGodotConstructAxisAngle1(t *testing.T) {
	q := axisAngle(Vector3.New(1.0, 0.0, 0.0), math.Pi*120.0/180.0)
	checkComponents(t, q, [4]float64{0.866025, 0.0, 0.0, 0.5})
}

// [Quaternion] Construct AxisAngle 2
func TestGodotConstructAxisAngle2(t *testing.T) {
	q := axisAngle(Vector3.New(0.0, 1.0, 0.0), math.Pi*30.0/180.0)
	checkComponents(t, q, [4]float64{0.0, 0.258819, 0.0, 0.965926})
}

// [Quaternion] Construct AxisAngle 3
func TestGodotConstructAxisAngle3(t *testing.T) {
	q := axisAngle(Vector3.New(0.0, 0.0, 1.0), math.Pi*60.0/180.0)
	checkComponents(t, q, [4]float64{0.0, 0.0, 0.5, 0.866025})
}

// [Quaternion] Construct AxisAngle 4
func TestGodotConstructAxisAngle4(t *testing.T) {
	q := axisAngle(Vector3.Normalized(Vector3.New(1.0, 2.0, 0.5)), math.Pi*35.0/180.0)
	checkComponents(t, q, [4]float64{0.131239, 0.262478, 0.0656194, 0.953717})
}

// [Quaternion] Construct from Quaternion
func TestGodotConstructFromQuaternion(t *testing.T) {
	qSrc := axisAngle(Vector3.Normalized(Vector3.New(1.0, 2.0, 0.5)), math.Pi*35.0/180.0)
	q := qSrc
	checkComponents(t, q, [4]float64{0.131239, 0.262478, 0.0656194, 0.953717})
}

// [Quaternion] Construct Euler SingleAxis
func TestGodotConstructEulerSingleAxis(t *testing.T) {
	yaw := math.Pi * 45.0 / 180.0
	pitch := math.Pi * 30.0 / 180.0
	roll := math.Pi * 10.0 / 180.0
	checkComponents(t, Quaternion.FromEuler(eulerRadians(0.0, yaw, 0.0)), [4]float64{0.0, 0.382684, 0.0, 0.923879})
	checkComponents(t, Quaternion.FromEuler(eulerRadians(pitch, 0.0, 0.0)), [4]float64{0.258819, 0.0, 0.0, 0.965926})
	checkComponents(t, Quaternion.FromEuler(eulerRadians(0.0, 0.0, roll)), [4]float64{0.0, 0.0, 0.0871558, 0.996195})
}

// [Quaternion] Construct Euler YXZ dynamic axes
func TestGodotConstructEulerYXZDynamicAxes(t *testing.T) {
	yaw := math.Pi * 45.0 / 180.0
	pitch := math.Pi * 30.0 / 180.0
	roll := math.Pi * 10.0 / 180.0
	qY := Quaternion.FromEuler(eulerRadians(0.0, yaw, 0.0))
	qP := Quaternion.FromEuler(eulerRadians(pitch, 0.0, 0.0))
	qR := Quaternion.FromEuler(eulerRadians(0.0, 0.0, roll))
	checkYXZ := Quaternion.Mul(Quaternion.Mul(qY, qP), qR)
	eulerYXZ := eulerRadians(pitch, yaw, roll)
	q := Quaternion.FromEuler(eulerYXZ)
	for i := range 4 {
		approx(t, float64(Quaternion.AsArray(q)[i]), float64(Quaternion.AsArray(checkYXZ)[i]))
	}
	gdtests.That(t, Quaternion.IsApproximatelyEqual(q, checkYXZ), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.EulerRadians(Angle.OrderYXZ, q).Vector3(), eulerYXZ.Vector3()), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.EulerRadians(Angle.OrderYXZ, checkYXZ).Vector3(), eulerYXZ.Vector3()), true)
}

// [Quaternion] Construct Basis Euler
func TestGodotConstructBasisEuler(t *testing.T) {
	yaw := math.Pi * 45.0 / 180.0
	pitch := math.Pi * 30.0 / 180.0
	roll := math.Pi * 10.0 / 180.0
	eulerYXZ := eulerRadians(pitch, yaw, roll)
	qYXZ := Quaternion.FromEuler(eulerYXZ)
	q := fromBasis(Basis.FromEuler(eulerYXZ, Angle.OrderYXZ))
	gdtests.That(t, Quaternion.IsApproximatelyEqual(q, qYXZ), true)
}

// [Quaternion] Construct Basis Axes
func TestGodotConstructBasisAxes(t *testing.T) {
	eulerYXZ := eulerRadians(math.Pi*31.41/180.0, math.Pi*-49.16/180.0, math.Pi*12.34/180.0)
	iUnit := Vector3.New(0.5545787, 0.1823950, 0.8118957)
	jUnit := Vector3.New(-0.5249245, 0.8337420, 0.1712555)
	kUnit := Vector3.New(-0.6456754, -0.5211586, 0.5581192)
	qCalc := Quaternion.IJKX{I: 0.2016913, J: -0.4245716, K: 0.206033, X: 0.8582598}
	qLocal := Quaternion.Mul(Quaternion.Mul(
		Quaternion.FromEuler(eulerRadians(0.0, float64(eulerYXZ.Y), 0.0)),
		Quaternion.FromEuler(eulerRadians(float64(eulerYXZ.X), 0.0, 0.0))),
		Quaternion.FromEuler(eulerRadians(0.0, 0.0, float64(eulerYXZ.Z))))
	qEuler := Quaternion.FromEuler(eulerYXZ)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(qCalc, qLocal), true)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(qLocal, qEuler), true)
	basisAxes := Basis.FromEuler(eulerYXZ, Angle.OrderYXZ)
	q := fromBasis(basisAxes)
	gdtests.That(t, Vector3.IsApproximatelyEqual(basisAxes.X, iUnit), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(basisAxes.Y, jUnit), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(basisAxes.Z, kUnit), true)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(q, qCalc), true)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(Quaternion.Inverse(q), qCalc), false)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(q, qLocal), true)
	gdtests.That(t, Quaternion.IsApproximatelyEqual(q, qEuler), true)
	checkComponents(t, q, [4]float64{0.2016913, -0.4245716, 0.206033, 0.8582598})
}

// [Quaternion] Construct Shortest Arc For 180 Degree Arc
func TestGodotConstructShortestArcFor180DegreeArc(t *testing.T) {
	t.Skip("Quaternion(Vector3, Vector3) shortest-arc constructor has no Go equivalent (needs Vector3.get_any_perpendicular)")
	// up(0,1,0) down(0,-1,0) left(-1,0,0) right(1,0,0) forward(0,0,-1) back(0,0,1)
	// diagonal_up = Vector3(1.2, 2.3, 4.5).normalized(); diagonal_down = -diagonal_up
	// left_to_right = Quaternion(left, right); right_to_left = Quaternion(right, left)
	// CHECK(Quaternion(left, right).xform(left).is_equal_approx(right));
	// CHECK(Quaternion(right, left).xform(right).is_equal_approx(left));
	// CHECK(Quaternion(up, down).xform(up).is_equal_approx(down));
	// CHECK(Quaternion(down, up).xform(down).is_equal_approx(up));
	// CHECK(Quaternion(forward, back).xform(forward).is_equal_approx(back));
	// CHECK(Quaternion(back, forward).xform(back).is_equal_approx(forward));
	// CHECK(Quaternion(diagonal_up, diagonal_down).xform(diagonal_down).is_equal_approx(diagonal_up));
	// CHECK(Quaternion(diagonal_up, diagonal_down).xform(diagonal_up).is_equal_approx(diagonal_down));
	// CHECK(left_to_right.is_equal_approx(right_to_left.inverse()));
	// CHECK(Quaternion(diagonal_up, diagonal_up).is_equal_approx(Quaternion()));
	// All ten use the shortest-arc constructor above, which has no Go equivalent.
}

// [Quaternion] Get Euler Orders
func TestGodotGetEulerOrders(t *testing.T) {
	euler := eulerRadians(math.Pi*30.0/180.0, math.Pi*45.0/180.0, math.Pi*10.0/180.0)
	for _, order := range []Angle.Order{Angle.OrderXYZ, Angle.OrderXZY, Angle.OrderYXZ, Angle.OrderYZX, Angle.OrderZXY, Angle.OrderZYX} {
		basis := Basis.FromEuler(euler, order)
		q := fromBasis(basis)
		check := Quaternion.EulerRadians(order, q).Vector3()
		gdtests.That(t, Vector3.IsApproximatelyEqual(check, euler.Vector3()), true)
		gdtests.That(t, Vector3.IsApproximatelyEqual(check, Basis.AsEulerAngles(basis, order).Vector3()), true)
	}
}

// [Quaternion] Product (book)
func TestGodotProductBook(t *testing.T) {
	p := Quaternion.IJKX{I: 1.0, J: -2.0, K: 1.0, X: 3.0}
	q := Quaternion.IJKX{I: -1.0, J: 2.0, K: 3.0, X: 2.0}
	checkComponents(t, Quaternion.Mul(p, q), [4]float64{-9.0, -2.0, 11.0, 8.0})
}

// [Quaternion] Product
func TestGodotProduct(t *testing.T) {
	yaw := math.Pi * 45.0 / 180.0
	pitch := math.Pi * 30.0 / 180.0
	roll := math.Pi * 10.0 / 180.0
	qY := Quaternion.FromEuler(eulerRadians(0.0, yaw, 0.0))
	checkComponents(t, qY, [4]float64{0.0, 0.382684, 0.0, 0.923879})
	qP := Quaternion.FromEuler(eulerRadians(pitch, 0.0, 0.0))
	checkComponents(t, qP, [4]float64{0.258819, 0.0, 0.0, 0.965926})
	qR := Quaternion.FromEuler(eulerRadians(0.0, 0.0, roll))
	checkComponents(t, qR, [4]float64{0.0, 0.0, 0.0871558, 0.996195})
	checkComponents(t, Quaternion.Mul(qY, qP), [4]float64{0.239118, 0.369644, -0.099046, 0.892399})
	checkComponents(t, Quaternion.Mul(qR, Quaternion.Mul(qY, qP)), [4]float64{0.205991, 0.389078, -0.0208912, 0.897636})
}

// [Quaternion] xform unit vectors
func TestGodotXformUnitVectors(t *testing.T) {
	i := Vector3.New(1.0, 0.0, 0.0)
	j := Vector3.New(0.0, 1.0, 0.0)
	k := Vector3.New(0.0, 0.0, 1.0)
	q := axisAngle(Vector3.New(1.0, 0.0, 0.0), math.Pi*120.0/180.0)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(i, q), i), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(j, q), Vector3.New(0.0, -0.5, 0.866025)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(k, q), Vector3.New(0.0, -0.866025, -0.5)), true)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(i, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(j, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(k, q))), 1.0)
	q = axisAngle(Vector3.New(0.0, 1.0, 0.0), math.Pi*30.0/180.0)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(i, q), Vector3.New(0.866025, 0.0, -0.5)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(j, q), j), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(k, q), Vector3.New(0.5, 0.0, 0.866025)), true)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(i, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(j, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(k, q))), 1.0)
	q = axisAngle(Vector3.New(0.0, 0.0, 1.0), math.Pi*60.0/180.0)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(i, q), Vector3.New(0.5, 0.866025, 0.0)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(j, q), Vector3.New(-0.866025, 0.5, 0.0)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Quaternion.Rotate(k, q), k), true)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(i, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(j, q))), 1.0)
	approx(t, float64(Vector3.LengthSquared(Quaternion.Rotate(k, q))), 1.0)
}

// [Quaternion] xform vector
func TestGodotXformVector(t *testing.T) {
	euler := eulerRadians(math.Pi*31.41/180.0, math.Pi*-49.16/180.0, math.Pi*12.34/180.0)
	basisAxes := Basis.FromEuler(euler, Angle.OrderYXZ)
	q := fromBasis(basisAxes)
	vArb := Vector3.New(3.0, 4.0, 5.0)
	vRot := Quaternion.Rotate(vArb, q)
	vCompare := Basis.Transform(vArb, basisAxes)
	approx(t, float64(Vector3.LengthSquared(vRot)), float64(Vector3.LengthSquared(vArb)))
	gdtests.That(t, Vector3.IsApproximatelyEqual(vRot, vCompare), true)
}

// The C++ helper test_quat_vec_rotate (2 CHECKs) is never called by any TEST_CASE upstream.
// CHECK(v_rot.length_squared() == doctest::Approx(v_in.length_squared()));
// CHECK(v_rot.is_equal_approx(v_compare));

// [Quaternion] Finite number checks
func TestGodotFiniteNumberChecks(t *testing.T) {
	x := Float.X(math.NaN())
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: 1, K: 2, X: 3}), true)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: 1, K: 2, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: x, K: 2, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: 1, K: x, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: 1, K: 2, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: x, K: 2, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: 1, K: x, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: 1, K: 2, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: x, K: x, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: x, K: 2, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: 1, K: x, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: 0, J: x, K: x, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: 1, K: x, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: x, K: 2, X: x}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: x, K: x, X: 3}), false)
	gdtests.That(t, Quaternion.IsFinite(Quaternion.IJKX{I: x, J: x, K: x, X: x}), false)
}
