package gd

import (
	"iter"
	"reflect"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/pointers"
	VariantPkg "graphics.gd/variant"
	AABBType "graphics.gd/variant/AABB"
	BasisType "graphics.gd/variant/Basis"
	ColorType "graphics.gd/variant/Color"
	PlaneType "graphics.gd/variant/Plane"
	ProjectionType "graphics.gd/variant/Projection"
	QuaternionType "graphics.gd/variant/Quaternion"
	RIDType "graphics.gd/variant/RID"
	Rect2Type "graphics.gd/variant/Rect2"
	Rect2iType "graphics.gd/variant/Rect2i"
	StringType "graphics.gd/variant/String"
	Transform2DType "graphics.gd/variant/Transform2D"
	Transform3DType "graphics.gd/variant/Transform3D"
	Vector2Type "graphics.gd/variant/Vector2"
	Vector2iType "graphics.gd/variant/Vector2i"
	Vector3Type "graphics.gd/variant/Vector3"
	Vector3iType "graphics.gd/variant/Vector3i"
	Vector4Type "graphics.gd/variant/Vector4"
	Vector4iType "graphics.gd/variant/Vector4i"
)

func InternalVariant(extract VariantPkg.Any) Variant {
	if extract.Type() == VariantPkg.TypeNil {
		return Variant{}
	}
	proxy, state := VariantPkg.Proxy(extract, newVariantProxy)
	return proxy.load(state)
}

func (proxy VariantProxy) Bool(raw complex128) bool {
	return variantAsValueType[bool](proxy.load(raw))
}
func (proxy VariantProxy) Int(raw complex128) int64 {
	return variantAsValueType[int64](proxy.load(raw))
}
func (proxy VariantProxy) Float(raw complex128) float64 {
	return variantAsValueType[float64](proxy.load(raw))
}
func (proxy VariantProxy) Vector2(raw complex128) Vector2Type.XY {
	return variantAsValueType[Vector2Type.XY](proxy.load(raw))
}
func (proxy VariantProxy) Vector2i(raw complex128) Vector2iType.XY {
	return variantAsValueType[Vector2iType.XY](proxy.load(raw))
}
func (proxy VariantProxy) Rect2(raw complex128) Rect2Type.PositionSize {
	return variantAsValueType[Rect2Type.PositionSize](proxy.load(raw))
}
func (proxy VariantProxy) Rect2i(raw complex128) Rect2iType.PositionSize {
	return variantAsValueType[Rect2iType.PositionSize](proxy.load(raw))
}
func (proxy VariantProxy) Vector3(raw complex128) Vector3Type.XYZ {
	return variantAsValueType[Vector3Type.XYZ](proxy.load(raw))
}
func (proxy VariantProxy) Vector3i(raw complex128) Vector3iType.XYZ {
	return variantAsValueType[Vector3iType.XYZ](proxy.load(raw))
}
func (proxy VariantProxy) Transform2D(raw complex128) Transform2DType.OriginXY {
	return variantAsValueType[Transform2DType.OriginXY](proxy.load(raw))
}
func (proxy VariantProxy) Vector4(raw complex128) Vector4Type.XYZW {
	return variantAsValueType[Vector4Type.XYZW](proxy.load(raw))
}
func (proxy VariantProxy) Vector4i(raw complex128) Vector4iType.XYZW {
	return variantAsValueType[Vector4iType.XYZW](proxy.load(raw))
}
func (proxy VariantProxy) Plane(raw complex128) PlaneType.NormalD {
	return variantAsValueType[PlaneType.NormalD](proxy.load(raw))
}
func (proxy VariantProxy) Quaternion(raw complex128) QuaternionType.IJKX {
	return variantAsValueType[QuaternionType.IJKX](proxy.load(raw))
}
func (proxy VariantProxy) AABB(raw complex128) AABBType.PositionSize {
	return variantAsValueType[AABBType.PositionSize](proxy.load(raw))
}

