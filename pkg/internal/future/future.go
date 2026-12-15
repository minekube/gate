package future

import (
	"sync"
)

// Future is a struct that holds a value of type T, a slice of callbacks to be called when the value is set,
// a boolean to track if the callbacks have been called, and a mutex for thread safety.
type Future[T any] struct {
	value     T          // The value that completes the Future
	callback  []func(T)  // The callbacks that get called when the Future is completed
	completed bool       // A flag to check if the Future is completed
	mu        sync.Mutex // Mutex for thread safety
}

// New returns a new Future.
func New[T any]() *Future[T] {
	return &Future[T]{}
}

// ThenAccept registers a callback to be called when the Future is completed.
// Callbacks run outside f.mu, so a callback may complete or register on the
// same future without deadlocking.
func (f *Future[T]) ThenAccept(callback func(T)) *Future[T] {
	f.mu.Lock()
	if f.completed {
		value := f.value
		f.mu.Unlock()
		callFutureCallback(callback, value)
		return f
	}
	f.callback = append(f.callback, callback)
	f.mu.Unlock()
	return f
}

// ThenCompose registers a callback to be called when the Future is completed and returns a new Future.
// A panicking or nil-returning callback still completes the composed future so
// downstream waiters never hang.
func ThenCompose[T any, U any](f *Future[T], callback func(T) *Future[U]) *Future[U] {
	out := New[U]()
	f.ThenAccept(func(value T) {
		defer func() {
			if r := recover(); r != nil {
				var zero U
				out.Complete(zero)
			}
		}()
		next := callback(value)
		if next == nil {
			var zero U
			out.Complete(zero)
			return
		}
		next.ThenAccept(func(v U) {
			out.Complete(v)
		})
	})
	return out
}

// Complete sets the value and calls the registered callbacks if they haven't been called yet.
// Callbacks run outside f.mu, and each callback is isolated so a panic cannot
// strand later callbacks.
func (f *Future[T]) Complete(value T) *Future[T] {
	f.mu.Lock()
	if f.completed {
		f.mu.Unlock()
		return f
	}
	f.value = value
	f.completed = true
	callbacks := f.callback
	f.callback = nil
	f.mu.Unlock()
	for _, fn := range callbacks {
		callFutureCallback(fn, value)
	}
	return f
}

func callFutureCallback[T any](callback func(T), value T) {
	defer func() {
		_ = recover()
	}()
	callback(value)
}
