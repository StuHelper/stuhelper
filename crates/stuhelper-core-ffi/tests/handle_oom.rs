use std::alloc::{GlobalAlloc, Layout, System};
use std::cell::Cell;
use std::ptr;
use stuhelper_core_ffi::{
    sh_core_cancel_token_new, sh_core_sha256_stream_init, sh_core_wiki_index_v1,
};
use stuhelper_core_rs::error::ShErrorCode;

struct TestAllocator;
#[global_allocator]
static ALLOCATOR: TestAllocator = TestAllocator;

// Only fail the allocation under test, never a concurrent test harness allocation.
thread_local! {
    static FAIL_NEXT: Cell<bool> = const { Cell::new(false) };
    static DENY_SIZE: Cell<usize> = const { Cell::new(0) };
}

unsafe impl GlobalAlloc for TestAllocator {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        if FAIL_NEXT.replace(false) || DENY_SIZE.get() == layout.size() {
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

#[test]
fn dense_toc_writes_exact_shwi_without_an_output_sized_allocation() {
    let mut input = b"SHWK\x01\0\0\0\xc9\0\0\0\0\0\0\0\xff\xff\xff\xff\0\0\0\0".to_vec();
    let mut expected = b"SHWI\x01\0\x02\0\x64\0\0\0\x64\0\0\0".to_vec();
    let mut headings = Vec::new();
    for block in 0..100u32 {
        let heading = 2 * block + 1;
        let anchor = format!("chapter-title-{block}");
        input.extend(heading.to_le_bytes());
        input.extend([0, 0, 0, 0, 1, 2, anchor.len() as u8, 0]);
        input.extend(anchor.as_bytes());
        input.extend((heading + 1).to_le_bytes());
        input.extend(heading.to_le_bytes());
        input.extend([12, 0, 0, 0]);

        expected.extend(heading.to_le_bytes());
        expected.extend((heading + 2).to_le_bytes());
        expected.extend([1, 2, 0, 0]);
        headings.extend(heading.to_le_bytes());
        headings.extend(block.to_le_bytes());
        headings.extend([2, 0, anchor.len() as u8, 0]);
        headings.extend(anchor.as_bytes());
    }
    expected.extend(headings);
    assert_eq!((input.len(), expected.len()), (4014, 4006));

    let mut output = vec![0xa5; expected.len() + 1];
    for (cap, status) in [(4006, ShErrorCode::Ok), (3216, ShErrorCode::BufferTooSmall)] {
        output.fill(0xa5);
        let mut len = 0;
        DENY_SIZE.set(expected.len());
        let rc = unsafe {
            sh_core_wiki_index_v1(
                input.as_ptr(),
                input.len() as u32,
                output.as_mut_ptr(),
                cap,
                &mut len,
                ptr::null(),
            )
        };
        DENY_SIZE.set(0);
        assert_eq!(rc, status.as_i32());
        assert_eq!(len as usize, expected.len());
        if status == ShErrorCode::Ok {
            assert_eq!(&output[..expected.len()], &expected);
            assert_eq!(output[expected.len()], 0xa5);
        } else {
            assert!(output.iter().all(|&byte| byte == 0xa5));
        }
    }
}
