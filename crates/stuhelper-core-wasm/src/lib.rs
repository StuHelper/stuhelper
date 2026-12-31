//! Bare `wasm32v1-none` `#![no_std]` linear-memory ABI wrapper for `stuhelper-core-rs`.
//! Zero host imports, zero exported globals, strictly i32 export types, strict MVP bytecode.

#![no_std]

extern crate alloc;

use alloc::boxed::Box;
use core::alloc::Layout;
use core::slice;
use zeroize::Zeroize;

// Validate the entire range before constructing a slice or dereferencing a
// host offset. Growth during the call cannot shrink a previously valid range.
fn in_memory(ptr: u32, len: usize) -> bool {
    #[cfg(target_arch = "wasm32")]
    let end = core::arch::wasm32::memory_size::<0>() * 65_536;
    #[cfg(not(target_arch = "wasm32"))]
    let end = 0;
    ptr != 0 && (ptr as usize).checked_add(len).is_some_and(|n| n <= end)
}

fn valid_context(ptr: u32) -> bool {
    (ptr as usize).is_multiple_of(core::mem::align_of::<Sha256State>())
        && in_memory(ptr, core::mem::size_of::<Sha256State>())
}

use stuhelper_core_rs::error::ShErrorCode;
use stuhelper_core_rs::sha256::{
    SHA256_DIGEST_LEN, SHA256_MAX_CHUNK_BYTES, SHA256_MAX_ONESHOT_BYTES, Sha256State,
    sha256_oneshot,
};
use stuhelper_core_rs::wiki::{
    WIKI_MAX_INPUT_BYTES, WIKI_MAX_OUTPUT_BYTES, buffers_overlap, prepare_wiki_index,
};
use stuhelper_core_rs::{SH_CORE_ABI_VERSION, SH_CORE_CAPABILITIES, SH_CORE_MAX_ALLOC_BYTES};

#[cfg(target_arch = "wasm32")]
#[panic_handler]
fn panic_abort(_: &core::panic::PanicInfo<'_>) -> ! {
    core::arch::wasm32::unreachable()
}

