use std::alloc::{GlobalAlloc, Layout, System};
use std::cell::Cell;
use std::ptr;
use stuhelper_core_ffi::{sh_core_cancel_token_new, sh_core_sha256_stream_init};

struct TestAllocator;
#[global_allocator]
static ALLOCATOR: TestAllocator = TestAllocator;

// Only fail the allocation under test, never a concurrent test harness allocation.
thread_local! { static FAIL_NEXT: Cell<bool> = const { Cell::new(false) }; }

unsafe impl GlobalAlloc for TestAllocator {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        if FAIL_NEXT.replace(false) {
            return ptr::null_mut();
        }
        unsafe { System.alloc(layout) }
    }

    unsafe fn dealloc(&self, ptr: *mut u8, layout: Layout) {
        unsafe { System.dealloc(ptr, layout) }
    }
}

#[test]
fn handle_constructors_return_null_on_allocation_failure() {
    FAIL_NEXT.set(true);
    assert!(sh_core_cancel_token_new().is_null());
    FAIL_NEXT.set(true);
    assert!(sh_core_sha256_stream_init().is_null());
}
