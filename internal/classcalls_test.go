//go:build !generate

package gd_test

import (
	"bytes"
	"io"
	"runtime"
	"sync/atomic"
	"testing"
	"unsafe"

	"graphics.gd/classdb/FileAccess"
	"graphics.gd/classdb/Image"
	"graphics.gd/classdb/WorkerThreadPool"
	"graphics.gd/classdb/XMLParser"
	"graphics.gd/variant/Color"
)

// TestClassCalls covers what the class packages have of the engine's
// interface that is about one class each.
func TestClassCalls(t *testing.T) {
	t.Run("FileAccess", func(t *testing.T) {
		file := FileAccess.Open("user://classcalls.dat", FileAccess.WriteRead)
		if file == (FileAccess.Instance{}) {
			t.Fatal("could not open the file")
		}
		want := []byte("written without a copy")
		if n, err := file.Write(want); n != len(want) || err != nil {
			t.Fatalf("Write: %d, %v", n, err)
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(want)+8)
		n, _ := file.Read(got)
		if !bytes.Equal(got[:n], want) {
			t.Fatalf("Read: %q", got[:n])
		}
		file.Close()
	})
	t.Run("Image", func(t *testing.T) {
		image := Image.CreateEmpty(2, 2, false, Image.FormatRgba8)
		image.SetPixel(1, 0, Color.RGBA{R: 1, G: 0, B: 0, A: 1})
		data := image.GetData()
		for i, b := range data {
			if got := image.ByteAt(i); got != b {
				t.Fatalf("ByteAt(%d) = %d, want %d", i, got, b)
			}
		}
		if got := image.UnsafeData().AddBytes(4).Get(); got != 255 {
			t.Fatalf("UnsafeData: red of the second pixel is %d", got)
		}
		image.UnsafeMutate().AddBytes(5).Set(128)
		if got := image.ByteAt(5); got != 128 {
			t.Fatalf("UnsafeMutate: green of the second pixel is %d", got)
		}
	})
	t.Run("XMLParser", func(t *testing.T) {
		text := []byte("<root><leaf/></root>")
		parser := XMLParser.New()
		if err := parser.OpenUnsafe(unsafe.Pointer(&text[0]), len(text)); err != nil {
			t.Fatal(err)
		}
		if err := parser.Read(); err != nil {
			t.Fatal(err)
		}
		if name := parser.GetNodeName(); name != "root" {
			t.Fatalf("first node is %q", name)
		}
	})
	t.Run("WorkerThreadPool", func(t *testing.T) {
		if runtime.GOOS == "js" {
			t.Skip("the engine's worker threads cannot call into Go on the web")
		}
		done := make(chan struct{})
		WorkerThreadPool.AddNativeTask(func() { close(done) }, false, "classcalls")
		<-done
		ran := false
		task := WorkerThreadPool.AddTask(func() { ran = true }, false, "classcalls callable")
		if err := WorkerThreadPool.WaitForTaskCompletion(task); err != nil {
			t.Fatal(err)
		}
		if !ran {
			t.Fatal("the function of AddTask was not called")
		}
		var each [4]int32
		group := WorkerThreadPool.AddGroupTask(func(index int) { atomic.AddInt32(&each[index], 1) }, len(each), false, "classcalls callable group")
		WorkerThreadPool.WaitForGroupTaskCompletion(group)
		if each != [4]int32{1, 1, 1, 1} {
			t.Fatalf("the function of AddGroupTask was called %v times", each)
		}
		indices := make(chan int, 4)
		WorkerThreadPool.AddNativeGroupTask(func(index int) { indices <- index }, 4, -1, false, "classcalls group")
		seen := 0
		for range 4 {
			seen |= 1 << <-indices
		}
		if seen != 0b1111 {
			t.Fatalf("group task ran for %04b", seen)
		}
	})
}