#[cfg(target_arch = "wasm32")]
#[global_allocator]
static ALLOCATOR: dlmalloc::GlobalDlmalloc = dlmalloc::GlobalDlmalloc;

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_abi_version() -> u32 {
    SH_CORE_ABI_VERSION
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_capabilities() -> u32 {
    SH_CORE_CAPABILITIES as u32
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_alloc(byte_len: u32) -> u32 {
    let len = byte_len as usize;
    if len == 0 || len > SH_CORE_MAX_ALLOC_BYTES {
        return 0;
    }
    let Ok(layout) = Layout::from_size_align(len, 8) else {
        return 0;
    };
    let ptr_val = unsafe { alloc::alloc::alloc(layout) };
    ptr_val as usize as u32
}

/// # Safety
/// Use the offset and exact length of an exclusively owned, live `sh_core_alloc` buffer.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_free(ptr_val: u32, byte_len: u32) {
    let len = byte_len as usize;
    if len == 0 || len > SH_CORE_MAX_ALLOC_BYTES || !in_memory(ptr_val, len) {
        return;
    }
    if let Ok(layout) = Layout::from_size_align(len, 8) {
        unsafe {
            let data = ptr_val as usize as *mut u8;
            slice::from_raw_parts_mut(data, len).zeroize();
            alloc::alloc::dealloc(data, layout);
        }
    }
}

/// # Safety
/// Use live, disjoint host allocations for the SHWK input, output and length word.
/// The output and length word must be exclusively writable.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_wiki_index_v1(
    in_ptr: u32,
    in_len: u32,
    out_ptr: u32,
    out_cap: u32,
    out_len_ptr: u32,
    _cancel_token: u32,
) -> i32 {
    if !in_memory(out_len_ptr, 4) || !out_len_ptr.is_multiple_of(4) || in_ptr == 0 || in_len == 0 {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let len = in_len as usize;
    if len > WIKI_MAX_INPUT_BYTES || out_cap as usize > WIKI_MAX_OUTPUT_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if !in_memory(in_ptr, len)
        || buffers_overlap(
            in_ptr as usize,
            len,
            out_ptr as usize,
            out_cap as usize,
            out_len_ptr as usize,
        )
    {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let input = unsafe { slice::from_raw_parts(in_ptr as usize as *const u8, len) };
    let plan = match prepare_wiki_index(input, None) {
        Ok(v) => v,
        Err(e) => return e.as_i32(),
    };
    let required = match plan.encoded_len() {
        Ok(v) => v,
        Err(e) => return e.as_i32(),
    };
    unsafe { *(out_len_ptr as usize as *mut u32) = required as u32 };
    if (out_cap as usize) < required {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if !in_memory(out_ptr, out_cap as usize) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    // SAFETY: checked, exclusive host storage. The input remains borrowed.
    let output = unsafe { slice::from_raw_parts_mut(out_ptr as *mut _, required) };
    match plan.write_into(output) {
        Ok(()) => ShErrorCode::Ok.as_i32(),
        Err(e) => e.as_i32(),
    }
}

/// # Safety
/// Keep the input readable and the digest destination exclusively writable.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_oneshot(
    in_ptr: u32,
    in_len: u32,
    out32_ptr: u32,
    out_cap: u32,
) -> i32 {
    let len = in_len as usize;
    if len > SHA256_MAX_ONESHOT_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if len > 0 && !in_memory(in_ptr, len) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    if (out_cap as usize) < SHA256_DIGEST_LEN {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if !in_memory(out32_ptr, out_cap as usize) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let input = if len == 0 {
        &[]
    } else {
        unsafe { slice::from_raw_parts(in_ptr as usize as *const u8, len) }
    };
    let digest = sha256_oneshot(input);
    let dst = out32_ptr as usize as *mut u8;
    let mut i = 0;
    while i < SHA256_DIGEST_LEN {
        unsafe { *dst.add(i) = digest[i] };
        i += 1;
    }
    ShErrorCode::Ok.as_i32()
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_sha256_stream_init() -> u32 {
    // SAFETY: the nonzero layout matches Box::from_raw in stream_free.
    let ctx = unsafe { alloc::alloc::alloc(Layout::new::<Sha256State>()).cast::<Sha256State>() };
    if ctx.is_null() {
        return 0;
    }
    unsafe { ctx.write(Sha256State::new()) };
    ctx as usize as u32
}

/// # Safety
/// Use a live, exclusive stream handle and a disjoint readable input chunk.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_update(
    ctx_ptr: u32,
    chunk_ptr: u32,
    chunk_len: u32,
) -> i32 {
    if !valid_context(ctx_ptr) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let len = chunk_len as usize;
    if len > SHA256_MAX_CHUNK_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if len > 0 && !in_memory(chunk_ptr, len) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let chunk = if len == 0 {
        &[]
    } else {
        unsafe { slice::from_raw_parts(chunk_ptr as usize as *const u8, len) }
    };
    let ctx = unsafe { &mut *(ctx_ptr as usize as *mut Sha256State) };
    if ctx.update(chunk) {
        ShErrorCode::Ok.as_i32()
    } else {
        ShErrorCode::InvalidArg.as_i32()
    }
}

/// # Safety
/// Use a live, exclusive stream handle and a separate writable digest buffer.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_finalize(
    ctx_ptr: u32,
    out32_ptr: u32,
    out_cap: u32,
) -> i32 {
    if !valid_context(ctx_ptr) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    if (out_cap as usize) < SHA256_DIGEST_LEN {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if !in_memory(out32_ptr, out_cap as usize) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let mut digest = [0u8; SHA256_DIGEST_LEN];
    let ctx = unsafe { &mut *(ctx_ptr as usize as *mut Sha256State) };
    if !ctx.finalize_into(&mut digest) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let dst = out32_ptr as usize as *mut u8;
    let mut i = 0;
    while i < SHA256_DIGEST_LEN {
        unsafe { *dst.add(i) = digest[i] };
        i += 1;
    }
    ShErrorCode::Ok.as_i32()
}

/// # Safety
/// Transfer an exclusively owned handle returned by `sh_core_sha256_stream_init` exactly once.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_free(ctx_ptr: u32) {
    if !valid_context(ctx_ptr) {
        return;
    }
    let _ = unsafe { Box::from_raw(ctx_ptr as usize as *mut Sha256State) };
}