// The engine stores a basis by rows, Go by columns (axes).
func (proxy VariantProxy) Basis(raw complex128) BasisType.XYZ {
	return BasisType.Transposed(variantAsValueType[BasisType.XYZ](proxy.load(raw)))
}
func (proxy VariantProxy) Transform3D(raw complex128) Transform3DType.BasisOrigin {
	return Transposed(variantAsValueType[Transform3DType.BasisOrigin](proxy.load(raw)))
}
func (proxy VariantProxy) Projection(raw complex128) ProjectionType.XYZW {
	return variantAsValueType[ProjectionType.XYZW](proxy.load(raw))
}
func (proxy VariantProxy) Color(raw complex128) ColorType.RGBA {
	return variantAsValueType[ColorType.RGBA](proxy.load(raw))
}
func (proxy VariantProxy) Interface(raw complex128) any {
	return proxy.load(raw).ConvenientInterface()
}
func (proxy VariantProxy) RID(raw complex128) RIDType.Any {
	return variantAsValueType[RIDType.Any](proxy.load(raw))
}
func (proxy VariantProxy) Bytes(raw complex128) []byte {
	packed := variantAsPointerType[PackedByteArray](proxy.load(raw))
	return packed.Bytes()
}

func (proxy VariantProxy) New(val any) complex128 {
	return proxy.store(NewVariant(val))
}
func (proxy VariantProxy) NewBool(val bool) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewInt(val int64) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewFloat(val float64) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector2(val Vector2Type.XY) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector2i(val Vector2iType.XY) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewRect2(val Rect2Type.PositionSize) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewRect2i(val Rect2iType.PositionSize) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector3(val Vector3Type.XYZ) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector3i(val Vector3iType.XYZ) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewTransform2D(val Transform2DType.OriginXY) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector4(val Vector4Type.XYZW) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewVector4i(val Vector4iType.XYZW) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewPlane(val PlaneType.NormalD) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewQuaternion(val QuaternionType.IJKX) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewAABB(val AABBType.PositionSize) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewBasis(val BasisType.XYZ) complex128 {
	val = BasisType.Transposed(val) // (rows, as the engine stores it)
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewTransform3D(val Transform3DType.BasisOrigin) complex128 {
	val = Transposed(val) // (rows, as the engine stores it)
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewProjection(val ProjectionType.XYZW) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewColor(val ColorType.RGBA) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}
func (proxy VariantProxy) NewRID(val RIDType.Any) complex128 {
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(val)))
}

func (proxy VariantProxy) NewBytes(val []byte) complex128 {
	var arr = pointers.Get(NewPackedByteSlice(val))
	return proxy.store(pointers.New[Variant](gdunsafe.NewVariant(arr)))
}

func (proxy VariantProxy) Convert(raw complex128, rtype reflect.Type) reflect.Value {
	rvalue, err := convertVariantToDesiredGoType(proxy.load(raw), rtype)
	if err != nil {
		panic(err)
	}
	return rvalue
}
func (VariantProxy) AssignableTo(raw complex128, rtype reflect.Type) bool { return true }
func (VariantProxy) ConvertibleTo(complex128, reflect.Type) bool          { return true }
func (VariantProxy) Calculate(complex128, VariantPkg.Operator, complex128) VariantPkg.Any {
	panic("not implemented")
}
func (VariantProxy) Call(complex128, StringType.Unicode, ...VariantPkg.Any) VariantPkg.Any {
	panic("not implemented")
}
func (VariantProxy) Has(complex128, VariantPkg.Any) bool {
	panic("not implemented")
}
func (VariantProxy) Set(complex128, VariantPkg.Any, VariantPkg.Any) bool {
	panic("not implemented")
}
func (VariantProxy) Get(complex128, VariantPkg.Any) (VariantPkg.Any, bool) {
	panic("not implemented")
}
func (VariantProxy) Iter(complex128) iter.Seq2[VariantPkg.Any, VariantPkg.Any] {
	panic("not implemented")
}
func (VariantProxy) Hash(complex128, int) uint32 {
	panic("not implemented")
}
func (VariantProxy) Duplicate(raw complex128) VariantPkg.Any {
	panic("not implemented")
}
func (proxy VariantProxy) Type(raw complex128) VariantPkg.Type {
	return VariantPkg.Type(proxy.load(raw).Type())
}
func (proxy VariantProxy) String(raw complex128) string {
	// the text is freed at once, untracked: a tracked temporary here races
	// the main thread's Cycle when called off it (as in StringName.String).
	return pointers.Get(proxy.load(raw)).String()
}

func (proxy VariantProxy) KeepAlive(val complex128) bool {
	return !pointers.Bad(proxy.load(val))
}
func (proxy VariantProxy) Free(val complex128) {
	proxy.load(val).Free()
}
