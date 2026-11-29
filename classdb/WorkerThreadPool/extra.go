package WorkerThreadPool

import (
	_ "unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
)

// AddNativeTask queues action to run on one of the pool's threads. It is
// [AddTask] without a Callable being made for the action, and without a task
// to wait for: nothing is returned.
func AddNativeTask(action func(), high_priority bool, description string) {
	once.Do(singleton)
	text := gdunsafe.UTF8.Decode(description)
	defer gdunsafe.Free(text)
	addTask(gdcast.To[uintptr](gdreference.GetObject(self[0].AsObject()[0])), action, high_priority, uintptr(gdcast.StringWord(text)[0]))
}

// AddNativeGroupTask queues action to run once for each index below
// elements, spread over at most tasks_needed of the pool's threads (-1 for
// as many as it has). It is [AddGroupTaskOptions] without a Callable being
// made for the action, and without a group to wait for: nothing is returned.
func AddNativeGroupTask(action func(index int), elements int, tasks_needed int, high_priority bool, description string) {
	once.Do(singleton)
	text := gdunsafe.UTF8.Decode(description)
	defer gdunsafe.Free(text)
	addGroupTask(gdcast.To[uintptr](gdreference.GetObject(self[0].AsObject()[0])), action, elements, tasks_needed, high_priority, uintptr(gdcast.StringWord(text)[0]))
}

// These are the engine's, by way of graphics.gd, which has no reason to
// export what is about this class alone.

//go:linkname addTask graphics%2egd.workerThreadPoolAddTask
func addTask(pool uintptr, fn func(), highPriority bool, description uintptr)

//go:linkname addGroupTask graphics%2egd.workerThreadPoolAddGroupTask
func addGroupTask(pool uintptr, fn func(index int), elements, threads int, highPriority bool, description uintptr)
